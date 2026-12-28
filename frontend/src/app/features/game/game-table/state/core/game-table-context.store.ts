import { Injectable, inject } from '@angular/core';
import { AuthStore } from '../../../../../core/auth/auth.store';
import { GameCardFaceRuntimeStats, GameCardInstance, GameCommandType, GameControlPlaneState, GameSnapshot, GameZoneName } from '../../../../../core/models/game.model';
import { SelectedCard } from '../../models/game-table-card.model';
import { GameTableBattlefieldDragContext } from '../../services/game-table-battlefield-drag-coordinator.service';
import { GameTableCardActionContext } from '../../services/game-table-card-actions.service';
import { GameTableCardStatsContext } from '../../services/game-table-card-stats.service';
import { GameTableDebouncedValueCommandContext } from '../../services/game-table-debounced-value-commands.service';
import { GameTableDragService } from '../../services/game-table-drag.service';
import { GameTableDropActionContext, PendingBattlefieldMove, PendingLibraryMove } from '../../services/game-table-drop-actions.service';
import { GameTableInteractionActionsService, GameTableInteractionContext } from '../../services/game-table-interaction-actions.service';
import { GameTableLibraryActionContext } from '../../services/game-table-library-actions.service';
import { GameTablePointerDragActionContext } from '../../services/game-table-pointer-drag-actions.service';
import { GameTableSessionContext, GameTableSessionService } from '../../services/game-table-session.service';
import { GameTableTurnActionContext } from '../../services/game-table-turn-actions.service';
import { GameTableZoneActionContext, GameTableZoneActionsService } from '../../services/game-table-zone-actions.service';
import { GameTableGameplayV2FlagsService } from '../../services/game-table-gameplay-v2-flags.service';
import { GameTableWebsocketGameplayService } from '../../services/game-table-websocket-gameplay.service';
import { GameTableArrowInteractionContext } from '../arrows/game-table-arrows.state';
import { GameTableAttachmentInteractionContext } from '../attachments/game-table-attachments.state';
import {
  GameTableBattlefieldContext,
  GameTableBattlefieldState,
  type GameTableLocalCardPositionOptions,
} from '../battlefield/game-table-battlefield.state';
import type { GameTableSnapshotOptions } from './game-table-snapshot-coordinator.state';
import { GameTableCardCounterContext } from '../cards/game-table-cards.state';
import { GameTableDragDropContext, GameTableDragDropStore, GameTablePendingMoveContext } from '../drag-drop/game-table-drag-drop.store';
import { GameTableHandContext, GameTableHandState } from '../hand/game-table-hand.state';
import { GameTableMulliganState } from '../mulligan/game-table-mulligan.state';
import { GameTableDropFeedbackState } from '../drag-drop/game-table-drop-feedback.state';
import { GameTableGameActionsStore } from '../game-actions/game-table-game-actions.store';
import { GameTablePendingTransferState } from './game-table-pending-transfer.state';
import { GameTablePlayersStore } from '../players/game-table-players.store';
import { GameTableSelectionService } from '../../services/game-table-selection.service';
import { PlaytestService } from '../../../playtest/playtest.service';
import { GameTableUiState } from './game-table-ui.state';
import { GameTableZoneModalState } from '../zones/game-table-zone-modal.state';
import { GameTableZonePilesState } from '../zones/game-table-zone-piles.state';
import { GameTableCommandContext } from './game-table-command.store';
import { GameTableCoreState } from './game-table-core.state';
import { gameTableErrorMessage } from './game-table-error-message.util';
import { updateGameSnapshotCards } from './game-snapshot-mutation';
import { GameTableToastState } from './game-table-toast.state';
import { GameTableLayoutState } from '../../game-table-layout/game-table-layout-state';
import { GameTableSessionPreferencesStore } from './game-table-session-preferences.store';
import { DiceRollResult } from '../../models/game-table-dice.model';

const GRID_STACK_DROP_OVERLAP_RATIO = 0.7;

export interface GameTableContextSource {
  readonly setSnapshot: (snapshot: GameSnapshot | null, options?: GameTableSnapshotOptions) => void;
  readonly setViewportReflowSnapshot: (snapshot: GameSnapshot | null) => void;
  readonly refetch: (force?: boolean) => Promise<void>;
  readonly command: (type: GameCommandType, payload: Record<string, unknown>, force?: boolean) => Promise<void>;
  readonly playCard: (playerId: string, zone: GameZoneName, card: GameCardInstance) => Promise<void>;
  readonly setPendingBattlefieldMove: (move: PendingBattlefieldMove | null) => void;
  readonly setPendingLibraryMove: (move: PendingLibraryMove | null) => void;
  readonly pendingBattlefieldMove: () => PendingBattlefieldMove | null;
  readonly pendingLibraryMove: () => PendingLibraryMove | null;
  readonly onControlPlaneAccepted: (controlPlane: GameControlPlaneState) => void;
  readonly openRevealedLibrary: (playerId: string, recipients?: readonly string[]) => void;
  readonly openRevealedTopLibrary: (playerId: string, count: number) => void;
  readonly openViewedTopLibrary: (playerId: string, count: number) => void;
  readonly onDiceRolled: (result: DiceRollResult) => void;
}

