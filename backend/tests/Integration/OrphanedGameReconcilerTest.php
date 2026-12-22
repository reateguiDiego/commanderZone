<?php

namespace App\Tests\Integration;

use App\Application\Game\GameRematchLifecycleSweeper;
use App\Application\Game\Lifecycle\AllDisconnectedGracePolicy;
use App\Application\Game\Lifecycle\GameLifecycleHandoff;
use App\Application\Game\Lifecycle\GameLifecycleProjector;
use App\Application\Game\Lifecycle\OrphanedGameReconciler;
use App\Application\Game\Runtime\GameRuntimePresenceClient;
use App\Application\Room\Lifecycle\WaitingRoomLifecycleSweeper;
use App\Domain\Game\Game;
use App\Domain\Room\Room;
use App\Domain\User\User;
use App\Infrastructure\Realtime\GameEventPublisher;
use App\Infrastructure\Realtime\RoomEventPublisher;
use App\UI\Console\GameLifecycleSweepCommand;
use Doctrine\DBAL\DriverManager;
use PDO;
use Psr\Log\NullLogger;
use Symfony\Component\Clock\MockClock;
use Symfony\Component\Console\Tester\CommandTester;
use Symfony\Component\HttpClient\MockHttpClient;
use Symfony\Component\HttpClient\Response\MockResponse;

final class OrphanedGameReconcilerTest extends ApiTestCase
{
    public function testColdAbandonedGameGetsGraceThenHibernateAndDeletionWithoutUserActivity(): void
    {
        $game = $this->game('cold');
        $gameId = $game->id();
        $roomId = $game->room()->id();
        $now = new \DateTimeImmutable('2026-12-01T10:00:00+00:00');
        $reconciler = $this->reconciler(fn () => [$gameId => false]);

        self::assertSame(1, $reconciler->reconcile($now));
        self::assertSame(0, $reconciler->reconcile($now->modify('+1 minute')));
        $this->entityManager->clear();
        $persisted = $this->entityManager->find(Game::class, $gameId);
        self::assertEquals($now, $persisted->allDisconnectedSince());
        self::assertEquals($now->modify('+120 seconds'), $persisted->nextLifecycleAt());
        self::assertEquals($now, $persisted->reconciledAllDisconnectedAt());
        self::assertSame(1, $persisted->controlPlaneRevision());
        self::assertSame(0, (int) $this->entityManager->getConnection()->fetchOne('SELECT COUNT(*) FROM game_event'));

        $sweeper = static::getContainer()->get(GameRematchLifecycleSweeper::class);
        $result = $sweeper->sweep($now->modify('+121 seconds'));
        self::assertSame('runtime_hibernation_scheduled', $result[0]['type']);
        $persisted = $this->entityManager->find(Game::class, $gameId);
        self::assertEquals($now->modify('+1800 seconds'), $persisted->nextLifecycleAt());
        $this->entityManager->clear();
        $result = $sweeper->sweep($now->modify('+1801 seconds'));
        self::assertSame('room_deleted', $result[0]['type']);
        self::assertNull($this->entityManager->find(Game::class, $gameId));
        self::assertNull($this->entityManager->find(Room::class, $roomId));
    }

    public function testConnectedGamesCannotStarveLaterBatches(): void
    {
        $online = $this->game('online');
        $offline = $this->game('offline');
        $seen = [];
        $reconciler = $this->reconciler(function (array $ids) use ($online, &$seen): array {
            $seen = [...$seen, ...$ids];
            return [$ids[0] => $ids[0] === $online->id()];
        });
        $now = new \DateTimeImmutable();
        self::assertSame(0, $reconciler->reconcile($now, 1));
        self::assertSame(1, $reconciler->reconcile($now, 1));
        self::assertSame([$online->id(), $offline->id()], $seen);
        self::assertSame(0, $reconciler->reconcile($now, 1)); // wrap at end
        self::assertSame(0, $reconciler->reconcile($now, 1));
        self::assertSame($online->id(), $seen[2]);
    }

