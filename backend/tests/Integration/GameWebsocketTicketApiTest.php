<?php

namespace App\Tests\Integration;

use App\Domain\Game\Game;

class GameWebsocketTicketApiTest extends ApiTestCase
{
    public function testWebsocketTicketEndpointRequiresAuthentication(): void
    {
        $this->jsonRequest('POST', '/games/00000000-0000-7000-8000-000000000001/websocket-ticket');

        self::assertResponseStatusCodeSame(401);
    }

    public function testWebsocketTicketEndpointEnforcesAccessAndIssuesTicketForGameParticipants(): void
    {
        $fixture = $this->startedGameFixture('ws-ticket');
        $outsiderToken = $this->registerAndLogin('ws-outsider@example.test', 'Ws Outsider');

        $this->jsonRequest('POST', '/games/00000000-0000-7000-8000-000000000000/websocket-ticket', token: $fixture['ownerToken']);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('POST', '/games/'.$fixture['gameId'].'/websocket-ticket', token: $outsiderToken);
        self::assertResponseStatusCodeSame(403);

        $this->jsonRequest('POST', '/games/'.$fixture['gameId'].'/websocket-ticket', token: $fixture['ownerToken']);
        self::assertResponseIsSuccessful();
        $ownerResponse = $this->jsonResponse();

        self::assertIsString($ownerResponse['ticket']);
        self::assertNotSame('', $ownerResponse['ticket']);
        self::assertIsString($ownerResponse['expiresAt']);
        self::assertSame('runtime_ws', $ownerResponse['route']);
        self::assertStringStartsWith('ws://127.0.0.1:8091/ws?ticket=', (string) $ownerResponse['websocketUrl']);
        self::assertStringNotContainsString(':8081', (string) $ownerResponse['websocketUrl']);
        self::assertSame($fixture['gameId'], $ownerResponse['claims']['gameId']);
        self::assertSame('player', $ownerResponse['claims']['role']);
        self::assertSame(['view', 'command'], $ownerResponse['claims']['permissions']);
        $runtimeSecret = static::getContainer()->getParameter('game_runtime_ticket_secret');
        self::assertIsString($runtimeSecret);
        self::assertTrue($this->ticketSignatureMatches($ownerResponse['ticket'], $runtimeSecret));
        $appSecret = static::getContainer()->getParameter('kernel.secret');
        if (is_string($appSecret) && $appSecret !== $runtimeSecret) {
            self::assertFalse($this->ticketSignatureMatches($ownerResponse['ticket'], $appSecret));
        }

        $this->jsonRequest('POST', '/games/'.$fixture['gameId'].'/websocket-ticket', token: $fixture['playerToken']);
        self::assertResponseIsSuccessful();
        $playerResponse = $this->jsonResponse();
        self::assertIsString($playerResponse['ticket']);
        self::assertSame('runtime_ws', $playerResponse['route']);
        self::assertSame(['view', 'command'], $playerResponse['claims']['permissions']);
        $metrics = static::getContainer()->get(\App\Infrastructure\Observability\RequestPerformanceContext::class)->metrics();
        self::assertLessThanOrEqual(5, $metrics['query_count'], 'Ticket access must not hydrate the game, room or player collections.');
    }

    public function testWebsocketTicketAssignsRuntimeViewerMaskForLegacySnapshots(): void
    {
        $fixture = $this->startedGameFixture('ws-ticket-legacy-mask');
        $game = $this->entityManager->getRepository(Game::class)->find($fixture['gameId']);
        self::assertInstanceOf(Game::class, $game);

        $legacySnapshot = $game->snapshot();
        unset($legacySnapshot['visibility']);
        $game->replaceSnapshot($legacySnapshot);
        $this->entityManager->flush();
        $this->entityManager->clear();

        $this->jsonRequest('POST', '/games/'.$fixture['gameId'].'/websocket-ticket', token: $fixture['ownerToken']);
        self::assertResponseIsSuccessful();
        $ownerMask = $this->ticketViewerMask((string) $this->jsonResponse()['ticket']);

        $this->jsonRequest('POST', '/games/'.$fixture['gameId'].'/websocket-ticket', token: $fixture['playerToken']);
        self::assertResponseIsSuccessful();
        $playerMask = $this->ticketViewerMask((string) $this->jsonResponse()['ticket']);

        self::assertGreaterThan(0, $ownerMask);
        self::assertGreaterThan(0, $playerMask);
        self::assertSame(0, $ownerMask & $playerMask);

        $this->jsonRequest('GET', '/games/'.$fixture['gameId'].'/snapshot', token: $fixture['ownerToken']);
        self::assertResponseIsSuccessful();
        $metrics = static::getContainer()->get(\App\Infrastructure\Observability\RequestPerformanceContext::class)->metrics();
        self::assertSame(1, $metrics['stages']['game.snapshot.players']['queries']);
        self::assertArrayHasKey('game.snapshot.project', $metrics['stages']);
    }

