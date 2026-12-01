<?php

namespace App\Application\Game\Runtime;

use Symfony\Component\DependencyInjection\Attribute\Autowire;
use Symfony\Contracts\HttpClient\Exception\ExceptionInterface;
use Symfony\Contracts\HttpClient\HttpClientInterface;

final readonly class GameRuntimePresenceClient
{
    public function __construct(
        private HttpClientInterface $httpClient,
        #[Autowire('%game_runtime_internal_url%')]
        private string $runtimeUrl = 'http://game-runtime:8091',
    ) {
    }

    /** @param list<string> $gameIds
     *  @return array<string,bool>
     */
    public function connections(array $gameIds): array
    {
        try {
            $response = $this->httpClient->request('POST', rtrim($this->runtimeUrl, '/').'/lifecycle/presence', [
                'json' => ['gameIds' => $gameIds],
                'timeout' => 3,
                'max_duration' => 5,
            ]);
            if ($response->getStatusCode() !== 200) {
                throw new GameRuntimeGatewayException('Runtime presence probe was rejected.');
            }
            $presence = $response->toArray()['connections'] ?? null;
            if (!is_array($presence)) {
                throw new GameRuntimeGatewayException('Runtime presence response is invalid.');
            }
            foreach ($gameIds as $gameId) {
                if (!array_key_exists($gameId, $presence) || !is_bool($presence[$gameId])) {
                    throw new GameRuntimeGatewayException('Runtime presence response is incomplete.');
                }
            }

            return array_intersect_key($presence, array_flip($gameIds));
        } catch (ExceptionInterface $exception) {
            throw new GameRuntimeGatewayException('Runtime presence probe failed.', 0, $exception);
        }
    }
}
