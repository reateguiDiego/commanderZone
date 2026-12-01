<?php

namespace App\Tests\Application;

use App\Application\Game\Lifecycle\GameLifecycleHandoff;
use App\Application\Game\Lifecycle\GameLifecycleProjector;
use App\Domain\Game\Game;
use App\Domain\Room\Room;
use App\Domain\User\User;
use PHPUnit\Framework\TestCase;

final class GameLifecycleProjectorTest extends TestCase
{
    public function testFinishProjectionPersistsWinnerAndIsIdempotent(): void
    {
        $game = $this->game();
        $projector = new GameLifecycleProjector();
        $finishedAt = new \DateTimeImmutable('2026-08-10T12:00:00+00:00');
        $handoff = new GameLifecycleHandoff(
            'game-event-8',
            $game->id(),
            GameLifecycleHandoff::GAME_FINISHED,
            8,
            1,
            12,
            $finishedAt,
            'concede-p2',
            'player-2',
            'conceded',
            'player-1',
            'last_player_standing',
        );

        self::assertSame(GameLifecycleProjector::APPLIED, $projector->apply($game, $handoff));
        self::assertSame(Game::STATUS_FINISHED, $game->status());
        self::assertSame('player-1', $game->winnerPlayerId());
        self::assertEquals($finishedAt, $game->finishedAt());
        self::assertSame('last_player_standing', $game->finishReason());
        self::assertSame('conceded', $game->lifecycleState()['players']['player-2']['status']);
        self::assertEquals($finishedAt->modify('+60 seconds'), $game->nextLifecycleAt());
        self::assertSame($finishedAt->modify('+60 seconds')->format(DATE_ATOM), $game->rematchState()['deadlineAt']);
        self::assertSame(1, $game->controlPlaneRevision());

        self::assertSame(GameLifecycleProjector::DUPLICATE, $projector->apply($game, $handoff));
        self::assertSame('player-1', $game->winnerPlayerId());
        self::assertSame(1, $game->controlPlaneRevision());
    }

    public function testStaleHandoffCannotOverwriteNewerLifecycleState(): void
    {
        $game = $this->game();
        $projector = new GameLifecycleProjector();
        $newer = new GameLifecycleHandoff(
            'presence-newer',
            $game->id(),
            GameLifecycleHandoff::ALL_PLAYERS_DISCONNECTED,
            7,
            1,
            3,
            new \DateTimeImmutable('2026-08-10T12:00:10+00:00'),
        );
        $stale = new GameLifecycleHandoff(
            'presence-stale',
            $game->id(),
            GameLifecycleHandoff::ALL_DISCONNECTED_CANCELLED,
            6,
            1,
            3,
            new \DateTimeImmutable('2026-08-10T12:00:20+00:00'),
        );

        self::assertSame(GameLifecycleProjector::APPLIED, $projector->apply($game, $newer));
        self::assertSame(GameLifecycleProjector::STALE, $projector->apply($game, $stale));
        self::assertEquals($newer->occurredAt, $game->allDisconnectedSince());
        self::assertEquals($newer->occurredAt->modify('+120 seconds'), $game->nextLifecycleAt());
    }

    public function testHigherGameplayVersionSurvivesSingleNodeFencingReset(): void
    {
        $game = $this->game();
        $projector = new GameLifecycleProjector();
        $projector->apply($game, new GameLifecycleHandoff(
            'presence-before-runtime-restart',
            $game->id(),
            GameLifecycleHandoff::ALL_PLAYERS_DISCONNECTED,
            197,
            1,
            30,
            new \DateTimeImmutable('2026-08-10T12:00:00+00:00'),
        ));

        $finishedAt = new \DateTimeImmutable('2026-08-10T12:01:00+00:00');
        $result = $projector->apply($game, new GameLifecycleHandoff(
            'finish-after-runtime-restart',
            $game->id(),
            GameLifecycleHandoff::GAME_FINISHED,
            1528,
            1,
            4,
            $finishedAt,
            'concede-player-2',
            'player-2',
            'conceded',
            'player-1',
            'last_player_standing',
        ));

        self::assertSame(GameLifecycleProjector::APPLIED, $result);
        self::assertSame(Game::STATUS_FINISHED, $game->status());
        self::assertEquals($finishedAt, $game->finishedAt());
        self::assertSame(1528, $game->lifecycleCursor()['version']);
        self::assertSame(4, $game->lifecycleCursor()['fencing']);
    }

