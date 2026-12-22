<?php

namespace App\UI\Console;

use App\Application\Game\GameRematchLifecycleSweeper;
use App\Application\Game\Lifecycle\OrphanedGameReconciler;
use App\Application\Room\Lifecycle\WaitingRoomLifecycleSweeper;
use App\Infrastructure\Realtime\GameEventPublisher;
use App\Infrastructure\Realtime\RoomEventPublisher;
use Symfony\Component\Clock\ClockInterface;
use Symfony\Component\Clock\NativeClock;
use Symfony\Component\Console\Attribute\AsCommand;
use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Command\SignalableCommandInterface;
use Symfony\Component\Console\Input\InputInterface;
use Symfony\Component\Console\Input\InputOption;
use Symfony\Component\Console\Output\OutputInterface;

#[AsCommand(name: 'app:game-lifecycle-sweep', description: 'Process due game lifecycle deadlines.')]
final class GameLifecycleSweepCommand extends Command implements SignalableCommandInterface
{
    private bool $running = true;

    public function __construct(
        private readonly GameRematchLifecycleSweeper $sweeper,
        private readonly WaitingRoomLifecycleSweeper $waitingRoomSweeper,
        private readonly GameEventPublisher $gamePublisher,
        private readonly RoomEventPublisher $roomPublisher,
        private readonly OrphanedGameReconciler $orphanedGames,
        private readonly ClockInterface $clock = new NativeClock(),
    ) {
        parent::__construct();
    }

    protected function configure(): void
    {
        $this
            ->addOption('watch', null, InputOption::VALUE_NONE, 'Keep processing lifecycle deadlines.')
            ->addOption('interval', null, InputOption::VALUE_REQUIRED, 'Polling interval in seconds when --watch is set.', '5')
            ->addOption('reconcile-interval', null, InputOption::VALUE_REQUIRED, 'Seconds between bounded orphan presence checks (also runs at startup).', '60')
            ->addOption('batch-size', null, InputOption::VALUE_REQUIRED, 'Maximum due lifecycle rows claimed per pass.', '100')
            ->addOption('skip-waiting-rooms', null, InputOption::VALUE_NONE, 'Delegate waiting-room expiration to a separate worker.')
            ->addOption('skip-finished-rematches', null, InputOption::VALUE_NONE, 'Delegate finished rematches to Go.');
    }

    protected function execute(InputInterface $input, OutputInterface $output): int
    {
        $this->running = true;
        $watch = (bool) $input->getOption('watch');
        $interval = max(1, (int) $input->getOption('interval'));
        $batchSize = max(1, (int) $input->getOption('batch-size'));
        $reconcileInterval = max(1, (int) $input->getOption('reconcile-interval'));
        $nextReconciliation = 0;

        do {
            if ($this->clock->now()->getTimestamp() >= $nextReconciliation) {
                $this->orphanedGames->reconcile($this->clock->now(), $batchSize);
                $nextReconciliation = $this->clock->now()->getTimestamp() + $reconcileInterval;
            }
            $processed = $this->sweepDueLifecycles($batchSize, (bool) $input->getOption('skip-waiting-rooms'), (bool) $input->getOption('skip-finished-rematches'));
            if (!$watch || !$this->running) {
                break;
            }
            if ($processed === $batchSize) {
                continue;
            }

            $this->clock->sleep($interval);
        } while ($this->running);

        return Command::SUCCESS;
    }

    public function getSubscribedSignals(): array
    {
        $signals = [];
        foreach (['SIGINT', 'SIGTERM'] as $signal) {
            if (defined($signal)) {
                $signals[] = constant($signal);
            }
        }

        return $signals;
    }

    public function handleSignal(int $signal, int|false $previousExitCode = 0): int|false
    {
        $this->running = false;

        return false;
    }

    private function sweepDueLifecycles(int $batchSize, bool $skipWaitingRooms, bool $skipFinished): int
    {
        $results = $this->sweeper->sweep(new \DateTimeImmutable(), $batchSize, $skipFinished);
        foreach ($results as $result) {
            if (in_array($result['type'], ['runtime_hibernation_scheduled', 'lifecycle_noop'], true)) {
                continue;
            }
            if ($result['type'] === 'moderation_evidence_retained') {
                // The source remains in the database solely for moderation,
                // but it is no longer visible to clients. Reuse the existing
                // teardown notifications so table and room UIs leave it.
                $this->gamePublisher->publishRoomDeleted($result['game']->id(), $result['roomId']);
                $this->roomPublisher->publishDeleted($result['roomId']);
                continue;
            }
            if ($result['type'] === 'room_ready') {
                // The waiting-room topic carries the authoritative room state;
                // game topic only instructs table clients to navigate.
                $this->gamePublisher->publishRematchCreated($result['game'], $result['game']->room(), null);
                $this->roomPublisher->publish($result['game']->room(), 'room.rematch.created');
                continue;
            }
            $this->gamePublisher->publishRoomDeleted($result['game']->id(), $result['roomId']);
            $this->roomPublisher->publishDeleted($result['roomId']);
        }

        $deletedWaitingRoomIds = $skipWaitingRooms ? [] : $this->waitingRoomSweeper->sweep(new \DateTimeImmutable(), $batchSize);
        foreach ($deletedWaitingRoomIds as $roomId) {
            $this->roomPublisher->publishDeleted($roomId);
        }

        return count($results) + count($deletedWaitingRoomIds);
    }
}