    public function testUnavailableRuntimeLeavesDeadlineEmptyAndRetriesSameBatch(): void
    {
        $game = $this->game('retry');
        $attempts = 0;
        $client = new MockHttpClient(function () use ($game, &$attempts): MockResponse {
            if (++$attempts === 1) {
                return new MockResponse('starting', ['http_code' => 503]);
            }
            return new MockResponse(json_encode(['connections' => [$game->id() => false]], JSON_THROW_ON_ERROR));
        });
        $reconciler = $this->withClient($client);
        self::assertSame(0, $reconciler->reconcile(new \DateTimeImmutable()));
        self::assertNull($this->entityManager->getConnection()->fetchOne('SELECT next_lifecycle_at FROM game WHERE id = ?', [$game->id()]));
        self::assertSame(1, $reconciler->reconcile(new \DateTimeImmutable()));
    }

    public function testReconnectCommittedBetweenProbeAndSchedulingWins(): void
    {
        $game = $this->game('race');
        $params = $this->entityManager->getConnection()->getParams();
        $params['driverOptions'][PDO::ATTR_PERSISTENT] = false;
        $other = DriverManager::getConnection($params);
        try {
            $reconciler = $this->reconciler(function () use ($game, $other): array {
                // The independent handoff transaction commits after the
                // candidate revision was read but before the offline reply.
                $other->executeStatement('UPDATE game SET control_plane_revision = control_plane_revision + 1 WHERE id = ?', [$game->id()]);
                return [$game->id() => false];
            });
            self::assertSame(0, $reconciler->reconcile(new \DateTimeImmutable()));
            self::assertNull($other->fetchOne('SELECT next_lifecycle_at FROM game WHERE id = ?', [$game->id()]));
        } finally {
            $other->close();
        }
    }

    public function testReconnectAfterSchedulingCancelsGraceDespiteRestartedFencing(): void
    {
        $game = $this->game('reconnect');
        $now = new \DateTimeImmutable('2026-12-01T10:00:00+00:00');
        $game->recordLifecycleCursor(1, 45, 947, 'before-restart', $now->modify('-1 day'));
        $this->entityManager->flush();
        self::assertSame(1, $this->reconciler(fn () => [$game->id() => false])->reconcile($now));
        $this->entityManager->clear();
        $game = $this->entityManager->find(Game::class, $game->id());
        $projector = new GameLifecycleProjector();
        self::assertSame(GameLifecycleProjector::STALE, $projector->apply($game, new GameLifecycleHandoff(
            'delayed-offline', $game->id(), GameLifecycleHandoff::ALL_PLAYERS_DISCONNECTED,
            947, 1, 45, $now->modify('-1 hour'),
        )));
        self::assertSame(GameLifecycleProjector::APPLIED, $projector->apply($game, new GameLifecycleHandoff(
            'reconnected', $game->id(), GameLifecycleHandoff::ALL_DISCONNECTED_CANCELLED,
            947, 1, 1, $now->modify('+10 seconds'),
            ownershipMode: 'single-node',
        )));
        $this->entityManager->flush();
        self::assertNull($game->nextLifecycleAt());
        self::assertNull($game->reconciledAllDisconnectedAt());
        self::assertSame(GameLifecycleProjector::STALE, $projector->apply($game, new GameLifecycleHandoff(
            'old-instance-offline', $game->id(), GameLifecycleHandoff::ALL_PLAYERS_DISCONNECTED,
            947, 1, 45, $now->modify('+5 seconds'),
        )));
    }

    public function testAlreadyScheduledFinishedAndClosingGamesAreExcluded(): void
    {
        $scheduled = $this->game('scheduled');
        $scheduled->markAllDisconnected(new \DateTimeImmutable('-1 minute'), new \DateTimeImmutable('+1 minute'));
        $finished = $this->game('finished');
        $finished->projectFinished(null, new \DateTimeImmutable(), 'test');
        $closing = $this->game('closing');
        $this->entityManager->flush();
        $this->entityManager->getConnection()->executeStatement('UPDATE game SET runtime_closing = TRUE WHERE id = ?', [$closing->id()]);
        $reconciler = $this->reconciler(function (): array {
            self::fail('No presence probe expected for ineligible games.');
        });
        self::assertSame(0, $reconciler->reconcile(new \DateTimeImmutable()));
    }

