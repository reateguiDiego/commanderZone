<?php

namespace App\Tests\Integration;

final class WorkerRequestIsolationTest extends ApiTestCase
{
    public function testReusedKernelIsolatesAuthenticationAndPrivateDecks(): void
    {
        $this->client->disableReboot();
        $first = $this->registerAndLogin('worker-first@example.test', 'Worker First');
        $second = $this->registerAndLogin('worker-second@example.test', 'Worker Second');
        $this->jsonRequest('POST', '/decks', ['name' => 'Private Worker Deck'], $first);
        self::assertResponseStatusCodeSame(201);
        $deckId = $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/me', token: $first);
        $firstId = $this->jsonResponse()['user']['id'];
        $this->jsonRequest('GET', '/me', token: $second);
        self::assertNotSame($firstId, $this->jsonResponse()['user']['id']);
        $this->jsonRequest('GET', '/decks/'.$deckId, token: $second);
        self::assertResponseStatusCodeSame(404);
        $this->jsonRequest('GET', '/me');
        self::assertResponseStatusCodeSame(401);
        $this->jsonRequest('GET', '/decks/'.$deckId, token: $first);
        self::assertResponseIsSuccessful();
        self::assertSame($deckId, $this->jsonResponse()['deck']['id']);
    }
}