@Injectable()
export class GameTableContextStore {
  private readonly playtest = inject(PlaytestService, { optional: true });
  private readonly auth = inject(AuthStore);
  private readonly core = inject(GameTableCoreState);
  private readonly battlefieldState = inject(GameTableBattlefieldState);
  private readonly drag = inject(GameTableDragService);
  private readonly dragDropStore = inject(GameTableDragDropStore);
  private readonly dropFeedbackState = inject(GameTableDropFeedbackState);
  private readonly gameActionsStore = inject(GameTableGameActionsStore);
  private readonly handState = inject(GameTableHandState);
  private readonly mulliganState = inject(GameTableMulliganState);
  private readonly interactionActions = inject(GameTableInteractionActionsService);
  private readonly pendingTransferState = inject(GameTablePendingTransferState);
  private readonly playersStore = inject(GameTablePlayersStore);
  private readonly selection = inject(GameTableSelectionService);
  private readonly sessionService = inject(GameTableSessionService);
  private readonly toastState = inject(GameTableToastState);
  private readonly uiState = inject(GameTableUiState);
  private readonly websocketCommands = inject(GameTableWebsocketGameplayService);
  private readonly zoneActions = inject(GameTableZoneActionsService);
  private readonly zoneModalState = inject(GameTableZoneModalState);
  private readonly zonePilesState = inject(GameTableZonePilesState);
  private readonly gameplayV2Flags = inject(GameTableGameplayV2FlagsService);
  private readonly gamePreferences = inject(GameTableSessionPreferencesStore).preferences;
  private readonly tableLayout = inject(GameTableLayoutState, { optional: true });
  private source: GameTableContextSource | null = null;

  bind(source: GameTableContextSource): void {
    this.source = source;
  }

  debouncedValueCommand(): GameTableDebouncedValueCommandContext {
    const source = this.boundSource();

    return {
      gameId: () => this.core.gameId(),
      pending: () => this.core.pending(),
      setPending: (pending) => this.core.pending.set(pending),
      setError: (message) => this.setGameActionError(message),
      send: (type, payload) => this.playtest?.active
        ? source.command(type, payload, true).then(() => true)
        : this.websocketCommands.sendCommand(this.command().websocket(), type, payload),
      snapshot: () => this.core.snapshot(),
      // Value controls only apply optimistic display state. They must not be
      // interpreted as a card entering or moving on the battlefield.
      setSnapshot: (snapshot) => source.setViewportReflowSnapshot(snapshot),
      refetch: () => source.refetch(true),
      errorMessage: (error) => this.errorMessage(error),
    };
  }

  libraryAction(): GameTableLibraryActionContext {
    const source = this.boundSource();

    return {
      isCurrentPlayer: (playerId) => this.playersStore.isCurrentPlayer(playerId, this.interaction()),
      currentPlayer: () => this.playersStore.currentPlayer(),
      focusedPlayer: () => this.playersStore.focusedPlayer(),
      focusPlayer: (playerId) => {
        this.playersStore.focusPlayer(playerId);
      },
      setError: (message) => this.setGameActionError(message),
      command: (type, payload) => source.command(type, payload),
    };
  }