    public function testWorkerReconcilesOnStartupWithoutWaitingForFirstInterval(): void
    {
        $game = $this->game('startup');
        $container = static::getContainer();
        $command = new GameLifecycleSweepCommand(
            $container->get(GameRematchLifecycleSweeper::class),
            $container->get(WaitingRoomLifecycleSweeper::class),
            $container->get(GameEventPublisher::class),
            $container->get(RoomEventPublisher::class),
            $this->reconciler(fn () => [$game->id() => false]),
        );
        $tester = new CommandTester($command);
        self::assertSame(0, $tester->execute(['--reconcile-interval' => 60]));
        self::assertNotNull($this->entityManager->getConnection()->fetchOne('SELECT next_lifecycle_at FROM game WHERE id = ?', [$game->id()]));
    }

    private function game(string $name): Game
    {
        $owner = new User($name.'@example.test', $name);
        $owner->setPassword('test-hash');
        $room = new Room($owner);
        $game = new Game($room, ['version' => 1, 'players' => []]);
        $room->start($game);
        $this->entityManager->persist($owner);
        $this->entityManager->persist($room);
        $this->entityManager->persist($game);
        $this->entityManager->flush();
        return $game;
    }

    /** @param callable(list<string>):array<string,bool> $probe */
    private function reconciler(callable $probe): OrphanedGameReconciler
    {
        return $this->withClient(new MockHttpClient(function (string $method, string $url, array $options) use ($probe): MockResponse {
            $ids = json_decode($options['body'], true, 512, JSON_THROW_ON_ERROR)['gameIds'];
            return new MockResponse(json_encode(['connections' => $probe($ids)], JSON_THROW_ON_ERROR));
        }));
    }

    private function withClient(MockHttpClient $http): OrphanedGameReconciler
    {
        return new OrphanedGameReconciler($this->entityManager->getConnection(), new GameRuntimePresenceClient($http), new AllDisconnectedGracePolicy(), new NullLogger(), true);
    }

    public function testWatchReconcilesPeriodicallyWithoutWaitingInRealTime(): void
    {
        $game = $this->game('periodic');
        $clock = new MockClock('2026-12-01T10:00:00+00:00');
        $observations = [];
        $command = null;
        $reconciler = $this->reconciler(function () use ($game, $clock, &$observations, &$command): array {
            $observations[] = $clock->now()->format('H:i:s');
            if (count($observations) === 2) {
                $command->handleSignal(0);
            }
            return [$game->id() => true];
        });
        $container = static::getContainer();
        $command = new GameLifecycleSweepCommand(
            $container->get(GameRematchLifecycleSweeper::class),
            $container->get(WaitingRoomLifecycleSweeper::class),
            $container->get(GameEventPublisher::class),
            $container->get(RoomEventPublisher::class),
            $reconciler,
            $clock,
        );
        self::assertSame(0, (new CommandTester($command))->execute(['--watch' => true, '--interval' => 5, '--reconcile-interval' => 60]));
        self::assertSame(['10:00:00', '10:01:00'], $observations);
    }

    public function testDisabledRuntimeDoesNotInferPresenceFromAnotherTransport(): void
    {
        $game = $this->game('disabled');
        $http = new MockHttpClient(static function (): MockResponse { self::fail('Runtime probe must be disabled.'); });
        $reconciler = new OrphanedGameReconciler($this->entityManager->getConnection(), new GameRuntimePresenceClient($http), new AllDisconnectedGracePolicy(), new NullLogger(), false);
        self::assertSame(0, $reconciler->reconcile(new \DateTimeImmutable()));
        self::assertNull($this->entityManager->getConnection()->fetchOne('SELECT next_lifecycle_at FROM game WHERE id = ?', [$game->id()]));
    }
}
