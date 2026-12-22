package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"commanderzone/game-runtime/internal/actor"
	"commanderzone/game-runtime/internal/protocol"
	runtimesvc "commanderzone/game-runtime/internal/runtime"
	"commanderzone/game-runtime/internal/state"
)

const defaultHTTPCommandTimeout = 3 * time.Second

type CommandHTTPServer struct {
	runtime           *runtimesvc.Service
	commandTimeout    time.Duration
	allowInitialState bool
	resultPublisher   func(context.Context, actor.CommandResult)
	connectedPlayers  func(string) []string
}

type CommandHTTPRequest struct {
	ActorID      string                     `json:"actorId"`
	InitialState *state.GameState           `json:"initialState,omitempty"`
	Command      protocol.CommandEnvelopeV2 `json:"command"`
}

type CommandHTTPResponse struct {
	Event          protocol.EventPayloadV2    `json:"event"`
	Patches        []protocol.PatchEnvelopeV2 `json:"patches"`
	Metrics        map[string]any             `json:"metrics,omitempty"`
	Error          string                     `json:"error,omitempty"`
	Code           string                     `json:"code,omitempty"`
	CurrentVersion int64                      `json:"currentVersion,omitempty"`
}

func NewCommandHTTPServer(runtime *runtimesvc.Service) *CommandHTTPServer {
	return &CommandHTTPServer{runtime: runtime, commandTimeout: defaultHTTPCommandTimeout}
}

func NewCommandHTTPServerAllowingInitialState(runtime *runtimesvc.Service) *CommandHTTPServer {
	server := NewCommandHTTPServer(runtime)
	server.allowInitialState = true
	return server
}

func (s *CommandHTTPServer) SetCommandTimeout(timeout time.Duration) {
	if timeout > 0 {
		s.commandTimeout = timeout
	}
}

func (s *CommandHTTPServer) SetResultPublisher(publisher func(context.Context, actor.CommandResult)) {
	s.resultPublisher = publisher
}

func (s *CommandHTTPServer) SetConnectedPlayers(provider func(string) []string) {
	s.connectedPlayers = provider
}