  cardAction(): GameTableCardActionContext {
    const source = this.boundSource();

    return {
      snapshot: () => this.core.snapshot(),
      canControlPlayer: (playerId) => this.playersStore.canControlPlayer(playerId, this.interaction()),
      activeKeyboardCard: () => this.interactionActions.activeKeyboardCard() as SelectedCard | null,
      selectedCards: () => this.selectedCards(),
      clearSelectedCards: () => this.selection.selectedCards.set([]),
      zoneModal: () => this.zoneModalState.zoneModal(),
      replaceZoneModalCards: (cards) => this.zoneActions.replaceZoneModalCards(cards),
      loadZone: () => this.zoneActions.loadZone(this.zoneAction()),
      battlefieldCards: (playerId) => this.core.snapshot()?.players[playerId]?.zones.battlefield ?? [],
      cardPosition: (card) => this.battlefieldState.cardPosition(card),
      battlefieldPosition: (playerId, instanceId, position) => this.battlefieldState.ratioPositionForBattlefield(playerId, instanceId, position),
      updateLocalCardPosition: (playerId, instanceId, position) =>
        this.battlefieldState.updateLocalCardPosition(this.battlefield(), playerId, instanceId, position),
      playerName: (playerId) => this.playersStore.playerName(playerId),
      setError: (message) => this.setGameActionError(message),
      closeContextMenu: () => this.uiState.closeContextMenu(),
      setPendingBattlefieldMove: (move) => source.setPendingBattlefieldMove(move),
      setPendingLibraryMove: (move) => source.setPendingLibraryMove(move),
      syncOpenZoneModalAfterMove: (playerId, fromZone, instanceIds) =>
        this.syncOpenZoneModalAfterMove(playerId, fromZone, instanceIds),
      recordCommanderCastIfNeeded: (playerId, fromZone, toZone, targetPlayerId, instanceIds) =>
        this.recordCommanderCastIfNeeded(playerId, fromZone, toZone, targetPlayerId, instanceIds),
      command: (type, payload) => source.command(type, payload),
    };
  }

  turnAction(): GameTableTurnActionContext {
    const source = this.boundSource();

    return {
      snapshot: () => this.core.snapshot(),
      players: () => this.playersStore.players(),
      phases: () => this.core.phases,
      command: (type, payload) => source.command(type, payload),
    };
  }

  arrowInteraction(): GameTableArrowInteractionContext {
    const source = this.boundSource();

    return {
      canControlOwnedCard: (playerId, card) => this.playersStore.canControlOwnedCard(playerId, card, this.interaction()),
      setError: (message) => this.setGameActionError(message),
      closeContextMenu: () => this.uiState.closeContextMenu(),
      showArrowTargetProgressToast: (remainingTargets) => this.toastState.showArrowTargetProgressToast(remainingTargets),
      showTargetToast: (message) => this.toastState.showTargetToast(message),
      clearTargetToast: () => this.toastState.clearTargetToast(),
      command: (type, payload) => source.command(type, payload),
    };
  }

  attachmentInteraction(): GameTableAttachmentInteractionContext {
    const source = this.boundSource();

    return {
      snapshot: () => this.core.snapshot(),
      canControlOwnedCard: (playerId, card) => this.playersStore.canControlOwnedCard(playerId, card, this.interaction()),
      battlefieldCards: (playerId) => this.core.snapshot()?.players[playerId]?.zones.battlefield ?? [],
      cardPosition: (card) => this.battlefieldState.cardPosition(card),
      battlefieldPosition: (playerId, instanceId, position) => this.battlefieldState.ratioPositionForBattlefield(playerId, instanceId, position),
      updateLocalCardPosition: (playerId, instanceId, position) =>
        this.battlefieldState.updateLocalCardPosition(this.battlefield(), playerId, instanceId, position),
      setError: (message) => this.setGameActionError(message),
      closeContextMenu: () => this.uiState.closeContextMenu(),
      showTargetToast: (message) => this.toastState.showTargetToast(message),
      clearTargetToast: () => this.toastState.clearTargetToast(),
      command: (type, payload) => source.command(type, payload),
    };
  }

  command(): GameTableCommandContext {
    const source = this.boundSource();

    return {
      setSnapshot: (snapshot) => source.setSnapshot(snapshot),
      websocket: () => ({
        gameId: () => this.core.gameId(),
        snapshot: () => this.core.snapshot(),
        setSnapshot: (snapshot) => source.setSnapshot(snapshot),
        refetch: (force) => source.refetch(force),
        setError: (message) => this.setGameActionError(message),
        isCurrentPlayerDefeated: () => this.isLocalPlayerDefeated(),
        onLibraryRevealed: (playerId, recipients) => source.openRevealedLibrary(playerId, recipients),
        onLibraryTopRevealed: (playerId, count) => source.openRevealedTopLibrary(playerId, count),
        onLibraryTopViewed: (playerId, count) => source.openViewedTopLibrary(playerId, count),
        onDiceRolled: (result) => source.onDiceRolled(result),
        onCommandBlocked: (_reason, type, payload) => this.handleCommandBlocked(source, type, payload),
      }),
      errorMessage: (error) => this.errorMessage(error),
      queueBattlefieldPositionCommand: (gameId, payload, persist) =>
        this.battlefieldState.tryQueueBattlefieldPositionCommand(this.battlefield(), gameId, payload, persist),
    };
  }

