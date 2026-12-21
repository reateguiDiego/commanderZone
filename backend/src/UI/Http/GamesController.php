<?php

namespace App\UI\Http;

use App\Application\Auth\ImpersonationContext;
use App\Application\Game\Contract\V2\GameplayV2ContractFactory;
use App\Application\Game\Contract\V2\GameplayV2Flags;
use App\Application\Game\GameControlPlaneProjection;
use App\Application\Game\GameCommandHandler;
use App\Application\Game\GameActivityStreamService;
use App\Application\Game\GameEventStoreV2;
use App\Application\Game\GameplayStreamsFlags;
use App\Application\Game\GameProjectionService;
use App\Application\Game\GameRematchService;
use App\Application\Game\RematchVoteActionConflictException;
use App\Application\Game\Debug\GameDebugHealthLiveStore;
use App\Application\Game\Performance\GameplayMetricsInspector;
use App\Application\Game\Performance\GameplayMetricsRecorderInterface;
use App\Application\Game\Runtime\GameplayRuntimeRoute;
use App\Application\Game\Runtime\GameplayRuntimeRouter;
use App\Application\Game\Runtime\GameRuntimeGatewayException;
use App\Application\Game\Runtime\GameRuntimeClosingFence;
use App\Application\Game\Runtime\GameRuntimeLifecycleCommandService;
use App\Application\Game\Runtime\GameRuntimeVersionConflictException;
use App\Application\Game\WebSocket\GameWebsocketRoomRegistry;
use App\Application\Game\WebSocket\GameWebsocketTicketManager;
use App\Application\Game\WebSocket\GameWebsocketAccessQuery;
use App\Application\Game\WebSocket\GameRuntimeWebsocketConfigurationException;
use App\Application\Game\WebSocket\GameRuntimeWebsocketUrlFactory;
use App\Application\Moderation\GameModerationRetentionService;
use App\Application\Room\Lifecycle\WaitingRoomInactivityPolicy;
use App\Domain\Game\Game;
use App\Domain\Game\GameEvent;
use App\Domain\Room\Room;
use App\Domain\User\User;
use App\Infrastructure\Realtime\GameEventPublisher;
use App\Infrastructure\Realtime\RoomEventPublisher;
use App\Infrastructure\Observability\RequestPerformanceContext;
use Doctrine\DBAL\Exception\DeadlockException;
use Doctrine\DBAL\Exception\LockWaitTimeoutException;
use Doctrine\DBAL\Exception\UniqueConstraintViolationException;
use Doctrine\DBAL\LockMode;
use Doctrine\ORM\EntityManagerInterface;
use Symfony\Component\HttpFoundation\JsonResponse;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\Routing\Attribute\Route;
use Symfony\Component\Security\Http\Attribute\CurrentUser;

class GamesController extends ApiController
{
    private const MULLIGAN_COMMAND_TYPES = [
        'mulligan.take',
        'mulligan.keep',
        'mulligan.scry_confirm',
    ];

    public function __construct(
        private readonly ?ImpersonationContext $impersonation = null,
        private readonly ?GameModerationRetentionService $moderationRetention = null,
    ) {
    }

    #[Route('/games/{id}/snapshot', methods: ['GET'])]
    #[Route('/games/{id}/bootstrap', methods: ['GET'])]
    public function snapshot(
        string $id,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        GameProjectionService $projection,
        GameDebugHealthLiveStore $debugHealth,
        ?Request $request = null,
        ?GameplayV2ContractFactory $contractsV2 = null,
        ?GameplayV2Flags $flagsV2 = null,
        ?GameEventStoreV2 $eventStoreV2 = null,
        ?GameControlPlaneProjection $controlPlane = null,
        ?RequestPerformanceContext $performance = null,
        ?\App\Application\Game\GameSnapshotPlayerPreloader $playerPreloader = null,
    ): JsonResponse
    {
        $performance ??= new RequestPerformanceContext();
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $game = $performance->measure('game.snapshot.load', fn () => $entityManager->getRepository(Game::class)->find($id));
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeViewedBy($user)) {
            return $this->fail('Game access denied.', 403);
        }
        // Load player metadata in one batch without repeating the large game
        // snapshot in every result row. The projection uses these managed entities.
        $performance->measure('game.snapshot.players', fn () => $playerPreloader?->preload($game->room()));
        if (($flagsV2?->eventEnabled() ?? false) && $eventStoreV2?->enabled() === true) {
            $performance->measure('game.snapshot.replay', fn () => $eventStoreV2->hydrateGame($game));
        }

        $startedAt = microtime(true);
        $projectedSnapshot = $performance->measure('game.snapshot.project', fn () => $projection->project($game, $user));
        $debugObserved = $debugHealth->isObserved($game->id());
        if ($debugObserved) {
            $debugHealth->recordBootstrapStage(
                $game->id(),
                'initial_snapshot',
                $this->elapsedMs($startedAt),
                $this->bootstrapStageContext($game, $debugObserved, $projectedSnapshot, $request),
            );
        }

        $bootstrapContractRequested = $request instanceof Request
            && str_ends_with($request->getPathInfo(), '/bootstrap')
            && strtolower(trim((string) $request->query->get('contract', ''))) === 'v2';
        if ($bootstrapContractRequested && ($flagsV2?->bootstrapEnabled() ?? false) && $contractsV2 instanceof GameplayV2ContractFactory) {
            return $this->json($contractsV2->bootstrap(
                $game,
                $user,
                $projectedSnapshot,
                $this->knownStaticCardsFromRequest($request),
            )->toArray());
        }

