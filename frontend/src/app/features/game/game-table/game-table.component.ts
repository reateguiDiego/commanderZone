import type { BattlefieldLayoutRect, BattlefieldViewLayout } from './game-table-layout/game-table-grid-seat.model';
import {
  measuredBattlefieldCardSize,
  renderedBattlefieldPositionForElement,
} from './utils/battlefield-position';
import { GameTableLayoutState } from './game-table-layout/game-table-layout-state';
import { GameTableGridLayoutComponent } from './game-table-layout/game-table-grid-layout.component';
import { BattlefieldConcedeButtonComponent } from './components/battlefield-concede-button/battlefield-concede-button.component';
import { NgTemplateOutlet } from '@angular/common';
import {
  RuntimeTranslatePipe,
  runtimeTranslationFallback,
} from '../../../core/localization/runtime-translate.pipe';
import {
  AfterViewChecked,
  AfterViewInit,
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  ElementRef,
  HostListener,
  OnDestroy,
  QueryList,
  ViewChild,
  ViewChildren,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { LucideAngularModule } from 'lucide-angular';
import { TranslateService } from '@ngx-translate/core';
import { firstValueFrom, Subscription } from 'rxjs';
import { AuthStore } from '../../../core/auth/auth.store';
import { RuntimeLanguageSelectorService } from '../../../core/localization/runtime-language-selector.service';
import { BodyScrollLockService } from '../../../shared/services/body-scroll-lock.service';
import { AppModalComponent } from '../../../shared/ui/app-modal/app-modal.component';
import { CompactCheckboxComponent } from '../../../shared/ui/compact-checkbox/compact-checkbox.component';
import { PrettyScrollDirective } from '../../../shared/ui/pretty-scroll/pretty-scroll.directive';
import { TabListComponent, type TabListItem } from '../../../shared/ui/tab-list/tab-list.component';
import {
  ChatMessage,
  ChatReactionType,
  GameCardDungeonMarker,
  GameCardInstance,
  GameCardPosition,
  GameCardStatValue,
  GamePowerToughnessValue,
  GameRematchVote,
  GameSnapshot,
  GameSpecialEntity,
  GameZoneName,
} from '../../../core/models/game.model';
import {
  GameSnapshotPatchOperation,
  GameplayPatchV2Message,
} from '../../../core/models/game-realtime.model';
import type { GameplayPatchV2Operation } from '../../../core/models/game-v2.model';
import { Card } from '../../../core/models/card.model';
import { CardsApi } from '../../../core/api/cards.api';
import { PlaytestService } from '../playtest/playtest.service';
import { GameTableCardActionsService } from './services/game-table-card-actions.service';
import { GameTableCardStatsService } from './services/game-table-card-stats.service';
import { GameTableBattlefieldDragCoordinatorService } from './services/game-table-battlefield-drag-coordinator.service';
import { GameTableCommandService } from './services/game-table-command.service';
import { GameTableDebouncedValueCommandsService } from './services/game-table-debounced-value-commands.service';
import { GameTableDragService } from './services/game-table-drag.service';
import {
  GameTableDropActionsService,
  type PendingLibraryMove,
} from './services/game-table-drop-actions.service';
import { GameTableInteractionActionsService } from './services/game-table-interaction-actions.service';
import { GameTableLibraryActionsService } from './services/game-table-library-actions.service';
import { GameTableLibraryImagePreloadService } from './services/game-table-library-image-preload.service';
import { GameTablePointerDragActionsService } from './services/game-table-pointer-drag-actions.service';
import { GameTablePointerDragService } from './services/game-table-pointer-drag.service';
import { GameTableGameRealtimeService } from './services/game-table-game-realtime.service';
import { GameTableSelectionService } from './services/game-table-selection.service';
import { GameTableSessionService } from './services/game-table-session.service';
import { ImagePreloadQueueService } from '../../../shared/services/image-preload-queue.service';
import { GameScheduledImageDirective } from './directives/game-scheduled-image.directive';
import { GameTableDisconnectVoteService } from './services/game-table-disconnect-vote.service';
import { GameTableRematchVoteService } from './services/game-table-rematch-vote.service';
import { GameTableRematchSyncService } from './services/game-table-rematch-sync.service';
import { GameTableWebsocketGameplayService } from './services/game-table-websocket-gameplay.service';
import { GameTableWebsocketTransportService } from './services/game-table-websocket-transport.service';
import { GameTableTurnActionsService } from './services/game-table-turn-actions.service';
import { GameTableZoneActionsService } from './services/game-table-zone-actions.service';
import { GameTableZonePointerMoveActionsService } from './services/game-table-zone-pointer-move-actions.service';
import { GameTableMotionService } from './services/game-table-motion.service';
import {
  GameTableChatReadStateService,
  type GameTableChatReadContext,
} from './services/game-table-chat-read-state.service';
import { GameTableNotificationSoundService } from './services/game-table-notification-sound.service';
import { GameTableLogHistoryService } from './services/game-table-log-history.service';
import { GameTableChatHistoryService } from './services/game-table-chat-history.service';
import { GameTableManaCometService } from './services/game-table-mana-comet.service';
import {
  GameTableRealtimeAnimationBusService,
  type GameTableRealtimePatchAnimationEvent,
} from './services/game-table-realtime-animation-bus.service';
import { GameTableE2eStaticCardCacheToolsService } from './services/game-table-e2e-static-card-cache-tools.service';
import { GameTableChatLogState } from './state/chat/game-table-chat-log.state';
import { GameTableChatStore } from './state/chat/game-table-chat.store';
import { GameTableCommandStore } from './state/core/game-table-command.store';
import { GameTableCoreState } from './state/core/game-table-core.state';
import { GameTablePendingTransferRegistrarState } from './state/core/game-table-pending-transfer-registrar.state';
import { GameTableBattlefieldDragState } from './state/drag-drop/game-table-battlefield-drag.state';
import { GameTableBattlefieldState } from './state/battlefield/game-table-battlefield.state';
import {
  GameTableBattlefieldZoomState,
  GameTableGridBattlefieldZoomState,
  MIN_BATTLEFIELD_ZOOM_PERCENT,
} from './state/battlefield/game-table-battlefield-zoom.state';
import { GameTableCardsState } from './state/cards/game-table-cards.state';
import { GameTableContextStore } from './state/core/game-table-context.store';
import { GameTableCountersState } from './state/cards/game-table-counters.state';
import { GameTableDragDropStore } from './state/drag-drop/game-table-drag-drop.store';
import { GameTableDropFeedbackState } from './state/drag-drop/game-table-drop-feedback.state';
import { GameTableGameActionsStore } from './state/game-actions/game-table-game-actions.store';
import { GameTableHandState } from './state/hand/game-table-hand.state';
import { GameTableLibraryTopState } from './state/zones/game-table-library-top.state';
import { GameTableMulliganState } from './state/mulligan/game-table-mulligan.state';
import { GameTablePendingTransferState } from './state/core/game-table-pending-transfer.state';
import { GameTableArrowsState } from './state/arrows/game-table-arrows.state';
import { GameTableAttachmentsState } from './state/attachments/game-table-attachments.state';
import { GameTableOpponentTargetsState } from './state/arrows/game-table-opponent-targets.state';
import { GameTablePlayersStore } from './state/players/game-table-players.store';
import { GameTableSnapshotCoordinatorState } from './state/core/game-table-snapshot-coordinator.state';
import { GameTableSnapshotSelectors } from './state/core/game-table-snapshot-selectors';
import { GameTableSessionPreferencesStore } from './state/core/game-table-session-preferences.store';
import { GameTableToastState } from './state/core/game-table-toast.state';
import { GameContextMenu, GameTableUiState } from './state/core/game-table-ui.state';
import { GameTableZoneModalState } from './state/zones/game-table-zone-modal.state';
import { GameTableZonePilesState } from './state/zones/game-table-zone-piles.state';
import { GameTableManaPoolState } from './state/mana/game-table-mana-pool.state';
import { GameTableNormalizedV2Store } from './state/realtime/game-table-normalized-v2.store';
import { GameTableStore, PlayerView, SelectedCard } from './game-table.store';
import { SpecialEntityPreviewRequest } from './models/special-entity-preview-request.model';
import { playerIsActiveForTurn, playerIsDefeated } from './utils/game-player-defeat';
import { gamePlayerNameColor } from './utils/game-player-name-color';
import { GameLogPanelComponent } from './components/game-log-panel/game-log-panel.component';
import { GameActivityPanelComponent } from './components/game-activity-panel/game-activity-panel.component';
import {
  GameChatMessageComponent,
  type GameChatReactionOption,
} from './components/game-chat-message/game-chat-message.component';
import { ZonePilesPanelComponent } from './components/zone-piles-panel/zone-piles-panel.component';
import { OpponentMiniBoardComponent } from './components/opponent-mini-board/opponent-mini-board.component';
import { PlayerSummaryPanelComponent } from './components/player-summary-panel/player-summary-panel.component';
import { TurnPhasePanelComponent } from './components/turn-phase-panel/turn-phase-panel.component';
import { PlayerHandPanelComponent } from './components/player-hand-panel/player-hand-panel.component';
import { FocusedBattlefieldComponent } from './components/focused-battlefield/focused-battlefield.component';
import { BattlefieldZoomControlsComponent } from './components/battlefield-zoom-controls/battlefield-zoom-controls.component';
import {
  ContextMenuAction,
  ContextMenuComponent,
} from './components/context-menu/context-menu.component';
import { GameplayPopoutComponent } from './popout/gameplay-popout.component';
import { GameplayPopoutService } from './popout/gameplay-popout.service';
import { forgetModalPopout, recoverModalPopout } from './popout/modal-popout-session';
import { GameplayPopoutMenuDirective } from './popout/gameplay-popout-menu.directive';
import { GameActivityWorkspaceComponent } from './components/game-activity-workspace/game-activity-workspace.component';
import { WindowActionComponent } from '../../../shared/ui/window-action/window-action.component';
import { type CardPreviewEvent } from './models/card-preview.model';
import { ZoneModalComponent } from './components/zone-modal/zone-modal.component';
import { NumberActionDialogComponent } from './components/number-action-dialog/number-action-dialog.component';
import {
  ManaActionDialogComponent,
  ManaActionDialogValueChange,
} from './components/mana-action-dialog/mana-action-dialog.component';
import { ManaCometLayerComponent } from './components/mana-comet-layer/mana-comet-layer.component';
import { GameTableHeaderComponent } from './components/game-table-header/game-table-header.component';
import { GameAdBannerComponent } from './components/game-ad-banner/game-ad-banner.component';
import { CardPreviewOverlayComponent } from './components/card-preview-overlay/card-preview-overlay.component';
import { DungeonLocationPinComponent } from './components/dungeon-location-pin/dungeon-location-pin.component';
import { CardMarkerRailComponent } from './components/game-card-view/card-marker-rail/card-marker-rail.component';
import { BattleCounterComponent } from './components/game-card-view/battle-counter/battle-counter.component';
import { LoyaltyCounterComponent } from './components/game-card-view/loyalty-counter/loyalty-counter.component';
import {
  PowerToughnessDialogComponent,
  PowerToughnessDialogValueChange,
} from './components/power-toughness-dialog/power-toughness-dialog.component';
import { GameArrowLayerComponent } from './components/game-arrow-layer/game-arrow-layer.component';
import {
  ArrowTargetDialogComponent,
  ArrowTargetDialogValue,
} from './components/arrow-target-dialog/arrow-target-dialog.component';
import {
  GameRematchModalComponent,
  RematchPlayerVoteView,
} from './components/game-rematch-modal/game-rematch-modal.component';
import { GameDisconnectVoteModalComponent } from './components/game-disconnect-vote-modal/game-disconnect-vote-modal.component';
import { MulliganOverlayComponent } from './components/mulligan-overlay/mulligan-overlay.component';
import {
  GameplayCardSearchKind,
  GameplayCardSearchSelection,
  TokenSearchModalComponent,
} from './components/token-search-modal/token-search-modal.component';
import { ChatRecipientSelectComponent } from './components/chat-recipient-select/chat-recipient-select.component';
import { RollModalComponent } from '../../../core/ui/roll-modal/roll-modal.component';
import { type RollKind } from '../../../core/ui/roll-modal/roll';
import { GlobalLoaderComponent } from '../../../shared/ui/global-loader/global-loader.component';
import { ReportModalComponent } from '../../reports/components/report-modal/report-modal.component';
import { FairPlayNoticeComponent } from '../../reports/components/fair-play-notice/fair-play-notice.component';
import { GameReportActionsService } from '../../reports/data-access/game-report-actions.service';
import { GameTablePermanentRelationService } from './services/game-table-permanent-relation.service';
import { GameTableSpecialEntityActionsService } from './services/game-table-special-entity-actions.service';
import { ZonePointerDropRequest } from './models/game-table-zone-pointer-drag.model';
import {
  buildCardPreviewAttachmentInfo,
  buildCardPreviewCardStateInfo,
  resolveCardPreviewCard,
} from './utils/card-preview-attachment-info';
import { dungeonMarkerForCard } from './utils/dungeon-marker';
import {
  isDayNightCard,
  isBattlefieldMechanicOverlayCard,
  isDungeonCard,
  isEmblemCard,
  isGameplayCardTapLocked,
  isInitiativeCard,
  isMonarchCard,
  isTheRingCard,
} from './utils/gameplay-card-kind';
import { ManaAddition, ManaPoolColor, ManaSourceSuggestion } from './utils/mana-source-detector';
import {
  GameTablePlayerSpecialEntitiesSummary,
  GameTableSpecialEntitiesState,
} from './state/helpers/game-table-special-entities.state';
import { VentureCardKind } from './utils/venture-card-kind';
import { buildGameActivityTimeline } from './utils/game-activity-timeline';

const MANA_POOL_TARGET_COLORS: readonly ManaPoolColor[] = ['W', 'U', 'B', 'R', 'G', 'C'];
const COLLAPSED_ACTIVITY_PREVIEW_ITEM_COUNT = 2;
// Square reserves 340px for the opponents column. Below 1360px that reserve
// exceeds one quarter of the viewport, so it must use the compact drawer.
const SQUARE_SIDEBAR_COMPACT_QUERY = '(min-width: 1181px) and (max-width: 1359px)';
const SQUARE_COMPACT_HEADER_QUERY = '(max-width: 1440px)';

type PendingManaPoolColorCounts = Readonly<
  Record<string, Readonly<Partial<Record<ManaPoolColor, number>>>>
>;

interface DrawNumberActionRequest {
  readonly kind: 'draw';
  readonly playerId: string;
  readonly title: string;
  readonly description: string;
  readonly defaultValue: number;
  readonly min: number;
  readonly max?: number;
  readonly confirmLabel: string;
}

interface MoveTopNumberActionRequest {
  readonly kind: 'moveTop';
  readonly playerId: string;
  readonly toZone: GameZoneName;
  readonly targetPlayerId?: string;
  readonly position?: 'top' | 'bottom';
  readonly title: string;
  readonly description: string;
  readonly defaultValue: number;
  readonly min: number;
  readonly max?: number;
  readonly confirmLabel: string;
}

interface ViewTopNumberActionRequest {
  readonly kind: 'viewTop';
  readonly playerId: string;
  readonly title: string;
  readonly description: string;
  readonly defaultValue: number;
  readonly min: number;
  readonly max?: number;
  readonly confirmLabel: string;
}

interface RevealTopNumberActionRequest {
  readonly kind: 'revealTop';
  readonly playerId: string;
  readonly targetPlayerId: string;
  readonly title: string;
  readonly description: string;
  readonly defaultValue: number;
  readonly min: number;
  readonly max?: number;
  readonly confirmLabel: string;
}

type NumberActionRequest =
  | DrawNumberActionRequest
  | MoveTopNumberActionRequest
  | ViewTopNumberActionRequest
  | RevealTopNumberActionRequest;
type TableExitAction = 'concede' | 'leave';
type FloatingPanelTab = 'chat' | 'log';
const CHAT_REACTION_WINDOW_MS = 30 * 60 * 1000;

interface ZoneMoveAllLibraryRequest {
  readonly playerId: string;
  readonly fromZone: GameZoneName;
  readonly count: number;
}

interface HandCardGiveRequest {
  readonly menu: GameContextMenu;
  readonly targetPlayerId: string;
  readonly targetPlayerName: string;
  readonly cardName: string;
}

interface LibraryCardMoveToHandRequest {
  readonly menu: GameContextMenu;
  readonly cardName: string;
}

interface GameplayCardSearchRequest {
  readonly playerId: string;
  readonly kind: GameplayCardSearchKind;
}

interface PendingDungeonReplacementRequest {
  readonly playerId: string;
  readonly card: Card;
  readonly currentDungeonName: string;
}

interface PendingCitysBlessingRemovalRequest {
  readonly playerId: string;
  readonly source: 'context-menu' | 'pill';
}

const GAMEPLAY_CARD_SEARCH_BATTLEFIELD_POSITION: GameCardPosition = { x: 0, y: 0, unit: 'ratio' };
const DAY_NIGHT_FIXED_BATTLEFIELD_POSITION: GameCardPosition = { x: 1, y: 0, unit: 'ratio' };
const DAY_NIGHT_SEARCH_QUERY = 'Day // Night';
const MONARCH_SEARCH_QUERY = 'The Monarch';
const INITIATIVE_SEARCH_QUERY = 'Undercity // The Initiative';
const CITYS_BLESSING_SEARCH_QUERY = "City's Blessing";
const SPECIAL_MECHANIC_CARD_SEARCH_LIMIT = 16;
const THE_RING_FALLBACK_CARD: Card = {
  id: 'the-ring',
  scryfallId: '7215460e-8c06-47d0-94e5-d1832d0218af',
  name: 'The Ring // The Ring Tempts You',
  manaCost: null,
  typeLine: 'Emblem // Card',
  oracleText:
    "Your Ring-bearer is legendary and can't be blocked by creatures with greater power.\nWhenever your Ring-bearer attacks, draw a card, then discard a card.\nWhenever your Ring-bearer becomes blocked by a creature, that creature's controller sacrifices it at end of combat.\nWhenever your Ring-bearer deals combat damage to a player, each opponent loses 3 life.\n//\nAs the Ring tempts you, you get an emblem named The Ring if you don't have one. Then your emblem gains its next ability and you choose a creature you control to become or remain your Ring-bearer.",
  colors: [],
  colorIdentity: [],
  legalities: {},
  imageUris: {
    normal:
      'https://cards.scryfall.io/normal/front/7/2/7215460e-8c06-47d0-94e5-d1832d0218af.jpg?1742651318',
  },
  cardFaces: [
    {
      name: 'The Ring',
      manaCost: null,
      typeLine: 'Emblem',
      oracleText:
        "Your Ring-bearer is legendary and can't be blocked by creatures with greater power.\nWhenever your Ring-bearer attacks, draw a card, then discard a card.\nWhenever your Ring-bearer becomes blocked by a creature, that creature's controller sacrifices it at end of combat.\nWhenever your Ring-bearer deals combat damage to a player, each opponent loses 3 life.",
      power: null,
      toughness: null,
      loyalty: null,
      colors: [],
      imageUris: {
        normal:
          'https://cards.scryfall.io/normal/front/7/2/7215460e-8c06-47d0-94e5-d1832d0218af.jpg?1742651318',
      },
    },
    {
      name: 'The Ring Tempts You',
      manaCost: null,
      typeLine: 'Card',
      oracleText:
        "As the Ring tempts you, you get an emblem named The Ring if you don't have one. Then your emblem gains its next ability and you choose a creature you control to become or remain your Ring-bearer.",
      power: null,
      toughness: null,
      loyalty: null,
      colors: [],
      imageUris: {
        normal:
          'https://cards.scryfall.io/normal/back/7/2/7215460e-8c06-47d0-94e5-d1832d0218af.jpg?1742651318',
      },
    },
  ],
  layout: 'double_faced_token',
  commanderLegal: false,
  set: 'tltr',
  collectorNumber: 'H13',
};

interface PowerToughnessActionRequest {
  readonly menu: GameContextMenu;
  readonly power: string;
  readonly toughness: string;
}

interface ManaActionRequest {
  readonly menu: GameContextMenu;
  readonly suggestion: ManaSourceSuggestion;
  readonly selectedColor: ManaPoolColor | null;
  readonly amount: number;
  readonly position: { x: number; y: number } | null;
}

interface ArrowTargetDialogRequest {
  readonly sourceMenu: GameContextMenu;
  readonly selectedPlayerId: string;
  readonly multipleTargets: boolean;
  readonly targetCount: number;
}

interface ContextMenuAvoidRect {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

const CONTEXT_MENU_AVOID_WIDTH = 264;
const CONTEXT_MENU_AVOID_COMPACT_WIDTH = 172;
const CONTEXT_MENU_AVOID_HEIGHT = 360;

interface ViewportPoint {
  readonly x: number;
  readonly y: number;
}

interface BattlefieldCardDoubleClickEvent {
  readonly event: MouseEvent;
  readonly playerId: string;
  readonly card: GameCardInstance;
}

interface HandCardPointerMovedEvent {
  readonly playerId: string;
  readonly targetPlayerId: string;
  readonly movedInstanceId: string;
  readonly toZone: GameZoneName;
  readonly sourceRect: MotionSourceRect;
  readonly rawZone?: string;
  readonly position?: { x: number; y: number };
}

function uniqueCardInstances(cards: readonly GameCardInstance[]): readonly GameCardInstance[] {
  const cardsByInstanceId = new Map<string, GameCardInstance>();

  for (const card of cards) {
    cardsByInstanceId.set(card.instanceId, card);
  }

  return [...cardsByInstanceId.values()];
}

interface HandDroppedEvent {
  readonly event: DragEvent;
  readonly playerId: string;
}

interface HandCardPointerReorderedEvent {
  readonly playerId: string;
  readonly movedInstanceId: string;
  readonly targetInstanceId: string;
  readonly placement: 'before' | 'after';
}

interface ZoneDropEvent {
  readonly event: DragEvent;
  readonly playerId: string;
  readonly zone: GameZoneName;
}

interface ZonePointerDragStartedEvent {
  readonly playerId: string;
  readonly zone: GameZoneName;
  readonly card: GameCardInstance | null;
}

interface ZonePointerDroppedEvent {
  readonly request: ZonePointerDropRequest | null;
  readonly moved: boolean;
}

interface ManaLaneDropEvent {
  readonly event: DragEvent;
  readonly playerId: string;
}

interface PlayerDropEvent {
  readonly event: DragEvent;
  readonly playerId: string;
}

type DropZoneTarget = GameZoneName | 'mana';
type PendingCardMotionTarget =
  | { readonly kind: 'zone'; readonly zone: DropZoneTarget }
  | { readonly kind: 'player' };

interface HandDragPayload {
  readonly playerId: string;
  readonly zone: GameZoneName;
  readonly instanceId: string;
  readonly instanceIds?: readonly string[];
}

interface HandGhostOptions {
  readonly sourceElement?: HTMLElement | null;
  readonly sourceInstanceId?: string | null;
  readonly sourceRect?: MotionSourceRect | null;
  readonly targetPlayerId?: string | null;
}

interface PlayerGhostOptions {
  readonly sourceElement?: HTMLElement | null;
  readonly sourceInstanceId?: string | null;
  readonly sourceRect?: MotionSourceRect | null;
  readonly targetPlayerId: string;
}

interface ZoneGhostOptions {
  readonly sourceElement?: HTMLElement | null;
  readonly sourceInstanceId?: string | null;
  readonly sourceRect?: MotionSourceRect | null;
  readonly targetPlayerId: string;
  readonly targetZone: DropZoneTarget;
  readonly battlefieldPosition?: { readonly x: number; readonly y: number };
  readonly dropEvent?: DragEvent;
}

interface RealtimeCardMove {
  readonly instanceId: string;
  readonly from: {
    readonly playerId: string;
    readonly zone: GameZoneName;
  };
  readonly to: {
    readonly playerId: string;
    readonly zone: GameZoneName;
  };
}

interface PendingCardMotion {
  readonly sourceInstanceId: string;
  readonly sourceRect?: MotionSourceRect | null;
  readonly targetPlayerId: string;
  readonly target: PendingCardMotionTarget;
}

interface MotionSourceRect {
  readonly left: number;
  readonly top: number;
  readonly width: number;
  readonly height: number;
}

interface DeferredDiceLog {
  readonly actorId: string | null;
  readonly existingEntryIds: ReadonlySet<string>;
}

const DICE_RESULT_REVEAL_DELAY_MS = 3_000;

@Component({
  selector: 'app-game-table',
  imports: [
    RuntimeTranslatePipe,
    FormsModule,
    LucideAngularModule,
    AppModalComponent,
    CompactCheckboxComponent,
    PrettyScrollDirective,
    NgTemplateOutlet,
    GameLogPanelComponent,
    GameActivityPanelComponent,
    GameChatMessageComponent,
    ZonePilesPanelComponent,
    OpponentMiniBoardComponent,
    PlayerSummaryPanelComponent,
    TurnPhasePanelComponent,
    PlayerHandPanelComponent,
    FocusedBattlefieldComponent,
    BattlefieldZoomControlsComponent,
    BattlefieldConcedeButtonComponent,
    GameTableGridLayoutComponent,
    ContextMenuComponent,
    ZoneModalComponent,
    GameplayPopoutComponent,
    GameplayPopoutMenuDirective,
    GameActivityWorkspaceComponent,
    WindowActionComponent,
    NumberActionDialogComponent,
    ManaActionDialogComponent,
    ManaCometLayerComponent,
    GameTableHeaderComponent,
    GameAdBannerComponent,
    CardPreviewOverlayComponent,
    DungeonLocationPinComponent,
    CardMarkerRailComponent,
    BattleCounterComponent,
    LoyaltyCounterComponent,
    PowerToughnessDialogComponent,
    GameArrowLayerComponent,
    ArrowTargetDialogComponent,
    GameRematchModalComponent,
    GameDisconnectVoteModalComponent,
    MulliganOverlayComponent,
    TokenSearchModalComponent,
    ChatRecipientSelectComponent,
    GlobalLoaderComponent,
    RollModalComponent,
    TabListComponent,
    GameScheduledImageDirective,
    ReportModalComponent,
    FairPlayNoticeComponent,
  ],
  providers: [
    PlaytestService,
    GameplayPopoutService,
    GameTableLayoutState,
    GameTableStore,
    GameTableCoreState,
    GameTableCommandStore,
    GameTablePendingTransferRegistrarState,
    GameTableArrowsState,
    GameTableAttachmentsState,
    GameTableOpponentTargetsState,
    GameTableBattlefieldState,
    GameTableBattlefieldZoomState,
    GameTableGridBattlefieldZoomState,
    GameTableCardsState,
    GameTableContextStore,
    GameTableCountersState,
    GameTableChatStore,
    GameTableDragDropStore,
    GameTableGameActionsStore,
    GameTableHandState,
    GameTableLibraryTopState,
    GameTableMulliganState,
    GameTablePlayersStore,
    GameTableSnapshotCoordinatorState,
    GameTableToastState,
    GameTableZonePilesState,
    GameTableManaPoolState,
    GameTableNormalizedV2Store,
    GameTableCardActionsService,
    GameTableCardStatsService,
    GameTableDebouncedValueCommandsService,
    GameTableBattlefieldDragCoordinatorService,
    GameTableGameRealtimeService,
    GameTableDisconnectVoteService,
    GameTableRematchVoteService,
    GameTableRematchSyncService,
    GameTableWebsocketGameplayService,
    GameTableWebsocketTransportService,
    GameTableCommandService,
    GameTableSelectionService,
    GameTableSessionService,
    ImagePreloadQueueService,
    GameTableLibraryImagePreloadService,
    GameTableDragService,
    GameTableDropActionsService,
    GameTableInteractionActionsService,
    GameTablePointerDragActionsService,
    GameTablePointerDragService,
    GameTableLibraryActionsService,
    GameTableTurnActionsService,
    GameTableZoneActionsService,
    GameTableZonePointerMoveActionsService,
    GameTableMotionService,
    GameTableChatReadStateService,
    GameTableNotificationSoundService,
    GameTableLogHistoryService,
    GameTableChatHistoryService,
    GameTableManaCometService,
    GameTableRealtimeAnimationBusService,
    GameTableE2eStaticCardCacheToolsService,
    GameTablePermanentRelationService,
    GameTableSpecialEntityActionsService,
    GameTableSnapshotSelectors,
    GameTableSessionPreferencesStore,
    GameTableUiState,
    GameTableBattlefieldDragState,
    GameTableDropFeedbackState,
    GameTablePendingTransferState,
    GameTableZoneModalState,
    GameTableChatLogState,
    GameTableSpecialEntitiesState,
  ],
  templateUrl: './game-table.component.html',
  styleUrls: [
    './game-table.component.scss',
    './game-table-drag-preview.scss',
    './game-table-chat-panel.scss',
    './game-table-responsive.scss',
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GameTableComponent implements AfterViewInit, AfterViewChecked, OnDestroy {
  readonly gamePreferences = inject(GameTableSessionPreferencesStore).preferences;
  readonly logHistory = inject(GameTableLogHistoryService);
  readonly chatHistory = inject(GameTableChatHistoryService);
  private readonly mobileScrollLockQuery =
    '(max-width: 1180px), (hover: none) and (pointer: coarse)';
  private readonly aggressiveCompactQuery = '(max-width: 1180px) and (max-height: 768px)';
  readonly store = inject(GameTableStore);
  readonly popouts = inject(GameplayPopoutService);
  readonly disconnectVote = inject(GameTableDisconnectVoteService);
  readonly specialEntityState = inject(GameTableSpecialEntitiesState);
  private readonly cardsApi = inject(CardsApi);
  private readonly rematchVotes = inject(GameTableRematchVoteService);
  private readonly rematchSync = inject(GameTableRematchSyncService);
  private readonly router = inject(Router);
  private readonly authStore = inject(AuthStore);
  readonly fairPlayUserId = computed(() => this.authStore.user()?.id ?? null);
  private readonly gameReportActions = inject(GameReportActionsService);
  private readonly motion = inject(GameTableMotionService);
  private readonly chatReadState = inject(GameTableChatReadStateService);
  readonly manaComets = inject(GameTableManaCometService);
  private readonly notificationSound = inject(GameTableNotificationSoundService);
  private readonly realtimeAnimations = inject(GameTableRealtimeAnimationBusService);
  private readonly translation = inject(TranslateService, { optional: true });
  private readonly runtimeLanguageSelector = inject(RuntimeLanguageSelectorService, {
    optional: true,
  });
  private readonly bodyScrollLock = inject(BodyScrollLockService);
  private readonly changeDetectorRef = inject(ChangeDetectorRef);
  private readonly e2eStaticCardCacheTools = inject(GameTableE2eStaticCardCacheToolsService);
  readonly tableLayout = inject(GameTableLayoutState);
  readonly squareBattlefieldSizeChanged = (rect: BattlefieldLayoutRect): void => this.updateBattlefieldLayoutSize(rect);
  readonly battlefieldZoom = inject(GameTableBattlefieldZoomState);
  readonly gridBattlefieldZoom = inject(GameTableGridBattlefieldZoomState);
  readonly suppressFloatingPanelHoverExpansion = signal(false);
  private readonly historicalAggressiveCompactViewport = signal(false);
  private readonly squareSidebarNeedsCompactViewport = signal(false);
  private readonly compactSquareHeaderViewport = signal(false);
  readonly aggressiveCompactViewport = computed(() =>
    this.historicalAggressiveCompactViewport()
    || (!this.store.isPlaytest && this.tableLayout.mode() === 'square' && this.squareSidebarNeedsCompactViewport()),
  );
  readonly compactSquareHeader = computed(() =>
    this.tableLayout.mode() === 'square'
    && !this.store.isPlaytest
    && (this.aggressiveCompactViewport() || this.compactSquareHeaderViewport()),
  );
  readonly effectiveBattlefieldZoomPercent = computed(() =>
    !this.store.isPlaytest && this.aggressiveCompactViewport()
      ? MIN_BATTLEFIELD_ZOOM_PERCENT
      : this.battlefieldZoom.zoomPercent(),
  );
  readonly effectiveBattlefieldCardWidthRem = computed(() =>
    this.battlefieldZoom.cardWidthRemFor(this.effectiveBattlefieldZoomPercent()),
  );
  readonly gridBattlefieldCardOverlayScale = computed(() =>
    this.gridBattlefieldZoom.zoomPercent() / this.battlefieldZoom.defaultZoomPercent,
  );
  readonly effectiveBattlefieldCardOverlayScale = computed(() =>
    Math.min(
      1,
      this.effectiveBattlefieldZoomPercent() / this.battlefieldZoom.defaultZoomPercent,
    ),
  );
  readonly effectiveBattlefieldGapRem = computed(() =>
    this.battlefieldZoom.gapRemFor(this.effectiveBattlefieldZoomPercent()),
  );
  readonly effectiveBattlefieldManaLaneHeightRem = computed(() =>
    this.battlefieldZoom.manaLaneMinHeightRemFor(this.effectiveBattlefieldZoomPercent()),
  );
  readonly autoApplyCommanderDamageToLife = computed(
    () => this.gamePreferences.autoApplyCommanderDamageToLife,
  );
  readonly handMotionActive = this.motion.handMotionActive;
  readonly handMotionLayoutMode = this.motion.handMotionLayoutMode;
  readonly counterPresets = ['-1/-1', '+1/+1', 'red', 'green', 'blue', 'black', 'yellow'];
  readonly colorAccent = (player: PlayerView | null): string => this.store.colorAccent(player);
  readonly topDraggableCard = (player: PlayerView, zone: GameZoneName): GameCardInstance | null =>
    this.store.topDraggableCard(player, zone);
  readonly zoneCount = (player: PlayerView, zone: GameZoneName): number =>
    this.store.zoneCount(player, zone);
  readonly zoneCardCountById = (playerId: string, zone: GameZoneName): number =>
    this.store.zoneCardCountById(playerId, zone);
  readonly logTime = (createdAt: string): string => this.store.logTime(createdAt);
  readonly isDropZoneHighlighted = (playerId: string, zone: GameZoneName): boolean =>
    this.store.isDropZoneHighlighted(playerId, zone);
  readonly zoneTitle = (zone: GameZoneName): string => this.store.zoneTitle(zone);
  readonly zonePreviewCard = (player: PlayerView, zone: GameZoneName): GameCardInstance | null =>
    this.store.zonePreviewCard(player, zone);
  readonly zonePreviewImage = (player: PlayerView, zone: GameZoneName): string | null =>
    this.store.zonePreviewImage(player, zone);
  readonly zoneStackLayerImage = (player: PlayerView, zone: GameZoneName): string | null =>
    this.store.zoneStackLayerImage(player, zone);
  readonly commandZoneCards = (player: PlayerView): readonly GameCardInstance[] =>
    this.store.commandZoneCards(player);
  readonly commanderCards = (player: PlayerView): readonly GameCardInstance[] =>
    this.store.commanderCards(player);
  readonly commanderCastCount = (player: PlayerView, commander: GameCardInstance): number =>
    this.store.commanderCastCount(player, commander);
  readonly playerCounterValue = (player: PlayerView, key: string): number =>
    this.store.playerCounterValue(player.id, key);
  readonly gridHelperPreviewRequested = (request: SpecialEntityPreviewRequest): void => this.showHelperPreview(request);
  readonly gridHelperContextRequested = (event: MouseEvent, entity: GameSpecialEntity): void =>
    this.handleHelperContextRequest({ event, entity });
  readonly gridLifeChanged = (playerId: string, delta: number): void =>
    void this.store.changeLife(playerId, delta, { debounce: false });
  readonly gridCommanderDamageChanged = (
    targetPlayerId: string,
    sourcePlayerId: string,
    commanderInstanceId: string,
    delta: number,
  ): void =>
    void this.store.setCommanderDamage(targetPlayerId, sourcePlayerId, commanderInstanceId, delta);
  readonly gridPlayerCounterChanged = (playerId: string, key: string, delta: number): void =>
    void this.store.changePlayerCounter(playerId, key, delta);
  readonly canReportPlayer = (playerId: string): boolean =>
    !this.store.isPlaytest && this.gameReportActions.canReportPlayer(
      this.store.players().find((player) => player.id === playerId),
    );
  readonly hideGridHelperPreview = (): void => this.store.hideCardPreview();
  readonly deckLabel = (player: PlayerView | null): string => this.store.deckLabel(player);
  readonly gameBackgroundImage = (player: PlayerView | null): string =>
    this.store.gameBackgroundImage(player);
  readonly manaSymbols = (player: PlayerView | null): string[] => this.store.manaSymbols(player);
  readonly pendingManaPoolColorsFor = (playerId: string): readonly ManaPoolColor[] => {
    const counts = this.pendingManaPoolColorCounts()[playerId] ?? {};

    return MANA_POOL_TARGET_COLORS.filter((color) => (counts[color] ?? 0) > 0);
  };
  readonly cardPosition = (card: GameCardInstance): { x: number; y: number } | null =>
    this.store.cardPosition(card);
  readonly battlefieldMechanicCardsForPlayer = (playerId: string): readonly GameCardInstance[] => {
    const battlefieldMechanics = this.store.players()
      .find((player) => player.id === playerId)
      ?.state.zones.battlefield.filter(isBattlefieldMechanicOverlayCard) ?? [];

    return uniqueCardInstances([
      ...this.specialEntityState.battlefieldMechanicCardsForPlayer(playerId),
      ...this.battlefieldEmblemsForPlayer(playerId),
      ...battlefieldMechanics,
    ]);
  };
  readonly cardImage = (card: GameCardInstance): string | null => this.store.cardImage(card);
  readonly cardBackImage = (player: PlayerView): string => this.store.cardBackImage(player);
  readonly dungeonMarkerForCard = dungeonMarkerForCard;
  readonly dungeonPinSizeForWidth = (width: number): string =>
    `${Math.round(Math.max(28, Math.min(58, width * 0.25)))}px`;
  readonly handCardImage = (card: GameCardInstance): string | null => {
    const handPlayer = this.store.handPlayer();
    const currentPlayer = this.store.currentPlayer();

    return handPlayer &&
      currentPlayer &&
      handPlayer.id !== currentPlayer.id &&
      (card.hidden ?? false)
      ? this.store.cardBackImage(handPlayer)
      : this.store.cardImage(card);
  };
  readonly isHandPlayerReadOnly = computed(() => {
    const handPlayer = this.store.handPlayer();
    const currentPlayer = this.store.currentPlayer();

    return Boolean(handPlayer && currentPlayer && handPlayer.id !== currentPlayer.id);
  });
  readonly isPlayerDropHighlighted = (playerId: string): boolean =>
    this.store.isPlayerDropHighlighted(playerId);
  readonly isPhasePast = (phase: string): boolean => this.store.isPhasePast(phase);
  readonly isCurrentPlayer = (playerId: string): boolean => this.store.isCurrentPlayer(playerId);
  readonly countItems = (count: number): number[] => this.store.countItems(count);
  readonly isSelected = (instanceId: string): boolean => this.store.isSelected(instanceId);
  readonly isDraggingCard = (card: GameCardInstance): boolean => this.store.isDraggingCard(card);
  readonly moveZones: GameZoneName[] = [
    'battlefield',
    'graveyard',
    'exile',
    'hand',
    'command',
    'library',
  ];
  readonly isHandDropTarget = (
    playerId: string,
    card: GameCardInstance,
    placement: 'before' | 'after',
  ): boolean => this.store.isHandDropTarget(playerId, card, placement);
  readonly isCardDropSettling = (
    playerId: string,
    zone: GameZoneName,
    card: GameCardInstance,
  ): boolean => this.store.isCardDropSettling(playerId, zone, card);
  readonly isManaDropSettling = (playerId: string, card: GameCardInstance): boolean =>
    this.store.isManaDropSettling(playerId, card);
  readonly isBattlefieldEntrySettling = (playerId: string, card: GameCardInstance): boolean =>
    this.store.isBattlefieldEntrySettling(playerId, card);
  readonly isCommanderEntrySettling = (playerId: string, card: GameCardInstance): boolean =>
    this.store.isCommanderEntrySettling(playerId, card);
  readonly isZoneDropSettling = (playerId: string, zone: GameZoneName): boolean =>
    this.store.isZoneDropSettling(playerId, zone);
  readonly isCardTransferPending = (
    playerId: string,
    zone: GameZoneName,
    card: GameCardInstance,
  ): boolean => this.store.isCardTransferPending(playerId, zone, card);
  readonly ownedArrowCount = (playerId: string): number => this.store.ownedArrowCount(playerId);
  readonly isZoneTransferPending = (playerId: string, zone: GameZoneName): boolean =>
    this.store.isZoneTransferPending(playerId, zone);
  private readonly tapAnimationLockedCardIds = signal<ReadonlySet<string>>(new Set<string>());
  private readonly pendingManaPoolColorCounts = signal<PendingManaPoolColorCounts>({});
  readonly canDragBattlefieldCard = (playerId: string, card: GameCardInstance): boolean =>
    !isDayNightCard(card) &&
    !isMonarchCard(card) &&
    !isInitiativeCard(card) &&
    this.store.canDragBattlefieldCard(playerId, card) &&
    !this.tapAnimationLockedCardIds().has(card.instanceId);
  readonly isPendingBattlefieldTransfer = (card: GameCardInstance): boolean =>
    this.store.isPendingBattlefieldTransfer(card);
  readonly shouldShowPowerToughness = (card: GameCardInstance): boolean =>
    this.store.shouldShowPowerToughness(card);
  readonly isLandStacked = (playerId: string, card: GameCardInstance): boolean =>
    this.store.isLandStacked(playerId, card);
  readonly isAttachedEquipment = (playerId: string, card: GameCardInstance): boolean =>
    this.store.isAttachedEquipment(playerId, card);
  readonly isAttachmentTarget = (playerId: string, card: GameCardInstance): boolean =>
    this.store.isAttachmentTarget(playerId, card);
  readonly canAttachEquipment = (playerId: string, card: GameCardInstance): boolean =>
    this.store.canAttachEquipment(playerId, card);
  readonly cardPowerValue = (card: GameCardInstance): GamePowerToughnessValue =>
    this.store.cardPowerValue(card);
  readonly cardToughnessValue = (card: GameCardInstance): GamePowerToughnessValue =>
    this.store.cardToughnessValue(card);
  readonly cardBattleValue = (card: GameCardInstance): GameCardStatValue =>
    this.store.cardBattleValue(card);
  readonly cardLoyaltyValue = (card: GameCardInstance): GameCardStatValue =>
    this.store.cardLoyaltyValue(card);
  readonly firstCounter = (card: GameCardInstance): { key: string; value: number } | null =>
    this.store.firstCounter(card);
  readonly cardCounters = (card: GameCardInstance): readonly { key: string; value: number }[] =>
    Object.entries(card.counters ?? {})
      .filter(([, value]) => Number.isFinite(Number(value)) && Number(value) >= 0)
      .map(([key, value]) => ({ key, value: Number(value) }));
  readonly alignmentGuideFor = (
    playerId: string,
  ): { y: number; referenceInstanceIds: readonly string[] } | null =>
    this.gamePreferences.showCardAlignmentHelper ? this.store.alignmentGuideFor(playerId) : null;
  readonly isManaLaneHighlighted = (playerId: string): boolean =>
    this.store.isManaLaneHighlighted(playerId);
  readonly manaSourceSuggestion = (
    playerId: string,
    card: GameCardInstance,
  ): ManaSourceSuggestion => this.store.manaSourceSuggestion(playerId, card);
  readonly canControlPlayer = (playerId: string): boolean => this.store.canControlPlayer(playerId);
  readonly numberActionDialog = signal<NumberActionRequest | null>(null);
  readonly powerToughnessDialog = signal<PowerToughnessActionRequest | null>(null);
  readonly manaActionDialog = signal<ManaActionRequest | null>(null);
  readonly arrowTargetDialog = signal<ArrowTargetDialogRequest | null>(null);
  readonly libraryMoveRandomOrder = signal(false);
  readonly zoneMoveAllLibraryDialog = signal<ZoneMoveAllLibraryRequest | null>(null);
  readonly zoneMoveAllLibraryRandomOrder = signal(false);
  readonly handCardGiveDialog = signal<HandCardGiveRequest | null>(null);
  readonly libraryCardMoveToHandDialog = signal<LibraryCardMoveToHandRequest | null>(null);
  private readonly pendingCardMotion = signal<PendingCardMotion | null>(null);
  readonly followActiveTurnPlayer = signal(false);
  readonly rematchModalOpen = signal(false);
  readonly rematchPending = signal(false);
  readonly rematchToast = signal<string | null>(null);
  readonly rematchCountdownSeconds = signal<number | null>(null);
  readonly tableExitAction = signal<TableExitAction | null>(null);
  readonly gameplayCardSearchRequest = signal<GameplayCardSearchRequest | null>(null);
  readonly gameplayCardSearchPending = signal(false);
  readonly pendingDungeonReplacement = signal<PendingDungeonReplacementRequest | null>(null);
  readonly dungeonReplacementPending = signal(false);
  readonly pendingCitysBlessingRemoval = signal<PendingCitysBlessingRemovalRequest | null>(null);
  readonly activeDayNight = computed(() => this.specialEntityState.dayNight() !== null);
  readonly monarchOwnerPlayerId = computed(
    () => this.specialEntityState.globalEntity('monarch')?.ownerPlayerId ?? null,
  );
  readonly initiativeOwnerPlayerId = computed(
    () => this.specialEntityState.globalEntity('initiative')?.ownerPlayerId ?? null,
  );
  readonly playerHasCitysBlessing = (playerId: string): boolean =>
    this.specialEntityState.playerEntity(playerId, 'citys_blessing') !== null;
  readonly playerHasTheRing = (playerId: string): boolean =>
    this.store
      .players()
      .find((player) => player.id === playerId)
      ?.state.zones.battlefield.some((card) => isTheRingCard(card)) ?? false;
  readonly rollModalOpen = signal(false);
  readonly rollModalPending = signal(false);
  readonly rollModalResult = signal<string | null>(null);
  private readonly deferredDiceLog = signal<DeferredDiceLog | null>(null);
  private readonly delayedDiceLogEntryIds = signal<ReadonlySet<string>>(new Set());
  private readonly knownEventLogEntryIds = new Set<string>();
  private readonly diceLogRevealTimers = new Map<string, number>();
  private eventLogInitialized = false;
  readonly visibleEventLog = computed(() => {
    const entries = this.store.eventLog();
    const deferredDiceLog = this.deferredDiceLog();
    const delayedDiceLogEntryIds = this.delayedDiceLogEntryIds();

    return entries.filter((entry) => (
      entry.type !== 'dice.rolled'
      || (!delayedDiceLogEntryIds.has(entry.id)
        && (!deferredDiceLog
          || deferredDiceLog.existingEntryIds.has(entry.id)
          || (deferredDiceLog.actorId !== null && entry.actorId !== deferredDiceLog.actorId)))
    ));
  });
  readonly tableExitTitle = computed(() =>
    this.tableExitAction() === 'leave'
      ? 'game.gameTable.leaveTableConfirmationTitle'
      : 'game.gameTable.concedeGameConfirmationTitle',
  );
  readonly tableExitMessage = computed(() =>
    this.tableExitAction() === 'leave'
      ? 'game.gameTable.leaveTableConfirmationMessage'
      : 'game.gameTable.concedeGameConfirmationMessage',
  );
  readonly tableExitPrimaryLabel = computed(() =>
    this.tableExitAction() === 'leave'
      ? 'game.contextMenu.labels.leaveTable'
      : 'game.contextMenu.labels.concede',
  );
  readonly canConcedeFromBattlefieldControls = computed(() => {
    const localPlayer = this.store.currentPlayer();

    return (
      localPlayer !== null &&
      localPlayer.state.status === 'active' &&
      (localPlayer.state.life <= 0 ||
        Object.values(localPlayer.state.commanderDamage).some((damage) => damage >= 21))
    );
  });
  readonly canConcedeForPlayer = (playerId: string): boolean =>
    this.store.currentPlayer()?.id === playerId && this.canConcedeFromBattlefieldControls();
  private readonly leavingTable = signal(false);
  private readonly tableExitPending = computed(
    () => this.tableExitAction() !== null || this.leavingTable(),
  );
  readonly manualRelationTargetingActive = computed(
    () => this.store.pendingArrowSource() !== null || this.store.pendingAttachmentSource() !== null,
  );
  readonly battlefieldLayoutSize = signal<BattlefieldLayoutRect>({
    width: 900,
    height: 520,
    left: 0,
    top: 0,
    right: 900,
    bottom: 520,
  });
  readonly contextMenuAvoidRect = computed<ContextMenuAvoidRect | null>(() => {
    const menu = this.store.contextMenu();
    const viewportHeight = window.innerHeight || 0;
    if (!menu || viewportHeight <= 0) {
      return null;
    }

    const width = menu.width ?? (
      menu.kind === 'counter' || menu.kind === 'arrow'
        ? CONTEXT_MENU_AVOID_COMPACT_WIDTH
        : CONTEXT_MENU_AVOID_WIDTH
    );
    const top =
      menu.verticalOrigin === 'bottom'
        ? viewportHeight - menu.y - CONTEXT_MENU_AVOID_HEIGHT
        : menu.y;

    return {
      left: menu.x,
      top,
      right: menu.x + width,
      bottom: top + CONTEXT_MENU_AVOID_HEIGHT,
    };
  });
  readonly isPowerToughnessDialogInvalid = computed(() => {
    const request = this.powerToughnessDialog();

    return (
      !request ||
      !Number.isFinite(Number(request.power)) ||
      !Number.isFinite(Number(request.toughness))
    );
  });
  readonly collapsedPreviewLogEntries = computed(() =>
    this.visibleEventLog().slice(-COLLAPSED_ACTIVITY_PREVIEW_ITEM_COUNT),
  );
  readonly collapsedPreviewChatMessages = computed(() =>
    (this.store.snapshot()?.chat ?? []).slice(-COLLAPSED_ACTIVITY_PREVIEW_ITEM_COUNT),
  );
  // Keep live development sessions safe if template HMR briefly retains the prior preview bindings.
  readonly latestLogEntry = computed(() => this.collapsedPreviewLogEntries().at(-1) ?? null);
  readonly latestChatMessage = computed(() => this.collapsedPreviewChatMessages().at(-1) ?? null);
  readonly combineChatAndGameLog = computed(() => !this.store.isPlaytest && this.gamePreferences.combineChatAndGameLog);
  readonly gameActivityTimeline = computed(() =>
    buildGameActivityTimeline(this.visibleEventLog(), this.store.snapshot()?.chat ?? []),
  );
  readonly collapsedPreviewGameActivities = computed(() =>
    this.gameActivityTimeline().slice(-COLLAPSED_ACTIVITY_PREVIEW_ITEM_COUNT),
  );
  readonly shouldCompactCollapsedPreview = computed(() => {
    if (this.combineChatAndGameLog()) {
      return this.collapsedPreviewGameActivities().length > 1;
    }

    return this.store.activeFloatingTab() === 'log'
      ? this.collapsedPreviewLogEntries().length > 1
      : this.collapsedPreviewChatMessages().length > 1;
  });
  readonly latestGameActivity = computed(
    () => this.collapsedPreviewGameActivities().at(-1) ?? null,
  );
  readonly activityHistoryLoadingOlder = computed(
    () => this.logHistory.loadingOlder() || this.chatHistory.loadingOlder(),
  );
  readonly activityHistoryLoadingNewer = computed(
    () => this.logHistory.loadingNewer() || this.chatHistory.loadingNewer(),
  );
  readonly canLoadOlderActivityHistory = computed(
    () => this.logHistory.canLoadOlder() || this.chatHistory.canLoadOlder(),
  );
  readonly canLoadNewerActivityHistory = computed(
    () => this.logHistory.canLoadNewer() || this.chatHistory.canLoadNewer(),
  );
  readonly floatingPanelTabs = computed<readonly TabListItem[]>(() => [
    {
      id: 'log',
      label: 'game.gameTable.gameLog',
      icon: 'scroll-text',
      testId: 'game-log-open',
      ariaLabel: this.unreadLog()
        ? 'game.gameTable.gameLogUnreadActions'
        : 'game.gameTable.gameLog',
      attention: this.unreadLog(),
      classNames: this.unreadLog() ? ['has-unread'] : [],
    },
    ...(!this.store.isPlaytest ? [{
      id: 'chat',
      label: 'game.gameTable.chat',
      icon: 'message-circle',
      testId: 'chat-open',
      ariaLabel: this.unreadChat() ? 'game.gameTable.chatUnreadMessages' : 'game.gameTable.chat',
      attention: this.unreadChat(),
      classNames: this.unreadChat() ? ['has-unread'] : [],
    } satisfies TabListItem] : []),
  ]);
  readonly hoveredPreviewAttachmentInfo = computed(() => {
    const previewCard = this.hoveredPreviewCard();

    return previewCard ? buildCardPreviewAttachmentInfo(this.store.snapshot(), previewCard) : null;
  });
  private readonly activeCardPreview = computed(() => this.detachedPreview() ?? this.store.hoveredPreview());
  readonly hoveredPreviewCard = computed(() => {
    const preview = this.activeCardPreview();
    const snapshot = this.store.snapshot();

    return preview ? resolveCardPreviewCard(snapshot, preview) : null;
  });
  readonly hoveredPreviewZone = computed<GameZoneName | null>(() => {
    const preview = this.activeCardPreview();
    const snapshot = this.store.snapshot();
    if (!preview) {
      return null;
    }

    const isOnBattlefield = Object.values(snapshot?.players ?? {}).some((player) =>
      player.zones.battlefield.some((card) => card.instanceId === preview.card.instanceId),
    );

    return isOnBattlefield ? 'battlefield' : preview.zone;
  });
  readonly hoveredPreviewCardStateInfo = computed(() => {
    const previewCard = this.hoveredPreviewCard();

    return previewCard ? buildCardPreviewCardStateInfo(previewCard) : null;
  });
  readonly hoveredPreviewRevealLabel = computed(() => {
    this.runtimeLanguageSelector?.selectedLanguage();
    const previewCard = this.hoveredPreviewCard();

    return previewCard ? this.revealLabelForCard(previewCard, this.hoveredPreviewZone()) : null;
  });

  private battlefieldEmblemsForPlayer(playerId: string): readonly GameCardInstance[] {
    const player = this.store.players().find((candidate) => candidate.id === playerId);

    return player?.state.zones.battlefield.filter((card) => isEmblemCard(card)) ?? [];
  }
  readonly hoveredPreviewDungeonMarkerOverride = computed<GameCardDungeonMarker | null>(() => {
    const preview = this.activeCardPreview();
    const override = this.store.dungeonMarkerPreviewOverride();

    return preview !== null && override?.instanceId === preview.card.instanceId
      ? override.marker
      : null;
  });
  readonly unreadChat = signal(false);
  readonly unreadLog = signal(false);
  readonly highlightedChatMessageKeys = signal<readonly string[]>([]);
  readonly fadingChatMessageKeys = signal<readonly string[]>([]);
  readonly highlightedLogEntryIds = signal<readonly string[]>([]);
  readonly fadingLogEntryIds = signal<readonly string[]>([]);
  readonly chatReactionClockMs = signal(Date.now());
  readonly chatReactionOptions: readonly GameChatReactionOption[] = [
    { type: 'like', label: 'game.reactions.like', emoji: '👍' },
    { type: 'dislike', label: 'game.reactions.dislike', emoji: '👎' },
    { type: 'love', label: 'game.reactions.love', emoji: '❤️' },
    { type: 'laugh', label: 'game.reactions.laugh', emoji: '😂' },
    { type: 'angry', label: 'game.reactions.angry', emoji: '🤬' },
    { type: 'vomit', label: 'game.reactions.vomit', emoji: '🤮' },
    { type: 'cry', label: 'game.reactions.cry', emoji: '😭' },
  ];
  readonly activityChatMessageHighlighted = (message: ChatMessage, index: number): boolean =>
    this.isChatMessageHighlighted(message, index);
  readonly activityChatMessageEvaporating = (message: ChatMessage, index: number): boolean =>
    this.isChatMessageEvaporating(message, index);
  readonly activityCanReactToChatMessage = (message: ChatMessage): boolean =>
    this.canReactToChatMessage(message);
  readonly activityCanReportChatMessage = (message: ChatMessage): boolean =>
    !this.store.isPlaytest && this.gameReportActions.canReportChatMessage(message, this.store.players());
  readonly activityHasOwnChatReaction = (
    message: ChatMessage,
    reaction: ChatReactionType,
  ): boolean => this.hasOwnChatReaction(message, reaction);
  readonly activityChatReactionCount = (
    message: ChatMessage,
    reaction: ChatReactionType,
  ): number => this.chatReactionCount(message, reaction);
  readonly activityChatReactionUsers = (
    message: ChatMessage,
    reaction: ChatReactionType,
  ): string => this.chatReactionUsers(message, reaction);
  readonly activityHasAnyChatReaction = (message: ChatMessage): boolean =>
    this.hasAnyChatReaction(message);
  readonly activityShouldShowChatReactionUsers = (
    message: ChatMessage,
    reaction: ChatReactionType,
  ): boolean => this.shouldShowChatReactionUsers(message, reaction);
  readonly tableToast = computed(() => this.store.tableToast() ?? this.rematchToast());
  readonly presentedPlayer = computed(() =>
    this.tableLayout.mode() === 'grid' ? this.store.currentPlayer() : this.store.focusedPlayer(),
  );
  readonly tableBackgroundImage = computed(
    () =>
      `url("${this.store.gameBackgroundImage(this.presentedPlayer() ?? this.store.currentPlayer())}")`,
  );
  readonly focusedOpponentPlayer = computed<PlayerView | null>(() => {
    const currentPlayer = this.store.currentPlayer();
    const focusedPlayer = this.store.focusedPlayer();

    return currentPlayer && focusedPlayer && currentPlayer.id !== focusedPlayer.id
      ? focusedPlayer
      : null;
  });
  readonly alivePlayers = computed(() =>
    this.store.players().filter((player) => playerIsActiveForTurn(player)),
  );
  readonly currentRematchVote = computed<GameRematchVote | null>(() => {
    const currentPlayerId = this.store.currentPlayer()?.id;

    return currentPlayerId
      ? (this.store.snapshot()?.rematch?.votes[currentPlayerId]?.vote ?? null)
      : null;
  });
  readonly rematchPromptKind = computed<'defeated' | 'winner' | null>(() => {
    const currentPlayer = this.store.currentPlayer();
    if (!currentPlayer) {
      return null;
    }
    if (playerIsDefeated(currentPlayer)) {
      return 'defeated';
    }
    if (this.store.isPlaytest) return null;

    const alivePlayers = this.alivePlayers();
    return alivePlayers.length === 1 && alivePlayers[0]?.id === currentPlayer.id ? 'winner' : null;
  });
  readonly rematchPromptKey = computed(() => {
    const kind = this.rematchPromptKind();
    const currentPlayerId = this.store.currentPlayer()?.id ?? '';

    return kind && currentPlayerId ? `${currentPlayerId}:${kind}` : '';
  });
  readonly isCurrentPlayerWinner = computed(() => this.rematchPromptKind() === 'winner');
  readonly gameFinished = computed(() => {
    const snapshot = this.store.snapshot();

    return snapshot?.status === 'finished' || snapshot?.gamePhase === 'FINISHED';
  });
  readonly shouldShowRematchVotesButton = computed(
    () => this.rematchPromptKind() !== null && !this.rematchModalOpen() && !this.tableExitPending(),
  );
  readonly rematchVotePlayers = computed<readonly RematchPlayerVoteView[]>(() => {
    const snapshot = this.store.snapshot();
    const votes = snapshot?.rematch?.votes ?? {};
    const winnerPlayerId = snapshot?.winnerPlayerId ?? null;

    return this.store.players().map((player) => ({
      playerId: player.id,
      displayName: player.state.user.displayName || player.state.user.email || player.id,
      winner: player.id === winnerPlayerId,
      life: player.state.life,
      defeated: playerIsDefeated(player),
      vote: votes[player.id]?.vote ?? null,
    }));
  });
  readonly rematchMissingVotePlayers = computed(() =>
    this.rematchVotePlayers().filter((player) => player.vote === null),
  );
  readonly rematchMissingVotePlayerNames = computed(() =>
    this.rematchMissingVotePlayers().map((player) => player.displayName),
  );
  readonly currentPlayerNeedsRematchVote = computed(() => {
    const currentPlayerId = this.store.currentPlayer()?.id ?? null;

    return (
      currentPlayerId !== null &&
      this.currentRematchVote() === null &&
      this.rematchVotePlayers().some((player) => player.playerId === currentPlayerId)
    );
  });
  readonly playAgainDisabledByOtherVotes = computed(() => {
    const currentPlayerId = this.store.currentPlayer()?.id ?? null;
    const otherPlayers = this.rematchVotePlayers().filter(
      (player) => player.playerId !== currentPlayerId,
    );
    if (otherPlayers.length === 0) {
      return false;
    }

    return otherPlayers.every((player) => player.vote === 'leave_room');
  });
  readonly opponentTargetingPills = computed(() => this.store.opponentTargetingPills());
  readonly opponentCardsTargetCards = computed(() => this.store.opponentCardsTargetCards());
  readonly opponentSidebarPlayers = computed(() => {
    const focusedPlayerId = this.store.focusedPlayer()?.id ?? null;
    const opponents = this.store.players().filter((player) => player.id !== focusedPlayerId);

    return this.sortOpponentSidebarPlayers(opponents);
  });
  private readonly detachedPreviewSelection = signal<CardPreviewEvent | null>(null);
  readonly detachedPreview = computed(() => {
    const preview = this.detachedPreviewSelection();
    if (!preview) return null;
    const card = resolveCardPreviewCard(this.store.snapshot(), preview);
    return card.hidden || card.faceDown ? null : preview;
  });
  readonly detachedPreviewBounds = signal<BattlefieldLayoutRect | null>(null);
  readonly detachedPreviewKind = signal<'activity' | 'zone' | 'tokens' | null>(null);
  private detachedPreviewWindow: Window | null = null;
  private readonly resizeDetachedPreview = (): void => {
    const viewport = this.detachedPreviewWindow;
    if (viewport && viewport.innerWidth > 0 && viewport.innerHeight > 0) {
      const width = viewport.innerWidth;
      const height = viewport.innerHeight;
      this.detachedPreviewBounds.set({
        left: 0, top: 0, right: width, bottom: height, width, height,
      });
    }
  };
  readonly activityWindowOpen = signal(false);
  private readonly activityWindowWide = signal(false);
  readonly playerSpecialEntitiesSummary = (
    playerId: string,
  ): GameTablePlayerSpecialEntitiesSummary => this.specialEntityState.summaryForPlayer(playerId);
  readonly playerSpecialEntities = (playerId: string): readonly GameSpecialEntity[] =>
    this.specialEntityState.displayEntitiesForPlayer(playerId);
  readonly opponentsDrawerOpen = signal(false);
  readonly arrowTargetPlayers = computed(() => {
    const currentPlayerId = this.store.currentPlayer()?.id;
    const players = this.store.players().filter((player) => playerIsActiveForTurn(player));
    if (!currentPlayerId) {
      return players;
    }

    return [
      ...players.filter((player) => player.id === currentPlayerId),
      ...players.filter((player) => player.id !== currentPlayerId),
    ];
  });
  readonly arrowTargetPlayerLabel = (player: PlayerView): string => {
    const deck = this.deckLabel(player);
    const name = player.state.user.displayName || player.state.user.email || player.id;

    return deck ? `${deck} - ${name}` : name;
  };
  private lastAutoScrollKey = '';
  private floatingScrollFrame: number | null = null;
  private floatingScrollTimer: number | null = null;
  private battlefieldReflowFrame: number | null = null;
  private battlefieldZoomReflowFrame: number | null = null;
  private pendingDragPointerEvent: PointerEvent | null = null;
  private dragPointerFrame: number | null = null;
  private destroyed = false;
  private rematchToastTimer: number | null = null;
  private rematchCountdownTimer: number | null = null;
  private rematchCountdownDeadlineMs: number | null = null;
  private chatReactionClockTimer: number | null = null;
  private rematchCountdownKey = '';
  private stopRematchSync: (() => void) | null = null;
  private rematchSyncGameId: string | null = null;
  private lastAutoRematchPromptKey = '';
  private lastFocusedTurnPlayerId: string | null = null;
  private lastObservedChatKey: string | null = null;
  private lastObservedLogKey: string | null = null;
  private lastObservedLogEntryId: string | null = null;
  private lastUnreadChatNotificationKey: string | null = null;
  private manaHelperStartupApplied = false;
  private modalRecoveryAttempted = false;
  private readonly chatHighlightTimers = new Map<string, number>();
  private readonly logHighlightTimers = new Map<string, number>();
  private readonly battlefieldDragStartRects = new Map<string, MotionSourceRect>();
  private readonly realtimeAnimationSubscriptions = new Subscription();
  private mobileScrollLockMediaQuery: MediaQueryList | null = null;
  private aggressiveCompactMediaQuery: MediaQueryList | null = null;
  private squareSidebarCompactMediaQuery: MediaQueryList | null = null;
  private compactSquareHeaderMediaQuery: MediaQueryList | null = null;
  private mobileScrollLocked = false;
  private readonly handleMobileScrollLockChange = (): void => this.syncMobileScrollLock();
  private readonly handleAggressiveCompactChange = (): void => this.syncAggressiveCompactViewport();

  @ViewChild('gameScreen', { static: true }) private readonly gameScreen?: ElementRef<HTMLElement>;
  @ViewChild('activityWorkspace', { read: ElementRef }) private readonly activityWorkspace?: ElementRef<HTMLElement>;
  @ViewChild(GameLogPanelComponent) private readonly gameLogPanel?: GameLogPanelComponent;
  @ViewChild(GameActivityPanelComponent)
  private readonly gameActivityPanel?: GameActivityPanelComponent;
  @ViewChildren('autoScrollFeed') private readonly autoScrollFeeds?: QueryList<
    ElementRef<HTMLElement>
  >;

  constructor() {
    effect(() => {
      if (!this.store.snapshot() || this.modalRecoveryAttempted) return;
      this.modalRecoveryAttempted = true;
      queueMicrotask(() => this.restoreDetachedModal());
    });

    this.tableLayout.connect({
      gameId: this.store.gameId,
      players: this.store.players,
      currentPlayer: this.store.currentPlayer,
      squareOnly: this.store.isPlaytest,
    });
    this.e2eStaticCardCacheTools.install();

    this.realtimeAnimationSubscriptions.add(
      this.realtimeAnimations.patchAnimation$.subscribe((event) =>
        this.handleRealtimePatchAnimation(event),
      ),
    );

    effect(() => {
      const currentPlayer = this.store.currentPlayer();
      if (this.manaHelperStartupApplied || !currentPlayer) {
        return;
      }

      this.manaHelperStartupApplied = true;
      if (!this.gamePreferences.showManaHelperOnStartup) {
        this.store.hideManaPool(currentPlayer.id);
      }
    });

    effect(() => {
      if (this.tableExitPending()) {
        return;
      }

      const key = this.rematchPromptKey();
      if (!key || key === this.lastAutoRematchPromptKey) {
        return;
      }
      if (
        this.rematchPromptKind() === 'defeated' &&
        this.alivePlayers().length > 1 &&
        this.currentRematchVote() !== null
      ) {
        this.lastAutoRematchPromptKey = key;
        return;
      }

      this.lastAutoRematchPromptKey = key;
      queueMicrotask(() => {
        if (this.rematchPromptKey() === key && !this.rematchModalOpen()) {
          this.rematchModalOpen.set(true);
        }
      });
    });

    effect(() => {
      if (this.tableExitPending()) {
        queueMicrotask(() => this.clearRematchCountdown());
        return;
      }

      const snapshot = this.store.snapshot();
      // The server owns the deadline, but it only becomes actionable after
      // the authoritative finish handoff. A conceded spectator may vote
      // early while gameplay continues; that must never start an endgame UI
      // countdown.
      const deadlineAt = this.gameFinished() ? (snapshot?.rematch?.deadlineAt ?? null) : null;
      queueMicrotask(() => this.syncRematchCountdown(deadlineAt));
    });

    effect(() => {
      const gameId = this.store.gameId();
      const snapshot = this.store.snapshot();
      const shouldSyncRematch = !this.store.isPlaytest && this.gameFinished()
        && this.rematchPromptKind() !== null
        && !this.tableExitPending();

      if (!gameId || !snapshot || !shouldSyncRematch) {
        this.stopRematchSync?.();
        this.stopRematchSync = null;
        this.rematchSyncGameId = null;
        return;
      }
      if (this.rematchSyncGameId === gameId) {
        return;
      }

      this.stopRematchSync?.();
      this.rematchSyncGameId = gameId;
      this.stopRematchSync = this.rematchSync.watch(
        gameId,
        Object.keys(snapshot.players),
        snapshot.controlPlaneRevision ?? 0,
        {
          applyControlPlane: (controlPlane) => this.store.applyControlPlaneAcknowledgement(controlPlane),
          navigateToRooms: () => {
            this.rematchModalOpen.set(false);
            void this.router.navigate(['/rooms']);
          },
          navigateToWaitingRoom: (roomId) => {
            this.rematchModalOpen.set(false);
            void this.router.navigate(['/rooms', roomId, 'waiting']);
          },
        },
      );
    });

    effect(() => {
      const activePlayerId = this.store.snapshot()?.turn.activePlayerId ?? null;
      const followEnabled = this.followActiveTurnPlayer();

      queueMicrotask(() => {
        if (followEnabled && this.followActiveTurnPlayer()) {
          this.syncFollowActiveTurnPlayer(activePlayerId);
        }
      });
    });

    effect(() => {
      const snapshot = this.store.snapshot();
      const entries = this.store.eventLog();
      if (!snapshot) {
        return;
      }

      this.scheduleReceivedDiceLogReveals(entries);
    });

    effect(() => {
      const snapshot = this.store.snapshot();
      const activeTab = this.store.activeFloatingTab();
      const combined = this.combineChatAndGameLog();
      const latestChat = snapshot?.chat.at(-1);
      const eventLog = this.visibleEventLog();
      const latestLog = eventLog.at(-1);
      const unreadKey = [
        activeTab,
        combined,
        snapshot?.chat.length ?? 0,
        latestChat?.createdAt ?? '',
        latestChat?.userId ?? '',
        latestChat?.message ?? '',
        eventLog.length,
        latestLog?.id ?? '',
      ].join(':');

      queueMicrotask(() => {
        if (
          this.store.activeFloatingTab() === activeTab &&
          this.combineChatAndGameLog() === combined &&
          unreadKey
        ) {
          this.syncFloatingUnreadState();
        }
      });
    });
  }

  ngAfterViewInit(): void {
    if (this.gameScreen) {
      this.tableLayout.observeViewport(this.gameScreen.nativeElement);
      this.motion.init(this.gameScreen);
    }
    if (this.gamePreferences.chatNotificationSounds) {
      this.notificationSound.startUserGestureUnlock();
    }
    this.startChatReactionClock();
    this.setupMobileScrollLock();
    this.setupAggressiveCompactViewport();
  }

  ngAfterViewChecked(): void {
    const snapshot = this.store.snapshot();
    if (!snapshot) {
      return;
    }

    this.syncFollowActiveTurnPlayer(snapshot.turn.activePlayerId);

    const activeTab = this.store.activeFloatingTab();
    if (!this.activityWindowOpen() && this.viewingFloatingHistory(activeTab)) {
      return;
    }

    const log = this.visibleEventLog();
    const latestChat = snapshot.chat.at(-1)?.createdAt ?? '';
    const latestLog = log.at(-1)?.id ?? '';
    const key = `${this.combineChatAndGameLog()}:${this.store.activeFloatingTab()}:${latestChat}:${latestLog}`;
    if (key === this.lastAutoScrollKey) {
      return;
    }

    this.lastAutoScrollKey = key;
    queueMicrotask(() => this.queueFloatingContentScrollToBottom());
    this.queueBattlefieldReflow();
  }

  loadOlderLogHistory(): void {
    this.clearQueuedFloatingContentScroll();
    void this.logHistory.loadOlder();
  }

  loadNewerLogHistory(): void {
    void this.logHistory.loadNewer();
  }

  loadOlderActivityHistory(): void {
    this.clearQueuedFloatingContentScroll();
    void Promise.all([this.logHistory.loadOlder(), this.chatHistory.loadOlder()]);
  }

  loadNewerActivityHistory(): void {
    void Promise.all([this.logHistory.loadNewer(), this.chatHistory.loadNewer()]);
  }

  async handleChatHistoryScroll(event: Event): Promise<void> {
    const feed = event.currentTarget;
    if (!(feed instanceof HTMLElement)) {
      return;
    }

    const threshold = 96;
    if (feed.scrollTop <= threshold) {
      const previousHeight = feed.scrollHeight;
      const previousTop = feed.scrollTop;
      await this.chatHistory.loadOlder();
      requestAnimationFrame(() => {
        feed.scrollTop = previousTop + feed.scrollHeight - previousHeight;
      });
    } else if (feed.scrollTop + feed.clientHeight >= feed.scrollHeight - threshold) {
      await this.chatHistory.loadNewer();
      requestAnimationFrame(() => {
        feed.scrollTop = Math.max(0, feed.scrollHeight - feed.clientHeight);
      });
    }
  }

  ngOnDestroy(): void {
    this.destroyed = true;
    this.clearDetachedPreview();
    this.stopRematchSync?.();
    this.stopRematchSync = null;
    this.cancelPendingDragPointerMove();
    this.realtimeAnimationSubscriptions.unsubscribe();
    this.destroyMobileScrollLock();
    this.destroyAggressiveCompactViewport();
    this.motion.destroy();
    this.clearQueuedFloatingContentScroll();
    this.clearQueuedBattlefieldReflow();
    this.clearQueuedBattlefieldZoomReflow();
    this.clearRematchToastTimer();
    this.clearRematchCountdown();
    this.clearChatReactionClock();
    this.clearMessageHighlightTimers();
    this.clearDiceLogRevealTimers();
    this.e2eStaticCardCacheTools.destroy();
  }

  private startChatReactionClock(): void {
    this.clearChatReactionClock();
    this.chatReactionClockTimer = window.setInterval(
      () => this.chatReactionClockMs.set(Date.now()),
      30_000,
    );
  }

  private clearChatReactionClock(): void {
    if (this.chatReactionClockTimer === null) {
      return;
    }

    window.clearInterval(this.chatReactionClockTimer);
    this.chatReactionClockTimer = null;
  }

  private setupMobileScrollLock(): void {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
      return;
    }

    this.mobileScrollLockMediaQuery = window.matchMedia(this.mobileScrollLockQuery);
    this.mobileScrollLockMediaQuery.addEventListener('change', this.handleMobileScrollLockChange);
    this.syncMobileScrollLock();
  }

  private syncMobileScrollLock(): void {
    const shouldLock = this.mobileScrollLockMediaQuery?.matches === true;
    if (shouldLock === this.mobileScrollLocked) {
      return;
    }

    this.mobileScrollLocked = shouldLock;
    if (shouldLock) {
      this.bodyScrollLock.lock();
    } else {
      this.bodyScrollLock.unlock();
    }
  }

  private destroyMobileScrollLock(): void {
    this.mobileScrollLockMediaQuery?.removeEventListener(
      'change',
      this.handleMobileScrollLockChange,
    );
    this.mobileScrollLockMediaQuery = null;
    if (!this.mobileScrollLocked) {
      return;
    }

    this.mobileScrollLocked = false;
    this.bodyScrollLock.unlock();
  }

  private setupAggressiveCompactViewport(): void {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
      return;
    }

    this.aggressiveCompactMediaQuery = window.matchMedia(this.aggressiveCompactQuery);
    this.squareSidebarCompactMediaQuery = window.matchMedia(SQUARE_SIDEBAR_COMPACT_QUERY);
    this.compactSquareHeaderMediaQuery = window.matchMedia(SQUARE_COMPACT_HEADER_QUERY);
    this.aggressiveCompactMediaQuery.addEventListener('change', this.handleAggressiveCompactChange);
    this.squareSidebarCompactMediaQuery.addEventListener('change', this.handleAggressiveCompactChange);
    this.compactSquareHeaderMediaQuery.addEventListener('change', this.handleAggressiveCompactChange);
    this.syncAggressiveCompactViewport();
  }

  private syncAggressiveCompactViewport(): void {
    const historicalAggressiveCompact = this.aggressiveCompactMediaQuery?.matches === true;
    const squareSidebarNeedsCompact = this.squareSidebarCompactMediaQuery?.matches === true;
    const compactSquareHeader = this.compactSquareHeaderMediaQuery?.matches === true;
    if (
      historicalAggressiveCompact === this.historicalAggressiveCompactViewport()
      && squareSidebarNeedsCompact === this.squareSidebarNeedsCompactViewport()
      && compactSquareHeader === this.compactSquareHeaderViewport()
    ) {
      return;
    }

    this.historicalAggressiveCompactViewport.set(historicalAggressiveCompact);
    this.squareSidebarNeedsCompactViewport.set(squareSidebarNeedsCompact);
    this.compactSquareHeaderViewport.set(compactSquareHeader);
    this.queueBattlefieldZoomReflow();
  }

  private destroyAggressiveCompactViewport(): void {
    this.aggressiveCompactMediaQuery?.removeEventListener(
      'change',
      this.handleAggressiveCompactChange,
    );
    this.squareSidebarCompactMediaQuery?.removeEventListener(
      'change',
      this.handleAggressiveCompactChange,
    );
    this.compactSquareHeaderMediaQuery?.removeEventListener(
      'change',
      this.handleAggressiveCompactChange,
    );
    this.aggressiveCompactMediaQuery = null;
    this.squareSidebarCompactMediaQuery = null;
    this.compactSquareHeaderMediaQuery = null;
  }

  scrollFloatingContentToBottom(): void {
    this.gameActivityPanel?.scrollToBottom();
    if (!this.activityWindowOpen() || !this.logHistory.viewingOlderHistory()) {
      this.gameLogPanel?.scrollToBottom();
    }
    if (this.activityWindowOpen() && this.chatHistory.viewingOlderHistory()) return;
    for (const feed of this.autoScrollFeeds?.toArray() ?? []) {
      feed.nativeElement.scrollTop = feed.nativeElement.scrollHeight;
    }
  }

  handleTableClick(event: MouseEvent): void {
    this.store.handleTableClick(event);

    const target = event.target instanceof Element ? event.target : null;
    if (!target?.closest('.player-sidebar')) {
      this.closeOpponentsDrawer();
    }
  }

  toggleOpponentsDrawer(event: MouseEvent): void {
    event.stopPropagation();
    this.opponentsDrawerOpen.update((open) => !open);
  }

  closeOpponentsDrawer(): void {
    if (this.opponentsDrawerOpen()) {
      this.opponentsDrawerOpen.set(false);
    }
  }

  openFloatingTab(tab: FloatingPanelTab): void {
    this.store.activeFloatingTab.set(tab);
    this.markVisibleFloatingContentRead(tab);
    queueMicrotask(() => this.queueFloatingContentScrollToBottom());
  }

  selectFloatingTab(tabId: string): void {
    if (tabId === 'chat' || tabId === 'log') {
      this.openFloatingTab(tabId);
    }
  }

  chatMessageKey(message: ChatMessage, index: number): string {
    return this.chatReadState.messageKey(message, index);
  }

  isChatMessageHighlighted(message: ChatMessage, index: number): boolean {
    return this.highlightedChatMessageKeys().includes(this.chatMessageKey(message, index));
  }

  isChatMessageEvaporating(message: ChatMessage, index: number): boolean {
    return this.fadingChatMessageKeys().includes(this.chatMessageKey(message, index));
  }

  readonly playerNameColor = (playerId: string | null | undefined): string =>
    gamePlayerNameColor(playerId, this.store.players());

  isOwnChatMessage(message: ChatMessage): boolean {
    const currentPlayer = this.store.currentPlayer();
    const currentUserId = currentPlayer?.state.user.id ?? currentPlayer?.id ?? null;

    return currentUserId !== null && message.userId === currentUserId;
  }

  chatReactionCount(message: ChatMessage, reaction: ChatReactionType): number {
    return message.reactions?.[reaction]?.length ?? 0;
  }

  chatReactionUsers(message: ChatMessage, reaction: ChatReactionType): string {
    return message.reactions?.[reaction]?.map((entry) => entry.displayName).join(', ') ?? '';
  }

  canReactToChatMessage(message: ChatMessage): boolean {
    return this.isChatMessageReactable(message, this.chatReactionClockMs());
  }

  private isChatMessageReactable(message: ChatMessage, nowMs: number): boolean {
    if (!message.id || this.isOwnChatMessage(message)) {
      return false;
    }

    const createdAtMs = Date.parse(message.createdAt);
    return Number.isFinite(createdAtMs) && nowMs - createdAtMs <= CHAT_REACTION_WINDOW_MS;
  }

  hasOwnChatReaction(message: ChatMessage, reaction: ChatReactionType): boolean {
    const currentPlayer = this.store.currentPlayer();
    const currentUserId = currentPlayer?.state.user.id ?? currentPlayer?.id ?? null;

    return currentUserId
      ? message.reactions?.[reaction]?.some((entry) => entry.userId === currentUserId) === true
      : false;
  }

  hasAnyChatReaction(message: ChatMessage): boolean {
    return this.chatReactionOptions.some(
      (reaction) => this.chatReactionCount(message, reaction.type) > 0,
    );
  }

  shouldShowChatReactionUsers(message: ChatMessage, reaction: ChatReactionType): boolean {
    return this.chatReactionCount(message, reaction) > 0;
  }

  toggleChatReaction(event: MouseEvent, message: ChatMessage, reaction: ChatReactionType): void {
    event.stopPropagation();
    if (!this.isChatMessageReactable(message, Date.now())) {
      return;
    }

    void this.store.toggleChatReaction(message.id, reaction);
  }

  openChatMessageReport(message: ChatMessage): void {
    this.gameReportActions.openChatMessageReport(this.store.gameId(), message, this.store.players());
  }

  openPlayerReport(playerId: string): void {
    this.gameReportActions.openGamePlayerReport(
      this.store.gameId(),
      this.store.players().find((player) => player.id === playerId),
    );
  }

  queueFloatingContentScrollToBottom(): void {
    this.clearQueuedFloatingContentScroll();
    this.scrollFloatingContentToBottom();
    this.floatingScrollFrame = window.requestAnimationFrame(() => {
      this.floatingScrollFrame = null;
      this.scrollFloatingContentToBottom();
    });
    this.floatingScrollTimer = window.setTimeout(() => {
      this.floatingScrollTimer = null;
      this.scrollFloatingContentToBottom();
    }, 260);
  }

  handleFloatingPanelFocusOut(event: FocusEvent): void {
    const currentTarget = event.currentTarget;
    const nextTarget = event.relatedTarget;
    if (
      currentTarget instanceof HTMLElement &&
      nextTarget instanceof Node &&
      currentTarget.contains(nextTarget)
    ) {
      return;
    }

    this.queueFloatingContentScrollToBottom();
  }

  handleFloatingPanelLeave(): void {
    this.suppressFloatingPanelHoverExpansion.set(false);
    this.queueFloatingContentScrollToBottom();
    if (this.store.isPlaytest) return;
    if (this.combineChatAndGameLog()) {
      void Promise.all([this.logHistory.restoreLatest(), this.chatHistory.restoreLatest()]);
      return;
    }

    if (this.store.activeFloatingTab() === 'log') {
      void this.logHistory.restoreLatest();
    } else {
      void this.chatHistory.restoreLatest();
    }
  }

  handleFloatingPanelTransitionEnd(event: TransitionEvent): void {
    if (event.propertyName === 'max-height') {
      this.queueFloatingContentScrollToBottom();
    }
  }

  updateBattlefieldLayoutSize(size: BattlefieldLayoutRect): void {
    const current = this.battlefieldLayoutSize();
    if (
      current.width === size.width &&
      current.height === size.height &&
      current.left === size.left &&
      current.top === size.top &&
      current.right === size.right &&
      current.bottom === size.bottom
    ) {
      return;
    }

    this.battlefieldLayoutSize.set(size);
    this.store.setBattlefieldLayoutSize(size);
    this.queueBattlefieldReflow();
  }

  selectBattlefieldViewLayout(layout: BattlefieldViewLayout): void {
    const leavingGridForSquare = this.tableLayout.mode() === 'grid' && layout === 'square';
    this.suppressFloatingPanelHoverExpansion.set(leavingGridForSquare);
    this.tableLayout.select(layout);
  }

  setBattlefieldZoom(percent: number): void {
    if (this.tableLayout.mode() === 'grid') {
      this.gridBattlefieldZoom.setZoomPercent(percent);
    } else {
      this.battlefieldZoom.setZoomPercent(percent);
    }
    this.queueBattlefieldZoomReflow();
  }

  resetBattlefieldZoom(): void {
    if (this.tableLayout.mode() === 'grid') {
      this.gridBattlefieldZoom.resetZoom();
    } else {
      this.battlefieldZoom.resetZoom();
    }
    this.queueBattlefieldZoomReflow();
  }

  requestUnsupportedViewportLeave(event: MouseEvent): void {
    event.stopPropagation();
    this.requestTableExit('leave');
  }

  requestBattlefieldConcedeConfirmation(): void {
    this.requestTableExit('concede');
  }

  @HostListener('window:resize')
  handleViewportResize(): void {
    this.queueBattlefieldReflow();
  }

  @HostListener('document:keydown', ['$event'])
  handleShortcut(event: KeyboardEvent): void {
    // Library inspection owns the keyboard until it is closed.
    if (this.store.zoneModal()?.zone === 'library') {
      if (event.key === 'Escape') {
        event.preventDefault();
        void this.store.closeZoneModal();
      }
      return;
    }
    if (
      event.target instanceof HTMLInputElement ||
      event.target instanceof HTMLTextAreaElement ||
      event.target instanceof HTMLSelectElement
    ) {
      return;
    }

    const current = this.store.currentPlayer();
    const selected = this.store.activeKeyboardCard();
    switch (event.key.toLowerCase()) {
      case 'escape':
        this.store.closeContextMenu();
        this.store.closeZoneModal();
        this.cancelNumberAction();
        this.cancelPowerToughnessDialog();
        this.cancelArrowTargetDialog();
        this.store.clearSelection();
        break;
      case 'd':
        if (current) {
          event.preventDefault();
          void this.drawToHand(current.id);
        }
        break;
      case 's':
        if (current) {
          event.preventDefault();
          void this.store.shuffle(current.id);
        }
        break;
      case 'u':
        if (current) {
          event.preventDefault();
          void this.store.untapCurrentBattlefield();
        }
        break;
      case 't':
        if (selected && this.store.canControlPlayer(selected.playerId)) {
          event.preventDefault();
          void this.toggleSelectedCardTapped(selected);
        }
        break;
      case 'z':
        if (selected && this.store.canControlPlayer(selected.playerId)) {
          event.preventDefault();
          void this.store.command('card.face_down.changed', {
            playerId: selected.playerId,
            zone: selected.zone,
            instanceId: selected.card.instanceId,
            faceDown: !selected.card.faceDown,
          });
        }
        break;
      case 'k':
        if (selected && this.store.canControlPlayer(selected.playerId)) {
          event.preventDefault();
          void this.store.command('stack.card_added', {
            playerId: selected.playerId,
            zone: selected.zone,
            instanceId: selected.card.instanceId,
          });
        }
        break;
      case 'w':
        if (selected && this.store.canControlPlayer(selected.playerId)) {
          event.preventDefault();
          void this.store.moveActiveCard('graveyard');
        }
        break;
    }
  }

  @HostListener('window:pointermove', ['$event'])
  handlePointerMove(event: PointerEvent): void {
    this.store.moveFloatingPanel(event);

    if (!this.store.hasActivePointerDrag()) {
      return;
    }

    event.preventDefault();
    this.queueCardPointerMove(event);
  }

  startBattlefieldPointerDrag(event: PointerEvent, playerId: string, card: GameCardInstance): void {
    const source = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    if (source) {
      this.battlefieldDragStartRects.set(
        card.instanceId,
        this.motionRect(source.getBoundingClientRect()),
      );
    }

    this.store.startBattlefieldPointerDrag(event, playerId, card);
  }

  @HostListener('window:pointerup', ['$event'])
  handlePointerUp(event: PointerEvent): void {
    this.store.endFloatingDrag();
    this.flushPendingDragPointerMove();

    if (!this.store.hasActivePointerDrag()) {
      return;
    }

    if (this.store.pointerDragPreview()) {
      const handDropTargetPlayerId = this.pointerHandDropTargetPlayerId(event);
      const draggingInstanceId = this.store.draggingCardInstanceId();
      if (handDropTargetPlayerId) {
        const draggedCards = this.battlefieldDragCardsForMotion(draggingInstanceId);
        const allDraggedCardsEvaporate =
          draggedCards.length > 0 &&
          draggedCards.every((card) => this.cardEvaporatesOutsideBattlefield(card, 'hand'));
        const sourceRect = draggingInstanceId
          ? (this.battlefieldDragStartRects.get(draggingInstanceId) ?? null)
          : null;
        this.animateGhostToHand({
          sourceElement: this.dragPreviewElement(),
          sourceInstanceId: draggingInstanceId,
          sourceRect,
          targetPlayerId: handDropTargetPlayerId,
        });
        this.clearBattlefieldDragStartRect(draggingInstanceId);
        if (allDraggedCardsEvaporate) {
          void this.store.endCardPointerDrag(event);
          return;
        }

        void this.animateHandLayoutAfterAction(() => this.store.endCardPointerDrag(event), {
          layoutMode: 'row',
        });
        return;
      }

      const zoneDropTarget = this.pointerZonePileDropTarget(event);
      if (zoneDropTarget) {
        this.animateGhostToDropZone({
          sourceElement: this.dragPreviewElement(),
          sourceInstanceId: draggingInstanceId,
          sourceRect: draggingInstanceId
            ? (this.battlefieldDragStartRects.get(draggingInstanceId) ?? null)
            : null,
          targetPlayerId: zoneDropTarget.playerId,
          targetZone: zoneDropTarget.zone,
        });
      }

      this.clearBattlefieldDragStartRect(draggingInstanceId);
      void this.store.endCardPointerDrag(event);
      return;
    }

    void this.store.endCardPointerDrag(event);
  }

  @HostListener('window:pointercancel', ['$event'])
  handlePointerCancel(event: PointerEvent): void {
    this.store.endFloatingDrag();
    this.cancelPendingDragPointerMove();
    this.clearBattlefieldDragStartRect(this.store.draggingCardInstanceId());
    void this.store.cancelCardPointerDrag(event);
  }

  private queueCardPointerMove(event: PointerEvent): void {
    this.pendingDragPointerEvent = event;

    if (this.dragPointerFrame !== null) {
      return;
    }

    let callbackRanSynchronously = false;
    const frame = window.requestAnimationFrame(() => {
      callbackRanSynchronously = true;
      this.dragPointerFrame = null;

      const latestEvent = this.pendingDragPointerEvent;
      this.pendingDragPointerEvent = null;

      if (latestEvent) {
        this.store.moveCardPointerDrag(latestEvent);
      }
    });
    this.dragPointerFrame = callbackRanSynchronously ? null : frame;
  }

  private flushPendingDragPointerMove(): void {
    const latestEvent = this.pendingDragPointerEvent;
    this.cancelPendingDragPointerMove();

    if (latestEvent) {
      this.store.moveCardPointerDrag(latestEvent);
    }
  }

  private cancelPendingDragPointerMove(): void {
    if (this.dragPointerFrame !== null) {
      window.cancelAnimationFrame(this.dragPointerFrame);
      this.dragPointerFrame = null;
    }

    this.pendingDragPointerEvent = null;
  }

  isLibraryMenu(menu: GameContextMenu): boolean {
    return menu.zone === 'library' && !menu.card;
  }

  isHandContextMenuOpenForPlayer(playerId: string): boolean {
    const menu = this.store.contextMenu();

    return menu?.playerId === playerId && menu.zone === 'hand';
  }

  private async drawToHand(playerId: string, count = 1): Promise<void> {
    await this.animateHandLayoutAfterAction(() => this.store.draw(playerId, count));
  }

  private async moveTopFromLibrary(
    request: MoveTopNumberActionRequest,
    count: number,
  ): Promise<void> {
    const movesToHand = request.toZone === 'hand';

    const action = () =>
      this.store.moveTop(request.playerId, request.toZone, count, {
        targetPlayerId: request.targetPlayerId,
        position: request.position,
      });

    if (!movesToHand) {
      await action();
      return;
    }

    await this.animateHandLayoutAfterAction(action);
  }

  private async moveCardFromMenu(
    menu: GameContextMenu,
    toZone: GameZoneName,
    options: { position?: 'top' | 'bottom' } = {},
  ): Promise<void> {
    const modalMotion = this.menuCardMotion(
      menu,
      menu.playerId,
      { kind: 'zone', zone: toZone },
      { fromFixedZoneModalOnly: true },
    );
    if (toZone === 'library' && !options.position) {
      this.pendingCardMotion.set(modalMotion);
      await this.store.moveCard(menu, toZone, options);
      if (!this.store.pendingLibraryMove()) {
        this.pendingCardMotion.set(null);
      }
      return;
    }

    if (
      toZone !== 'hand' ||
      menu.zone === 'hand' ||
      !menu.card ||
      this.cardEvaporatesOutsideBattlefield(menu.card, toZone)
    ) {
      this.animateCardMotion(modalMotion);
      await this.store.moveCard(menu, toZone, options);
      return;
    }

    this.animateGhostToHand({
      sourceInstanceId: menu.card.instanceId,
      sourceRect: menu.sourceRect,
      targetPlayerId: menu.playerId,
    });
    await this.animateHandLayoutAfterAction(() => this.store.moveCard(menu, toZone, options));
  }

  private async giveCardFromMenu(
    menu: GameContextMenu,
    targetPlayerId: string,
    destination: 'battlefield' | 'hand',
  ): Promise<void> {
    if (destination === 'hand' && menu.zone === 'hand') {
      this.openHandCardGiveDialog(menu, targetPlayerId);
      return;
    }

    const giveMotion = this.menuCardMotion(menu, targetPlayerId, { kind: 'player' });
    if (destination === 'battlefield') {
      this.pendingCardMotion.set(giveMotion);
      await this.store.giveCardToPlayer(menu, targetPlayerId, destination);
      if (!this.store.pendingBattlefieldMove()) {
        this.pendingCardMotion.set(null);
      }
      return;
    }

    this.animateCardMotion(giveMotion);
    await this.store.giveCardToPlayer(menu, targetPlayerId, destination);
  }

  private menuCardMotion(
    menu: GameContextMenu,
    targetPlayerId: string,
    target: PendingCardMotionTarget,
    options: { fromFixedZoneModalOnly?: boolean } = {},
  ): PendingCardMotion | null {
    if (!menu.card || (options.fromFixedZoneModalOnly && !menu.fromFixedZoneModal)) {
      return null;
    }

    return {
      sourceInstanceId: menu.card.instanceId,
      sourceRect: menu.sourceRect ?? null,
      targetPlayerId,
      target,
    };
  }

  private animateCardMotion(motion: PendingCardMotion | null): void {
    if (!motion) {
      return;
    }

    if (motion.target.kind === 'player') {
      this.animateGhostToPlayer({
        sourceInstanceId: motion.sourceInstanceId,
        sourceRect: motion.sourceRect,
        targetPlayerId: motion.targetPlayerId,
      });
      return;
    }

    if (motion.target.zone === 'hand') {
      this.animateGhostToHand({
        sourceInstanceId: motion.sourceInstanceId,
        sourceRect: motion.sourceRect,
        targetPlayerId: motion.targetPlayerId,
      });
      return;
    }

    this.animateGhostToDropZone({
      sourceInstanceId: motion.sourceInstanceId,
      sourceRect: motion.sourceRect,
      targetPlayerId: motion.targetPlayerId,
      targetZone: motion.target.zone,
    });
  }

  private handleRealtimePatchAnimation(event: GameTableRealtimePatchAnimationEvent): void {
    if (!this.gamePreferences.gameAnimations) {
      return;
    }

    const stateAnimations = [
      ...this.realtimePatchRotationAnimationsFor(event),
      ...this.realtimePatchFaceDownAnimationsFor(event),
    ];

    if (!event.isLocalPatch) {
      this.prepareRemoteHandLayoutMotion(event);
      this.playRealtimeMoveGhosts(event);
    }

    if (stateAnimations.length > 0 || !event.isLocalPatch) {
      window.requestAnimationFrame(() => {
        if (this.destroyed) {
          return;
        }

        for (const playAnimation of stateAnimations) {
          playAnimation();
        }

        if (!event.isLocalPatch) {
          this.playRealtimePatchArrivalAnimations(event);
        }
      });
    }
  }

  private realtimePatchRotationAnimationsFor(
    event: GameTableRealtimePatchAnimationEvent,
  ): Array<() => void> {
    if (event.isLocalPatch || event.patch.kind !== 'game_patch') {
      return [];
    }

    const animations: Array<() => void> = [];

    for (const operation of event.patch.operations) {
      switch (operation.op) {
        case 'card.state.set':
          this.collectRealtimeCardStateAnimation(event.previousSnapshot, operation, animations);
          break;
        case 'cards.state.set':
          this.collectRealtimeCardsStateAnimations(event.previousSnapshot, operation, animations);
          break;
      }
    }

    return animations;
  }

  private realtimePatchFaceDownAnimationsFor(
    event: GameTableRealtimePatchAnimationEvent,
  ): Array<() => void> {
    const animations: Array<() => void> = [];

    if (event.patch.kind === 'game_patch') {
      for (const operation of event.patch.operations) {
        switch (operation.op) {
          case 'card.state.set':
            this.collectRealtimeCardFaceDownAnimation(
              event.previousSnapshot,
              operation,
              animations,
            );
            break;
          case 'cards.state.set':
            for (const state of operation.cards) {
              this.collectRealtimeCardFaceDownAnimation(
                event.previousSnapshot,
                {
                  ...state,
                  playerId: operation.playerId,
                  zone: operation.zone,
                },
                animations,
              );
            }
            break;
        }
      }

      return animations;
    }

    for (const rawOperation of event.patch.ops) {
      const operation = this.normalizedRealtimeV2Operation(rawOperation);
      if (operation.op === 'card.field.set') {
        this.collectRealtimeCardFaceDownAnimation(event.previousSnapshot, operation, animations);
      }
    }

    return animations;
  }

  private collectRealtimeCardStateAnimation(
    snapshot: GameSnapshot,
    operation: Extract<GameSnapshotPatchOperation, { op: 'card.state.set' }>,
    animations: Array<() => void>,
  ): void {
    if (!this.shouldAnimateVisibleBattlefield(operation.playerId, operation.zone)) {
      return;
    }

    const card =
      snapshot.players[operation.playerId]?.zones[operation.zone]?.find(
        (candidate) => candidate.instanceId === operation.instanceId,
      ) ?? null;
    if (!card || !this.hasRealtimeRotationStateChange(card, operation)) {
      return;
    }

    animations.push(this.motion.prepareCardRotationFlip(operation.instanceId));
  }

  private collectRealtimeCardsStateAnimations(
    snapshot: GameSnapshot,
    operation: Extract<GameSnapshotPatchOperation, { op: 'cards.state.set' }>,
    animations: Array<() => void>,
  ): void {
    if (!this.shouldAnimateVisibleBattlefield(operation.playerId, operation.zone)) {
      return;
    }

    for (const state of operation.cards) {
      const card =
        snapshot.players[operation.playerId]?.zones[operation.zone]?.find(
          (candidate) => candidate.instanceId === state.instanceId,
        ) ?? null;
      if (card && this.hasRealtimeRotationStateChange(card, state)) {
        animations.push(this.motion.prepareCardRotationFlip(state.instanceId));
      }
    }
  }

  private collectRealtimeCardFaceDownAnimation(
    snapshot: GameSnapshot,
    state: Pick<
      Extract<GameSnapshotPatchOperation, { op: 'card.state.set' }>,
      'playerId' | 'zone' | 'instanceId' | 'faceDown'
    >,
    animations: Array<() => void>,
  ): void {
    if (!this.shouldAnimateVisibleBattlefield(state.playerId, state.zone)) {
      return;
    }

    const card =
      snapshot.players[state.playerId]?.zones[state.zone]?.find(
        (candidate) => candidate.instanceId === state.instanceId,
      ) ?? null;
    if (!card || !this.hasRealtimeFaceDownStateChange(card, state)) {
      return;
    }

    animations.push(
      this.motion.prepareCardFaceDownFlip(state.instanceId, { faceDown: state.faceDown }),
    );
  }

  private hasRealtimeRotationStateChange(
    card: GameCardInstance,
    state: Pick<
      Extract<GameSnapshotPatchOperation, { op: 'card.state.set' }>,
      'tapped' | 'rotation'
    >,
  ): boolean {
    return (
      (state.tapped !== undefined && card.tapped !== state.tapped) ||
      (state.rotation !== undefined && card.rotation !== state.rotation)
    );
  }

  private hasRealtimeFaceDownStateChange(
    card: GameCardInstance,
    state: Pick<Extract<GameSnapshotPatchOperation, { op: 'card.state.set' }>, 'faceDown'>,
  ): state is { faceDown: boolean } {
    return state.faceDown !== undefined && card.faceDown !== state.faceDown;
  }

  private playRealtimeMoveGhosts(event: GameTableRealtimePatchAnimationEvent): void {
    for (const move of this.realtimeCardMoves(event.patch)) {
      this.playRealtimeCardMoveGhost(event.previousSnapshot, move);
    }
  }

  private realtimeCardMoves(
    eventPatch: GameTableRealtimePatchAnimationEvent['patch'],
  ): readonly RealtimeCardMove[] {
    if (eventPatch.kind === 'game_patch') {
      return eventPatch.operations
        .filter(
          (operation): operation is Extract<GameSnapshotPatchOperation, { op: 'card.move' }> =>
            operation.op === 'card.move',
        )
        .map((operation) => ({
          instanceId: operation.instanceId,
          from: operation.from,
          to: operation.to,
        }));
    }

    return eventPatch.ops.flatMap((rawOperation) => {
      const operation = this.normalizedRealtimeV2Operation(rawOperation);
      switch (operation.op) {
        case 'zone.cards.move':
          return [
            {
              instanceId: operation.instanceId,
              from: operation.from,
              to: operation.to,
            },
          ];
        case 'zone.cards.batchMove':
          return operation.moves.map((move) => ({
            instanceId: move.instanceId,
            from: move.from,
            to: move.to,
          }));
        default:
          return [];
      }
    });
  }

  private prepareRemoteHandLayoutMotion(event: GameTableRealtimePatchAnimationEvent): void {
    const handPlayerId = this.store.handPlayer()?.id;
    if (
      !handPlayerId ||
      !this.realtimeCardMoves(event.patch).some(
        (move) =>
          (move.from.playerId === handPlayerId && move.from.zone === 'hand') ||
          (move.to.playerId === handPlayerId && move.to.zone === 'hand'),
      )
    ) {
      return;
    }

    const playHandoff = this.motion.prepareHandDropHandoff(
      '[data-zone="hand"][data-card-instance-id]',
    );
    window.requestAnimationFrame(() => {
      if (!this.destroyed) {
        playHandoff();
      }
    });
  }

  private playRealtimeCardMoveGhost(snapshot: GameSnapshot, move: RealtimeCardMove): void {
    if (!this.shouldAnimateVisibleRemoteMoveSource(move.from.playerId, move.from.zone)) {
      return;
    }

    if (!this.cardFromSnapshotFrom(snapshot, move.from.playerId, move.from.zone, move.instanceId)) {
      return;
    }

    const sourceElement = this.realtimeMoveSourceElement(
      move.from.playerId,
      move.from.zone,
      move.instanceId,
    );

    if (move.to.playerId !== move.from.playerId) {
      this.animateGhostToPlayer({
        sourceElement,
        sourceInstanceId: move.instanceId,
        targetPlayerId: move.to.playerId,
      });
      return;
    }

    if (move.to.zone === 'hand') {
      this.animateGhostToHand({
        sourceElement,
        sourceInstanceId: move.instanceId,
        targetPlayerId: move.to.playerId,
      });
      return;
    }

    this.animateGhostToDropZone({
      sourceElement,
      sourceInstanceId: move.instanceId,
      targetPlayerId: move.to.playerId,
      targetZone: move.to.zone,
    });
  }

  private shouldAnimateVisibleRemoteMoveSource(playerId: string, zone: GameZoneName): boolean {
    return zone === 'battlefield' || zone === 'hand' || this.store.dockZones.includes(zone);
  }

  private playRealtimePatchArrivalAnimations(event: GameTableRealtimePatchAnimationEvent): void {
    if (event.patch.kind === 'patch.v2') {
      this.playRealtimeV2PatchArrivalAnimations(event.patch);
      return;
    }

    const punchCardIds = new Set<string>();

    for (const operation of event.patch.operations) {
      switch (operation.op) {
        case 'card.move':
          if (this.shouldAnimateVisibleBattlefield(operation.to.playerId, operation.to.zone)) {
            punchCardIds.add(operation.instanceId);
          }
          break;
        case 'card.create':
          if (this.shouldAnimateVisibleBattlefield(operation.playerId, operation.zone)) {
            punchCardIds.add(operation.card.instanceId);
          }
          break;
        case 'card.counters.set':
        case 'card.stats.set':
          if (this.shouldAnimateVisibleBattlefield(operation.playerId, operation.zone)) {
            punchCardIds.add(operation.instanceId);
          }
          break;
        case 'card.state.set':
          if (
            operation.counters !== undefined &&
            this.shouldAnimateVisibleBattlefield(operation.playerId, operation.zone)
          ) {
            punchCardIds.add(operation.instanceId);
          }
          break;
      }
    }

    this.playRealtimeCardPunches(punchCardIds);
  }

  private playRealtimeV2PatchArrivalAnimations(patch: GameplayPatchV2Message): void {
    const punchCardIds = new Set<string>();

    for (const rawOperation of patch.ops) {
      const operation = this.normalizedRealtimeV2Operation(rawOperation);
      switch (operation.op) {
        case 'zone.cards.move':
          this.addV2BattlefieldArrivalCard(
            punchCardIds,
            operation.to.playerId,
            operation.to.zone,
            operation.instanceId,
          );
          break;
        case 'zone.cards.batchMove':
          for (const move of operation.moves) {
            this.addV2BattlefieldArrivalCard(
              punchCardIds,
              move.to.playerId,
              move.to.zone,
              move.instanceId,
            );
          }
          break;
        case 'zone.cards.add':
          if (this.shouldAnimateVisibleBattlefield(operation.playerId, operation.zone)) {
            operation.cards.forEach((card) => punchCardIds.add(card.instanceId));
          }
          break;
        case 'card.field.set':
          if (this.hasV2PermanentVisualChange(operation)) {
            this.addV2BattlefieldArrivalCard(
              punchCardIds,
              operation.playerId,
              operation.zone,
              operation.instanceId,
            );
          }
          break;
        case 'card.counters.patch':
        case 'card.stats.set':
        case 'card.counters.set':
          this.addV2BattlefieldArrivalCard(
            punchCardIds,
            operation.playerId,
            operation.zone,
            operation.instanceId,
          );
          break;
        case 'card.state.set':
          if (operation.counters !== undefined) {
            this.addV2BattlefieldArrivalCard(
              punchCardIds,
              operation.playerId,
              operation.zone,
              operation.instanceId,
            );
          }
          break;
      }
    }

    this.playRealtimeCardPunches(punchCardIds);
  }

  private normalizedRealtimeV2Operation(
    operation: GameplayPatchV2Operation,
  ): GameplayPatchV2Operation {
    const wireOperation = operation as GameplayPatchV2Operation & {
      data?: Record<string, unknown>;
    };
    if (!wireOperation.data || Array.isArray(wireOperation.data)) {
      return operation;
    }

    return { ...wireOperation.data, op: operation.op } as GameplayPatchV2Operation;
  }

  private addV2BattlefieldArrivalCard(
    instanceIds: Set<string>,
    playerId: string,
    zone: GameZoneName,
    instanceId: string,
  ): void {
    if (this.shouldAnimateVisibleBattlefield(playerId, zone)) {
      instanceIds.add(instanceId);
    }
  }

  private hasV2PermanentVisualChange(
    operation: Extract<GameplayPatchV2Operation, { op: 'card.field.set' }>,
  ): boolean {
    return (
      operation.counters !== undefined ||
      operation.power !== undefined ||
      operation.toughness !== undefined ||
      operation.loyalty !== undefined ||
      operation.defense !== undefined ||
      operation.saga !== undefined
    );
  }

  private playRealtimeCardPunches(punchCardIds: ReadonlySet<string>): void {
    if (punchCardIds.size === 0) {
      return;
    }

    window.requestAnimationFrame(() => {
      if (this.destroyed) {
        return;
      }

      for (const instanceId of punchCardIds) {
        this.motion.punchCard(instanceId, 'damage');
      }
    });
  }

  private shouldAnimateVisibleBattlefield(playerId: string, zone: GameZoneName): boolean {
    return (
      zone === 'battlefield' &&
      (this.tableLayout.mode() === 'grid' || this.store.focusedPlayer()?.id === playerId)
    );
  }

  private realtimeBattlefieldCardSelector(instanceId: string): string {
    return `[data-zone="battlefield"][data-card-instance-id="${this.cssEscape(instanceId)}"]`;
  }

  private cssEscape(value: string): string {
    if (typeof CSS !== 'undefined' && typeof CSS.escape === 'function') {
      return CSS.escape(value);
    }

    return value.replace(/["\\]/g, '\\$&');
  }

  private async animateHandLayoutAfterAction(
    action: () => Promise<void>,
    options: { readonly freezeHand?: boolean; readonly layoutMode?: 'fan' | 'row' } = {},
  ): Promise<void> {
    const handCardSelector = '[data-zone="hand"][data-card-instance-id]';
    const playFlip =
      options.freezeHand === undefined && options.layoutMode === undefined
        ? this.motion.prepareHandDropHandoff(handCardSelector)
        : this.motion.prepareHandDropHandoff(handCardSelector, options);

    try {
      await action();
    } catch (error) {
      playFlip();
      throw error;
    }

    this.changeDetectorRef.detectChanges();
    playFlip();
  }

  private async animateHandReorderAfterAction(action: () => Promise<void>): Promise<void> {
    const handCardSelector = '[data-zone="hand"][data-card-instance-id]';
    const handRoot = this.gameScreen?.nativeElement ?? null;
    const playFlip = handRoot?.isConnected
      ? this.motion.prepareHandLayoutFlip(handRoot, handCardSelector)
      : this.motion.prepareCardFlip(handCardSelector, { freezeHand: false });

    try {
      await action();
    } catch (error) {
      playFlip();
      throw error;
    }

    this.changeDetectorRef.detectChanges();
    window.requestAnimationFrame(playFlip);
  }

  private handDragPayload(event: DragEvent): HandDragPayload | null {
    const raw = event.dataTransfer?.getData('application/json');
    if (!raw) {
      return null;
    }

    try {
      const parsed: unknown = JSON.parse(raw);

      return this.isHandDragPayload(parsed) ? parsed : null;
    } catch {
      return null;
    }
  }

  private isHandDragPayload(value: unknown): value is HandDragPayload {
    if (!value || typeof value !== 'object') {
      return false;
    }

    const payload = value as Record<string, unknown>;
    const playerId = payload['playerId'];
    const zone = payload['zone'];
    const instanceId = payload['instanceId'];
    const instanceIds = payload['instanceIds'];

    return (
      typeof playerId === 'string' &&
      this.isGameZoneName(zone) &&
      typeof instanceId === 'string' &&
      (instanceIds === undefined ||
        (Array.isArray(instanceIds) && instanceIds.every((id) => typeof id === 'string')))
    );
  }

  private isGameZoneName(value: unknown): value is GameZoneName {
    return typeof value === 'string' && this.moveZones.includes(value as GameZoneName);
  }

  private dragPayloadInstanceId(payload: HandDragPayload | null): string | null {
    return payload?.instanceId ?? null;
  }

  private dragPayloadCards(payload: HandDragPayload): readonly GameCardInstance[] {
    const instanceIds = payload.instanceIds?.length ? payload.instanceIds : [payload.instanceId];

    return instanceIds
      .map((instanceId) => this.cardFromSnapshot(payload.playerId, payload.zone, instanceId))
      .filter((card): card is GameCardInstance => Boolean(card));
  }

  private battlefieldDragCardsForMotion(instanceId: string | null): readonly GameCardInstance[] {
    if (!instanceId) {
      return [];
    }

    const selectedBattlefieldCards = this.store
      .selectedCards()
      .filter((selection) => selection.zone === 'battlefield')
      .map((selection) => selection.card);
    if (selectedBattlefieldCards.some((card) => card.instanceId === instanceId)) {
      return selectedBattlefieldCards;
    }

    const card = this.battlefieldCardFromSnapshot(instanceId);

    return card ? [card] : [];
  }

  private battlefieldCardFromSnapshot(instanceId: string): GameCardInstance | null {
    const players = this.store.snapshot()?.players ?? {};
    for (const player of Object.values(players)) {
      const card = player.zones.battlefield.find(
        (candidate) => candidate.instanceId === instanceId,
      );
      if (card) {
        return card;
      }
    }

    return null;
  }

  private cardFromSnapshot(
    playerId: string,
    zone: GameZoneName,
    instanceId: string,
  ): GameCardInstance | null {
    return (
      this.store
        .snapshot()
        ?.players[playerId]?.zones[zone]?.find((card) => card.instanceId === instanceId) ?? null
    );
  }

  private cardFromSnapshotFrom(
    snapshot: GameSnapshot,
    playerId: string,
    zone: GameZoneName,
    instanceId: string,
  ): GameCardInstance | null {
    return (
      snapshot.players[playerId]?.zones[zone]?.find((card) => card.instanceId === instanceId) ??
      null
    );
  }

  private realtimeMoveSourceElement(
    playerId: string,
    zone: GameZoneName,
    instanceId: string,
  ): HTMLElement | null {
    const host = this.gameScreen?.nativeElement;
    if (!host) {
      return null;
    }

    const matchingCards = Array.from(
      host.querySelectorAll<HTMLElement>('[data-card-instance-id], [data-motion-origin-card-id]'),
    ).filter(
      (element) =>
        (element.dataset['cardInstanceId'] === instanceId ||
          element.dataset['motionOriginCardId'] === instanceId) &&
        this.isRealtimeMoveSourceElement(element, playerId, zone) &&
        this.isDropTargetVisible(element),
    );

    return matchingCards.reduce<HTMLElement | null>((largest, candidate) => {
      if (!largest) {
        return candidate;
      }

      const largestRect = largest.getBoundingClientRect();
      const candidateRect = candidate.getBoundingClientRect();
      return candidateRect.width * candidateRect.height > largestRect.width * largestRect.height
        ? candidate
        : largest;
    }, null);
  }

  private isRealtimeMoveSourceElement(
    element: HTMLElement,
    playerId: string,
    zone: GameZoneName,
  ): boolean {
    const zoneElement = element.closest<HTMLElement>('[data-zone]');
    const playerElement = element.closest<HTMLElement>('[data-player-id]');
    const isOpponentMiniBattlefield =
      zone === 'battlefield' &&
      element.closest<HTMLElement>('[data-testid="opponent-mini-board"]')?.dataset['playerId'] ===
        playerId;

    return (
      isOpponentMiniBattlefield ||
      (zoneElement?.dataset['zone'] === zone && playerElement?.dataset['playerId'] === playerId)
    );
  }

  private cardEvaporatesOutsideBattlefield(
    card: GameCardInstance | null,
    targetZone: DropZoneTarget,
  ): boolean {
    return (
      targetZone !== 'battlefield' &&
      targetZone !== 'mana' &&
      (card?.isToken === true || card?.isTokenCopy === true)
    );
  }

  private animateGhostToHand(options: HandGhostOptions): void {
    const targetPlayerId = options.targetPlayerId ?? this.store.handPlayer()?.id ?? null;
    if (!targetPlayerId) {
      return;
    }

    const handTarget = this.dropZoneTargetElement(targetPlayerId, 'hand');
    if (!handTarget) {
      return;
    }

    const ghostTarget = this.handGhostTarget(targetPlayerId) ?? { element: handTarget };
    if (!options.sourceElement && !options.sourceInstanceId) {
      ghostTarget.cleanup?.();
      this.motion.impactZone(handTarget);
      return;
    }

    if (options.sourceElement) {
      this.motion.throwElementGhost(options.sourceElement, ghostTarget.element, {
        scaleToTarget: true,
        rotate: -6,
        sourceRect: options.sourceRect,
        onComplete: ghostTarget.cleanup,
      });
      this.motion.impactZone(handTarget);
      return;
    }

    if (options.sourceInstanceId) {
      this.motion.throwGhost(options.sourceInstanceId, ghostTarget.element, {
        scaleToTarget: true,
        rotate: -6,
        sourceRect: options.sourceRect,
        onComplete: ghostTarget.cleanup,
      });
    }
    this.motion.impactZone(handTarget);
  }

  private motionRect(rect: DOMRect): MotionSourceRect {
    return {
      left: rect.left,
      top: rect.top,
      width: rect.width,
      height: rect.height,
    };
  }

  private clearBattlefieldDragStartRect(instanceId: string | null): void {
    if (instanceId) {
      this.battlefieldDragStartRects.delete(instanceId);
    }
  }

  private animateDropToDropZone(
    sourceInstanceId: string | null,
    payload: HandDragPayload | null,
    targetPlayerId: string,
    targetZone: DropZoneTarget,
    dropEvent?: DragEvent,
  ): void {
    if (!sourceInstanceId) {
      return;
    }

    if (
      targetZone !== 'mana' &&
      payload &&
      payload.playerId === targetPlayerId &&
      payload.zone === targetZone
    ) {
      return;
    }

    this.animateGhostToDropZone({
      sourceInstanceId,
      targetPlayerId,
      targetZone,
      dropEvent,
    });
  }

  private animateGhostToDropZone(options: ZoneGhostOptions): void {
    const sourceInstanceId = options.sourceInstanceId;
    if (!options.sourceElement && !sourceInstanceId) {
      return;
    }

    const targetZone = options.targetZone;
    const target = this.dropZoneTargetElement(options.targetPlayerId, targetZone);
    if (!target) {
      return;
    }

    const battlefieldTarget = options.battlefieldPosition
      ? (this.dropZoneTargetElement(options.targetPlayerId, 'battlefield') ?? target)
      : target;
    const usesBattlefieldPointTarget = targetZone === 'battlefield' || options.battlefieldPosition;
    const ghostTarget = usesBattlefieldPointTarget
      ? this.createBattlefieldDropGhostTarget(
          battlefieldTarget,
          options.dropEvent,
          options.battlefieldPosition,
        )
      : { element: target };

    const ghostOptions = {
      scaleToTarget: !usesBattlefieldPointTarget,
      rotate: -6,
      sourceRect: options.sourceRect,
      onComplete: ghostTarget.cleanup,
    };

    if (options.sourceElement) {
      this.motion.throwElementGhost(options.sourceElement, ghostTarget.element, ghostOptions);
    } else if (sourceInstanceId) {
      this.motion.throwGhost(sourceInstanceId, ghostTarget.element, ghostOptions);
    }
    window.requestAnimationFrame(() => this.motion.impactZone(target));
  }

  private animateDropToPlayer(
    targetPlayerId: string,
    sourceInstanceId: string | null,
    payload: HandDragPayload | null,
  ): void {
    if (!sourceInstanceId || (payload && payload.playerId === targetPlayerId)) {
      return;
    }

    this.animateGhostToPlayer({ sourceInstanceId, targetPlayerId });
  }

  private animateGhostToPlayer(options: PlayerGhostOptions): void {
    if (!options.sourceElement && !options.sourceInstanceId) {
      return;
    }

    const target = this.playerDropTargetElement(options.targetPlayerId);
    if (!target) {
      return;
    }

    const ghostOptions = {
      scaleToTarget: true,
      rotate: -6,
      sourceRect: options.sourceRect,
    };

    if (options.sourceElement) {
      this.motion.throwElementGhost(options.sourceElement, target, ghostOptions);
    } else if (options.sourceInstanceId) {
      this.motion.throwGhost(options.sourceInstanceId, target, ghostOptions);
    }
    window.requestAnimationFrame(() => this.motion.impactZone(target));
  }

  private dropZoneTargetElement(playerId: string, zone: DropZoneTarget): HTMLElement | null {
    return this.resolveDropTargetElement(
      `[data-game-drop-zone][data-player-id="${playerId}"][data-zone="${zone}"]`,
    );
  }

  private createBattlefieldDropGhostTarget(
    battlefieldTarget: HTMLElement,
    dropEvent?: DragEvent,
    battlefieldPosition?: { readonly x: number; readonly y: number },
  ): { element: HTMLElement; cleanup?: () => void } {
    const rect = battlefieldTarget.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) {
      return { element: battlefieldTarget };
    }

    const targetCardSize = battlefieldPosition
      ? measuredBattlefieldCardSize(battlefieldTarget)
      : null;
    const renderedBattlefieldPosition = battlefieldPosition && targetCardSize
      ? renderedBattlefieldPositionForElement(
          battlefieldTarget,
          battlefieldPosition,
          targetCardSize.height,
        )
      : null;
    const targetPoint = renderedBattlefieldPosition && targetCardSize
      ? {
          x: rect.left + renderedBattlefieldPosition.x + targetCardSize.width / 2,
          y: rect.top + renderedBattlefieldPosition.y + targetCardSize.height / 2,
        }
      : dropEvent
        ? { x: dropEvent.clientX, y: dropEvent.clientY }
        : null;
    if (!targetPoint || !Number.isFinite(targetPoint.x) || !Number.isFinite(targetPoint.y)) {
      return { element: battlefieldTarget };
    }

    const clampedX = Math.min(Math.max(targetPoint.x, rect.left), rect.right);
    const clampedY = Math.min(Math.max(targetPoint.y, rect.top), rect.bottom);
    const element = document.createElement('span');

    element.style.position = 'fixed';
    element.style.left = `${clampedX}px`;
    element.style.top = `${clampedY}px`;
    element.style.width = '2px';
    element.style.height = '2px';
    element.style.transform = 'translate(-50%, -50%)';
    // Motion service ignores fully transparent targets (opacity === 0).
    // Keep it visually invisible but still eligible as animation destination.
    element.style.opacity = '0.001';
    element.style.pointerEvents = 'none';
    element.style.zIndex = '-1';
    document.body.appendChild(element);

    return {
      element,
      cleanup: () => element.remove(),
    };
  }

  private handGhostTarget(playerId: string): { element: HTMLElement; cleanup?: () => void } | null {
    const host = this.gameScreen?.nativeElement;
    if (!host) {
      return null;
    }

    const handArea = host.querySelector<HTMLElement>(
      `[data-testid="hand-area"][data-player-id="${playerId}"]`,
    );
    if (!handArea || !this.isDropTargetVisible(handArea)) {
      return null;
    }

    const slot = Array.from(handArea.querySelectorAll<HTMLElement>('.hand-drop-slot')).find(
      (element) => this.isDropTargetVisible(element),
    );
    if (slot) {
      return { element: slot };
    }

    const preview = this.store.handDropPreview();
    if (preview?.playerId !== playerId) {
      return null;
    }

    const handCards = Array.from(
      handArea.querySelectorAll<HTMLElement>('[data-zone="hand"][data-card-instance-id]'),
    );
    const targetCard = handCards.find(
      (element) => element.dataset['cardInstanceId'] === preview.targetInstanceId,
    );
    if (!targetCard || !this.isDropTargetVisible(targetCard)) {
      return null;
    }

    const element = this.createVirtualHandSlotTarget(
      handArea,
      handCards,
      targetCard,
      preview.placement,
    );

    return { element, cleanup: () => element.remove() };
  }

  private createVirtualHandSlotTarget(
    handArea: HTMLElement,
    handCards: readonly HTMLElement[],
    targetCard: HTMLElement,
    placement: 'before' | 'after',
  ): HTMLElement {
    const targetRect = targetCard.getBoundingClientRect();
    const rowStep = this.handRowStepPx(handCards, targetRect.width);
    const targetCenterX = targetRect.left + targetRect.width / 2;
    const slotCenterX = targetCenterX + (placement === 'after' ? rowStep / 2 : -rowStep / 2);
    const element = document.createElement('span');

    element.className = 'hand-ghost-slot-target';
    element.style.position = 'fixed';
    element.style.left = `${slotCenterX - targetRect.width / 2}px`;
    element.style.top = `${targetRect.top}px`;
    element.style.width = `${targetRect.width}px`;
    element.style.height = `${targetRect.height}px`;
    element.style.opacity = '0';
    element.style.pointerEvents = 'none';
    element.style.zIndex = '-1';
    handArea.appendChild(element);

    return element;
  }

  private handRowStepPx(handCards: readonly HTMLElement[], fallbackWidth: number): number {
    const centers = handCards
      .map((element) => {
        const rect = element.getBoundingClientRect();

        return rect.width > 0 ? rect.left + rect.width / 2 : null;
      })
      .filter((center): center is number => center !== null)
      .sort((left, right) => left - right);
    const distances = centers
      .slice(1)
      .map((center, index) => center - centers[index]!)
      .filter((distance) => distance > 1);

    return distances[0] ?? Math.max(1, fallbackWidth - 10);
  }

  private playerDropTargetElement(playerId: string): HTMLElement | null {
    return this.resolveDropTargetElement(`[data-player-drop-target="${playerId}"]`);
  }

  private resolveDropTargetElement(selector: string): HTMLElement | null {
    const host = this.gameScreen?.nativeElement;
    if (!host) {
      return null;
    }

    return (
      Array.from(host.querySelectorAll<HTMLElement>(selector)).find((element) =>
        this.isDropTargetVisible(element),
      ) ?? null
    );
  }

  private isDropTargetVisible(element: HTMLElement): boolean {
    const rect = element.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) {
      return false;
    }

    const style = window.getComputedStyle(element);
    return style.display !== 'none' && style.visibility !== 'hidden' && style.opacity !== '0';
  }

  private dragPreviewElement(): HTMLElement | null {
    return this.gameScreen?.nativeElement.querySelector<HTMLElement>('.drag-card-preview') ?? null;
  }

  private zonePointerDragPreviewElement(): HTMLElement | null {
    return this.gameScreen?.nativeElement.querySelector<HTMLElement>('.zone-floating-card') ?? null;
  }

  private handPointerDragPreviewElement(): HTMLElement | null {
    return this.gameScreen?.nativeElement.querySelector<HTMLElement>('.hand-floating-card') ?? null;
  }

  private pointerHandDropTargetPlayerId(event: PointerEvent): string | null {
    const activeDropTarget = this.store.activeDropTarget();
    if (!activeDropTarget || activeDropTarget.zone !== 'hand') {
      return null;
    }

    for (const element of document.elementsFromPoint(event.clientX, event.clientY)) {
      const target = element.closest<HTMLElement>('[data-game-drop-zone][data-zone="hand"]');
      const playerId = target?.dataset['playerId'];
      if (playerId && playerId === activeDropTarget.playerId) {
        return playerId;
      }
    }

    return null;
  }

  private pointerZonePileDropTarget(
    event: PointerEvent,
  ): { playerId: string; zone: GameZoneName } | null {
    const activeDropTarget = this.store.activeDropTarget();
    if (
      !activeDropTarget ||
      activeDropTarget.zone === 'hand' ||
      activeDropTarget.zone === 'battlefield'
    ) {
      return null;
    }

    for (const element of document.elementsFromPoint(event.clientX, event.clientY)) {
      const target = element.closest<HTMLElement>('[data-game-drop-zone]');
      const playerId = target?.dataset['playerId'];
      const zone = target?.dataset['zone'];
      if (playerId === activeDropTarget.playerId && zone === activeDropTarget.zone) {
        return activeDropTarget;
      }
    }

    return null;
  }

  private queueBattlefieldReflow(): void {
    if (this.battlefieldReflowFrame !== null) {
      return;
    }

    this.battlefieldReflowFrame = window.requestAnimationFrame(() => {
      this.battlefieldReflowFrame = null;
      if (this.destroyed) {
        return;
      }
      this.store.reflowBattlefieldCardPositions();
    });
  }

  private clearQueuedBattlefieldReflow(): void {
    if (this.battlefieldReflowFrame === null) {
      return;
    }

    window.cancelAnimationFrame(this.battlefieldReflowFrame);
    this.battlefieldReflowFrame = null;
  }

  private queueBattlefieldZoomReflow(): void {
    this.queueBattlefieldReflow();
    this.clearQueuedBattlefieldZoomReflow();
    this.battlefieldZoomReflowFrame = window.requestAnimationFrame(() => {
      this.battlefieldZoomReflowFrame = null;
      if (this.destroyed) {
        return;
      }
      this.changeDetectorRef.detectChanges();
      this.queueBattlefieldReflow();
    });
  }

  private clearQueuedBattlefieldZoomReflow(): void {
    if (this.battlefieldZoomReflowFrame === null) {
      return;
    }

    window.cancelAnimationFrame(this.battlefieldZoomReflowFrame);
    this.battlefieldZoomReflowFrame = null;
  }

  reloadPage(): void {
    if (this.store.isPlaytest) {
      this.store.closeContextMenu();
      return;
    }
    window.location.reload();
  }

  isZoneOnlyMenu(menu: GameContextMenu): boolean {
    return !menu.card && menu.zone !== 'library';
  }

  handleContextMenuAction(action: ContextMenuAction, menu: GameContextMenu): void {
    this.store.clearCardPreview();
    const current = this.store.currentPlayer();

    switch (action.type) {
      case 'drawMine':
        if (current) void this.drawToHand(current.id);
        this.store.closeContextMenu();
        return;
      case 'draw7Mine':
        if (current) void this.drawToHand(current.id, 7);
        this.store.closeContextMenu();
        return;
      case 'revealTopMine':
        if (current) void this.store.revealTop(current.id);
        this.store.closeContextMenu();
        return;
      case 'shuffleMine':
        if (current) void this.store.shuffle(current.id);
        this.store.closeContextMenu();
        return;
      case 'copyGameId':
        this.store.copyGameId();
        return;
      case 'refreshSnapshot':
        this.store.closeContextMenu();
        this.reloadPage();
        return;
      case 'focusCurrentPlayer':
        this.store.focusCurrentPlayer();
        this.store.closeContextMenu();
        return;
      case 'openDebug':
        this.openDebugTab();
        return;
      case 'openChat':
        this.openFloatingTab('chat');
        this.store.closeContextMenu();
        return;
      case 'openLog':
        this.openFloatingTab('log');
        this.store.closeContextMenu();
        return;
      case 'leaveTable':
        this.requestTableExit('leave');
        return;
      case 'concedeGame':
        this.requestTableExit('concede');
        return;
      case 'focusPlayer':
        this.focusPlayerBattlefield(menu.playerId);
        return;
      case 'reportPlayer':
        this.store.closeContextMenu();
        this.openPlayerReport(menu.playerId);
        return;
      case 'openZone':
        this.store.closeContextMenu();
        void this.store.openZone(menu.playerId, action.zone);
        return;
      case 'changeLife':
        this.store.changeLife(menu.playerId, action.delta);
        this.store.closeContextMenu();
        return;
      case 'drawCard':
        this.store.closeContextMenu();
        void this.drawToHand(menu.playerId);
        return;
      case 'drawPrompt':
        this.openDrawDialog(menu.playerId);
        return;
      case 'revealTopPrompt':
        this.openRevealTopDialog(menu.playerId, action.targetPlayerId);
        return;
      case 'moveTop':
        this.openMoveTopDialog(menu.playerId, action.zone, {
          targetPlayerId: action.targetPlayerId,
          position: action.position,
        });
        return;
      case 'shuffle':
        this.store.closeContextMenu();
        void this.store.shuffle(menu.playerId);
        return;
      case 'revealTop':
        this.store.closeContextMenu();
        void this.store.revealTop(menu.playerId, action.target ?? 'all');
        return;
      case 'stopRevealTop':
        this.store.closeContextMenu();
        void this.store.stopRevealTop(menu.playerId, action.target);
        return;
      case 'revealLibrary':
        this.store.closeContextMenu();
        void this.store.revealLibrary(menu.playerId, action.targetPlayerId);
        return;
      case 'playTopRevealed':
        this.store.closeContextMenu();
        void this.store.setPlayTopRevealed(menu.playerId, action.enabled, action.target);
        return;
      case 'openLibraryView':
        if (action.mode === 'all') {
          this.store.closeContextMenu();
          void this.store.viewLibrary(menu.playerId);
          return;
        }
        this.openViewTopLibraryDialog(menu.playerId);
        return;
      case 'moveAll':
        this.moveAllFromZone(menu, action.zone, action.targetPlayerId);
        return;
      case 'selectRandomCard':
        this.store.closeContextMenu();
        void this.store.selectRandomZoneCard(menu.playerId, menu.zone);
        return;
      case 'selectAllZoneCards':
        this.store.selectAllZoneCards(menu.playerId, menu.zone);
        return;
      case 'tapCard':
        void this.tapCardFromMenu(menu);
        return;
      case 'addManaFromCard':
        this.openManaActionDialog(menu);
        return;
      case 'faceDown':
        void this.store.faceDown(menu);
        return;
      case 'playFaceDown':
        void this.store.playFaceDown(menu);
        return;
      case 'playTopFaceDown':
        void this.store.playTopFaceDown(menu.playerId);
        return;
      case 'flipCardFace':
        void this.store.flipCardFace(menu);
        return;
      case 'revealCard':
        void this.store.revealCard(menu, action.target);
        return;
      case 'stopRevealCard':
        void this.store.stopRevealCard(menu);
        return;
      case 'createToken':
        this.openGameplayCardSearchModal(menu.playerId, 'token');
        return;
      case 'createMonarch':
        void this.createMonarch(menu.playerId);
        return;
      case 'removeMonarch':
        void this.removeMonarch();
        return;
      case 'giveMonarchToPlayer':
        void this.createMonarch(action.targetPlayerId);
        return;
      case 'createInitiative':
        void this.createInitiative(menu.playerId);
        return;
      case 'removeInitiative':
        void this.removeInitiative();
        return;
      case 'giveInitiativeToPlayer':
        void this.createInitiative(action.targetPlayerId);
        return;
      case 'createDayNight':
        void this.createDayNightFromMenu();
        return;
      case 'createTheRing':
        void this.createTheRing(menu.playerId);
        return;
      case 'createCitysBlessing':
        void this.createCitysBlessing(menu.playerId);
        return;
      case 'removeCitysBlessing':
        this.requestCitysBlessingRemoval(menu.playerId, 'context-menu');
        return;
      case 'setDayNightMode':
        void this.setDayNightMode(action.mode);
        return;
      case 'removeDayNight':
        void this.removeDayNight();
        return;
      case 'openGameplayCardSearch':
        this.openGameplayCardSearchModal(menu.playerId, action.kind);
        return;
      case 'addVenture':
        void this.addVentureFromMenu(menu, action.kind);
        return;
      case 'rollDice':
        this.openRollModal();
        return;
      case 'showManaPool':
        this.store.showManaPool(menu.playerId);
        this.store.closeContextMenu();
        return;
      case 'resetManaPool':
        this.store.resetManaPool(menu.playerId);
        this.store.closeContextMenu();
        return;
      case 'tokenCopy':
        void this.store.tokenCopy(menu);
        return;
      case 'drawArrow':
        this.openArrowTargetDialog(menu);
        return;
      case 'equipCard':
        this.store.startAttachmentFrom(menu);
        return;
      case 'unequipCard':
        void this.store.removeAttachment(menu);
        return;
      case 'unequipAttachedCards':
        void this.store.removeAttachmentsFromTarget(menu);
        return;
      case 'addToStack':
        void this.store.addToStack(menu);
        return;
      case 'removeStack':
        void this.store.removeLandStack(menu);
        return;
      case 'setPowerToughness':
        this.openPowerToughnessDialog(menu);
        return;
      case 'clearPowerToughness':
        void this.store.clearPowerToughness(menu);
        return;
      case 'changeCounter':
        void this.store.setCardCounter(menu, action.counter, 1);
        return;
      case 'removeCounter':
        void this.store.deleteCardCounterByKey(menu, action.counter);
        return;
      case 'removeAllCounters':
        void this.store.deleteAllCardCounters(menu);
        return;
      case 'giveToPlayer':
        const giveDestination = action.zone ?? (menu.zone === 'hand' ? 'hand' : 'battlefield');
        void this.giveCardFromMenu(menu, action.targetPlayerId, giveDestination);
        return;
      case 'moveCard':
        if (menu.zone === 'library' && action.zone === 'hand' && menu.card) {
          this.openLibraryCardMoveToHandDialog(menu);
          return;
        }
        void this.moveCardFromMenu(menu, action.zone, { position: action.position });
        return;
      case 'deleteArrow':
        void this.store.deleteArrow(menu);
        return;
      case 'deleteArrows':
        void this.store.deleteOwnedArrows(menu);
        return;
      case 'deleteCounter':
        void this.store.deleteCardCounter(menu);
        return;
      case 'previewCard':
        if (menu.card) {
          this.store.showCardPreview(menu.card);
        }
        this.store.closeContextMenu();
        return;
      case 'lookAtFaceDownCard':
        this.store.closeContextMenu();
        if (menu.card && this.canInspectOwnFaceDownCard(menu.card)) {
          this.store.inspectFaceDownCard(menu.card, menu.playerId, menu.zone, true);
          this.store.recordFaceDownCardInspection(menu.card, menu.playerId, menu.zone);
        }
        return;
    }
  }

  confirmNumberAction(value: number): void {
    const request = this.numberActionDialog();
    this.numberActionDialog.set(null);

    if (!request) {
      return;
    }

    switch (request.kind) {
      case 'draw':
        void this.drawToHand(request.playerId, value);
        return;
      case 'moveTop':
        void this.moveTopFromLibrary(request, value);
        return;
      case 'viewTop':
        void this.store.viewTopLibrary(request.playerId, value);
        return;
      case 'revealTop':
        void this.store.revealTop(request.playerId, request.targetPlayerId, value);
        return;
    }
  }

  updateManaActionDialog(change: ManaActionDialogValueChange): void {
    this.manaActionDialog.update((request) =>
      request
        ? {
            ...request,
            selectedColor: change.color ?? request.selectedColor,
            amount: change.amount ?? request.amount,
          }
        : request,
    );
  }

  confirmManaActionDialog(dialogAdditions: readonly ManaAddition[] = []): void {
    const request = this.manaActionDialog();
    this.manaActionDialog.set(null);
    if (!request || request.suggestion.manualOnly) {
      return;
    }

    const additions =
      dialogAdditions.length > 0
        ? dialogAdditions
        : request.suggestion.additions.length > 0
          ? request.suggestion.additions
          : request.selectedColor
            ? [{ color: request.selectedColor, amount: request.amount }]
            : [];

    if (additions.length > 0) {
      this.addManaFromCardAfterComet(
        request.menu.playerId,
        request.menu.card ?? undefined,
        additions,
        {
          x: request.menu.x,
          y: request.menu.y,
        },
      );
    }
  }

  cancelManaActionDialog(): void {
    this.manaActionDialog.set(null);
  }

  onZoneDoubleClick(playerId: string, zone: GameZoneName): void {
    if (zone === 'library') {
      void this.drawToHand(playerId);
    }
  }

  async handleBattlefieldCardDoubleClicked(event: BattlefieldCardDoubleClickEvent): Promise<void> {
    if (isGameplayCardTapLocked(event.card)) {
      return;
    }

    this.store.clearCardPreview();
    this.lockTapAnimation(event.card.instanceId);
    const animateRotation = this.motion.prepareCardRotationFlip(event.card.instanceId, {
      onComplete: () => this.unlockTapAnimation(event.card.instanceId),
    });
    const automaticManaSuggestion = this.store.automaticTapManaSuggestion(
      event.playerId,
      'battlefield',
      event.card,
    );
    const automaticManaDialogSuggestion =
      this.nonFixedAutomaticTapManaSuggestion(automaticManaSuggestion);
    const tapManaIntentSuggestion = this.store.tapManaIntentSuggestion(
      event.playerId,
      'battlefield',
      event.card,
    );

    try {
      await this.store.toggleTapped(event.playerId, 'battlefield', event.card, {
        addAutomaticMana: false,
      });
      window.requestAnimationFrame(() => animateRotation());
      this.addAutomaticFixedManaAfterComet(event.playerId, event.card, automaticManaSuggestion, {
        x: event.event.clientX,
        y: event.event.clientY,
      });
      this.openAutomaticTapManaDialog(
        event.playerId,
        'battlefield',
        event.card,
        automaticManaDialogSuggestion,
      );
      this.openTapManaIntentDialog(
        event.playerId,
        'battlefield',
        event.card,
        tapManaIntentSuggestion,
        event.event,
      );
    } catch (error) {
      this.unlockTapAnimation(event.card.instanceId);
      throw error;
    }
  }

  private async tapCardFromMenu(menu: GameContextMenu): Promise<void> {
    const automaticManaSuggestion =
      menu.card && this.store.selectedCards().length <= 1
        ? this.store.automaticTapManaSuggestion(menu.playerId, menu.zone, menu.card)
        : null;
    const automaticManaDialogSuggestion =
      this.nonFixedAutomaticTapManaSuggestion(automaticManaSuggestion);
    const tapManaIntentSuggestion =
      menu.card && this.store.selectedCards().length <= 1
        ? this.store.tapManaIntentSuggestion(menu.playerId, menu.zone, menu.card)
        : null;

    await this.store.tapCard(menu, { addAutomaticMana: false });
    if (menu.card) {
      this.addAutomaticFixedManaAfterComet(menu.playerId, menu.card, automaticManaSuggestion, {
        x: menu.x,
        y: menu.y,
      });
      this.openAutomaticTapManaDialog(
        menu.playerId,
        menu.zone,
        menu.card,
        automaticManaDialogSuggestion,
      );
      this.openTapManaIntentDialog(
        menu.playerId,
        menu.zone,
        menu.card,
        tapManaIntentSuggestion,
        undefined,
        { x: menu.x, y: menu.y },
      );
    }
  }

  private async toggleSelectedCardTapped(selected: SelectedCard): Promise<void> {
    const automaticManaSuggestion = this.store.automaticTapManaSuggestion(
      selected.playerId,
      selected.zone,
      selected.card,
    );
    const automaticManaDialogSuggestion =
      this.nonFixedAutomaticTapManaSuggestion(automaticManaSuggestion);
    const tapManaIntentSuggestion = this.store.tapManaIntentSuggestion(
      selected.playerId,
      selected.zone,
      selected.card,
    );

    await this.store.toggleTapped(selected.playerId, selected.zone, selected.card, {
      addAutomaticMana: false,
    });
    this.addAutomaticFixedManaAfterComet(selected.playerId, selected.card, automaticManaSuggestion);
    this.openAutomaticTapManaDialog(
      selected.playerId,
      selected.zone,
      selected.card,
      automaticManaDialogSuggestion,
    );
    this.openTapManaIntentDialog(
      selected.playerId,
      selected.zone,
      selected.card,
      tapManaIntentSuggestion,
    );
  }

  private nonFixedAutomaticTapManaSuggestion(
    suggestion: ManaSourceSuggestion | null,
  ): ManaSourceSuggestion | null {
    if (!suggestion || suggestion.kind === 'fixed') {
      return null;
    }

    return suggestion;
  }

  private addAutomaticFixedManaAfterComet(
    playerId: string,
    card: GameCardInstance,
    suggestion: ManaSourceSuggestion | null,
    fallbackPosition?: ViewportPoint,
  ): void {
    if (suggestion?.kind !== 'fixed' || suggestion.additions.length === 0) {
      return;
    }

    this.addManaFromCardAfterComet(playerId, card, suggestion.additions, fallbackPosition);
  }

  private openAutomaticTapManaDialog(
    playerId: string,
    zone: GameZoneName,
    card: GameCardInstance,
    suggestion: ManaSourceSuggestion | null,
  ): void {
    if (!suggestion) {
      return;
    }

    const position = zone === 'battlefield' ? this.tapManaIntentPosition(card) : null;
    this.manaActionDialog.set({
      menu: {
        x: position?.x ?? 0,
        y: position?.y ?? 0,
        kind: 'card',
        playerId,
        zone,
        card,
      },
      suggestion,
      selectedColor: suggestion.colors[0] ?? null,
      amount: suggestion.amount > 0 ? suggestion.amount : 1,
      position,
    });
  }

  private openTapManaIntentDialog(
    playerId: string,
    zone: GameZoneName,
    card: GameCardInstance,
    suggestion: ManaSourceSuggestion | null,
    event?: MouseEvent,
    fallbackPosition?: { x: number; y: number },
  ): void {
    if (!suggestion || this.manaActionDialog()) {
      return;
    }

    const position = this.tapManaIntentPosition(card, event, fallbackPosition);
    this.openManaActionDialogFor(
      {
        x: position.x,
        y: position.y,
        kind: 'card',
        playerId,
        zone,
        card,
      },
      suggestion,
    );
  }

  private tapManaIntentPosition(
    card: GameCardInstance,
    event?: MouseEvent,
    fallbackPosition?: { x: number; y: number },
  ): { x: number; y: number } {
    const cardElement = this.battlefieldCardElement(card.instanceId, event);
    const bounds = cardElement?.getBoundingClientRect();
    const x = bounds
      ? bounds.left + bounds.width / 2
      : (fallbackPosition?.x ?? event?.clientX ?? window.innerWidth / 2);
    const y = bounds
      ? bounds.top + this.tappedCardTopOffset(bounds)
      : (fallbackPosition?.y ?? event?.clientY ?? window.innerHeight / 2);

    return {
      x: Math.max(64, Math.min(window.innerWidth - 64, x)),
      y: Math.max(48, y),
    };
  }

  private battlefieldCardElement(instanceId: string, event?: MouseEvent): HTMLElement | null {
    const target =
      event?.target instanceof HTMLElement
        ? event.target.closest<HTMLElement>('[data-zone="battlefield"][data-card-instance-id]')
        : null;
    if (target?.dataset['cardInstanceId'] === instanceId) {
      return target;
    }

    return document.querySelector<HTMLElement>(this.realtimeBattlefieldCardSelector(instanceId));
  }

  private tappedCardTopOffset(bounds: DOMRect): number {
    return Math.max(0, (bounds.height - bounds.width) / 2);
  }

  private addManaFromCardAfterComet(
    playerId: string,
    card: GameCardInstance | undefined,
    additions: readonly ManaAddition[],
    fallbackPosition?: ViewportPoint,
  ): void {
    if (additions.length === 0) {
      return;
    }

    if (!this.canAnimateManaComets(playerId)) {
      this.store.addMana(playerId, additions);
      return;
    }

    const pendingTargetColors = this.showPendingManaTargetColors(playerId, additions);
    this.changeDetectorRef.detectChanges();

    window.requestAnimationFrame(() => {
      const source = this.manaCometSourcePoint(card, fallbackPosition);
      if (!source) {
        this.finishManaCometAdd(playerId, additions, pendingTargetColors);
        return;
      }

      const animated = this.manaComets.animateFromSource(source, additions, () =>
        this.finishManaCometAdd(playerId, additions, pendingTargetColors),
      );
      if (!animated) {
        this.finishManaCometAdd(playerId, additions, pendingTargetColors);
      }
    });
  }

  private showPendingManaTargetColors(
    playerId: string,
    additions: readonly ManaAddition[],
  ): readonly ManaPoolColor[] {
    const colors = Array.from(new Set(additions.map((addition) => addition.color)));
    if (colors.length === 0) {
      return [];
    }

    this.pendingManaPoolColorCounts.update((current) => {
      const playerCounts = { ...(current[playerId] ?? {}) };
      for (const color of colors) {
        playerCounts[color] = (playerCounts[color] ?? 0) + 1;
      }

      return { ...current, [playerId]: playerCounts };
    });

    return colors;
  }

  private finishManaCometAdd(
    playerId: string,
    additions: readonly ManaAddition[],
    pendingTargetColors: readonly ManaPoolColor[],
  ): void {
    this.store.addMana(playerId, additions);
    this.hidePendingManaTargetColors(playerId, pendingTargetColors);
  }

  private hidePendingManaTargetColors(playerId: string, colors: readonly ManaPoolColor[]): void {
    if (colors.length === 0) {
      return;
    }

    this.pendingManaPoolColorCounts.update((current) => {
      const currentPlayerCounts = current[playerId];
      if (!currentPlayerCounts) {
        return current;
      }

      const nextPlayerCounts: Partial<Record<ManaPoolColor, number>> = { ...currentPlayerCounts };
      for (const color of colors) {
        const nextCount = (nextPlayerCounts[color] ?? 0) - 1;
        if (nextCount > 0) {
          nextPlayerCounts[color] = nextCount;
        } else {
          delete nextPlayerCounts[color];
        }
      }

      if (Object.keys(nextPlayerCounts).length === 0) {
        const remaining: Record<string, Readonly<Partial<Record<ManaPoolColor, number>>>> = {
          ...current,
        };
        delete remaining[playerId];
        return remaining;
      }

      return { ...current, [playerId]: nextPlayerCounts };
    });
  }

  private canAnimateManaComets(playerId: string): boolean {
    return (
      this.gamePreferences.gameAnimations &&
      (this.tableLayout.mode() === 'grid' || this.store.focusedPlayer()?.id === playerId) &&
      this.canControlPlayer(playerId) &&
      !this.store.isManaPoolHidden(playerId)
    );
  }

  private manaCometSourcePoint(
    card: GameCardInstance | undefined,
    fallbackPosition?: ViewportPoint,
  ): ViewportPoint | null {
    const bounds = card
      ? this.battlefieldCardElement(card.instanceId)?.getBoundingClientRect()
      : null;
    if (bounds && bounds.width > 0 && bounds.height > 0) {
      return {
        x: bounds.left + bounds.width / 2,
        y: bounds.top + bounds.height / 2,
      };
    }

    return fallbackPosition ?? null;
  }

  private lockTapAnimation(instanceId: string): void {
    this.tapAnimationLockedCardIds.update((current) => new Set([...current, instanceId]));
  }

  private unlockTapAnimation(instanceId: string): void {
    this.tapAnimationLockedCardIds.update((current) => {
      if (!current.has(instanceId)) {
        return current;
      }

      const next = new Set(current);
      next.delete(instanceId);

      return next;
    });
  }

  async handleHandCardPointerMoved(event: HandCardPointerMovedEvent): Promise<void> {
    const sourceElement = this.handPointerDragPreviewElement();
    if (event.toZone === 'hand') {
      this.animateGhostToHand({
        sourceElement,
        sourceInstanceId: event.movedInstanceId,
        sourceRect: event.sourceRect,
        targetPlayerId: event.targetPlayerId,
      });
    } else {
      this.animateGhostToDropZone({
        sourceElement,
        sourceInstanceId: event.movedInstanceId,
        sourceRect: event.sourceRect,
        targetPlayerId: event.targetPlayerId,
        targetZone: event.rawZone === 'mana' ? 'mana' : event.toZone,
        battlefieldPosition: event.toZone === 'battlefield' ? event.position : undefined,
      });
    }

    await this.animateHandLayoutAfterAction(
      () =>
        this.store.moveHandCardByPointer(
          event.playerId,
          event.targetPlayerId,
          event.movedInstanceId,
          event.toZone,
          event.position,
          event.rawZone,
        ),
      { layoutMode: 'fan' },
    );
  }

  handleZoneDrop(event: ZoneDropEvent): void {
    const payload = this.handDragPayload(event.event);
    if (payload) {
      const sourceInstanceId = this.dragPayloadInstanceId(payload);
      this.animateDropToDropZone(
        sourceInstanceId,
        payload,
        event.playerId,
        event.zone,
        event.event,
      );
    }
    void this.store.dropOnZone(event.event, event.playerId, event.zone);
  }

  handleGridBattlefieldDrop(event: ZoneDropEvent): void {
    const sourcePlayerId = this.handDragPayload(event.event)?.playerId;
    if (sourcePlayerId && sourcePlayerId !== event.playerId) {
      this.handlePlayerDrop(event);
      return;
    }

    this.handleZoneDrop(event);
  }

  handleZonePointerDragStarted(event: ZonePointerDragStartedEvent): void {
    this.store.closeContextMenu();
    if (event.card) {
      this.store.beginZonePointerDrag(event.card.instanceId);
    }
  }

  async handleZonePointerDropped(event: ZonePointerDroppedEvent): Promise<void> {
    this.store.updatePointerDropTarget(null);
    if (!event.moved || !event.request) {
      this.store.endZonePointerDrag();
      return;
    }

    const sourceElement = this.zonePointerDragPreviewElement();
    if (!event.request.instanceId) {
      await this.store.moveZoneCardByPointer(event.request);
      return;
    }
    if (event.request.toZone === 'hand') {
      this.animateGhostToHand({
        sourceElement,
        sourceInstanceId: event.request.instanceId,
        targetPlayerId: event.request.targetPlayerId,
      });
    } else {
      this.animateGhostToDropZone({
        sourceElement,
        sourceInstanceId: event.request.instanceId,
        targetPlayerId: event.request.targetPlayerId,
        targetZone: event.request.rawZone === 'mana' ? 'mana' : event.request.toZone,
        battlefieldPosition:
          event.request.toZone === 'battlefield' ? event.request.position : undefined,
      });
    }

    await this.store.moveZoneCardByPointer(event.request);
  }

  handleManaLaneDrop(event: ManaLaneDropEvent): void {
    const payload = this.handDragPayload(event.event);
    if (payload) {
      const sourceInstanceId = this.dragPayloadInstanceId(payload);
      this.animateDropToDropZone(sourceInstanceId, payload, event.playerId, 'mana');
    }
    void this.store.dropOnManaLane(event.event, event.playerId);
  }

  handlePlayerDrop(event: PlayerDropEvent): void {
    const payload = this.handDragPayload(event.event);
    if (payload) {
      const sourceInstanceId = this.dragPayloadInstanceId(payload);
      this.animateDropToPlayer(event.playerId, sourceInstanceId, payload);
    }
    void this.store.dropOnPlayer(event.event, event.playerId);
  }

  handleNativeDragStart(event: DragEvent): void {
    const source =
      event.target instanceof HTMLElement
        ? event.target.closest<HTMLElement>('[draggable="true"]')
        : null;
    if (source) {
      return;
    }

    event.preventDefault();
    event.stopPropagation();
  }

  async handleHandDropped(event: HandDroppedEvent): Promise<void> {
    const payload = this.handDragPayload(event.event);
    const dropOnHand = () => this.store.dropOnHand(event.event, event.playerId);

    if (payload?.zone === 'hand') {
      await dropOnHand();
      return;
    }

    const payloadCards = payload ? this.dragPayloadCards(payload) : [];
    if (
      payloadCards.length > 0 &&
      payloadCards.every((card) => this.cardEvaporatesOutsideBattlefield(card, 'hand'))
    ) {
      this.animateGhostToHand({
        sourceElement: this.dragPreviewElement(),
        sourceInstanceId: payload?.instanceId ?? this.store.draggingCardInstanceId(),
        targetPlayerId: event.playerId,
      });
      await dropOnHand();
      return;
    }

    this.animateGhostToHand({
      sourceElement: this.dragPreviewElement(),
      sourceInstanceId: payload?.instanceId ?? this.store.draggingCardInstanceId(),
      targetPlayerId: event.playerId,
    });
    await this.animateHandLayoutAfterAction(dropOnHand, { layoutMode: 'row' });
  }

  async handleHandCardPointerReordered(event: HandCardPointerReorderedEvent): Promise<void> {
    await this.animateHandReorderAfterAction(() =>
      this.store.reorderHandCard(
        event.playerId,
        event.movedInstanceId,
        event.targetInstanceId,
        event.placement,
      ),
    );
  }

  cancelNumberAction(): void {
    this.numberActionDialog.set(null);
  }

  updateZoneMoveAllLibraryRandomOrder(event: Event): void {
    const input = event.target instanceof HTMLInputElement ? event.target : null;
    this.zoneMoveAllLibraryRandomOrder.set(input?.checked ?? false);
  }

  confirmZoneMoveAllToLibrary(position: 'top' | 'bottom'): void {
    const request = this.zoneMoveAllLibraryDialog();
    if (!request) {
      return;
    }

    const randomOrder = request.count > 1 && this.zoneMoveAllLibraryRandomOrder();
    this.zoneMoveAllLibraryDialog.set(null);
    this.zoneMoveAllLibraryRandomOrder.set(false);
    void this.store.moveAllZoneCards(request.playerId, request.fromZone, 'library', {
      position,
      randomOrder,
    });
  }

  cancelZoneMoveAllToLibrary(): void {
    this.zoneMoveAllLibraryDialog.set(null);
    this.zoneMoveAllLibraryRandomOrder.set(false);
  }

  confirmHandCardGive(): void {
    const request = this.handCardGiveDialog();
    this.handCardGiveDialog.set(null);
    if (!request) {
      return;
    }

    this.animateCardMotion(
      this.menuCardMotion(request.menu, request.targetPlayerId, { kind: 'player' }),
    );
    void this.store.giveHandCardToPlayer(request.menu, request.targetPlayerId);
  }

  async confirmLibraryCardMoveToHand(reveal: boolean): Promise<void> {
    const request = this.libraryCardMoveToHandDialog();
    this.libraryCardMoveToHandDialog.set(null);
    if (!request) {
      return;
    }

    this.animateGhostToHand({
      sourceInstanceId: request.menu.card?.instanceId ?? null,
      sourceRect: request.menu.sourceRect,
      targetPlayerId: request.menu.playerId,
    });
    await this.animateHandLayoutAfterAction(() =>
      this.store.moveLibraryCardToHand(request.menu, reveal),
    );
  }

  cancelLibraryCardMoveToHand(): void {
    this.libraryCardMoveToHandDialog.set(null);
    this.store.closeContextMenu();
  }

  cancelHandCardGive(): void {
    this.handCardGiveDialog.set(null);
  }

  updatePowerToughnessValue(change: PowerToughnessDialogValueChange): void {
    this.powerToughnessDialog.update((request) =>
      request ? { ...request, [change.stat]: change.value } : request,
    );
  }

  confirmPowerToughnessDialog(): void {
    const request = this.powerToughnessDialog();
    if (!request || this.isPowerToughnessDialogInvalid()) {
      return;
    }

    this.powerToughnessDialog.set(null);
    void this.store.setPowerToughness(
      request.menu,
      Number(request.power),
      Number(request.toughness),
    );
  }

  cancelPowerToughnessDialog(): void {
    this.powerToughnessDialog.set(null);
  }

  updateArrowTargetDialog(value: ArrowTargetDialogValue): void {
    const request = this.arrowTargetDialog();
    if (!request) {
      return;
    }

    this.arrowTargetDialog.set({
      ...request,
      selectedPlayerId: value.playerId,
      multipleTargets: value.multipleTargets,
      targetCount: value.targetCount,
    });
    this.focusPlayerBattlefield(value.playerId);
    window.requestAnimationFrame(() => this.focusPlayerBattlefield(value.playerId));
  }

  confirmArrowTargetDialog(value: ArrowTargetDialogValue): void {
    const request = this.arrowTargetDialog();
    if (!request) {
      return;
    }

    this.arrowTargetDialog.set(null);
    this.focusPlayerBattlefield(value.playerId);
    window.requestAnimationFrame(() => this.focusPlayerBattlefield(value.playerId));
    this.store.startArrowFrom(request.sourceMenu, value.targetCount);
  }

  cancelArrowTargetDialog(): void {
    this.arrowTargetDialog.set(null);
  }

  async confirmTableExitAction(): Promise<void> {
    const action = this.tableExitAction();
    this.tableExitAction.set(null);
    if (action === 'concede') {
      await this.store.concedeGame();
      return;
    }
    if (action === 'leave') {
      await this.leaveTableFromContextMenu();
    }
  }

  requestPlaytestExit(): void {
    this.requestTableExit('leave');
  }

  cancelTableExitAction(): void {
    this.tableExitAction.set(null);
  }

  async createSelectedGameplayCard(selection: GameplayCardSearchSelection): Promise<void> {
    const request = this.gameplayCardSearchRequest();
    if (!request || this.gameplayCardSearchPending() || request.kind !== selection.kind) {
      return;
    }

    if (selection.kind === 'dungeon') {
      const currentDungeonName = this.activeDungeonName(request.playerId);
      if (currentDungeonName !== null) {
        this.pendingDungeonReplacement.set({
          playerId: request.playerId,
          card: selection.card,
          currentDungeonName,
        });
        this.gameplayCardSearchRequest.set(null);
        return;
      }
    }

    this.gameplayCardSearchPending.set(true);
    try {
      await this.createGameplayCardOnBattlefield(
        request.playerId,
        selection.card,
        selection.kind === 'token' ? selection.quantity : 1,
      );
      this.gameplayCardSearchRequest.set(null);
    } finally {
      this.gameplayCardSearchPending.set(false);
    }
  }

  closeGameplayCardSearchModal(): void {
    if (this.gameplayCardSearchPending()) {
      return;
    }

    this.gameplayCardSearchRequest.set(null);
  }

  async confirmDungeonReplacement(): Promise<void> {
    const request = this.pendingDungeonReplacement();
    if (!request || this.dungeonReplacementPending()) {
      return;
    }

    this.dungeonReplacementPending.set(true);
    try {
      await this.createGameplayCardOnBattlefield(request.playerId, request.card, 1);
      this.pendingDungeonReplacement.set(null);
    } finally {
      this.dungeonReplacementPending.set(false);
    }
  }

  cancelDungeonReplacement(): void {
    if (this.dungeonReplacementPending()) {
      return;
    }

    this.pendingDungeonReplacement.set(null);
  }

  confirmCitysBlessingRemoval(): void {
    const request = this.pendingCitysBlessingRemoval();
    this.pendingCitysBlessingRemoval.set(null);
    if (!request) {
      return;
    }

    void this.removeCitysBlessing(request.playerId);
  }

  cancelCitysBlessingRemoval(): void {
    this.pendingCitysBlessingRemoval.set(null);
  }

  private async createGameplayCardOnBattlefield(
    playerId: string,
    card: Card,
    quantity: number,
  ): Promise<void> {
    await this.store.createToken(playerId, card, quantity, {
      position: GAMEPLAY_CARD_SEARCH_BATTLEFIELD_POSITION,
    });
  }

  private async createMonarch(playerId: string): Promise<void> {
    if (!this.store.players().some((player) => player.id === playerId)) {
      this.store.error.set('errors.runtime.could-not-find-target-player-for-monarch');
      this.store.closeContextMenu();
      return;
    }

    const card = await this.specialMechanicTokenCardRef(MONARCH_SEARCH_QUERY);
    await this.store.createHelper('monarch', playerId, card ? { card } : {});
  }

  private async createInitiative(playerId: string): Promise<void> {
    if (!this.store.players().some((player) => player.id === playerId)) {
      this.store.error.set('errors.runtime.could-not-find-target-player-for-initiative');
      this.store.closeContextMenu();
      return;
    }

    if (this.initiativeOwnerPlayerId() === playerId) {
      this.store.closeContextMenu();
      return;
    }

    const card = await this.specialMechanicTokenCardRef(INITIATIVE_SEARCH_QUERY);
    await this.store.createHelper('initiative', playerId, card ? { card } : {});
  }

  private async createTheRing(playerId: string): Promise<void> {
    if (!this.store.players().some((player) => player.id === playerId)) {
      this.store.error.set('errors.runtime.could-not-find-target-player-for-the-ring');
      this.store.closeContextMenu();
      return;
    }

    await this.createGameplayCardOnBattlefield(playerId, THE_RING_FALLBACK_CARD, 1);
  }

  private async removeMonarch(): Promise<void> {
    const entity =
      this.store.specialEntities().find((candidate) => candidate.template === 'monarch') ?? null;
    if (!entity) {
      this.store.closeContextMenu();
      return;
    }

    await this.store.removeHelper(entity.id);
  }

  private async removeInitiative(): Promise<void> {
    const entity =
      this.store.specialEntities().find((candidate) => candidate.template === 'initiative') ?? null;
    if (!entity) {
      this.store.closeContextMenu();
      return;
    }

    await this.store.removeHelper(entity.id);
  }

  openRollModal(): void {
    this.store.closeContextMenu();
    this.rollModalPending.set(false);
    this.rollModalResult.set(null);
    this.rollModalOpen.set(true);
  }

  closeRollModal(): void {
    this.rollModalPending.set(false);
    this.rollModalResult.set(null);
    this.revealDeferredDiceRollLog();
    this.rollModalOpen.set(false);
  }

  clearRollModalResult(): void {
    if (!this.rollModalPending()) {
      this.rollModalResult.set(null);
    }
  }

  async requestDiceRoll(kind: RollKind): Promise<void> {
    if (this.rollModalPending()) {
      return;
    }

    this.deferDiceRollLog();
    this.rollModalPending.set(true);
    this.rollModalResult.set(null);
    let receivedResult = false;
    try {
      const result = await this.store.recordDiceRoll({ kind });
      if (result?.kind === kind) {
        this.rollModalResult.set(result.finalResult);
        receivedResult = true;
      }
    } finally {
      this.rollModalPending.set(false);
      if (!receivedResult) {
        this.revealDeferredDiceRollLog();
      }
    }
  }

  revealDeferredDiceRollLog(): void {
    this.deferredDiceLog.set(null);
  }

  openDebugTab(): void {
    if (this.store.isPlaytest) {
      this.store.closeContextMenu();
      return;
    }
    const gameId = this.store.gameId();
    this.store.closeContextMenu();
    if (!gameId) {
      return;
    }

    window.open(`/games/${encodeURIComponent(gameId)}/debug`, '_blank', 'noopener');
  }

  openRematchModal(): void {
    this.rematchModalOpen.set(true);
  }

  closeRematchModal(): void {
    this.rematchModalOpen.set(false);
  }

  async votePlayAgain(): Promise<void> {
    await this.submitRematchVote('play_again');
  }

  async abandonRematchRoom(): Promise<void> {
    await this.submitRematchVote('leave_room');
  }

  closeDisconnectVoteModal(): void {
    this.disconnectVote.closeModal();
  }

  async voteDisconnectWait(): Promise<void> {
    await this.disconnectVote.vote('wait');
  }

  async voteDisconnectExpel(): Promise<void> {
    await this.disconnectVote.vote('expel');
  }

  pendingLibraryMoveSupportsRandomOrder(pendingMove: PendingLibraryMove): boolean {
    const instanceIds = pendingMove.payload['instanceIds'];

    return (
      pendingMove.commandType === 'cards.moved' &&
      pendingMove.payload['toZone'] === 'library' &&
      Array.isArray(instanceIds) &&
      instanceIds.length > 1
    );
  }

  pendingLibraryMoveCount(pendingMove: PendingLibraryMove): number {
    const instanceIds = pendingMove.payload['instanceIds'];

    return Array.isArray(instanceIds) ? instanceIds.length : 1;
  }

  pendingLibraryMoveMessageKey(pendingMove: PendingLibraryMove): string {
    return this.pendingLibraryMoveCount(pendingMove) > 1
      ? 'game.gameTable.libraryPlacementMultiplePrompt'
      : 'game.gameTable.libraryPlacementSinglePrompt';
  }

  updateLibraryMoveRandomOrder(event: Event): void {
    const input = event.target instanceof HTMLInputElement ? event.target : null;
    this.libraryMoveRandomOrder.set(input?.checked ?? false);
  }

  confirmPendingBattlefieldMove(): void {
    const motion = this.pendingCardMotion();
    this.pendingCardMotion.set(null);
    this.animateCardMotion(motion);
    void this.store.confirmPendingBattlefieldMove();
  }

  cancelPendingBattlefieldMove(): void {
    this.pendingCardMotion.set(null);
    void this.store.cancelPendingBattlefieldMove();
  }

  confirmPendingLibraryMove(position: 'top' | 'bottom'): void {
    const pendingMove = this.store.pendingLibraryMove();
    const randomOrder = pendingMove
      ? this.pendingLibraryMoveSupportsRandomOrder(pendingMove) && this.libraryMoveRandomOrder()
      : false;

    const motion = this.pendingCardMotion();
    this.pendingCardMotion.set(null);
    this.libraryMoveRandomOrder.set(false);
    this.animateCardMotion(motion);
    void this.store.confirmPendingLibraryMove(position, randomOrder);
  }

  cancelPendingLibraryMove(): void {
    this.pendingCardMotion.set(null);
    this.libraryMoveRandomOrder.set(false);
    void this.store.cancelPendingLibraryMove();
  }

  focusPlayerBattlefield(playerId: string): void {
    if (this.tableLayout.mode() === 'grid') {
      return;
    }
    const focused = this.store.focusPlayer(playerId);
    if (focused) {
      this.refreshFocusedPlayerView(playerId);
      this.reapplyFollowActiveTurnPlayerIfNeeded(playerId);
    }
  }

  focusOpponentFromSidebar(playerId: string): void {
    if (this.followActiveTurnPlayer()) {
      this.updateFollowActiveTurnPlayer(false);
    }

    this.focusPlayerBattlefield(playerId);
    this.closeOpponentsDrawer();
  }

  focusOpponentFromActivityWindow(playerId: string): void {
    this.clearDetachedPreview();
    if (this.tableLayout.mode() === 'grid') {
      this.selectBattlefieldViewLayout('square');
    }
    this.focusOpponentFromSidebar(playerId);
  }

  focusOpponentFromActivityCard(event: { event: MouseEvent; playerId: string }): void {
    event.event.preventDefault();
    event.event.stopPropagation();
    this.focusOpponentFromActivityWindow(event.playerId);
  }

  showDetachedPreview(
    preview: GameCardInstance | CardPreviewEvent,
    kind: 'activity' | 'zone' | 'tokens' = 'activity',
    sourceWindow?: Window | null,
  ): void {
    this.clearDetachedPreview();
    const selection: CardPreviewEvent = 'card' in preview ? preview : {
      card: preview, playerId: preview.controllerId || preview.ownerId || '',
      zone: preview.zone ?? 'battlefield', sourceRect: null,
    };
    if (selection.card.hidden || selection.card.faceDown) return;
    const viewport = sourceWindow ?? (kind === 'activity' ? this.activityWorkspace?.nativeElement.ownerDocument.defaultView : null);
    if (!viewport) return;
    this.detachedPreviewWindow = viewport;
    viewport.addEventListener('resize', this.resizeDetachedPreview);
    this.resizeDetachedPreview();
    this.detachedPreviewKind.set(kind);
    this.detachedPreviewSelection.set(selection);
  }

  showDetachedHelperPreview(request: SpecialEntityPreviewRequest): void {
    const card = this.specialEntityState.helperPreviewCard(request.entity);
    if (!card) return;
    this.showDetachedPreview({
      card, playerId: request.entity.ownerPlayerId ?? '', zone: 'command', sourceRect: request.sourceRect,
    });
  }

  clearDetachedPreview(): void {
    this.detachedPreviewWindow?.removeEventListener('resize', this.resizeDetachedPreview);
    this.detachedPreviewWindow = null;
    this.detachedPreviewKind.set(null);
    this.detachedPreviewSelection.set(null);
    this.detachedPreviewBounds.set(null);
  }

  setActivityWindowOpen(open: boolean): void {
    this.activityWindowOpen.set(open);
    if (!open) {
      this.activityWindowWide.set(false);
      this.clearDetachedPreview();
    }
    this.markVisibleFloatingContentRead(this.store.activeFloatingTab());
    if (open) queueMicrotask(() => this.queueFloatingContentScrollToBottom());
  }

  setActivityWindowWide(wide: boolean): void {
    this.activityWindowWide.set(wide);
    this.markVisibleFloatingContentRead(this.store.activeFloatingTab());
  }

  handleOpponentMiniBattlefieldCardClick(event: {
    event: MouseEvent;
    playerId: string;
    card: GameCardInstance;
    forceOpenLeft?: boolean;
  }): void {
    event.event.preventDefault();
    event.event.stopPropagation();
    this.focusOpponentFromSidebar(event.playerId);
  }

  returnToCurrentPlayerBattlefield(): void {
    const currentPlayer = this.store.currentPlayer();
    if (!currentPlayer) {
      return;
    }
    if (this.followActiveTurnPlayer()) {
      this.updateFollowActiveTurnPlayer(false);
    }

    this.focusPlayerBattlefield(currentPlayer.id);
  }

  updateFollowActiveTurnPlayer(enabled: boolean): void {
    this.followActiveTurnPlayer.set(enabled);
    if (!enabled) {
      this.lastFocusedTurnPlayerId = null;
      return;
    }

    this.syncFollowActiveTurnPlayer(this.store.snapshot()?.turn.activePlayerId ?? null);
  }

  private openDrawDialog(playerId: string): void {
    this.store.closeContextMenu();
    const max = this.numberActionLibraryMax(playerId);
    if (max < 1) {
      return;
    }

    this.numberActionDialog.set({
      kind: 'draw',
      playerId,
      title: 'game.numberAction.drawCards.title',
      description: 'game.numberAction.drawCards.description',
      defaultValue: 1,
      min: 1,
      max,
      confirmLabel: 'shared.text.draw',
    });
  }

  private openLibraryCardMoveToHandDialog(menu: GameContextMenu): void {
    if (!menu.card) {
      return;
    }

    this.store.closeContextMenu();
    this.libraryCardMoveToHandDialog.set({
      menu,
      cardName: menu.card.name,
    });
  }

  private requestTableExit(action: TableExitAction): void {
    this.store.closeContextMenu();
    this.rematchModalOpen.set(false);
    this.tableExitAction.set(action);
  }

  private openGameplayCardSearchModal(playerId: string, kind: GameplayCardSearchKind): void {
    this.store.closeContextMenu();
    this.gameplayCardSearchRequest.set({ playerId, kind });
  }

  private restoreDetachedModal(): void {
    if (!this.store.snapshot()) return;
    const recovered = recoverModalPopout();
    if (!recovered) return;
    const { context, name } = recovered.session;
    const valid = context.kind === 'zone'
      ? this.store.canRestorePublicZone(context.playerId, context.zone)
        && !!this.store.snapshot()?.players[context.playerId]?.zones[context.zone].length
      : this.store.canControlPlayer(context.playerId);
    if (!valid) {
      forgetModalPopout(name);
      recovered.popup.close();
      return;
    }
    if (context.kind === 'zone') {
      void this.store.openZone(context.playerId, context.zone, null, !this.store.canControlPlayer(context.playerId));
    } else {
      this.openGameplayCardSearchModal(context.playerId, context.search);
    }
  }

  private async createDayNightFromMenu(): Promise<void> {
    if (this.specialEntityState.dayNight()) {
      await this.setOrCreateDayNightMode('day');
      return;
    }

    await this.createDayNight('day');
  }

  private async setOrCreateDayNightMode(mode: 'day' | 'night'): Promise<void> {
    const entity = this.specialEntityState.dayNight();
    if (!entity) {
      await this.createDayNight(mode);
      return;
    }

    const card = entity.card ? null : await this.dayNightCardRef();
    await this.store.updateHelper(
      entity.id,
      {
        ...entity.state,
        mode,
      },
      card ? { card } : {},
    );
  }

  private async createDayNight(mode: 'day' | 'night'): Promise<void> {
    const card = await this.dayNightCardRef();
    await this.store.createHelper('day_night', null, {
      ...(card ? { card } : {}),
      state: {
        mode,
        positions: this.initialDayNightPositions(),
      },
    });
  }

  private async setDayNightMode(mode: 'day' | 'night'): Promise<void> {
    const entity = this.specialEntityState.dayNight();
    if (!entity) {
      this.store.closeContextMenu();
      return;
    }

    await this.store.updateHelper(entity.id, {
      ...entity.state,
      mode,
    });
  }

  private async removeDayNight(): Promise<void> {
    const entity = this.specialEntityState.dayNight();
    if (!entity) {
      this.store.closeContextMenu();
      return;
    }

    await this.store.removeHelper(entity.id);
  }

  private async createCitysBlessing(playerId: string): Promise<void> {
    if (!this.store.players().some((player) => player.id === playerId)) {
      this.store.error.set('errors.runtime.could-not-find-target-player-for-citys-blessing');
      this.store.closeContextMenu();
      return;
    }

    const card = await this.specialMechanicTokenCardRef(CITYS_BLESSING_SEARCH_QUERY);
    await this.store.createHelper('citys_blessing', playerId, card ? { card } : {});
  }

  private async removeCitysBlessing(playerId: string): Promise<void> {
    const entity = this.specialEntityState.playerEntity(playerId, 'citys_blessing');
    if (!entity) {
      this.store.closeContextMenu();
      return;
    }

    await this.store.removeHelper(entity.id);
  }

  private initialDayNightPositions(): Record<string, GameCardPosition> {
    return Object.fromEntries(
      this.store.players().map((player) => [player.id, DAY_NIGHT_FIXED_BATTLEFIELD_POSITION]),
    );
  }

  private async dayNightCardRef(): Promise<GameSpecialEntity['card'] | null> {
    if (this.store.isPlaytest) return null;
    try {
      const response = await firstValueFrom(
        this.cardsApi.search(DAY_NIGHT_SEARCH_QUERY, 1, 8, { gameplayKind: 'token' }),
      );
      const card =
        response.data.find(
          (candidate) =>
            candidate.name === DAY_NIGHT_SEARCH_QUERY && candidate.layout === 'double_faced_token',
        ) ??
        response.data.find((candidate) => candidate.name === DAY_NIGHT_SEARCH_QUERY) ??
        null;

      return card ? this.gameplayCardRef(card) : null;
    } catch {
      return null;
    }
  }

  private async specialMechanicTokenCardRef(
    name: string,
  ): Promise<GameSpecialEntity['card'] | null> {
    const card = await this.specialMechanicTokenCard(name);

    return card ? this.gameplayCardRef(card) : null;
  }

  private async specialMechanicTokenCard(
    name: string,
    preferredLayout?: string,
  ): Promise<Card | null> {
    if (this.store.isPlaytest) {
      return this.store.localPlaytestTokens().find(card => card.name.toLowerCase() === name.toLowerCase()) ?? null;
    }
    try {
      const response = await firstValueFrom(
        this.cardsApi.search(name, 1, SPECIAL_MECHANIC_CARD_SEARCH_LIMIT, {
          gameplayKind: 'token',
        }),
      );
      const normalizedName = name.toLowerCase();
      const normalizedPreferredLayout = preferredLayout?.toLowerCase() ?? null;
      const card =
        response.data.find(
          (candidate) =>
            candidate.name.toLowerCase() === normalizedName &&
            (normalizedPreferredLayout
              ? candidate.layout === normalizedPreferredLayout
              : candidate.layout === 'token'),
        ) ??
        response.data.find((candidate) => candidate.name.toLowerCase() === normalizedName) ??
        response.data[0] ??
        null;

      return card;
    } catch {
      return null;
    }
  }

  private async addVentureFromMenu(menu: GameContextMenu, kind: VentureCardKind): Promise<void> {
    if (!menu.card || menu.zone !== 'battlefield' || !this.store.canControlPlayer(menu.playerId)) {
      this.store.closeContextMenu();
      return;
    }

    if (kind === 'initiative') {
      await this.createInitiative(menu.playerId);
      return;
    }

    if (!this.hasActiveDungeon(menu.playerId)) {
      this.openGameplayCardSearchModal(menu.playerId, 'dungeon');
      return;
    }

    this.store.closeContextMenu();
  }

  private hasActiveDungeon(playerId: string): boolean {
    return this.activeDungeonName(playerId) !== null;
  }

  private activeDungeonName(playerId: string): string | null {
    const player = this.store.players().find((candidate) => candidate.id === playerId);
    const dungeon = (player?.state.zones.battlefield ?? []).find((card) => isDungeonCard(card));

    return dungeon?.name ?? null;
  }

  showHelperPreview(request: SpecialEntityPreviewRequest): void {
    const { entity, sourceRect } = request;
    const previewCard = this.specialEntityState.helperPreviewCard(entity);
    if (!previewCard) {
      return;
    }

    this.store.showCardPreview({
      card: previewCard,
      playerId: entity.ownerPlayerId ?? '',
      zone: 'command',
      sourceRect,
    });
  }

  handleHelperContextRequest(request: { event: MouseEvent; entity: GameSpecialEntity }): void {
    const { entity } = request;
    if (
      entity.template !== 'citys_blessing' ||
      !entity.ownerPlayerId ||
      !this.canControlPlayer(entity.ownerPlayerId)
    ) {
      return;
    }

    this.requestCitysBlessingRemoval(entity.ownerPlayerId, 'pill');
  }

  private requestCitysBlessingRemoval(
    playerId: string,
    source: PendingCitysBlessingRemovalRequest['source'],
  ): void {
    this.pendingCitysBlessingRemoval.set({ playerId, source });
  }

  private gameplayCardRef(card: Card): NonNullable<GameSpecialEntity['card']> {
    return {
      scryfallId: card.scryfallId,
      name: card.name,
      imageUris: card.imageUris,
      cardFaces: card.cardFaces,
      typeLine: card.typeLine,
      oracleText: card.oracleText,
      layout: card.layout,
    };
  }

  private async leaveTableFromContextMenu(): Promise<void> {
    this.store.closeContextMenu();
    this.rematchModalOpen.set(false);
    this.leavingTable.set(true);
    try {
      await this.store.leaveTable();
    } catch (error) {
      this.leavingTable.set(false);
      throw error;
    }
  }

  private openMoveTopDialog(
    playerId: string,
    toZone: GameZoneName,
    options: { targetPlayerId?: string; position?: 'top' | 'bottom' } = {},
  ): void {
    this.store.closeContextMenu();
    const destination = this.libraryMoveTopDestinationLabel(
      toZone,
      options.targetPlayerId,
      options.position,
    );
    this.numberActionDialog.set({
      kind: 'moveTop',
      playerId,
      toZone,
      targetPlayerId: options.targetPlayerId,
      position: options.position,
      title: 'game.numberAction.moveTopCards.title',
      description: 'game.numberAction.moveTopCards.description',
      defaultValue: 1,
      min: 1,
      confirmLabel: 'game.numberAction.moveTopCards.confirm',
    });
  }

  private openViewTopLibraryDialog(playerId: string): void {
    this.store.closeContextMenu();
    const max = this.numberActionLibraryMax(playerId);
    if (max < 1) {
      return;
    }

    this.numberActionDialog.set({
      kind: 'viewTop',
      playerId,
      title: 'game.numberAction.viewTopCards.title',
      description: 'game.numberAction.viewTopCards.description',
      defaultValue: 1,
      min: 1,
      max,
      confirmLabel: 'shared.text.view',
    });
  }

  private openRevealTopDialog(playerId: string, targetPlayerId: string): void {
    this.store.closeContextMenu();
    const max = this.numberActionLibraryMax(playerId);
    if (max < 1) {
      return;
    }

    this.numberActionDialog.set({
      kind: 'revealTop',
      playerId,
      targetPlayerId,
      title: 'game.numberAction.revealTopCards.title',
      description: 'game.numberAction.revealTopCards.description',
      defaultValue: 1,
      min: 1,
      max,
      confirmLabel: 'shared.text.reveal',
    });
  }

  private numberActionLibraryMax(playerId: string): number {
    return Math.min(99, Math.max(0, this.store.zoneCardCountById(playerId, 'library')));
  }

  private libraryMoveTopDestinationLabel(
    toZone: GameZoneName,
    targetPlayerId?: string,
    position?: 'top' | 'bottom',
  ): string {
    if (toZone === 'library' && position === 'bottom') {
      return 'game.contextMenu.labels.bottomOfLibrary';
    }
    if (targetPlayerId) {
      return `${this.store.playerDisplayName(targetPlayerId)} ${this.store.zoneTitle(toZone).toLowerCase()}`;
    }

    return this.store.zoneTitle(toZone).toLowerCase();
  }

  private moveAllFromZone(
    menu: GameContextMenu,
    toZone: GameZoneName,
    targetPlayerId?: string,
  ): void {
    this.store.closeContextMenu();
    const instanceIds = this.store.zoneCardInstanceIds(menu.playerId, menu.zone);
    if (instanceIds.length <= 0) {
      return;
    }

    if (toZone === 'library') {
      this.zoneMoveAllLibraryDialog.set({
        playerId: menu.playerId,
        fromZone: menu.zone,
        count: instanceIds.length,
      });
      return;
    }

    if (toZone === 'hand' && menu.zone !== 'hand') {
      this.animateGhostToHand({
        sourceInstanceId: instanceIds[0] ?? null,
        targetPlayerId: targetPlayerId ?? menu.playerId,
      });
      void this.animateHandLayoutAfterAction(() =>
        this.store.moveAllZoneCards(menu.playerId, menu.zone, toZone, { targetPlayerId }),
      );
      return;
    }

    void this.store.moveAllZoneCards(menu.playerId, menu.zone, toZone, { targetPlayerId });
  }

  private openHandCardGiveDialog(menu: GameContextMenu, targetPlayerId: string): void {
    if (!menu.card || menu.zone !== 'hand') {
      return;
    }

    const selected = this.store.selectedCards();
    const validSelection =
      selected.length > 1 &&
      selected.some((item) => item.card.instanceId === menu.card?.instanceId) &&
      selected.every((item) => item.playerId === menu.playerId && item.zone === 'hand');

    this.store.closeContextMenu();
    this.handCardGiveDialog.set({
      menu,
      targetPlayerId,
      targetPlayerName: this.playerName(targetPlayerId),
      cardName: validSelection ? `${selected.length} cards` : menu.card.name,
    });
  }

  private playerName(playerId: string): string {
    return (
      this.store.players().find((player) => player.id === playerId)?.state.user.displayName ||
      playerId
    );
  }

  revealLabelForCard(card: GameCardInstance, zone: GameZoneName | null): string | null {
    const recipients = this.revealRecipientsForCard(card, zone);
    if (
      (zone !== 'hand' && zone !== 'library') ||
      card.hidden ||
      card.faceDown ||
      recipients.length === 0
    ) {
      return null;
    }

    const players = this.store.players();
    const recipientsLabel =
      recipients.includes('all') || recipients.length === players.length
        ? this.translateText('game.chat.allPlayers')
        : recipients.map((playerId) => this.playerName(playerId)).join(', ');

    const targetPrefix = this.translateText('common.ui.messageTargetPrefix');
    const targetSuffix = this.translateText('common.ui.messageTargetSuffix');

    return [
      this.translateText('common.ui.revealed'),
      targetPrefix,
      recipientsLabel + targetSuffix,
    ].filter((value) => value !== '').join(' ');
  }

  private translateText(key: string, params?: Record<string, unknown>): string {
    const translated = this.translation?.instant(key, params);

    return typeof translated === 'string' && translated !== key
      ? translated
      : runtimeTranslationFallback(key, params);
  }

  private revealRecipientsForCard(
    card: GameCardInstance,
    zone: GameZoneName | null,
  ): readonly string[] {
    if ((card.revealedTo?.length ?? 0) > 0 || zone !== 'library') {
      return card.revealedTo ?? [];
    }

    const snapshot = this.store.snapshot();
    const owner = Object.values(snapshot?.players ?? {}).find((player) =>
      player.zones.library.some((libraryCard) => libraryCard.instanceId === card.instanceId),
    );

    return owner?.topLibraryRevealedTo ?? [];
  }

  private canInspectOwnFaceDownCard(card: GameCardInstance): boolean {
    return card.faceDown === true && card.ownerId === this.store.currentPlayer()?.id;
  }

  private sortOpponentSidebarPlayers(players: readonly PlayerView[]): PlayerView[] {
    return players
      .map((player, index) => ({
        player,
        index,
        defeated: playerIsDefeated(player),
      }))
      .sort((left, right) => {
        if (left.defeated !== right.defeated) {
          return left.defeated ? 1 : -1;
        }

        return left.index - right.index;
      })
      .map(({ player }) => player);
  }

  private openPowerToughnessDialog(menu: GameContextMenu): void {
    if (!menu.card) {
      return;
    }

    this.store.closeContextMenu();
    this.powerToughnessDialog.set({
      menu,
      power: String(menu.card.power ?? 0),
      toughness: String(menu.card.toughness ?? 0),
    });
  }

  private openManaActionDialog(menu: GameContextMenu): void {
    if (!menu.card) {
      return;
    }

    const suggestion = this.store.manaSourceSuggestion(menu.playerId, menu.card);
    if (suggestion.kind === 'none' || suggestion.manualOnly) {
      this.store.closeContextMenu();
      return;
    }

    this.openManaActionDialogFor(menu, suggestion);
  }

  private openManaActionDialogFor(menu: GameContextMenu, suggestion: ManaSourceSuggestion): void {
    this.store.closeContextMenu();
    const position =
      menu.card && menu.zone === 'battlefield'
        ? this.tapManaIntentPosition(menu.card, undefined, { x: menu.x, y: menu.y })
        : null;
    this.manaActionDialog.set({
      menu,
      suggestion,
      selectedColor: suggestion.colors[0] ?? null,
      amount: suggestion.amount > 0 ? suggestion.amount : 1,
      position,
    });
  }

  private syncFollowActiveTurnPlayer(activePlayerId: string | null | undefined): void {
    if (this.tableLayout.mode() === 'grid') {
      return;
    }
    if (!this.followActiveTurnPlayer()) {
      this.lastFocusedTurnPlayerId = null;
      return;
    }

    if (!activePlayerId) {
      return;
    }

    const focusedPlayerId = this.store.focusedPlayer()?.id ?? null;
    if (activePlayerId === this.lastFocusedTurnPlayerId && focusedPlayerId === activePlayerId) {
      return;
    }

    this.lastFocusedTurnPlayerId = activePlayerId;
    this.focusPlayerBattlefield(activePlayerId);
  }

  private viewingFloatingHistory(activeTab: FloatingPanelTab): boolean {
    if (this.combineChatAndGameLog()) {
      return this.logHistory.viewingOlderHistory() || this.chatHistory.viewingOlderHistory();
    }

    return activeTab === 'log'
      ? this.logHistory.viewingOlderHistory()
      : this.chatHistory.viewingOlderHistory();
  }

  private isChatFeedVisible(activeTab: FloatingPanelTab): boolean {
    if (this.activityWindowOpen()) return this.activityWindowWide() || activeTab === 'chat';
    return this.combineChatAndGameLog() || activeTab === 'chat';
  }

  private isLogFeedVisible(activeTab: FloatingPanelTab): boolean {
    if (this.activityWindowOpen()) return this.activityWindowWide() || activeTab === 'log';
    return this.combineChatAndGameLog() || activeTab === 'log';
  }

  private syncFloatingUnreadState(): void {
    const chatKey = this.latestChatKey();
    const logKey = this.latestLogKey();
    const activeTab = this.store.activeFloatingTab();

    this.syncChatUnreadState(activeTab, chatKey);

    this.syncLogUnreadState(activeTab, logKey);

    this.markVisibleFloatingContentRead(activeTab);
  }

  private markVisibleFloatingContentRead(tab: FloatingPanelTab): void {
    if (this.isChatFeedVisible(tab)) {
      this.markChatRead();
    }

    if (!this.isLogFeedVisible(tab)) {
      return;
    }

    this.markLogRead();
  }

  private markLogRead(): void {
    this.fadeHighlightedLogEntryIds();
    this.unreadLog.set(false);
    this.lastObservedLogKey = this.latestLogKey();
    this.lastObservedLogEntryId = this.visibleEventLog().at(-1)?.id ?? null;
  }

  private syncChatUnreadState(activeTab: FloatingPanelTab, chatKey: string): void {
    if (this.lastObservedChatKey === null) {
      this.lastObservedChatKey = chatKey;
      this.syncInitialChatReadState(activeTab);
      return;
    }

    this.lastObservedChatKey = chatKey;
    if (this.isChatFeedVisible(activeTab)) {
      return;
    }

    const unreadMessageKey = this.latestUnreadChatMessageKey();
    const unreadMessageKeys = this.unreadChatMessageKeys();
    this.unreadChat.set(unreadMessageKeys.length > 0);
    if (unreadMessageKey && unreadMessageKey !== this.lastUnreadChatNotificationKey) {
      this.lastUnreadChatNotificationKey = unreadMessageKey;
      this.addHighlightedChatMessageKeys(unreadMessageKeys);
      if (this.gamePreferences.chatNotificationSounds) {
        this.notificationSound.playChatMessage();
      }
    }
  }

  private syncInitialChatReadState(activeTab: FloatingPanelTab): void {
    if (this.isChatFeedVisible(activeTab)) {
      this.markChatRead();
      return;
    }

    const context = this.chatReadContext();
    if (!context) {
      return;
    }

    if (!this.chatReadState.hasStoredReadKey(context)) {
      this.chatReadState.markRead(context);
      return;
    }

    const unreadMessageKey = this.chatReadState.latestUnreadMessageKey(context);
    this.unreadChat.set(unreadMessageKey !== null);
    this.lastUnreadChatNotificationKey = unreadMessageKey;
  }

  private markChatRead(): void {
    this.fadeHighlightedChatMessageKeys();
    this.unreadChat.set(false);
    this.lastObservedChatKey = this.latestChatKey();
    this.lastUnreadChatNotificationKey = null;

    const context = this.chatReadContext();
    if (context) {
      this.chatReadState.markRead(context);
    }
  }

  private latestUnreadChatMessageKey(): string | null {
    const context = this.chatReadContext();

    return context ? this.chatReadState.latestUnreadMessageKey(context) : null;
  }

  private unreadChatMessageKeys(): string[] {
    const context = this.chatReadContext();

    return context ? this.chatReadState.unreadMessageKeys(context) : [];
  }

  private syncLogUnreadState(activeTab: FloatingPanelTab, logKey: string): void {
    const previousLatestLogEntryId = this.lastObservedLogEntryId;
    const latestLogEntryId = this.visibleEventLog().at(-1)?.id ?? null;

    if (this.lastObservedLogKey === null) {
      this.lastObservedLogKey = logKey;
      this.lastObservedLogEntryId = latestLogEntryId;
      return;
    }

    if (logKey === this.lastObservedLogKey) {
      return;
    }

    this.lastObservedLogKey = logKey;
    this.lastObservedLogEntryId = latestLogEntryId;
    if (!this.isLogFeedVisible(activeTab)) {
      this.unreadLog.set(true);
      this.addHighlightedLogEntryIds(this.newLogEntryIdsAfter(previousLatestLogEntryId));
      if (this.gamePreferences.chatNotificationSounds) {
        this.notificationSound.playGameLogMessage();
      }
    }
  }

  private newLogEntryIdsAfter(previousLatestLogEntryId: string | null): string[] {
    const entries = this.visibleEventLog();
    if (!previousLatestLogEntryId) {
      return entries.map((entry) => entry.id);
    }

    const previousIndex = entries.findIndex((entry) => entry.id === previousLatestLogEntryId);

    return entries.slice(previousIndex + 1).map((entry) => entry.id);
  }

  private chatReadContext(): GameTableChatReadContext | null {
    const gameId = this.store.gameId();
    const currentPlayer = this.store.currentPlayer();
    const snapshot = this.store.snapshot();
    if (!gameId || !currentPlayer || !snapshot) {
      return null;
    }

    return {
      gameId,
      currentPlayerId: currentPlayer.id,
      currentUserId: currentPlayer.state.user.id,
      messages: snapshot.chat,
    };
  }

  private addHighlightedChatMessageKeys(keys: readonly string[]): void {
    if (keys.length === 0) {
      return;
    }

    const highlighted = new Set(this.highlightedChatMessageKeys());
    const fading = new Set(this.fadingChatMessageKeys());
    for (const key of keys) {
      highlighted.add(key);
      fading.delete(key);
      this.clearChatHighlightTimer(key);
    }

    this.highlightedChatMessageKeys.set([...highlighted]);
    this.fadingChatMessageKeys.set([...fading]);
  }

  private fadeHighlightedChatMessageKeys(): void {
    const keys = this.highlightedChatMessageKeys().filter(
      (key) => !this.fadingChatMessageKeys().includes(key),
    );
    if (keys.length === 0) {
      return;
    }

    this.fadingChatMessageKeys.update((current) => [...new Set([...current, ...keys])]);
    for (const key of keys) {
      this.clearChatHighlightTimer(key);
      this.chatHighlightTimers.set(
        key,
        window.setTimeout(() => this.removeHighlightedChatMessageKey(key), 3000),
      );
    }
  }

  private removeHighlightedChatMessageKey(key: string): void {
    this.clearChatHighlightTimer(key);
    this.highlightedChatMessageKeys.update((keys) => keys.filter((candidate) => candidate !== key));
    this.fadingChatMessageKeys.update((keys) => keys.filter((candidate) => candidate !== key));
  }

  private clearChatHighlightTimer(key: string): void {
    const timer = this.chatHighlightTimers.get(key);
    if (timer === undefined) {
      return;
    }

    window.clearTimeout(timer);
    this.chatHighlightTimers.delete(key);
  }

  private addHighlightedLogEntryIds(ids: readonly string[]): void {
    if (ids.length === 0) {
      return;
    }

    const highlighted = new Set(this.highlightedLogEntryIds());
    const fading = new Set(this.fadingLogEntryIds());
    for (const id of ids) {
      highlighted.add(id);
      fading.delete(id);
      this.clearLogHighlightTimer(id);
    }

    this.highlightedLogEntryIds.set([...highlighted]);
    this.fadingLogEntryIds.set([...fading]);
  }

  private fadeHighlightedLogEntryIds(): void {
    const ids = this.highlightedLogEntryIds().filter(
      (id) => !this.fadingLogEntryIds().includes(id),
    );
    if (ids.length === 0) {
      return;
    }

    this.fadingLogEntryIds.update((current) => [...new Set([...current, ...ids])]);
    for (const id of ids) {
      this.clearLogHighlightTimer(id);
      this.logHighlightTimers.set(
        id,
        window.setTimeout(() => this.removeHighlightedLogEntryId(id), 3000),
      );
    }
  }

  private removeHighlightedLogEntryId(id: string): void {
    this.clearLogHighlightTimer(id);
    this.highlightedLogEntryIds.update((ids) => ids.filter((candidate) => candidate !== id));
    this.fadingLogEntryIds.update((ids) => ids.filter((candidate) => candidate !== id));
  }

  private clearLogHighlightTimer(id: string): void {
    const timer = this.logHighlightTimers.get(id);
    if (timer === undefined) {
      return;
    }

    window.clearTimeout(timer);
    this.logHighlightTimers.delete(id);
  }

  private clearMessageHighlightTimers(): void {
    for (const timer of this.chatHighlightTimers.values()) {
      window.clearTimeout(timer);
    }
    this.chatHighlightTimers.clear();

    for (const timer of this.logHighlightTimers.values()) {
      window.clearTimeout(timer);
    }
    this.logHighlightTimers.clear();
  }

  private latestChatKey(): string {
    const messages = this.store.snapshot()?.chat ?? [];
    const latest = messages.at(-1);

    return latest
      ? `${messages.length}:${latest.id ?? latest.createdAt}:${latest.userId}:${latest.message}`
      : '0';
  }

  private deferDiceRollLog(): void {
    this.deferredDiceLog.set({
      actorId: this.authStore.user()?.id ?? null,
      existingEntryIds: new Set(this.store.eventLog().map((entry) => entry.id)),
    });
  }

  private scheduleReceivedDiceLogReveals(entries: readonly { id: string; type: string; actorId?: string | null }[]): void {
    if (!this.eventLogInitialized) {
      for (const entry of entries) {
        this.knownEventLogEntryIds.add(entry.id);
      }
      this.eventLogInitialized = true;
      return;
    }

    for (const entry of entries) {
      if (this.knownEventLogEntryIds.has(entry.id)) {
        continue;
      }

      this.knownEventLogEntryIds.add(entry.id);
      if (entry.type !== 'dice.rolled' || this.isDiceLogDeferredByLocalRoll(entry)) {
        continue;
      }

      this.delayedDiceLogEntryIds.update((entryIds) => new Set(entryIds).add(entry.id));
      const revealTimer = window.setTimeout(() => {
        this.diceLogRevealTimers.delete(entry.id);
        this.delayedDiceLogEntryIds.update((entryIds) => {
          const nextEntryIds = new Set(entryIds);
          nextEntryIds.delete(entry.id);
          return nextEntryIds;
        });
      }, DICE_RESULT_REVEAL_DELAY_MS);
      this.diceLogRevealTimers.set(entry.id, revealTimer);
    }
  }

  private isDiceLogDeferredByLocalRoll(entry: { id: string; type: string; actorId?: string | null }): boolean {
    const deferredDiceLog = this.deferredDiceLog();
    return !!deferredDiceLog
      && !deferredDiceLog.existingEntryIds.has(entry.id)
      && (deferredDiceLog.actorId === null || entry.actorId === deferredDiceLog.actorId);
  }

  private clearDiceLogRevealTimers(): void {
    for (const revealTimer of this.diceLogRevealTimers.values()) {
      window.clearTimeout(revealTimer);
    }
    this.diceLogRevealTimers.clear();
  }

  private latestLogKey(): string {
    const entries = this.visibleEventLog();
    const latest = entries.at(-1);

    return latest ? `${entries.length}:${latest.id}` : '0';
  }

  private refreshFocusedPlayerView(playerId: string): void {
    this.store.hideCardPreview();
    this.queueBattlefieldZoomReflow();
    queueMicrotask(() => {
      if (!this.destroyed && this.store.focusedPlayer()?.id === playerId) {
        this.queueBattlefieldZoomReflow();
      }
    });
    window.requestAnimationFrame(() => {
      if (!this.destroyed && this.store.focusedPlayer()?.id === playerId) {
        this.queueBattlefieldZoomReflow();
      }
    });
  }

  private reapplyFollowActiveTurnPlayerIfNeeded(focusedPlayerId: string): void {
    const activePlayerId = this.store.snapshot()?.turn.activePlayerId ?? null;
    if (!this.followActiveTurnPlayer() || !activePlayerId || activePlayerId === focusedPlayerId) {
      return;
    }

    this.syncFollowActiveTurnPlayer(activePlayerId);
  }

  private openArrowTargetDialog(menu: GameContextMenu): void {
    if (!menu.card || menu.zone !== 'battlefield') {
      return;
    }

    const selectedPlayerId = this.arrowTargetPlayers()[0]?.id ?? menu.playerId;
    this.store.closeContextMenu();
    this.arrowTargetDialog.set({
      sourceMenu: menu,
      selectedPlayerId,
      multipleTargets: false,
      targetCount: 1,
    });
    this.focusPlayerBattlefield(selectedPlayerId);
    window.requestAnimationFrame(() => this.focusPlayerBattlefield(selectedPlayerId));
  }

  private clearQueuedFloatingContentScroll(): void {
    if (this.floatingScrollFrame !== null) {
      window.cancelAnimationFrame(this.floatingScrollFrame);
      this.floatingScrollFrame = null;
    }

    if (this.floatingScrollTimer !== null) {
      window.clearTimeout(this.floatingScrollTimer);
      this.floatingScrollTimer = null;
    }
  }

  private syncRematchCountdown(deadlineAt: string | null): void {
    const deadlineMs = deadlineAt ? Date.parse(deadlineAt) : Number.NaN;
    if (!Number.isFinite(deadlineMs)) {
      this.clearRematchCountdown();
      return;
    }

    const countdownKey = deadlineAt ?? '';
    if (this.rematchCountdownKey === countdownKey && this.rematchCountdownDeadlineMs !== null) {
      this.updateRematchCountdown();
      return;
    }

    this.rematchCountdownKey = countdownKey;
    this.rematchCountdownDeadlineMs = deadlineMs;
    this.startRematchCountdownTimer();
    this.updateRematchCountdown();
  }

  private startRematchCountdownTimer(): void {
    if (this.rematchCountdownTimer !== null) {
      return;
    }

    this.rematchCountdownTimer = window.setInterval(() => this.updateRematchCountdown(), 1000);
  }

  private updateRematchCountdown(): void {
    if (this.rematchCountdownDeadlineMs === null) {
      return;
    }
    const seconds = Math.max(0, Math.ceil((this.rematchCountdownDeadlineMs - Date.now()) / 1000));
    this.rematchCountdownSeconds.set(seconds);
  }

  private async submitRematchVote(vote: GameRematchVote): Promise<void> {
    if (this.store.isPlaytest) {
      this.rematchModalOpen.set(false);
      if (vote === 'play_again') this.store.restartPlaytest();
      else await this.store.leaveTable();
      return;
    }
    if (this.rematchPending()) {
      return;
    }

    const gameId = this.store.gameId();
    if (!gameId) {
      return;
    }

    this.rematchPending.set(true);
    this.rematchToast.set(null);
    try {
      const response = await this.rematchVotes.submit(gameId, vote);
      if (response.controlPlane) {
        this.store.applyControlPlaneAcknowledgement(response.controlPlane);
        this.rematchVotes.acceptControlPlane(
          gameId,
          this.store.currentPlayer()?.id ?? null,
          response.controlPlane,
        );
      }
      if (vote === 'leave_room') {
        this.rematchModalOpen.set(false);
        await this.router.navigate(['/rooms']);
        return;
      }
      if (response.status === 'room_ready' && response.room) {
        this.rematchModalOpen.set(false);
        await this.router.navigate(['/rooms', response.room.id, 'waiting']);
        return;
      }
      if (response.status === 'left' || response.status === 'room_deleted') {
        this.rematchModalOpen.set(false);
        await this.router.navigate(['/rooms']);
        return;
      }
      if (response.status === 'waiting_for_game_end') {
        this.rematchModalOpen.set(false);
        this.showRematchToast(
          response.message ?? this.translateText('game.gameRematchModal.waitForGameEnd'),
        );
      }
    } catch (error) {
      const controlPlane = this.rematchVotes.controlPlaneFromError(error);
      if (controlPlane) {
        this.store.applyControlPlaneAcknowledgement(controlPlane);
        this.rematchVotes.acceptControlPlane(
          gameId,
          this.store.currentPlayer()?.id ?? null,
          controlPlane,
        );
      }
      this.showRematchToast(this.rematchErrorMessage(error));
    } finally {
      this.rematchPending.set(false);
    }
  }

  private showRematchToast(message: string): void {
    this.clearRematchToastTimer();
    this.rematchToast.set(message);
    this.rematchToastTimer = window.setTimeout(() => {
      if (this.rematchToast() === message) {
        this.rematchToast.set(null);
      }
      this.rematchToastTimer = null;
    }, 3000);
  }

  private rematchErrorMessage(error: unknown): string {
    if (typeof error === 'object' && error !== null && 'error' in error) {
      const response = (error as { error?: { error?: string; detail?: string } }).error;
      return response?.error ?? response?.detail ?? 'errors.runtime.no-se-pudo-aplicar-la-accion';
    }

    return 'errors.runtime.no-se-pudo-aplicar-la-accion';
  }

  private clearRematchToastTimer(): void {
    if (this.rematchToastTimer === null) {
      return;
    }

    window.clearTimeout(this.rematchToastTimer);
    this.rematchToastTimer = null;
  }

  private clearRematchCountdown(): void {
    if (this.rematchCountdownTimer !== null) {
      window.clearInterval(this.rematchCountdownTimer);
      this.rematchCountdownTimer = null;
    }

    this.rematchCountdownDeadlineMs = null;
    this.rematchCountdownKey = '';
    this.rematchCountdownSeconds.set(null);
  }
}