  cardCounter(): GameTableCardCounterContext {
    const source = this.boundSource();

    return {
      // Card counters are optimistic presentation updates. Publishing them as
      // authoritative input can replace the feedback baseline with viewport
      // clamped positions before the WebSocket patch arrives.
      setViewportReflowSnapshot: (snapshot) => source.setViewportReflowSnapshot(snapshot),
      errorMessage: (error) => this.errorMessage(error),
      refetch: (force) => source.refetch(force),
      command: (type, payload) => this.playtest?.active
        ? source.command(type, payload, true).then(() => true)
        : this.websocketCommands.sendCommand(this.command().websocket(), type, payload),
    };
  }

  battlefield(): GameTableBattlefieldContext {
    const source = this.boundSource();

    return {
      snapshot: () => this.core.snapshot(),
      setSnapshot: (snapshot, options) => source.setSnapshot(snapshot, options),
      setViewportReflowSnapshot: (snapshot) => source.setViewportReflowSnapshot(snapshot),
      setError: (message) => this.setGameActionError(message),
      errorMessage: (error) => this.errorMessage(error),
      battlefieldDragContext: () => this.battlefieldDrag(),
      alignmentGuideFor: (playerId) => this.gamePreferences.showCardAlignmentHelper
        ? this.dragDropStore.alignmentGuideFor(playerId)
        : null,
    };
  }

  battlefieldDrag(): GameTableBattlefieldDragContext {
    return {
      zones: this.core.zones,
      snapshot: () => this.core.snapshot(),
      selectedCards: () => this.selectedCards(),
      findCard: (playerId, zone, instanceId) => this.findCard(playerId, zone, instanceId),
      cardPosition: (card) => this.battlefieldState.cardPosition(card),
      battlefieldCardSize: (playerId) => this.battlefieldState.battlefieldCardSizeFor(playerId),
      updateLocalCardPosition: (playerId, instanceId, position) =>
        this.battlefieldState.updateLocalCardPosition(this.battlefield(), playerId, instanceId, position),
    };
  }

  cardStats(): GameTableCardStatsContext {
    const source = this.boundSource();

    return {
      canControlOwnedCard: (playerId, card) => this.playersStore.canControlOwnedCard(playerId, card, this.interaction()),
      findCard: (playerId, zone, instanceId) => this.findCard(playerId, zone, instanceId),
      updateLocalCardPowerToughness: (playerId, zone, instanceId, power, toughness, faceIndex) =>
        this.updateLocalCardPowerToughness(playerId, zone, instanceId, power, toughness, faceIndex),
      updateLocalCardBattleValue: (playerId, zone, instanceId, defense, faceIndex) =>
        this.updateLocalCardBattleValue(playerId, zone, instanceId, defense, faceIndex),
      updateLocalCardSagaValue: (playerId, zone, instanceId, saga, faceIndex) =>
        this.updateLocalCardSagaValue(playerId, zone, instanceId, saga, faceIndex),
      updateLocalCardLoyalty: (playerId, zone, instanceId, loyalty, faceIndex) => this.updateLocalCardLoyalty(playerId, zone, instanceId, loyalty, faceIndex),
      setError: (message) => this.setGameActionError(message),
      command: (type, payload, force) => source.command(type, payload, force),
    };
  }

  dropAction(): GameTableDropActionContext {
    const source = this.boundSource();

    return {
      zones: this.core.zones,
      snapshot: () => this.core.snapshot(),
      handDropPreview: () => this.handState.handDropPreview(),
      findCard: (playerId, zone, instanceId) => this.findCard(playerId, zone, instanceId),
      canControlPlayer: (playerId) => this.playersStore.canControlPlayer(playerId, this.interaction()),
      canControlOwnedCard: (playerId, card) => this.playersStore.canControlOwnedCard(playerId, card, this.interaction()),
      playerName: (playerId) => this.playersStore.playerName(playerId),
      setPendingBattlefieldMove: (move) => source.setPendingBattlefieldMove(move),
      setPendingLibraryMove: (move) => source.setPendingLibraryMove(move),
      endCardDrag: () => this.dragDropStore.endCardDrag(this.dragDrop()),
      clearHandDropPreview: () => this.handState.clearHandDropPreview(),
      clearSelectedCards: () => this.selection.selectedCards.set([]),
      suppressCardPreview: () => this.uiState.suppressCardPreview(450),
      setError: (message) => this.setGameActionError(message),
      cardPosition: (card) => this.battlefieldState.cardPosition(card),
      battlefieldCardSize: (playerId) => this.battlefieldState.battlefieldCardSizeFor(playerId),
      stackDropOverlapRatio: () => this.stackDropOverlapRatio(),
      snapBattlefieldPosition: (playerId, instanceId, position, rawZone) =>
        this.battlefieldState.snappedBattlefieldPosition(this.battlefield(), playerId, instanceId, position, rawZone),
      markPendingManaDrop: (playerId, instanceIds) => this.dropFeedbackState.markPendingManaDrop(playerId, instanceIds),
      markPendingTransfer: (playerId, fromZone, instanceIds) => this.pendingTransferState.register({
        playerId,
        fromZone,
        instanceIds,
        sourceVersion: this.core.snapshot()?.version ?? null,
      }),
      syncOpenZoneModalAfterMove: (playerId, fromZone, instanceIds) =>
        this.syncOpenZoneModalAfterMove(playerId, fromZone, instanceIds),
      command: (type, payload) => source.command(type, payload),
      recordCommanderCastIfNeeded: (playerId, fromZone, toZone, targetPlayerId, instanceIds) =>
        this.recordCommanderCastIfNeeded(playerId, fromZone, toZone, targetPlayerId, instanceIds),
    };
  }