    public function testLaterReconnectAtSameGameplayVersionCancelsGraceDeadline(): void
    {
        $game = $this->game();
        $projector = new GameLifecycleProjector();
        $offlineAt = new \DateTimeImmutable('2026-08-10T12:00:00+00:00');
        $projector->apply($game, new GameLifecycleHandoff(
            'presence-offline', $game->id(), GameLifecycleHandoff::ALL_PLAYERS_DISCONNECTED,
            4, 1, 2, $offlineAt,
        ));

        $hibernateAt = $offlineAt->modify('+120 seconds');
        $expiresAt = $offlineAt->modify('+1800 seconds');
        self::assertTrue($game->scheduleAllDisconnectedHibernation($hibernateAt, $expiresAt));
        self::assertSame(GameLifecycleProjector::APPLIED, $projector->apply($game, new GameLifecycleHandoff(
            'repeated-offline', $game->id(), GameLifecycleHandoff::ALL_PLAYERS_DISCONNECTED,
            4, 1, 2, $offlineAt->modify('+5 minutes'),
        )));
        self::assertEquals($offlineAt, $game->allDisconnectedSince());
        self::assertEquals($hibernateAt, $game->allDisconnectedHibernateRequestedAt());
        self::assertEquals($expiresAt, $game->nextLifecycleAt());

        $result = $projector->apply($game, new GameLifecycleHandoff(
            'presence-online', $game->id(), GameLifecycleHandoff::ALL_DISCONNECTED_CANCELLED,
            4, 1, 2, $offlineAt->modify('+6 minutes'),
        ));

        self::assertSame(GameLifecycleProjector::APPLIED, $result);
        self::assertNull($game->allDisconnectedSince());
        self::assertNull($game->allDisconnectedHibernateRequestedAt());
        self::assertNull($game->nextLifecycleAt());
    }

    public function testLowerFencingWithoutReconciliationRemainsStale(): void
    {
        $game = $this->game();
        $offlineAt = new \DateTimeImmutable('2026-12-01T10:00:00+00:00');
        $game->markAllDisconnected($offlineAt, $offlineAt->modify('+120 seconds'));
        $game->recordLifecycleCursor(1, 45, 947, 'offline', $offlineAt);
        self::assertSame(GameLifecycleProjector::STALE, (new GameLifecycleProjector())->apply($game, new GameLifecycleHandoff(
            'stale-owner', $game->id(), GameLifecycleHandoff::ALL_DISCONNECTED_CANCELLED,
            947, 1, 1, $offlineAt->modify('+10 seconds'),
        )));
        self::assertNotNull($game->nextLifecycleAt());
    }

    private function game(): Game
    {
        $owner = new User('lifecycle-owner@example.test', 'Lifecycle Owner');

        return new Game(new Room($owner), [
            'version' => 1,
            'players' => [
                'player-1' => ['status' => 'active', 'life' => 0, 'commanderDamage' => ['commander' => 21]],
                'player-2' => ['status' => 'active', 'life' => 40, 'commanderDamage' => []],
            ],
        ]);
    }

    public function testSingleNodeReconnectBeforeReconciliationAdvancesRevisionAfterFencingReset(): void
    {
        $game = $this->game();
        $before = new \DateTimeImmutable('2026-12-01T10:00:00+00:00');
        $game->recordLifecycleCursor(1, 45, 947, 'before-restart', $before);
        $revision = $game->controlPlaneRevision();
        $handoff = GameLifecycleHandoff::fromArray([
            'eventId' => 'reconnect-after-restart', 'gameId' => $game->id(),
            'type' => GameLifecycleHandoff::ALL_DISCONNECTED_CANCELLED,
            'version' => 947, 'generation' => 1, 'fencing' => 1,
            'occurredAt' => $before->modify('+1 day')->format(DATE_ATOM), 'ownershipMode' => 'single-node',
        ]);
        self::assertSame(GameLifecycleProjector::APPLIED, (new GameLifecycleProjector())->apply($game, $handoff));
        self::assertSame($revision + 1, $game->controlPlaneRevision());
        self::assertNull($game->nextLifecycleAt());
    }
}