    /**
     * @return array{gameId: string, ownerToken: string, playerToken: string}
     */
    private function startedGameFixture(string $slug): array
    {
        $ownerToken = $this->registerAndLogin($slug.'-owner@example.test', 'Ws Owner');
        $playerToken = $this->registerAndLogin($slug.'-player@example.test', 'Ws Player');
        $commanderScryfallId = sprintf('aaaaaaaa-0000-7000-8000-%012d', abs(crc32($slug)));
        $landScryfallId = sprintf('bbbbbbbb-1111-7111-8111-%012d', abs(crc32($slug.' land')));

        $this->seedCard($commanderScryfallId, 'Ws '.$slug.' Commander', [
            'type_line' => 'Legendary Creature - Human Soldier',
            'color_identity' => [],
            'set' => 'tst',
            'collector_number' => '1',
        ]);
        $this->seedCard($landScryfallId, 'Ws '.$slug.' Plains', [
            'type_line' => 'Basic Land - Plains',
            'set' => 'tst',
            'collector_number' => '2',
        ]);

        $ownerDeckId = $this->quickBuildDeck($ownerToken, 'Ws Owner Deck', $commanderScryfallId, $landScryfallId);
        $playerDeckId = $this->quickBuildDeck($playerToken, 'Ws Player Deck', $commanderScryfallId, $landScryfallId);

        $this->jsonRequest('POST', '/rooms', [
            'visibility' => 'public',
            'maxPlayers' => 2,
            'deckId' => $ownerDeckId,
        ], $ownerToken);
        self::assertResponseStatusCodeSame(201);
        $roomId = (string) $this->jsonResponse()['room']['id'];

        $this->jsonRequest('POST', '/rooms/'.$roomId.'/join', ['deckId' => $playerDeckId], $playerToken);
        self::assertResponseIsSuccessful();

        $this->resolveTurnOrder($roomId, [$ownerToken, $playerToken]);

        $this->jsonRequest('POST', '/rooms/'.$roomId.'/start', token: $ownerToken);
        self::assertResponseStatusCodeSame(201);

        return [
            'gameId' => (string) $this->jsonResponse()['game']['id'],
            'ownerToken' => $ownerToken,
            'playerToken' => $playerToken,
        ];
    }

    private function quickBuildDeck(string $token, string $name, string $commanderScryfallId, string $landScryfallId): string
    {
        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => $name,
            'cards' => [
                ['scryfallId' => $commanderScryfallId, 'quantity' => 1, 'section' => 'commander'],
                ['scryfallId' => $landScryfallId, 'quantity' => 99, 'section' => 'main'],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);

        return (string) $this->jsonResponse()['deck']['id'];
    }

    private function ticketSignatureMatches(string $ticket, string $secret): bool
    {
        [$payload, $signature] = explode('.', $ticket, 2);
        $expected = rtrim(strtr(base64_encode(hash_hmac('sha256', $payload, $secret, true)), '+/', '-_'), '=');

        return hash_equals($expected, $signature);
    }

    private function ticketViewerMask(string $ticket): int
    {
        [$encodedPayload] = explode('.', $ticket, 2);
        $payloadJson = base64_decode(str_pad(
            strtr($encodedPayload, '-_', '+/'),
            (int) ceil(strlen($encodedPayload) / 4) * 4,
            '=',
            STR_PAD_RIGHT,
        ), true);
        self::assertIsString($payloadJson);

        $payload = json_decode($payloadJson, true, flags: JSON_THROW_ON_ERROR);
        self::assertIsArray($payload);

        return max(0, (int) ($payload['viewerMask'] ?? 0));
    }

}