  dragDrop(): GameTableDragDropContext {
    const source = this.boundSource();

    return {
      zones: this.core.zones,
      snapshot: () => this.core.snapshot(),
      players: () => this.playersStore.players(),
      selectedCards: () => this.selectedCards(),
      setSelectedCards: (cards) => this.selection.selectedCards.set(cards),
      canControlOwnedCard: (playerId, card) => this.playersStore.canControlOwnedCard(playerId, card, this.interaction()),
      battlefieldDragContext: () => this.battlefieldDrag(),
      pointerDragActionContext: () => this.pointerDragAction(),
      cardPosition: (card) => this.battlefieldState.cardPosition(card),
      battlefieldCardSize: (playerId) => this.battlefieldState.battlefieldCardSizeFor(playerId),
      stackDropOverlapRatio: () => this.stackDropOverlapRatio(),
      updateLocalCardPosition: (
        playerId,
        instanceId,
        position,
        options?: GameTableLocalCardPositionOptions,
      ) => this.battlefieldState.updateLocalCardPosition(
        this.battlefield(),
        playerId,
        instanceId,
        position,
        options,
      ),
      hideCardPreview: () => this.uiState.hideCardPreview(),
      clearCardPreview: () => this.uiState.clearCardPreview(),
      closeContextMenuForCardDrag: (instanceId) => this.uiState.closeContextMenuForCardDrag(instanceId),
      suppressCardPreview: () => this.uiState.suppressCardPreview(450),
      clearHandDropPreview: () => this.handState.clearHandDropPreview(),
      setError: (message) => this.setGameActionError(message),
      applyDeferredRemoteSnapshot: () => this.sessionService.applyDeferredRemoteSnapshot(this.session()),
    };
  }

  pendingMove(): GameTablePendingMoveContext {
    const source = this.boundSource();

    return {
      refetch: (force) => source.refetch(force),
      setPendingBattlefieldMove: (move) => source.setPendingBattlefieldMove(move),
      setPendingLibraryMove: (move) => source.setPendingLibraryMove(move),
    };
  }

  hand(): GameTableHandContext {
    const source = this.boundSource();

    return {
      zones: this.core.zones,
      snapshot: () => this.core.snapshot(),
      selectedDragInstanceIds: (playerId, zone, instanceId) =>
        this.dragDropStore.selectedDragInstanceIds(this.dragDrop(), playerId, zone, instanceId),
      findCard: (playerId, zone, instanceId) => this.findCard(playerId, zone, instanceId),
      canControlOwnedCard: (playerId, card) => this.playersStore.canControlOwnedCard(playerId, card, this.interaction()),
      playerName: (playerId) => this.playersStore.playerName(playerId),
      battlefieldDragContext: () => this.battlefieldDrag(),
      stackDropOverlapRatio: () => this.stackDropOverlapRatio(),
      battlefieldCardSize: (playerId) => this.battlefieldState.battlefieldCardSizeFor(playerId),
      snapBattlefieldPosition: (playerId, instanceId, position, rawZone) =>
        this.battlefieldState.snappedBattlefieldPosition(this.battlefield(), playerId, instanceId, position, rawZone),
      moveLocalCardsFromHandToBattlefield: (playerId, targetPlayerId, movedInstanceIds, position) =>
        this.battlefieldState.moveLocalCardsFromHandToBattlefield(
          this.battlefield(),
          playerId,
          targetPlayerId,
          movedInstanceIds,
          position,
        ),
      markPendingManaDrop: (playerId, instanceIds) => this.dropFeedbackState.markPendingManaDrop(playerId, instanceIds),
      markPendingBattlefieldEntry: (playerId, instanceIds) => this.dropFeedbackState.markPendingBattlefieldEntry(playerId, instanceIds),
      markPendingTransfer: (playerId, fromZone, instanceIds) => this.pendingTransferState.register({
        playerId,
        fromZone,
        instanceIds,
        sourceVersion: this.core.snapshot()?.version ?? null,
      }),
      setPendingBattlefieldMove: (move) => source.setPendingBattlefieldMove(move),
      setPendingLibraryMove: (move) => source.setPendingLibraryMove(move),
      clearSelectedCards: () => this.selection.selectedCards.set([]),
      setError: (message) => this.setGameActionError(message),
      command: (type, payload) => source.command(type, payload),
      recordCommanderCastIfNeeded: (playerId, fromZone, toZone, targetPlayerId, instanceIds) =>
        this.recordCommanderCastIfNeeded(playerId, fromZone, toZone, targetPlayerId, instanceIds),
    };
  }

