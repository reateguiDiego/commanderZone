<?php

namespace App\Application\Game\Lifecycle;

use App\Application\Game\Runtime\GameRuntimeGatewayException;
use App\Application\Game\Runtime\GameRuntimePresenceClient;
use Doctrine\DBAL\Connection;
use Doctrine\DBAL\ParameterType;
use Psr\Log\LoggerInterface;
use Symfony\Component\DependencyInjection\Attribute\Autowire;

/** Repairs missing deadlines using live presence and a compare-and-set revision. */
final class OrphanedGameReconciler
{
    private string $afterId = '';

    public function __construct(
        private readonly Connection $connection,
        private readonly GameRuntimePresenceClient $presence,
        private readonly AllDisconnectedGracePolicy $grace,
        private readonly LoggerInterface $logger,
        #[Autowire('%runtime_service_enabled%')]
        private readonly bool $runtimeEnabled = false,
    ) {
    }

    public function reconcile(\DateTimeImmutable $now, int $limit = 100): int
    {
        if (!$this->runtimeEnabled) {
            return 0;
        }
        $limit = max(1, min(100, $limit));
        $candidates = $this->connection->fetchAllAssociative(<<<'SQL'
SELECT g.id, g.control_plane_revision
FROM game g
INNER JOIN room r ON r.id = g.room_id AND r.game_id = g.id AND r.status = 'started'
WHERE g.status = 'active' AND g.next_lifecycle_at IS NULL AND g.runtime_closing = FALSE
  AND g.id > :afterId
ORDER BY g.id
LIMIT :limit
SQL, ['afterId' => $this->afterId, 'limit' => $limit], ['limit' => ParameterType::INTEGER]);
        if ($candidates === []) {
            $this->afterId = '';
            return 0;
        }

        try {
            $connections = $this->presence->connections(array_column($candidates, 'id'));
        } catch (GameRuntimeGatewayException $exception) {
            $this->logger->warning('Orphaned game reconciliation deferred: runtime presence unavailable.', ['exception' => $exception]);
            return 0;
        }

        $scheduled = 0;
        foreach ($candidates as $candidate) {
            if ($connections[$candidate['id']]) {
                continue;
            }
            // Read the revision BEFORE probing presence. A reconnect that
            // commits before this update changes it; one that commits after
            // this update cancels the deadline through the normal handoff.
            $scheduled += $this->connection->executeStatement(<<<'SQL'
UPDATE game
SET all_disconnected_since = :now,
    all_disconnected_hibernate_requested_at = NULL,
    next_lifecycle_at = :hibernateAt,
    lifecycle_state = jsonb_set(lifecycle_state::jsonb, '{reconciledAllDisconnectedAt}', to_jsonb(CAST(:observedAt AS text)))::json,
    control_plane_revision = control_plane_revision + 1,
    updated_at = :now
WHERE id = :id AND control_plane_revision = :revision
  AND status = 'active' AND next_lifecycle_at IS NULL AND runtime_closing = FALSE
SQL, [
                'id' => $candidate['id'],
                'revision' => $candidate['control_plane_revision'],
                'now' => $now->format('Y-m-d H:i:s'),
                'observedAt' => $now->format('Y-m-d\TH:i:s.uP'),
                'hibernateAt' => $this->grace->hibernateAt($now)->format('Y-m-d H:i:s'),
            ]);
        }
        // Keyset pagination prevents permanently connected games at the front
        // of a batch from starving later abandoned games.
        $this->afterId = count($candidates) < $limit ? '' : (string) $candidates[array_key_last($candidates)]['id'];
        if ($scheduled > 0) {
            $this->logger->info('Scheduled missing all-disconnected deadlines.', ['games' => $scheduled]);
        }

        return $scheduled;
    }
}