        return $this->json([
            'game' => [
                ...$game->toArray(),
                'snapshot' => $projectedSnapshot,
                'controlPlane' => ($controlPlane ?? new GameControlPlaneProjection())->project($game),
            ],
        ]);
    }

    /**
     * @return list<string>
     */
    private function knownStaticCardsFromRequest(Request $request): array
    {
        $query = $request->query->all();
        $value = $query['knownStaticCards'] ?? '';
        $raw = is_array($value) ? $value : (is_string($value) ? explode(',', $value) : []);

        return array_values(array_filter(array_map(
            static fn (mixed $value): string => is_string($value) ? trim($value) : '',
            $raw,
        ), static fn (string $value): bool => $value !== ''));
    }

    #[Route('/games/{id}/websocket-ticket', methods: ['POST'])]
    public function websocketTicket(
        string $id,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        GameWebsocketTicketManager $tickets,
        GameDebugHealthLiveStore $debugHealth,
        GameRuntimeWebsocketUrlFactory $runtimeWebsocketUrls,
        GameWebsocketAccessQuery $accessQuery,
    ): JsonResponse {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $access = $accessQuery->forUser($id, $user->id());
        if ($access === null) {
            return $this->fail('Game not found.', 404);
        }
        if (!$access['allowed']) {
            return $this->fail('Game access denied.', 403);
        }

        $startedAt = microtime(true);
        $canControl = $access['canControl'];
        $role = $canControl ? 'player' : 'viewer';
        $permissions = $canControl ? ['view', 'command'] : ['view'];
        $ticket = $tickets->issue(
            $id,
            $user->id(),
            playerId: $user->id(),
            role: $role,
            permissions: $permissions,
            viewerMask: $this->viewerMaskForSnapshot($access['snapshot'], $user->id()),
        );
        $debugObserved = $debugHealth->isObserved($id);
        if ($debugObserved && ($game = $entityManager->find(Game::class, $id)) instanceof Game) {
            $debugHealth->recordBootstrapStage(
                $game->id(),
                'websocket_ticket',
                $this->elapsedMs($startedAt),
                $this->bootstrapStageContext($game, $debugObserved),
            );
        }

        try {
            $websocketUrl = $runtimeWebsocketUrls->urlWithTicket($ticket->ticket);
        } catch (GameRuntimeWebsocketConfigurationException $exception) {
            return $this->fail($exception->getMessage(), 503);
        }

        return $this->json([
            'ticket' => $ticket->ticket,
            'expiresAt' => $ticket->expiresAt->format(DATE_ATOM),
            'websocketUrl' => $websocketUrl,
            'route' => 'runtime_ws',
            'claims' => [
                'gameId' => $ticket->gameId,
                'userId' => $ticket->userId,
                'playerId' => $ticket->playerId,
                'role' => $ticket->role,
                'permissions' => $ticket->permissions,
                'expiry' => $ticket->expiresAt->getTimestamp(),
            ],
        ]);
    }

    /**
     * Legacy snapshots can predate the persisted visibility index. The runtime
     * assigns missing viewer bits in lexical player-id order, so tickets must
     * use the same deterministic fallback or group visibility patches (such as
     * library.reveal_top) cannot reach their intended recipients.
     *
     * @param array<string,mixed> $snapshot
     */
    private function viewerMaskForSnapshot(array $snapshot, string $viewerId): int
    {
        $viewerBits = is_array($snapshot['visibility']['viewerBits'] ?? null)
            ? $snapshot['visibility']['viewerBits']
            : [];
        $knownMask = max(0, (int) ($viewerBits[$viewerId] ?? 0));
        if ($knownMask > 0) {
            return $knownMask;
        }

        $missingPlayerIds = [];
        foreach (array_keys(is_array($snapshot['players'] ?? null) ? $snapshot['players'] : []) as $playerId) {
            if (!is_string($playerId) || $playerId === '') {
                continue;
            }
            if (max(0, (int) ($viewerBits[$playerId] ?? 0)) === 0) {
                $missingPlayerIds[] = $playerId;
            }
        }
        sort($missingPlayerIds, SORT_STRING);

        foreach ($missingPlayerIds as $playerId) {
            $assignedMask = $this->nextViewerMask($viewerBits);
            if ($assignedMask === 0) {
                return 0;
            }
            $viewerBits[$playerId] = $assignedMask;
            if ($playerId === $viewerId) {
                return $assignedMask;
            }
        }

        return 0;
    }

    /**
     * @param array<string,mixed> $viewerBits
     */
    private function nextViewerMask(array $viewerBits): int
    {
        $usedMask = 0;
        foreach ($viewerBits as $viewerMask) {
            $usedMask |= max(0, (int) $viewerMask);
        }

        for ($mask = 1; $mask > 0; $mask <<= 1) {
            if (($usedMask & $mask) === 0) {
                return $mask;
            }
        }

        return 0;
    }

    #[Route('/games/{id}/debug/health', methods: ['GET'])]
    public function debugHealth(
        string $id,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        GameDebugHealthLiveStore $debugHealth,
    ): JsonResponse {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $game = $entityManager->getRepository(Game::class)->find($id);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeViewedBy($user)) {
            return $this->fail('Game access denied.', 403);
        }

        $report = $debugHealth->reportForGame($game->id());

        return $this->json([
            'gameId' => $game->id(),
            'enabled' => true,
            'context' => $this->debugHealthContext($game, (bool) ($report['enabled'] ?? false)),
            'health' => $report['health'] ?? [],
            'generatedAt' => $report['generatedAt'] ?? (new \DateTimeImmutable())->format(DATE_ATOM),
            'updatedAt' => $report['updatedAt'] ?? (new \DateTimeImmutable())->format(DATE_ATOM),
        ]);
    }

    /**
     * @return array{
     *     players: list<array{playerId: string, displayName: string, deckName: ?string, status: string}>,
     *     viewerCount: int,
     *     languageCount: int,
     *     uniqueCardCount: int,
     *     uniqueScryfallIdCount: int,
     *     debugObserved: bool,
     *     usingLegacyLocalizationFallback: null
     * }
     */
    private function debugHealthContext(Game $game, bool $debugObserved): array
    {
        $players = [];
        $snapshotPlayers = $game->snapshot()['players'] ?? [];
        if (!is_array($snapshotPlayers)) {
            return [
                'players' => [],
                'viewerCount' => 0,
                'languageCount' => 0,
                'uniqueCardCount' => 0,
                'uniqueScryfallIdCount' => 0,
                'debugObserved' => $debugObserved,
                'usingLegacyLocalizationFallback' => null,
            ];
        }

        $languages = [];
        foreach ($snapshotPlayers as $playerId => $player) {
            if (!is_string($playerId) || !is_array($player)) {
                continue;
            }

            $user = is_array($player['user'] ?? null) ? $player['user'] : [];
            $displayName = is_string($user['displayName'] ?? null) && trim($user['displayName']) !== ''
                ? trim($user['displayName'])
                : $playerId;

            $players[] = [
                'playerId' => $playerId,
                'displayName' => $displayName,
                'deckName' => is_string($player['deckName'] ?? null) && trim($player['deckName']) !== '' ? trim($player['deckName']) : null,
                'status' => is_string($player['status'] ?? null) && trim($player['status']) !== '' ? trim($player['status']) : 'active',
            ];
        }

        $ownerLanguage = $this->normalizedCardLanguage($game->room()->owner());
        if ($ownerLanguage !== null) {
            $languages[$ownerLanguage] = true;
        }
        foreach ($game->room()->orderedPlayers() as $roomPlayer) {
            $language = $this->normalizedCardLanguage($roomPlayer->user());
            if ($language !== null) {
                $languages[$language] = true;
            }
        }

        return [
            'players' => $players,
            'viewerCount' => count($players),
            'languageCount' => count($languages),
            'uniqueCardCount' => $this->uniqueSnapshotCardCount($game->snapshot()),
            'uniqueScryfallIdCount' => $this->uniqueSnapshotScryfallIdCount($game->snapshot()),
            'debugObserved' => $debugObserved,
            'usingLegacyLocalizationFallback' => null,
        ];
    }

    /**
     * @return array{
     *     viewerCount: int,
     *     languageCount: int,
     *     uniqueCardCount: int,
     *     uniqueScryfallIdCount: int,
     *     debugObserved: bool,
     *     usingLegacyLocalizationFallback: null
     * }
     */
    private function bootstrapStageContext(Game $game, bool $debugObserved, ?array $projectedSnapshot = null, ?Request $request = null): array
    {
        $context = $this->debugHealthContext($game, $debugObserved);
        $stageContext = [
            'viewerCount' => $context['viewerCount'],
            'languageCount' => $context['languageCount'],
            'uniqueCardCount' => $context['uniqueCardCount'],
            'uniqueScryfallIdCount' => $context['uniqueScryfallIdCount'],
            'debugObserved' => $context['debugObserved'],
            'usingLegacyLocalizationFallback' => $context['usingLegacyLocalizationFallback'],
        ];

        if (is_array($projectedSnapshot) && ($projectedSnapshot['gamePhase'] ?? null) === 'MULLIGAN') {
            $payloadBytes = $this->jsonBytes([
                'game' => [
                    ...$game->toArray(),
                    'snapshot' => $projectedSnapshot,
                ],
            ]);
            $isReconnectBootstrap = $request instanceof Request && str_ends_with($request->getPathInfo(), '/bootstrap');
            $stageContext = [
                ...$stageContext,
                'mulligan.bootstrap_bytes' => $payloadBytes,
                'mulligan.reconnect_bootstrap_bytes' => $isReconnectBootstrap ? $payloadBytes : 0,
            ];
        }

        return $stageContext;
    }

    private function jsonBytes(mixed $value): int
    {
        try {
            return strlen(json_encode($value, JSON_THROW_ON_ERROR));
        } catch (\JsonException) {
            return 0;
        }
    }

    private function normalizedCardLanguage(User $user): ?string
    {
        $language = trim((string) $user->cardLanguage());

        return $language !== '' ? strtolower($language) : null;
    }

    private function uniqueSnapshotCardCount(array $snapshot): int
    {
        $cards = [];
        $players = $snapshot['players'] ?? null;
        if (!is_array($players)) {
            return 0;
        }

        foreach ($players as $player) {
            if (!is_array($player) || !is_array($player['zones'] ?? null)) {
                continue;
            }

            foreach ($player['zones'] as $zoneCards) {
                if (!is_array($zoneCards)) {
                    continue;
                }

                foreach ($zoneCards as $card) {
                    if (!is_array($card)) {
                        continue;
                    }

                    $instanceId = trim((string) ($card['instanceId'] ?? ''));
                    if ($instanceId !== '') {
                        $cards[$instanceId] = true;
                    }
                }
            }
        }

        return count($cards);
    }

    private function uniqueSnapshotScryfallIdCount(array $snapshot): int
    {
        $scryfallIds = [];
        $players = $snapshot['players'] ?? null;
        if (!is_array($players)) {
            return 0;
        }

        foreach ($players as $player) {
            if (!is_array($player) || !is_array($player['zones'] ?? null)) {
                continue;
            }

            foreach ($player['zones'] as $zoneCards) {
                if (!is_array($zoneCards)) {
                    continue;
                }

                foreach ($zoneCards as $card) {
                    if (!is_array($card)) {
                        continue;
                    }

                    $scryfallId = trim((string) ($card['scryfallId'] ?? ''));
                    if ($scryfallId !== '') {
                        $scryfallIds[$scryfallId] = true;
                    }
                }
            }
        }

        return count($scryfallIds);
    }

    private function elapsedMs(float $startedAt): float
    {
        return round(max(0, (microtime(true) - $startedAt) * 1000), 2);
    }

    #[Route('/games/{id}/commands', methods: ['POST'])]
    public function command(
        string $id,
        Request $request,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        GameCommandHandler $handler,
        GameProjectionService $projection,
        GameEventPublisher $publisher,
        GameplayMetricsRecorderInterface $metrics,
        GameplayMetricsInspector $metricsInspector,
        ?GameplayV2Flags $flagsV2 = null,
        ?GameEventStoreV2 $eventStoreV2 = null,
        ?GameActivityStreamService $activityStreams = null,
        ?GameplayStreamsFlags $streamFlags = null,
        ?GameplayRuntimeRouter $runtimeRouter = null,
    ): JsonResponse
    {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $startedAt = microtime(true);
        $usageStartedAt = $metricsInspector->usageSnapshot();
        $snapshotLoadStartedAt = microtime(true);
        $game = $entityManager->getRepository(Game::class)->find($id);
        $snapshotLoadMs = $this->elapsedMs($snapshotLoadStartedAt);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeControlledBy($user)) {
            return $this->fail('Game access denied.', 403);
        }
        if (($flagsV2?->eventEnabled() ?? false) && $eventStoreV2?->enabled() === true) {
            $eventStoreV2->hydrateGame($game);
        }

        $snapshotBytesBefore = $metricsInspector->jsonBytes($game->snapshot());
        $snapshotBytesAfter = $snapshotBytesBefore;
        $numberOfPlayers = $metricsInspector->countPlayers($game->snapshot());
        $numberOfInstances = $metricsInspector->countInstances($game->snapshot());
        $numberOfVisibleCards = 0;
        $normalizeMs = 0.0;
        $commandApplyMs = 0.0;
        $persistMs = 0.0;
        $projectionMs = 0.0;
        $duplicate = false;
        $projectedSnapshot = null;

        $payload = $this->payload($request);
        $type = trim((string) ($payload['type'] ?? ''));
        if ($type === '') {
            return $this->fail('Command type is required.');
        }
        if (!GameCommandHandler::isSupportedCommand($type)) {
            return $this->fail(sprintf('Unknown game command: %s', $type));
        }
        if (($runtimeRouter?->routeFor($type) ?? GameplayRuntimeRoute::LegacyOnly) === GameplayRuntimeRoute::RuntimePrimary) {
            $this->recordGameplayMetric(
                $metrics,
                $metricsInspector,
                [
                    'transport' => 'http',
                    'command.type' => $type,
                    'gameId' => $game->id(),
                    'snapshot_load_ms' => $snapshotLoadMs,
                    'normalize_ms' => $normalizeMs,
                    'command_apply_ms' => $commandApplyMs,
                    'persist_ms' => $persistMs,
                    'projection_ms' => $projectionMs,
                    'patch_build_ms' => 0.0,
                    'total_server_ms' => $this->elapsedMs($startedAt),
                    'snapshot_bytes_before' => $snapshotBytesBefore,
                    'snapshot_bytes_after' => $snapshotBytesAfter,
                    'patch_bytes' => 0,
                    'number_of_players' => $numberOfPlayers,
                    'number_of_instances' => $numberOfInstances,
                    'number_of_visible_cards' => 0,
                    'resync_required' => false,
                    'clientActionId_duplicate' => false,
                    'status' => 'http_runtime_primary_rejected',
                    'gameplay.runtime_route' => 1,
                    'gameplay.runtime_fallback_count' => 0,
                    'command.legacy_fallback_count' => 0,
                    'gameplay.legacy_route_reject_reason' => 'runtime_primary_requires_websocket',
                ],
                $usageStartedAt,
            );

            return $this->fail('This gameplay command is routed to the runtime WebSocket and cannot be applied through the legacy HTTP command endpoint.', 409);
        }
        if ($game->status() === Game::STATUS_FINISHED && !GameCommandHandler::isAllowedWhenFinished($type)) {
            return $this->fail(sprintf('Game is finished. Command not allowed: %s', $type), 409);
        }
        if (($streamFlags?->enabled() ?? false)
            && $activityStreams instanceof GameActivityStreamService
            && in_array($type, ['chat.message', 'chat.reaction.toggled'], true)) {
            return $this->streamChatCommandResponse(
                $game,
                $user,
                $type,
                is_array($payload['payload'] ?? null) ? $payload['payload'] : [],
                $entityManager,
                $projection,
                $publisher,
                $activityStreams,
            );
        }

        $clientActionId = isset($payload['clientActionId']) && is_string($payload['clientActionId']) && trim($payload['clientActionId']) !== ''
            ? trim($payload['clientActionId'])
            : null;
        if ($clientActionId !== null) {
            $existingEvent = $entityManager->getRepository(GameEvent::class)->findOneBy([
                'game' => $game,
                'clientActionId' => $clientActionId,
            ]);
            if ($existingEvent instanceof GameEvent) {
                $duplicate = true;
                $projectionStartedAt = microtime(true);
                $projectedSnapshot = $projection->project($game, $user);
                $projectionMs = $this->elapsedMs($projectionStartedAt);
                $numberOfVisibleCards = $metricsInspector->countVisibleCards($projectedSnapshot);
                $this->recordGameplayMetric(
                    $metrics,
                    $metricsInspector,
                    [
                        'transport' => 'http',
                        'command.type' => $type,
                        'gameId' => $game->id(),
                        'snapshot_load_ms' => $snapshotLoadMs,
                        'normalize_ms' => $normalizeMs,
                        'command_apply_ms' => $commandApplyMs,
                        'persist_ms' => $persistMs,
                        'projection_ms' => $projectionMs,
                        'patch_build_ms' => 0.0,
                        'total_server_ms' => $this->elapsedMs($startedAt),
                        'snapshot_bytes_before' => $snapshotBytesBefore,
                        'snapshot_bytes_after' => $snapshotBytesAfter,
                        'patch_bytes' => 0,
                        'number_of_players' => $numberOfPlayers,
                        'number_of_instances' => $numberOfInstances,
                        'number_of_visible_cards' => $numberOfVisibleCards,
                        'resync_required' => false,
                        'clientActionId_duplicate' => $duplicate,
                        'status' => 'duplicate',
                    ],
                    $usageStartedAt,
                );

                return $this->existingEventResponse($existingEvent, $game, $user, $projection, $projectedSnapshot);
            }
        }

        $event = null;
        try {
            $entityManager->beginTransaction();
            $entityManager->lock($game, LockMode::PESSIMISTIC_WRITE);
            if ($game->status() === Game::STATUS_FINISHED && !GameCommandHandler::isAllowedWhenFinished($type)) {
                $entityManager->rollback();

                return $this->fail(sprintf('Game is finished. Command not allowed: %s', $type), 409);
            }
            if ($clientActionId !== null) {
                $existingEvent = $entityManager->getRepository(GameEvent::class)->findOneBy([
                    'game' => $game,
                    'clientActionId' => $clientActionId,
                ]);
                if ($existingEvent instanceof GameEvent) {
                    $entityManager->rollback();

                    return $this->existingEventResponse($existingEvent, $game, $user, $projection);
                }
            }

            $event = $handler->apply($game, $type, is_array($payload['payload'] ?? null) ? $payload['payload'] : [], $user, $clientActionId);
            $handlerMetrics = $handler->consumeLastCommandMetrics() ?? [];
            $normalizeMs = (float) ($handlerMetrics['normalize_ms'] ?? 0.0);
            $commandApplyMs = (float) ($handlerMetrics['command_apply_ms'] ?? 0.0);
            $snapshotBytesAfter = (int) ($handlerMetrics['snapshot_bytes_after'] ?? $snapshotBytesBefore);
            $numberOfPlayers = (int) ($handlerMetrics['number_of_players'] ?? $numberOfPlayers);
            $numberOfInstances = (int) ($handlerMetrics['number_of_instances'] ?? $numberOfInstances);
            $persistStartedAt = microtime(true);
            $entityManager->persist($event);
            if (($streamFlags?->enabled() ?? false) && $activityStreams instanceof GameActivityStreamService) {
                $activityStreams->appendLogEntries(
                    $entityManager,
                    $game,
                    max(1, (int) ($game->snapshot()['version'] ?? 1)),
                    $handler->consumePendingStreamLogEntries(),
                );
            }
            if (($flagsV2?->eventEnabled() ?? false) && $eventStoreV2?->enabled() === true) {
                $eventStoreV2->persistCompactSnapshotIfDue($entityManager, $game, $game->snapshot());
            }
            $entityManager->flush();
            $entityManager->commit();
            $persistMs = $this->elapsedMs($persistStartedAt);
        } catch (\InvalidArgumentException $exception) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }

            $handlerMetrics = $handler->consumeLastCommandMetrics() ?? [];
            $normalizeMs = (float) ($handlerMetrics['normalize_ms'] ?? 0.0);
            $commandApplyMs = (float) ($handlerMetrics['command_apply_ms'] ?? 0.0);
            $snapshotBytesAfter = (int) ($handlerMetrics['snapshot_bytes_after'] ?? $snapshotBytesBefore);
            $numberOfPlayers = (int) ($handlerMetrics['number_of_players'] ?? $numberOfPlayers);
            $numberOfInstances = (int) ($handlerMetrics['number_of_instances'] ?? $numberOfInstances);
            $this->recordGameplayMetric(
                $metrics,
                $metricsInspector,
                [
                    'transport' => 'http',
                    'command.type' => $type,
                    'gameId' => $game->id(),
                    'snapshot_load_ms' => $snapshotLoadMs,
                    'normalize_ms' => $normalizeMs,
                    'command_apply_ms' => $commandApplyMs,
                    'persist_ms' => $persistMs,
                    'projection_ms' => 0.0,
                    'patch_build_ms' => 0.0,
                    'total_server_ms' => $this->elapsedMs($startedAt),
                    'snapshot_bytes_before' => $snapshotBytesBefore,
                    'snapshot_bytes_after' => $snapshotBytesAfter,
                    'patch_bytes' => 0,
                    'number_of_players' => $numberOfPlayers,
                    'number_of_instances' => $numberOfInstances,
                    'number_of_visible_cards' => $numberOfVisibleCards,
                    'resync_required' => false,
                    'clientActionId_duplicate' => false,
                    'status' => 'rejected',
                ],
                $usageStartedAt,
            );

            return $this->fail($exception->getMessage());
        } catch (UniqueConstraintViolationException) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }
            $existingEvent = $clientActionId === null
                ? null
                : $entityManager->getRepository(GameEvent::class)->findOneBy([
                    'game' => $game,
                    'clientActionId' => $clientActionId,
                ]);
            if ($existingEvent instanceof GameEvent) {
                $duplicate = true;
                $projectionStartedAt = microtime(true);
                $projectedSnapshot = $projection->project($game, $user);
                $projectionMs = $this->elapsedMs($projectionStartedAt);
                $numberOfVisibleCards = $metricsInspector->countVisibleCards($projectedSnapshot);
                $this->recordGameplayMetric(
                    $metrics,
                    $metricsInspector,
                    [
                        'transport' => 'http',
                        'command.type' => $type,
                        'gameId' => $game->id(),
                        'snapshot_load_ms' => $snapshotLoadMs,
                        'normalize_ms' => $normalizeMs,
                        'command_apply_ms' => $commandApplyMs,
                        'persist_ms' => $persistMs,
                        'projection_ms' => $projectionMs,
                        'patch_build_ms' => 0.0,
                        'total_server_ms' => $this->elapsedMs($startedAt),
                        'snapshot_bytes_before' => $snapshotBytesBefore,
                        'snapshot_bytes_after' => $snapshotBytesAfter,
                        'patch_bytes' => 0,
                        'number_of_players' => $numberOfPlayers,
                        'number_of_instances' => $numberOfInstances,
                        'number_of_visible_cards' => $numberOfVisibleCards,
                        'resync_required' => false,
                        'clientActionId_duplicate' => true,
                        'status' => 'duplicate',
                    ],
                    $usageStartedAt,
                );

                return $this->existingEventResponse($existingEvent, $game, $user, $projection, $projectedSnapshot);
            }

            $this->recordGameplayMetric(
                $metrics,
                $metricsInspector,
                [
                    'transport' => 'http',
                    'command.type' => $type,
                    'gameId' => $game->id(),
                    'snapshot_load_ms' => $snapshotLoadMs,
                    'normalize_ms' => $normalizeMs,
                    'command_apply_ms' => $commandApplyMs,
                    'persist_ms' => $persistMs,
                    'projection_ms' => 0.0,
                    'patch_build_ms' => 0.0,
                    'total_server_ms' => $this->elapsedMs($startedAt),
                    'snapshot_bytes_before' => $snapshotBytesBefore,
                    'snapshot_bytes_after' => $snapshotBytesAfter,
                    'patch_bytes' => 0,
                    'number_of_players' => $numberOfPlayers,
                    'number_of_instances' => $numberOfInstances,
                    'number_of_visible_cards' => $numberOfVisibleCards,
                    'resync_required' => true,
                    'clientActionId_duplicate' => false,
                    'status' => 'conflict',
                ],
                $usageStartedAt,
            );

            return $this->fail('Command conflict. Please retry.', 409);
        } catch (DeadlockException|LockWaitTimeoutException) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }

            $this->recordGameplayMetric(
                $metrics,
                $metricsInspector,
                [
                    'transport' => 'http',
                    'command.type' => $type,
                    'gameId' => $game->id(),
                    'snapshot_load_ms' => $snapshotLoadMs,
                    'normalize_ms' => $normalizeMs,
                    'command_apply_ms' => $commandApplyMs,
                    'persist_ms' => $persistMs,
                    'projection_ms' => 0.0,
                    'patch_build_ms' => 0.0,
                    'total_server_ms' => $this->elapsedMs($startedAt),
                    'snapshot_bytes_before' => $snapshotBytesBefore,
                    'snapshot_bytes_after' => $snapshotBytesAfter,
                    'patch_bytes' => 0,
                    'number_of_players' => $numberOfPlayers,
                    'number_of_instances' => $numberOfInstances,
                    'number_of_visible_cards' => $numberOfVisibleCards,
                    'resync_required' => true,
                    'clientActionId_duplicate' => false,
                    'status' => 'conflict',
                ],
                $usageStartedAt,
            );

            return $this->fail('Game command conflict. Please retry.', 409);
        } catch (\Throwable $exception) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }

            throw $exception;
        }

        if (!$event instanceof GameEvent) {
            return $this->fail('Could not apply game command.', 500);
        }

        if (!in_array($type, self::MULLIGAN_COMMAND_TYPES, true)) {
            $publisher->publish($game, $event);
        }

        $projectionStartedAt = microtime(true);
        $projectedSnapshot = $projection->project($game, $user);
        $projectionMs = $this->elapsedMs($projectionStartedAt);
        $numberOfVisibleCards = $metricsInspector->countVisibleCards($projectedSnapshot);
        $this->recordGameplayMetric(
            $metrics,
            $metricsInspector,
            [
                'transport' => 'http',
                'command.type' => $type,
                'gameId' => $game->id(),
                'snapshot_load_ms' => $snapshotLoadMs,
                'normalize_ms' => $normalizeMs,
                'command_apply_ms' => $commandApplyMs,
                'persist_ms' => $persistMs,
                'projection_ms' => $projectionMs,
                'patch_build_ms' => 0.0,
                'total_server_ms' => $this->elapsedMs($startedAt),
                'snapshot_bytes_before' => $snapshotBytesBefore,
                'snapshot_bytes_after' => $snapshotBytesAfter,
                'patch_bytes' => 0,
                'number_of_players' => $numberOfPlayers,
                'number_of_instances' => $numberOfInstances,
                'number_of_visible_cards' => $numberOfVisibleCards,
                'resync_required' => false,
                'clientActionId_duplicate' => false,
                'status' => 'applied',
            ],
            $usageStartedAt,
        );

        return $this->json([
            'event' => $event->toArray(),
            'snapshot' => $projectedSnapshot,
            'version' => $game->snapshot()['version'] ?? null,
            'applied' => true,
        ], 201);
    }

    #[Route('/games/{id}/control-plane', methods: ['GET'])]
    public function controlPlane(
        string $id,
        Request $request,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        GameControlPlaneProjection $controlPlane,
    ): Response {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $game = $entityManager->getRepository(Game::class)->find($id);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeViewedBy($user)) {
            return $this->fail('Game access denied.', 403);
        }

        $afterRevision = $this->controlPlaneAfterRevision($request);
        if ($afterRevision === null) {
            return $this->fail('afterRevision must be a non-negative integer.', 400);
        }

        $state = $controlPlane->project($game);
        if ($afterRevision >= $state['controlPlaneRevision']) {
            return new Response('', Response::HTTP_NO_CONTENT);
        }

        return $this->json(['controlPlane' => $state]);
    }

    #[Route('/games/{id}/rematch-vote', methods: ['POST'])]
    public function rematchVote(
        string $id,
        Request $request,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        GameRematchService $rematch,
        GameControlPlaneProjection $controlPlane,
        GameEventPublisher $gamePublisher,
        RoomEventPublisher $roomPublisher,
        \App\Application\Game\Runtime\GameRuntimeLifecycleControlInterface $runtimeControl,
        GameRuntimeLifecycleCommandService $runtimeLifecycle,
        ?GameRuntimeClosingFence $closingFence = null,
        ?WaitingRoomInactivityPolicy $waitingRoomInactivity = null,
    ): JsonResponse {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $payload = $this->payload($request);
        $vote = (string) ($payload['vote'] ?? '');
        $clientActionId = $this->controlPlaneActionId($payload['clientActionId'] ?? null);
        if ($clientActionId === null) {
            return $this->fail('clientActionId must be between 1 and 120 characters.', 422);
        }
        $previousActionId = $this->optionalControlPlaneActionId($payload['previousActionId'] ?? null);
        if ($previousActionId === false) {
            return $this->fail('previousActionId must be between 1 and 120 characters when provided.', 422);
        }

        $game = $entityManager->getRepository(Game::class)->find($id);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if ($game->room()->status() === Room::STATUS_ARCHIVED) {
            // A replayed vote must not bypass the evidence-retention fence.
            return $this->fail('Game evidence is being collected.', 409, ['code' => 'GAME_EVIDENCE_PENDING']);
        }
        if ($closingFence?->isClaimed($id)) {
            return $this->fail('Game lifecycle is closing.', 409, ['code' => 'GAME_CLOSING']);
        }
        // A matching replay remains authorized after leave_room removed the
        // membership. It returns the durable acknowledgement without a second
        // mutation or publication.
        $knownReplay = $game->hasRematchAction($user->id(), $clientActionId);
        if (!$game->canBeViewedBy($user) && !$knownReplay) {
            return $this->fail('Game access denied.', 403);
        }
        if (!$game->room()->hasPlayer($user) && !$knownReplay) {
            return $this->fail('Only room players can vote for a rematch.', 403);
        }

        // leave_room during active gameplay is also a gameplay concession.
        // The Go actor must accept that mutation before Symfony removes the
        // membership. Do this cross-process handoff before taking Doctrine
        // locks/starting a transaction: the actor must never wait on the
        // control-plane transaction that it indirectly needs to project.
        if (
            !$knownReplay
            && $vote === GameRematchService::VOTE_LEAVE
            && $this->gameCanConcedeLeavingPlayer($game, $user)
        ) {
            try {
                // Reuse the same deterministic lifecycle identity as the
                // normal room leave endpoint, so concurrent/retried leaves
                // converge on one Go command without a second append.
                $runtimeLifecycle->concedeForLeave($game, $user, 'room_leave');
            } catch (GameRuntimeVersionConflictException $exception) {
                return $this->fail($exception->getMessage(), 409, [
                    'status' => 'resync_required',
                    'code' => 'BASE_VERSION_MISMATCH',
                    'currentVersion' => $exception->currentVersion,
                ]);
            } catch (GameRuntimeGatewayException $exception) {
                // The room membership is deliberately untouched. A retry can
                // safely resume once the authoritative actor is available.
                return $this->fail($exception->getMessage(), 503);
            } catch (\InvalidArgumentException $exception) {
                return $this->fail($exception->getMessage());
            }

            // Go can durably append a concession while its lifecycle handoff
            // is temporarily unavailable. Membership must not outrun that
            // durable Symfony fact: a retry with the same action id causes Go
            // to redeliver the existing handoff without another game_event.
            $entityManager->refresh($game);
            if ($game->status() === Game::STATUS_ACTIVE && $this->gameCanConcedeLeavingPlayer($game, $user)) {
                return $this->fail('Gameplay lifecycle confirmation is pending. Retry leave_room.', 503, [
                    'code' => 'LIFECYCLE_CONFIRMATION_PENDING',
                ]);
            }
        }

        $event = null;
        $room = $game->room();
        $roomDeleted = false;
        $roomRetainedForEvidence = false;
        $roomReady = false;
        $deduplicated = false;
        $runtimeStopRequired = false;

        try {
            $entityManager->beginTransaction();
            // The entity was loaded before entering the transaction for the
            // authorization fast-path. Refresh it after acquiring the row
            // lock so a concurrent rematch command is always compared with
            // the newest persisted action cursor, never an in-memory stale
            // rematchState.
            $entityManager->lock($game, LockMode::PESSIMISTIC_WRITE);
            $entityManager->refresh($game, LockMode::PESSIMISTIC_WRITE);
            $room = $game->room();
            $entityManager->lock($room, LockMode::PESSIMISTIC_WRITE);
            $entityManager->refresh($room);

            // Rematch is strictly control-plane state. Never hydrate or append
            // GameEvent records here: Go remains the sole gameplay writer.
            $recorded = $rematch->recordVote($game, $user, $vote, $clientActionId, $previousActionId);
            $event = $recorded['event'];
            $deduplicated = $recorded['deduplicated'];

            if (!$deduplicated && $vote === GameRematchService::VOTE_LEAVE) {
                $wasOwner = $room->owner()->id() === $user->id();
                $room->removeUser($user);
                if ($wasOwner && $room->players()->count() > 0) {
                    $room->transferOwnershipToOldestRemainingPlayer();
                }
                if ($room->players()->count() === 0) {
                    $roomDeleted = true;
                    $closingFence?->claim($id);
                    $runtimeStopRequired = true;
                    $roomRetainedForEvidence = $this->removeRoomWithGame($room, $entityManager);
                }
            }

            if (!$deduplicated && !$roomDeleted && $game->status() === Game::STATUS_FINISHED) {
                if ($game->requiresModerationReview()) {
                    // The report wins over a rematch. The archived source is
                    // hidden from every player while the evidence worker runs.
                    $closingFence?->claim($id);
                    $runtimeStopRequired = true;
                    $roomRetainedForEvidence = $this->moderationRetention?->retainForEvidenceIfRequired($game) ?? false;
                } else {
                    $roomReady = $this->returnRoomToWaitingIfRematchReady($room, $game, $rematch, $entityManager, $waitingRoomInactivity);
                    if (!$roomReady && $rematch->allRemainingRoomPlayersHaveVoted($room, $game)) {
                        // Fewer than two players chose play_again. This terminal
                        // path removes the remaining memberships with the room.
                        $roomDeleted = true;
                        $closingFence?->claim($id);
                        $runtimeStopRequired = true;
                        $roomRetainedForEvidence = $this->removeRoomWithGame($room, $entityManager);
                    }
                }
            }

            if ($roomReady) {
                $closingFence?->claim($id);
                $runtimeStopRequired = true;
            }

            $entityManager->flush();
            $entityManager->commit();
        } catch (RematchVoteActionConflictException $exception) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }

            return $this->json([
                'error' => $exception->getMessage(),
                'code' => 'CONTROL_PLANE_ACTION_STALE',
                'controlPlane' => $controlPlane->project($game),
            ], Response::HTTP_CONFLICT);
        } catch (\InvalidArgumentException $exception) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }

            return $this->fail($exception->getMessage());
        } catch (\Throwable $exception) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }

            throw $exception;
        }

        if ($runtimeStopRequired) {
            // Remote runtime disposal never runs while Doctrine owns a game
            // row lock. The durable closing fence committed above prevents a
            // remote owner from appending during this post-commit handoff.
            $runtimeControl->stopByGameId($game->id());
        }

        $state = $controlPlane->project($game);
        if (is_array($event) && !$roomDeleted && !$roomReady && !$roomRetainedForEvidence) {
            $gamePublisher->publishControlPlane($game, $event);
        }
        if (!$deduplicated && $vote === GameRematchService::VOTE_LEAVE && !$roomDeleted && !$roomRetainedForEvidence) {
            $roomPublisher->publish($room, 'room.player.left');
        }
        if ($roomDeleted || $roomRetainedForEvidence) {
            $gamePublisher->publishRoomDeleted($id, $room->id());
            $roomPublisher->publishDeleted($room->id());

            return $this->json([
                'status' => GameRematchService::STATUS_ROOM_DELETED,
                'clientActionId' => $clientActionId,
                'deduplicated' => $deduplicated,
                'controlPlane' => $state,
                'left' => true,
                'roomDeleted' => true,
            ]);
        }
        if ($roomReady) {
            $gamePublisher->publishRematchCreated($game, $room, $user);
            $roomPublisher->publish($room, 'room.rematch.created');

            return $this->json([
                'status' => GameRematchService::STATUS_ROOM_READY,
                'clientActionId' => $clientActionId,
                'deduplicated' => $deduplicated,
                'controlPlane' => $state,
                'room' => $room->toArray(),
            ]);
        }
        if (!$room->hasPlayer($user)) {
            return $this->json([
                'status' => GameRematchService::STATUS_LEFT,
                'clientActionId' => $clientActionId,
                'deduplicated' => $deduplicated,
                'controlPlane' => $state,
                'left' => true,
                'roomDeleted' => false,
            ]);
        }

        $status = GameRematchService::STATUS_WAITING_FOR_VOTES;
        $message = null;
        if ($rematch->shouldWaitForGameEnd($game)) {
            $status = GameRematchService::STATUS_WAITING_FOR_GAME_END;
            $message = 'Tu voto se ha guardado. Espera a que termine la partida.';
        }

        return $this->json(array_filter([
            'status' => $status,
            'message' => $message,
            'clientActionId' => $clientActionId,
            'deduplicated' => $deduplicated,
            'event' => $event,
            'controlPlane' => $state,
        ], static fn (mixed $value): bool => $value !== null));
    }

    #[Route('/games/{id}/disconnect-vote', methods: ['POST'])]
    public function disconnectVote(
        string $id,
        Request $request,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        GameWebsocketRoomRegistry $rooms,
        GameRuntimeLifecycleCommandService $runtimeLifecycle,
    ): JsonResponse {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $game = $entityManager->getRepository(Game::class)->find($id);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeControlledBy($user)) {
            return $this->fail('Game access denied.', 403);
        }

        $payload = $this->payload($request);
        $targetPlayerId = trim((string) ($payload['targetPlayerId'] ?? ''));
        $vote = trim((string) ($payload['vote'] ?? ''));
        if ($targetPlayerId === '' || $vote === '') {
            return $this->fail('targetPlayerId and vote are required.');
        }

        if (!$runtimeLifecycle->isRuntimePrimary('disconnect.vote')) {
            return $this->fail('Disconnect votes require the active gameplay runtime.', 503);
        }

        try {
            $result = $runtimeLifecycle->recordDisconnectVote(
                $game,
                $user,
                $targetPlayerId,
                $vote,
                array_values(array_unique([...$rooms->connectedUserIdsForGame($game->id()), $user->id()])),
            );
        } catch (GameRuntimeVersionConflictException $exception) {
            return $this->fail($exception->getMessage(), 409, [
                'status' => 'resync_required',
                'code' => 'BASE_VERSION_MISMATCH',
                'currentVersion' => $exception->currentVersion,
            ]);
        } catch (\InvalidArgumentException $exception) {
            return $this->fail($exception->getMessage());
        }

        return $this->json([
            'status' => 'recorded',
            'event' => $result?->event,
            'snapshot' => null,
            'version' => $result?->event['version'] ?? null,
        ], 201);
    }

    #[Route('/games/{id}/events', methods: ['GET'])]
    public function events(string $id, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, ?GameActivityStreamService $activityStreams = null, ?GameplayStreamsFlags $streamFlags = null): JsonResponse
    {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $game = $entityManager->getRepository(Game::class)->find($id);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeViewedBy($user)) {
            return $this->fail('Game access denied.', 403);
        }

        $limit = max(1, min(500, (int) $request->query->get('limit', 200)));
        $cursor = trim((string) $request->query->get('cursor', ''));
        if (($streamFlags?->enabled() ?? false) && $activityStreams instanceof GameActivityStreamService) {
            return $this->json([
                'data' => $activityStreams->activityEntries($game, $user, $limit, $cursor !== '' ? $cursor : null),
                'limit' => $limit,
            ]);
        }

        $after = $request->query->get('after');
        $afterDate = null;
        if (is_string($after) && $after !== '') {
            try {
                $afterDate = new \DateTimeImmutable($after);
            } catch (\Exception) {
                return $this->fail('after must be a valid ISO-8601 date-time.');
            }
        }

        $queryBuilder = $entityManager->getRepository(\App\Domain\Game\GameEvent::class)->createQueryBuilder('event')
            ->where('event.game = :game')
            ->setParameter('game', $game)
            ->orderBy('event.createdAt', 'ASC')
            ->setMaxResults($limit);

        if ($afterDate instanceof \DateTimeImmutable) {
            $queryBuilder
                ->andWhere('event.createdAt > :after')
                ->setParameter('after', $afterDate);
        }

        return $this->json([
            'data' => array_map(
                static fn (\App\Domain\Game\GameEvent $event) => $event->toArray(),
                $queryBuilder->getQuery()->getResult(),
            ),
            'limit' => $limit,
        ]);
    }

    #[Route('/games/{id}/chat', methods: ['GET'])]
    public function chat(
        string $id,
        Request $request,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        ?GameActivityStreamService $activityStreams = null,
        ?GameplayStreamsFlags $streamFlags = null,
    ): JsonResponse {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $game = $entityManager->getRepository(Game::class)->find($id);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeViewedBy($user)) {
            return $this->fail('Game access denied.', 403);
        }
        if (!(($streamFlags?->enabled() ?? false) && $activityStreams instanceof GameActivityStreamService)) {
            return $this->fail('Chat stream is not enabled.', 404);
        }

        $limit = max(1, min(500, (int) $request->query->get('limit', 50)));
        $cursor = trim((string) $request->query->get('cursor', ''));
        $before = trim((string) $request->query->get('before', ''));

        if ($cursor !== '' && $before !== '') {
            return $this->fail('cursor and before cannot be used together.');
        }

        if ($before !== '') {
            $page = $activityStreams->chatHistoryPage($game, $user, $limit, $before);

            return $this->json([
                'data' => $page['entries'],
                'limit' => $limit,
                'hasMore' => $page['hasMore'],
                'nextBefore' => $page['nextBefore'],
            ]);
        }

        if ($cursor !== '') {
            $page = $activityStreams->chatForwardPage($game, $user, $limit, $cursor);

            return $this->json([
                'data' => $page['entries'],
                'limit' => $limit,
                'hasMore' => $page['hasMore'],
                'nextAfter' => $page['nextAfter'],
            ]);
        }

        return $this->json([
            'data' => $activityStreams->chatMessagesForViewer($game, $user, $limit),
            'limit' => $limit,
        ]);
    }

    #[Route('/games/{id}/log', methods: ['GET'])]
    public function log(
        string $id,
        Request $request,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        ?GameActivityStreamService $activityStreams = null,
        ?GameplayStreamsFlags $streamFlags = null,
    ): JsonResponse {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $game = $entityManager->getRepository(Game::class)->find($id);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeViewedBy($user)) {
            return $this->fail('Game access denied.', 403);
        }
        if (!(($streamFlags?->enabled() ?? false) && $activityStreams instanceof GameActivityStreamService)) {
            return $this->fail('Log stream is not enabled.', 404);
        }

        $limit = max(1, min(500, (int) $request->query->get('limit', 50)));
        $cursor = trim((string) $request->query->get('cursor', ''));
        $before = trim((string) $request->query->get('before', ''));

        if ($cursor !== '' && $before !== '') {
            return $this->fail('cursor and before cannot be used together.');
        }

        if ($before !== '') {
            $page = $activityStreams->logHistoryPage($game, $limit, $before);

            return $this->json([
                'data' => $page['entries'],
                'limit' => $limit,
                'hasMore' => $page['hasMore'],
                'nextBefore' => $page['nextBefore'],
            ]);
        }

        if ($cursor !== '') {
            $page = $activityStreams->logForwardPage($game, $limit, $cursor);

            return $this->json([
                'data' => $page['entries'],
                'limit' => $limit,
                'hasMore' => $page['hasMore'],
                'nextAfter' => $page['nextAfter'],
            ]);
        }

        return $this->json([
            'data' => $activityStreams->logEntries($game, $limit),
            'limit' => $limit,
        ]);
    }

    #[Route('/games/{id}/zones/{playerId}/{zone}', methods: ['GET'])]
    public function zone(string $id, string $playerId, string $zone, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, GameProjectionService $projection, GameCommandHandler $normalizer, ?GameplayV2Flags $flagsV2 = null, ?GameEventStoreV2 $eventStoreV2 = null): JsonResponse
    {
        if (($response = $this->denyImpersonatedGameplay($this->impersonation)) instanceof JsonResponse) {
            return $response;
        }

        $game = $entityManager->getRepository(Game::class)->find($id);
        if (!$game instanceof Game) {
            return $this->fail('Game not found.', 404);
        }
        if (!$game->canBeViewedBy($user)) {
            return $this->fail('Game access denied.', 403);
        }
        if (($flagsV2?->eventEnabled() ?? false) && $eventStoreV2?->enabled() === true) {
            $eventStoreV2->hydrateGame($game);
        }

        $snapshot = $normalizer->normalizeSnapshot($game->snapshot());
        if (!isset($snapshot['players'][$playerId]['zones'][$zone])) {
            return $this->fail('Zone not found.', 404);
        }

        $cards = [];
        if (!(($snapshot['gamePhase'] ?? null) === 'MULLIGAN' && $zone === 'library')) {
            $cards = $projection->projectZone(
                $snapshot['players'][$playerId]['zones'][$zone],
                $playerId,
                $zone,
                $user,
                ($snapshot['players'][$playerId]['playTopLibraryRevealed'] ?? false) === true
                    && (
                        !is_array($snapshot['players'][$playerId]['playTopLibraryRevealedTo'] ?? null)
                        || in_array('all', $snapshot['players'][$playerId]['playTopLibraryRevealedTo'], true)
                        || in_array($user->id(), $snapshot['players'][$playerId]['playTopLibraryRevealedTo'], true)
                    ),
                playerState: is_array($snapshot['players'][$playerId] ?? null) ? $snapshot['players'][$playerId] : null,
            );
        }
        $type = mb_strtolower(trim((string) $request->query->get('type', '')));
        $search = mb_strtolower(trim((string) $request->query->get('search', '')));

        if ($type !== '') {
            $cards = array_values(array_filter($cards, static fn (array $card): bool => str_contains(mb_strtolower((string) ($card['typeLine'] ?? '')), $type)));
        }
        if ($search !== '') {
            $cards = array_values(array_filter($cards, static fn (array $card): bool => str_contains(mb_strtolower((string) ($card['name'] ?? '')), $search)));
        }

        $limit = max(1, min(200, (int) $request->query->get('limit', 100)));
        $offset = max(0, (int) $request->query->get('offset', 0));

        return $this->json([
            'gameId' => $game->id(),
            'playerId' => $playerId,
            'zone' => $zone,
            'total' => count($cards),
            'data' => array_slice($cards, $offset, $limit),
        ]);
    }

    private function existingEventResponse(
        GameEvent $event,
        Game $game,
        User $user,
        GameProjectionService $projection,
        ?array $projectedSnapshot = null,
    ): JsonResponse
    {
        $projectedSnapshot ??= $projection->project($game, $user);

        return $this->json([
            'event' => $event->toArray(),
            'snapshot' => $projectedSnapshot,
            'version' => $game->snapshot()['version'] ?? null,
            'applied' => false,
        ]);
    }

    /**
     * @param array<string,mixed> $payload
     */
    private function streamChatCommandResponse(
        Game $game,
        User $user,
        string $type,
        array $payload,
        EntityManagerInterface $entityManager,
        GameProjectionService $projection,
        GameEventPublisher $publisher,
        GameActivityStreamService $activityStreams,
    ): JsonResponse {
        $event = null;
        try {
            $entityManager->beginTransaction();
            if ($type === 'chat.message') {
                $message = trim((string) ($payload['message'] ?? ''));
                if ($message === '') {
                    throw new \InvalidArgumentException('Message is required.');
                }

                $targetPlayerId = $this->chatTargetPlayerId($game->snapshot(), $payload, $user);
                $targetDisplayName = $targetPlayerId !== null
                    ? $this->playerName($game->snapshot(), $targetPlayerId)
                    : null;
                $record = $activityStreams->appendChatMessage(
                    $entityManager,
                    $game,
                    $user,
                    $message,
                    $targetPlayerId,
                    $targetDisplayName,
                );
                $event = new GameEvent($game, 'chat.message', [
                    'private' => $targetPlayerId !== null,
                ], $user);
            } else {
                $messageId = trim((string) ($payload['messageId'] ?? ''));
                $reaction = trim((string) ($payload['reaction'] ?? ''));
                $record = $activityStreams->toggleReaction($entityManager, $game, $user, $messageId, $reaction);
                $event = new GameEvent($game, 'chat.reaction.toggled', [
                    'messageId' => $record->messageId(),
                    'reaction' => $reaction,
                ], $user);
            }

            $entityManager->flush();
            $entityManager->commit();
        } catch (\InvalidArgumentException $exception) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }

            return $this->fail($exception->getMessage());
        } catch (\Throwable $exception) {
            if ($entityManager->getConnection()->isTransactionActive()) {
                $entityManager->rollback();
            }

            throw $exception;
        }

        \assert($event instanceof GameEvent);
        $publisher->publish($game, $event);

        return $this->json([
            'event' => $event->toArray(),
            'snapshot' => $projection->project($game, $user),
            'version' => $game->snapshot()['version'] ?? null,
            'applied' => true,
        ], 201);
    }

    private function gameCanConcedeLeavingPlayer(Game $game, User $user): bool
    {
        if ($game->status() !== Game::STATUS_ACTIVE) {
            return false;
        }

        $player = $game->snapshot()['players'][$user->id()] ?? null;
        $lifecyclePlayer = $game->lifecycleState()['players'][$user->id()] ?? null;
        if (is_array($lifecyclePlayer) && ($lifecyclePlayer['status'] ?? null) === 'conceded') {
            return false;
        }

        return is_array($player) && ($player['status'] ?? null) === 'active';
    }

    private function controlPlaneAfterRevision(Request $request): ?int
    {
        $value = $request->query->get('afterRevision');
        if (!is_string($value) || !preg_match('/^\d+$/', $value)) {
            return null;
        }
        if (strlen($value) > 10 || (strlen($value) === 10 && $value > '2147483647')) {
            return null;
        }

        return (int) $value;
    }

    private function controlPlaneActionId(mixed $value): ?string
    {
        if (!is_string($value)) {
            return null;
        }

        $actionId = trim($value);

        return $actionId !== '' && strlen($actionId) <= 120 ? $actionId : null;
    }

    /** @return string|null|false False means an invalid value was supplied. */
    private function optionalControlPlaneActionId(mixed $value): string|null|false
    {
        if ($value === null) {
            return null;
        }

        return $this->controlPlaneActionId($value) ?? false;
    }

    /**
     * @param array<string,mixed> $snapshot
     * @param array<string,mixed> $payload
     */
    private function chatTargetPlayerId(array $snapshot, array $payload, User $actor): ?string
    {
        $targetPlayerId = $payload['targetPlayerId'] ?? null;
        if ($targetPlayerId === null || $targetPlayerId === '' || $targetPlayerId === 'all') {
            return null;
        }
        if (!is_string($targetPlayerId) || !isset($snapshot['players'][$targetPlayerId])) {
            throw new \InvalidArgumentException('Chat target player not found.');
        }
        if ($targetPlayerId === $actor->id()) {
            throw new \InvalidArgumentException('Private chat target must be another player.');
        }

        return $targetPlayerId;
    }

    /**
     * @param array<string,mixed> $snapshot
     */
    private function playerName(array $snapshot, string $playerId): string
    {
        $player = $snapshot['players'][$playerId] ?? null;
        $user = is_array($player['user'] ?? null) ? $player['user'] : [];
        $displayName = trim((string) ($user['displayName'] ?? ''));

        return $displayName !== '' ? $displayName : $playerId;
    }

    /**
     * @param array<string,mixed> $metric
     * @param array<string,int>|null $usageStartedAt
     */
    private function recordGameplayMetric(
        GameplayMetricsRecorderInterface $metrics,
        GameplayMetricsInspector $metricsInspector,
        array $metric,
        ?array $usageStartedAt,
    ): void {
        $metrics->record([
            ...$metric,
            'memory_peak_bytes' => $metricsInspector->memoryPeakBytes(),
            ...$metricsInspector->cpuDiffMs($usageStartedAt),
        ]);
    }

    /**
     * @return bool true when the Game/Room were archived for moderation
     *              rather than physically deleted
     */
    private function removeRoomWithGame(Room $room, EntityManagerInterface $entityManager): bool
    {
        $game = $room->game();
        if ($game instanceof Game) {
            if ($this->moderationRetention?->retainForEvidenceIfRequired($game) === true) {
                return true;
            }

            $room->detachGame();
            $entityManager->flush();
            $entityManager->remove($game);
            $entityManager->flush();
        }

        $entityManager->remove($room);

        return false;
    }

    private function returnRoomToWaitingIfRematchReady(
        Room $room,
        Game $game,
        GameRematchService $rematch,
        EntityManagerInterface $entityManager,
        ?WaitingRoomInactivityPolicy $waitingRoomInactivity,
    ): bool {
        if ($game->status() !== Game::STATUS_FINISHED || !$rematch->allRemainingRoomPlayersHaveVoted($room, $game)) {
            return false;
        }

        $eligiblePlayerIds = $rematch->eligiblePlayAgainPlayerIds($room, $game);
        if (count($eligiblePlayerIds) < Room::MIN_PLAYERS) {
            return false;
        }

        $owner = $rematch->rematchOwner($room, $eligiblePlayerIds);
        $room->returnToWaitingForRematch($owner, $eligiblePlayerIds);
        if ($waitingRoomInactivity instanceof WaitingRoomInactivityPolicy) {
            $room->scheduleWaitingExpiry($waitingRoomInactivity->expiresFromNow());
        }
        $entityManager->remove($game);

        return true;
    }
}