  pointerDragAction(): GameTablePointerDragActionContext {
    const source = this.boundSource();

    return {
      zones: this.core.zones,
      snapshot: () => this.core.snapshot(),
      handDropPreview: () => this.handState.handDropPreview(),
      selectedCards: () => this.selectedCards(),
      battlefieldDragContext: () => this.battlefieldDrag(),
      alignmentGuideY: (playerId) => this.gamePreferences.showCardAlignmentHelper
        ? (this.dragDropStore.alignmentGuideFor(playerId)?.y ?? null)
        : null,
      isManaLaneHighlighted: (playerId) => this.dragDropStore.isManaLaneHighlighted(playerId),
      findCard: (playerId, zone, instanceId) => this.findCard(playerId, zone, instanceId),
      cardPosition: (card) => this.battlefieldState.cardPosition(card),
      battlefieldCardSize: (playerId) => this.battlefieldState.battlefieldCardSizeFor(playerId),
      stackDropOverlapRatio: () => this.stackDropOverlapRatio(),
      landStackDetachSource: () => this.dragDropStore.landStackDetachSource(),
      attachmentStackDetachSource: () => this.dragDropStore.attachmentStackDetachSource(),
      canControlPlayer: (playerId) => this.playersStore.canControlPlayer(playerId, this.interaction()),
      canControlOwnedCard: (playerId, card) => this.playersStore.canControlOwnedCard(playerId, card, this.interaction()),
      playerName: (playerId) => this.playersStore.playerName(playerId),
      battlefieldPosition: (playerId, instanceId, position) => this.battlefieldState.ratioPositionForBattlefield(playerId, instanceId, position),
      updateLocalCardPosition: (playerId, instanceId, position) =>
        this.battlefieldState.updateLocalCardPosition(this.battlefield(), playerId, instanceId, position),
      setPendingBattlefieldMove: (move) => source.setPendingBattlefieldMove(move),
      setPendingLibraryMove: (move) => source.setPendingLibraryMove(move),
      endCardDrag: () => this.dragDropStore.endCardDrag(this.dragDrop()),
      clearSelectedCards: () => this.selection.selectedCards.set([]),
      suppressCardPreview: () => this.uiState.suppressCardPreview(450),
      setError: (message) => this.setGameActionError(message),
      applyDeferredRemoteSnapshot: () => this.sessionService.applyDeferredRemoteSnapshot(this.session()),
      refetch: (force) => source.refetch(force),
      markPendingManaDrop: (playerId, instanceIds) => this.dropFeedbackState.markPendingManaDrop(playerId, instanceIds),
      markPendingTransfer: (playerId, fromZone, instanceIds) => this.pendingTransferState.register({
        playerId,
        fromZone,
        instanceIds,
        sourceVersion: this.core.snapshot()?.version ?? null,
      }),
      command: (type, payload) => source.command(type, payload),
    };
  }

  zoneAction(): GameTableZoneActionContext {
    return {
      gameId: () => this.core.gameId(),
      snapshot: () => this.core.snapshot(),
      playerName: (playerId) => this.playersStore.playerName(playerId),
      zoneTitle: (zone) => this.zonePilesState.zoneTitle(zone),
      setError: (message) => this.setGameActionError(message),
    };
  }

  interaction(): GameTableInteractionContext {
    const source = this.boundSource();

    return {
      currentPlayer: () => this.playersStore.currentPlayer(),
      focusedPlayer: () => this.playersStore.focusedPlayer(),
      zoneCardCount: (playerId, zone) => this.playersStore.zoneCardCountById(playerId, zone),
      setError: (message) => this.setGameActionError(message),
      playCard: (playerId, zone, card) => source.playCard(playerId, zone, card),
    };
  }