func (s *CommandHTTPServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var request CommandHTTPRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeCommandHTTPError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if strings.TrimSpace(request.ActorID) == "" {
		writeCommandHTTPError(w, http.StatusBadRequest, "invalid_request", "actorId is required")
		return
	}
	if err := request.Command.Validate(); err != nil {
		writeCommandHTTPError(w, http.StatusBadRequest, "invalid_command", err.Error())
		return
	}
	if request.InitialState != nil {
		s.runtime.RecordInitialStatePerCommand()
		if !s.allowInitialState {
			writeCommandHTTPError(w, http.StatusBadRequest, "initial_state_rejected", "initialState is not accepted by /commands in final runtime mode")
			return
		}
	}

	if request.Command.Type == "disconnect.vote" && request.Command.Client["source"] == "web_api_disconnect_vote" && s.connectedPlayers != nil {
		players := s.connectedPlayers(request.Command.GameID)
		players = append(players, request.ActorID)
		request.Command.Payload["connectedUserIds"] = players
		request.Command.Payload["playerId"] = request.ActorID
	}

	var initial *state.GameState
	if request.InitialState != nil {
		initial = request.InitialState
	}
	gameActor, _, err := s.runtime.LoadActorRecovered(r.Context(), request.Command.GameID, initial)
	if err != nil {
		if errors.Is(err, runtimesvc.ErrOwnershipNotHeld) {
			writeCommandHTTPError(w, http.StatusConflict, "ownership_not_held", err.Error())
			return
		}
		writeCommandHTTPError(w, http.StatusInternalServerError, "actor_recovery_failed", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.commandTimeout)
	defer cancel()
	result := gameActor.Submit(ctx, request.Command, request.ActorID)
	if result.Err != nil {
		status := http.StatusConflict
		code := "command_failed"
		if errors.Is(result.Err, actor.ErrVersionConflict) {
			writeCommandHTTPJSON(w, status, CommandHTTPResponse{
				Error:          result.Err.Error(),
				Code:           "base_version_mismatch",
				CurrentVersion: gameActor.Version(),
			})
			return
		}
		if result.Err == actor.ErrUnknownCommand {
			status = http.StatusBadRequest
			code = "unknown_command"
		}
		if result.Err == actor.ErrQueueFull {
			code = "queue_full"
		}
		if errors.Is(result.Err, actor.ErrRuntimePatchReceiptMissing) {
			code = "patch_receipt_missing"
		}
		if errors.Is(result.Err, runtimesvc.ErrOwnershipNotHeld) {
			code = "ownership_not_held"
		}
		writeCommandHTTPError(w, status, code, result.Err.Error())
		return
	}
	if s.resultPublisher != nil {
		s.resultPublisher(r.Context(), result)
	}

	metrics := metricsFromEventPayload(result.Event.Payload)
	metrics = mergeActorMetrics(metrics, gameActor.Metrics())
	metrics = mergeRuntimeMetrics(metrics, s.runtime.RuntimeMetrics())
	writeCommandHTTPJSON(w, http.StatusOK, CommandHTTPResponse{
		Event:   result.Event,
		Patches: result.Patches,
		Metrics: metrics,
	})
}

func metricsFromEventPayload(payload map[string]any) map[string]any {
	metrics, ok := payload["metrics"].(map[string]any)
	if !ok || len(metrics) == 0 {
		return nil
	}
	out := make(map[string]any, len(metrics))
	for key, value := range metrics {
		out[key] = value
	}
	return out
}

func mergeActorMetrics(metrics map[string]any, actorMetrics actor.ActorMetrics) map[string]any {
	if metrics == nil {
		metrics = map[string]any{}
	}
	metrics["actor.queue_depth"] = actorMetrics.QueueDepth
	metrics["actor.queue_capacity"] = actorMetrics.QueueCapacity
	metrics["actor.queue_full_count"] = actorMetrics.QueueFullCount
	metrics["actor.command_enqueued_count"] = actorMetrics.CommandEnqueuedCount
	metrics["actor.command_rejected_count"] = actorMetrics.CommandRejectedCount
	metrics["actor.command_applied_count"] = actorMetrics.CommandAppliedCount
	metrics["actor.command_latency_ms"] = actorMetrics.CommandLatencyMs
	metrics["actor.queue_wait_ms"] = actorMetrics.QueueWaitMs
	metrics["command.runtime_coverage_percent"] = actorMetrics.RuntimeCoveragePct
	metrics["command.alias_translation_count"] = actorMetrics.AliasTranslationCount
	metrics["command.unsupported_count"] = actorMetrics.UnsupportedCount
	metrics["command.legacy_fallback_count"] = actorMetrics.LegacyFallbackCount
	metrics["actor.duplicate_action_count"] = actorMetrics.DuplicateActionCount
	metrics["actor.duplicate_memory_count"] = actorMetrics.DuplicateMemoryCount
	metrics["actor.duplicate_durable_count"] = actorMetrics.DuplicateDurableCount
	metrics["actor.duplicate_receipt_missing_count"] = actorMetrics.DuplicateReceiptMissingCount
	metrics["actor.version_conflict_count"] = actorMetrics.VersionConflictCount
	metrics["actor.snapshot_post_append_failure_count"] = actorMetrics.SnapshotPostAppendFailureCount
	metrics["actor.seen_action_cache_size"] = actorMetrics.SeenActionCacheSize
	metrics["actor.seen_action_cache_capacity"] = actorMetrics.SeenActionCacheCapacity
	return metrics
}

func mergeRuntimeMetrics(metrics map[string]any, runtimeMetrics runtimesvc.RuntimeMetrics) map[string]any {
	if metrics == nil {
		metrics = map[string]any{}
	}
	metrics["runtime.initial_state_per_command_count"] = runtimeMetrics.InitialStatePerCommandCount
	metrics["runtime.actor_load_from_snapshot_count"] = runtimeMetrics.ActorLoadFromSnapshotCount
	metrics["runtime.actor_load_from_events_count"] = runtimeMetrics.ActorLoadFromEventsCount
	metrics["runtime.actor_recovered_event_count"] = runtimeMetrics.ActorRecoveredEventCount
	metrics["runtime.actor_cache_hit_count"] = runtimeMetrics.ActorCacheHitCount
	metrics["runtime.actor_cache_miss_count"] = runtimeMetrics.ActorCacheMissCount
	metrics["runtime.instance_id"] = runtimeMetrics.RuntimeInstanceID
	metrics["runtime.ownership_mode"] = runtimeMetrics.RuntimeOwnershipMode
	metrics["runtime.ownership_acquire_count"] = runtimeMetrics.OwnershipAcquireCount
	metrics["runtime.ownership_renew_count"] = runtimeMetrics.OwnershipRenewCount
	metrics["runtime.ownership_reject_count"] = runtimeMetrics.OwnershipRejectCount
	metrics["runtime.ownership_release_count"] = runtimeMetrics.OwnershipReleaseCount
	metrics["runtime.ownership_lost_count"] = runtimeMetrics.OwnershipLostCount
	metrics["runtime.ownership_stolen_count"] = runtimeMetrics.OwnershipStolenCount
	metrics["runtime.ownership_expired_count"] = runtimeMetrics.OwnershipExpiredCount
	metrics["command.runtime_coverage_percent"] = runtimeMetrics.CommandRuntimeCoveragePct
	metrics["command.legacy_fallback_count"] = runtimeMetrics.CommandLegacyFallbackCount
	return metrics
}

func writeCommandHTTPError(w http.ResponseWriter, status int, code string, message string) {
	writeCommandHTTPJSON(w, status, CommandHTTPResponse{Error: message, Code: code})
}

func writeCommandHTTPJSON(w http.ResponseWriter, status int, response CommandHTTPResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}
