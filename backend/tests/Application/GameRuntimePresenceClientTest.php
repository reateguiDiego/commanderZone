<?php

namespace App\Tests\Application;

use App\Application\Game\Runtime\GameRuntimeGatewayException;
use App\Application\Game\Runtime\GameRuntimePresenceClient;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpClient\MockHttpClient;
use Symfony\Component\HttpClient\Exception\TransportException;
use Symfony\Component\HttpClient\Response\MockResponse;

final class GameRuntimePresenceClientTest extends TestCase
{
    public function testPresenceRequiresExplicitBooleansForEveryGame(): void
    {
        $http = new MockHttpClient(function (string $method, string $url, array $options): MockResponse {
            self::assertSame('POST', $method);
            self::assertSame('http://game-runtime:8091/lifecycle/presence', $url);
            self::assertSame(['gameIds' => ['a', 'b']], json_decode($options['body'], true));
            return new MockResponse('{"connections":{"a":false,"b":true}}');
        });
        self::assertSame(['a' => false, 'b' => true], (new GameRuntimePresenceClient($http))->connections(['a', 'b']));
    }

    #[DataProvider('invalidResponses')]
    public function testUnavailableOrInvalidPresenceNeverMeansOffline(string $body, int $status): void
    {
        $this->expectException(GameRuntimeGatewayException::class);
        (new GameRuntimePresenceClient(new MockHttpClient(new MockResponse($body, ['http_code' => $status]))))->connections(['game']);
    }

    public static function invalidResponses(): iterable
    {
        yield ['{}', 200];
        yield ['{"connections":{}}', 200];
        yield ['{"connections":{"game":null}}', 200];
        yield ['{"connections":{"game":"false"}}', 200];
        yield ['not json', 200];
        yield ['{"connections":{"game":false}}', 503];
        yield ['not found', 404];
    }

    public function testConnectionFailureNeverMeansOffline(): void
    {
        $this->expectException(GameRuntimeGatewayException::class);
        $http = new MockHttpClient(static function (): MockResponse {
            throw new TransportException('connection refused');
        });
        (new GameRuntimePresenceClient($http))->connections(['game']);
    }
}