  session(): GameTableSessionContext {
    const source = this.boundSource();

    return {
      gameId: () => this.core.gameId(),
      snapshot: () => this.core.snapshot(),
      setSnapshot: (snapshot) => source.setSnapshot(snapshot),
      focusedPlayerId: () => this.uiState.focusedPlayerId(),
      setFocusedPlayerId: (playerId) => this.uiState.focusedPlayerId.set(playerId),
      ownPlayerId: (snapshot) => this.ownPlayerId(snapshot),
      hasActivePointerDrag: () => this.drag.hasActivePointerDrag(),
      isPending: () => this.core.pending(),
      setLoading: (loading) => this.core.loading.set(loading),
      setError: (message) => this.core.error.set(message),
      onMulliganPublicState: (message) => this.mulliganState.handlePublicState(message),
      onMulliganPrivateState: (message) => this.mulliganState.handlePrivateState(message),
      onMulliganError: (message) => this.mulliganState.handleError(message),
      onMulliganCompleted: (message) => this.mulliganState.handleCompleted(message),
      onMulliganPatchV2Applied: (patch, snapshot) => this.mulliganState.handlePatchV2Applied(patch, snapshot),
      onLibraryRevealed: (playerId, recipients) => source.openRevealedLibrary(playerId, recipients),
      onLibraryTopRevealed: (playerId, count) => source.openRevealedTopLibrary(playerId, count),
      onLibraryTopViewed: (playerId, count) => source.openViewedTopLibrary(playerId, count),
      onDiceRolled: (result) => source.onDiceRolled(result),
      onControlPlaneAccepted: (controlPlane) => source.onControlPlaneAccepted(controlPlane),
      refreshViewerControlAccess: () => this.gameActionsStore.refreshViewerControlAccess(),
      navigateToRooms: () => {
        void this.gameActionsStore.navigateToRooms();
      },
      navigateToRoomsWithLoadError: () => {
        void this.gameActionsStore.navigateToRoomsWithLoadError();
      },
      navigateToWaitingRoom: (roomId) => {
        void this.gameActionsStore.navigateToWaitingRoom(roomId);
      },
    };
  }

  private selectedCards(): SelectedCard[] {
    return this.selection.selectedCards() as SelectedCard[];
  }

  private findCard(playerId: string, zone: GameZoneName, instanceId: string): GameCardInstance | null {
    return this.core.snapshot()?.players[playerId]?.zones[zone]?.find((card) => card.instanceId === instanceId) ?? null;
  }

  private updateLocalCardPowerToughness(playerId: string, zone: GameZoneName, instanceId: string, power: number, toughness: number, faceIndex?: number): void {
    this.updateLocalCard(playerId, zone, instanceId, (card) =>
      this.withLocalFaceRuntimeStats(card, faceIndex, { power, toughness }),
    );
  }

  private updateLocalCardBattleValue(playerId: string, zone: GameZoneName, instanceId: string, defense: number, faceIndex?: number): void {
    this.updateLocalCard(playerId, zone, instanceId, (card) =>
      this.withLocalFaceRuntimeStats(card, faceIndex, { defense }),
    );
  }

  private updateLocalCardSagaValue(playerId: string, zone: GameZoneName, instanceId: string, saga: number, faceIndex?: number): void {
    this.updateLocalCard(playerId, zone, instanceId, (card) =>
      this.withLocalFaceRuntimeStats(card, faceIndex, { saga }),
    );
  }

  private updateLocalCardLoyalty(playerId: string, zone: GameZoneName, instanceId: string, loyalty: number, faceIndex?: number): void {
    this.updateLocalCard(playerId, zone, instanceId, (card) =>
      this.withLocalFaceRuntimeStats(card, faceIndex, { loyalty }),
    );
  }

  private withLocalFaceRuntimeStats(card: GameCardInstance, faceIndex: number | undefined, values: Partial<GameCardFaceRuntimeStats>): GameCardInstance {
    if (faceIndex === undefined || !card.faceRuntimeStats?.[faceIndex]) {
      return { ...card, ...values };
    }
    const faceRuntimeStats = [...card.faceRuntimeStats];
    faceRuntimeStats[faceIndex] = { ...faceRuntimeStats[faceIndex], ...values };

    return { ...card, faceRuntimeStats };
  }

  private updateLocalCard(
    playerId: string,
    zone: GameZoneName,
    instanceId: string,
    update: (card: GameCardInstance) => GameCardInstance,
  ): void {
    const snapshot = this.core.snapshot();
    if (!snapshot) {
      return;
    }

    const next = updateGameSnapshotCards(snapshot, [{ playerId, zone, instanceId, update }]);
    if (next !== snapshot) {
      // Card stats are optimistic presentation updates; their WebSocket patch
      // remains the authoritative source for entry and move feedback.
      this.boundSource().setViewportReflowSnapshot(next);
    }
  }

  private async recordCommanderCastIfNeeded(
    playerId: string,
    fromZone: GameZoneName,
    toZone: GameZoneName = 'battlefield',
    targetPlayerId: string = playerId,
    instanceIds: readonly string[] = [],
  ): Promise<void> {
    if (this.playtest?.active || this.gameplayV2Flags.enabled()) {
      return;
    }

    const player = this.playersStore.players().find((candidate) => candidate.id === playerId);
    if (!player || fromZone !== 'command' || toZone !== 'battlefield' || targetPlayerId !== playerId) {
      return;
    }

    const commanderIds = instanceIds.length > 0
      ? instanceIds
      : this.playersStore.commandZoneCards(player).map((card) => card.instanceId).slice(0, 1);

    for (const commanderInstanceId of commanderIds) {
      const commander = Object.values(player.state.zones)
        .flat()
        .find((card) => card.instanceId === commanderInstanceId && card.isCommander === true);
      if (!commander) {
        continue;
      }

      await this.boundSource().command('counter.changed', {
        scope: `commander:${commander.instanceId}`,
        key: 'casts',
        value: this.playersStore.commanderCastCount(player, commander) + 1,
      });
    }
  }

  private ownPlayerId(snapshot: GameSnapshot): string | null {
    if (!this.core.viewerCanControlTable()) {
      return null;
    }

    const userId = this.auth.user()?.id;
    if (!userId) {
      return null;
    }

    return Object.entries(snapshot.players).find(([, player]) => player.user.id === userId)?.[0] ?? null;
  }

  private async syncOpenZoneModalAfterMove(playerId: string, fromZone: GameZoneName, instanceIds: readonly string[]): Promise<void> {
    const modal = this.zoneModalState.zoneModal();
    if (!modal || modal.playerId !== playerId || modal.zone !== fromZone || instanceIds.length === 0) {
      return;
    }

    if (modal.zone === 'library' && modal.showFilters) {
      await this.zoneActions.loadZone(this.zoneAction());
      return;
    }

    this.zoneActions.removeZoneModalCards(instanceIds);
  }

  private errorMessage(error: unknown): string {
    return gameTableErrorMessage(error, { actorDefeated: this.isLocalPlayerDefeated() });
  }

  private setGameActionError(message: string | null): void {
    if (message === null) {
      this.core.error.set(null);
      return;
    }

    this.core.error.set(this.isLocalPlayerDefeated()
      ? 'game.gameTable.defeatedActionBlocked'
      : message);
  }

  private isLocalPlayerDefeated(): boolean {
    const snapshot = this.core.snapshot();
    const userId = this.auth.user()?.id;
    if (!snapshot || !userId) {
      return false;
    }

    return Object.values(snapshot.players).some(
      (player) => player.user.id === userId && player.status === 'conceded',
    );
  }

  private stackDropOverlapRatio(): number | null {
    return this.tableLayout?.mode() === 'grid' ? GRID_STACK_DROP_OVERLAP_RATIO : null;
  }

  private handleCommandBlocked(
    source: GameTableContextSource,
    type: GameCommandType | 'disconnect.vote',
    payload: Record<string, unknown>,
  ): void {
    const pendingBattlefieldMove = source.pendingBattlefieldMove();
    if (
      pendingBattlefieldMove
      && (pendingBattlefieldMove.commandType ?? 'card.moved') === type
      && this.samePayload(pendingBattlefieldMove.payload, payload)
    ) {
      source.setPendingBattlefieldMove(null);
    }

    const pendingLibraryMove = source.pendingLibraryMove();
    if (
      pendingLibraryMove
      && pendingLibraryMove.commandType === type
      && this.samePayload(pendingLibraryMove.payload, payload)
    ) {
      source.setPendingLibraryMove(null);
    }
  }

  private samePayload(left: Record<string, unknown>, right: Record<string, unknown>): boolean {
    return this.stableStringify(left) === this.stableStringify(right);
  }

  private stableStringify(value: unknown): string {
    if (Array.isArray(value)) {
      return `[${value.map((entry) => this.stableStringify(entry)).join(',')}]`;
    }

    if (value && typeof value === 'object') {
      const record = value as Record<string, unknown>;
      const keys = Object.keys(record).sort();

      return `{${keys.map((key) => `${JSON.stringify(key)}:${this.stableStringify(record[key])}`).join(',')}}`;
    }

    const serialized = JSON.stringify(value);
    return serialized ?? 'null';
  }

  private boundSource(): GameTableContextSource {
    if (!this.source) {
      throw new Error('GameTableContextStore must be bound before building contexts.');
    }

    return this.source;
  }
}
