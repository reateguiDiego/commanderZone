import { User } from './user.model';
import { CardFace, CardImageUris } from './card.model';

export type GameZoneName = 'library' | 'hand' | 'battlefield' | 'graveyard' | 'exile' | 'command';
export type GameSpecialEntityTemplate = 'monarch' | 'initiative' | 'citys_blessing' | 'day_night' | 'the_ring' | 'emblem' | 'dungeon';
export type GameSpecialEntityScope = 'global' | 'player';
export type GameCardStatValue = number | string | null;
export type GamePowerToughnessValue = GameCardStatValue;
export interface GameCardFaceRuntimeStats {
  defaultPower: GamePowerToughnessValue;
  defaultToughness: GamePowerToughnessValue;
  defaultLoyalty: GameCardStatValue;
  defaultDefense: GameCardStatValue;
  power: GamePowerToughnessValue;
  toughness: GamePowerToughnessValue;
  loyalty: GameCardStatValue;
  defense: GameCardStatValue;
  saga: number | null;
}
export type GamePhase = 'MULLIGAN' | 'PLAYING' | 'FINISHED';
export type MulliganRule = 'LONDON' | 'VANCOUVER' | 'PARIS' | 'GENEROUS';
export type BottomOrderMode = 'NONE' | 'PLAYER_CHOSEN_ORDER' | 'RANDOM_SERVER_SIDE';
export type MulliganPlayerStatus = 'DECIDING' | 'SCRYING' | 'READY';
export interface GameCardPixelPosition {
  x: number;
  y: number;
  unit?: undefined;
}

export interface GameCardRatioPosition {
  x: number;
  y: number;
  unit: 'ratio';
}

export type GameCardPosition = GameCardPixelPosition | GameCardRatioPosition;

export interface GameCardDungeonMarker {
  x: number;
  y: number;
}

export type GameCommandType =
  | 'game.concede'
  | 'chat.message'
  | 'chat.reaction.toggled'
  | 'dice.rolled'
  | 'life.changed'
  | 'commander.damage.changed'
  | 'counter.changed'
  | 'card.counter.changed'
  | 'card.power_toughness.changed'
  | 'card.moved'
  | 'cards.moved'
  | 'card.tapped'
  | 'card.position.changed'
  | 'card.dungeon_marker.changed'
  | 'cards.position.changed'
  | 'card.face_down.changed'
  | 'card.face_down.inspected'
  | 'card.face.changed'
  | 'card.revealed'
  | 'card.token.created'
  | 'card.token_copy.created'
  | 'card.controller.changed'
  | 'turn.changed'
  | 'battlefield.untap_all'
  | 'zone.changed'
  | 'zone.move_all'
  | 'zone.random_card.selected'
  | 'library.draw'
  | 'library.draw_many'
  | 'library.shuffle'
  | 'library.move_top'
  | 'library.play_top_face_down'
  | 'library.reveal_top'
  | 'library.reveal'
  | 'library.view'
  | 'library.play_top_revealed'
  | 'library.reorder_top'
  | 'stack.card_added'
  | 'stack.item_removed'
  | 'arrow.created'
  | 'arrow.removed'
  | 'attachment.created'
  | 'attachment.removed'
  | 'battlefield_stack.created'
  | 'battlefield_stack.removed'
  | 'helper.created'
  | 'helper.updated'
  | 'helper.removed'
  | 'disconnect.vote';

export interface GameCardInstance {
  instanceId: string;
  ownerId?: string;
  controllerId?: string;
  scryfallId?: string;
  name: string;
  imageUris?: Record<string, string>;
  cardFaces?: CardFace[];
  /** Mutable statistics for each face in post-face-runtime snapshots only. */
  faceRuntimeStats?: GameCardFaceRuntimeStats[];
  hasRulings?: boolean;
  typeLine?: string | null;
  layout?: string | null;
  manaCost?: string | null;
  oracleText?: string | null;
  colorIdentity?: string[];
  power?: GamePowerToughnessValue;
  toughness?: GamePowerToughnessValue;
  loyalty?: GameCardStatValue;
  defense?: GameCardStatValue;
  saga?: number | null;
  defaultPower?: GamePowerToughnessValue;
  defaultToughness?: GamePowerToughnessValue;
  defaultLoyalty?: GameCardStatValue;
  defaultDefense?: GameCardStatValue;
  tapped: boolean;
  faceDown?: boolean;
  activeFaceIndex?: number;
  hidden?: boolean;
  /** Static metadata is being resolved after a realtime patch has been rendered. */
  staticCardPending?: boolean;
  revealedTo?: string[];
  revealMarker?: boolean;
  position?: GameCardPosition;
  dungeonMarker?: GameCardDungeonMarker | null;
  rotation?: number;
  counters?: Record<string, number>;
  zone?: GameZoneName;
  isToken?: boolean;
  isTokenCopy?: boolean;
  isCommander?: boolean;
}

export interface GameCompactCardRef {
  instanceId: string;
  cardKey?: string | null;
  printId?: string | null;
  cardVersion?: string | null;
  language?: string | null;
  viewerVisibility?: string | null;
  name?: string | null;
  hidden?: boolean;
  tapped?: boolean;
  zone?: GameZoneName;
}

export type GameZones = Record<GameZoneName, GameCardInstance[]>;
export type GameZoneCounts = Record<GameZoneName, number>;

export interface GameMulliganConfig {
  rule: MulliganRule;
  firstMulliganFree: boolean;
}

export interface GamePlayerMulliganState {
  rule?: MulliganRule;
  firstMulliganFree?: boolean;
  mulligansTaken: number;
  effectiveMulligans: number;
  drawCount?: number;
  bottomSelectionCount?: number;
  finalHandSize?: number;
  needsBottomSelection?: boolean;
  bottomOrderMode?: BottomOrderMode;
  needsScryAfterKeep?: boolean;
  canTakeAnotherMulligan?: boolean;
  status: MulliganPlayerStatus;
  ready: boolean;
  handCount?: number;
  scryCard?: GameCardInstance;
}

export interface GamePlayerState {
  user: User;
  isOnline?: boolean;
  status?: 'active' | 'conceded';
  concededAt?: string | null;
  deckName?: string | null;
  colorIdentity?: string[];
  backgroundName?: string;
  sleevesName?: string;
  playTopLibraryRevealed?: boolean;
  topLibraryRevealMarker?: boolean;
  topLibraryRevealedTo?: string[];
  revealedLibraryTo?: string[];
  /** Local render revision, advanced by a confirmed realtime library shuffle. */
  libraryShuffleRevision?: number;
  revealedHandIndexes?: number[];
  life: number;
  zones: GameZones;
  zoneCounts?: GameZoneCounts;
  handCount?: number;
  mulligan?: GamePlayerMulliganState;
  commanderDamage: Record<string, number>;
  counters: Record<string, number>;
}

export interface GameTurn {
  activePlayerId: string | null;
  phase: string;
  number: number;
}

export type ChatReactionType = 'like' | 'dislike' | 'love' | 'laugh' | 'angry' | 'vomit' | 'cry';

export interface ChatReactionEntry {
  userId: string;
  displayName: string;
  createdAt: string;
}

export type ChatReactions = Partial<Record<ChatReactionType, ChatReactionEntry[]>>;

export interface ChatMessage {
  id?: string;
  userId: string;
  displayName: string;
  message: string;
  targetPlayerId?: string | null;
  targetDisplayName?: string | null;
  createdAt: string;
  reactions?: ChatReactions;
}

export interface GameLogSubject {
  kind: 'player';
  playerId: string;
}

export interface GameLogEntry {
  id: string;
  type: string;
  message?: string;
  version?: number;
  createdAt?: string;
  actorId?: string | null;
  displayName?: string | null;
  i18nKey?: string;
  params?: Record<string, unknown>;
  subject?: GameLogSubject;
  refs?: {
    players?: Record<string, {
      id: string;
      displayName: string;
    }>;
    cards?: Record<string, {
      instanceId?: string;
      cardKey?: string;
      cardRef?: string;
      name?: string;
      visibility: 'public' | 'private' | 'hidden';
    }>;
  };
  visibility?: 'public' | 'private' | 'group';
  cardNames?: string[];
  cardInstanceId?: string;
  cardPlayerId?: string;
  cardZone?: GameZoneName;
}

export interface GameStackItem {
  id: string;
  kind: string;
  card?: GameCardInstance;
  createdAt: string;
}

export interface GameArrow {
  id: string;
  ownerId?: string;
  fromInstanceId: string;
  toInstanceId: string;
  color: string;
  createdAt: string;
}

export interface GameAttachment {
  id: string;
  ownerId?: string;
  equipmentInstanceId: string;
  attachedToInstanceId: string;
  createdAt: string;
}

/**
 * A manual visual stack on a battlefield. Unlike an attachment, this has no
 * gameplay meaning; it only preserves the player's layout choice.
 */
export interface GameBattlefieldStack {
  id: string;
  ownerId?: string;
  stackedInstanceId: string;
  stackTopInstanceId: string;
  createdAt: string;
}

export interface GameSpecialEntityCardRef {
  scryfallId: string;
  name: string;
  imageUris?: CardImageUris;
  cardFaces?: CardFace[];
  typeLine?: string | null;
  oracleText?: string | null;
  layout?: string | null;
}

export interface GameSpecialEntity {
  id: string;
  template: GameSpecialEntityTemplate;
  scope: GameSpecialEntityScope;
  ownerPlayerId: string | null;
  card: GameSpecialEntityCardRef | null;
  state: Record<string, unknown>;
  createdAt: string;
}

export type GameRematchVote = 'play_again' | 'leave_room';

export interface GameRematchVoteState {
  playerId: string;
  displayName: string;
  vote: GameRematchVote;
  votedAt: string;
  /** Idempotency token for this player's last accepted control-plane vote. */
  clientActionId?: string | null;
}

export interface GameRematchState {
  votes: Record<string, GameRematchVoteState>;
  /** Server-authoritative lifecycle deadline. The browser only renders it. */
  deadlineAt?: string | null;
}

/**
 * Low-frequency room and lifecycle state published by Symfony/Mercure.
 * It intentionally has no gameplay stream version: the Go actor remains the
 * only writer of the versioned gameplay stream.
 */
export interface GameControlPlaneState {
  /**
   * Monotonic Symfony control-plane revision. It is deliberately independent
   * from the Go-owned gameplay event version.
   */
  controlPlaneRevision: number;
  status: string;
  winnerPlayerId: string | null;
  finishedAt: string | null;
  finishReason: string | null;
  allDisconnectedSince: string | null;
  nextLifecycleAt: string | null;
  ownerId: string | null;
  rematch: GameRematchState;
}

export type GameDisconnectVoteChoice = 'wait' | 'expel';
export type GameDisconnectVoteStatus = 'open' | 'resolved_wait' | 'resolved_expel' | 'cancelled';

export interface GameDisconnectVoteEntry {
  playerId: string;
  displayName: string;
  vote: GameDisconnectVoteChoice;
  votedAt: string;
}

export interface GameDisconnectVoteState {
  targetPlayerId: string | null;
  status: GameDisconnectVoteStatus;
  openedAt: string | null;
  deadlineAt: string | null;
  cooldownUntil: string | null;
  eligible?: string[];
  version?: number;
  votes: Record<string, GameDisconnectVoteEntry>;
}

export type GameDisconnectVotes = Record<string, GameDisconnectVoteState>;

export interface GameSnapshot {
  version: number;
  /** Enables per-face runtime stats for snapshots created after the feature rollout. */
  faceRuntimeStatsVersion?: 1;
  /** Low-frequency control-plane cursor, never a gameplay stream version. */
  controlPlaneRevision?: number;
  ownerId?: string;
  status?: string;
  winnerPlayerId?: string | null;
  finishedAt?: string | null;
  finishReason?: string | null;
  allDisconnectedSince?: string | null;
  nextLifecycleAt?: string | null;
  gamePhase?: GamePhase;
  mulligan?: GameMulliganConfig;
  players: Record<string, GamePlayerState>;
  turn: GameTurn;
  timer?: {
    mode: 'none' | 'turn';
    status: 'idle' | 'running' | 'paused';
    durationSeconds: number | null;
    remainingSeconds: number | null;
  };
  stack: GameStackItem[];
  arrows: GameArrow[];
  attachments?: GameAttachment[];
  battlefieldStacks?: GameBattlefieldStack[];
  specialEntities?: GameSpecialEntity[];
  chat: ChatMessage[];
  eventLog: GameLogEntry[];
  rematch?: GameRematchState;
  disconnectVotes?: GameDisconnectVotes;
  createdAt: string;
  updatedAt?: string;
  counters?: Record<string, Record<string, number>>;
}

export interface Game {
  id: string;
  status: 'active' | string;
  controlPlaneRevision?: number;
  /** Compact Symfony-owned lifecycle/rematch projection returned with bootstrap. */
  controlPlane?: GameControlPlaneState;
  winnerPlayerId?: string | null;
  finishedAt?: string | null;
  finishReason?: string | null;
  allDisconnectedSince?: string | null;
  nextLifecycleAt?: string | null;
  snapshot: GameSnapshot;
}

export interface GameEvent {
  id: string;
  type: GameCommandType | string;
  payload: Record<string, unknown>;
  createdBy: string | null;
  createdAt: string;
}

export interface GameCommand<TPayload extends Record<string, unknown> = Record<string, unknown>> {
  type: GameCommandType;
  payload: TPayload;
  clientActionId?: string;
}

export interface MercureGameEvent {
  gameId: string;
  event: GameEvent;
  version: number | null;
  /** Mirrors controlPlane.controlPlaneRevision for lightweight diagnostics. */
  controlPlaneRevision?: number | null;
  controlPlane?: GameControlPlaneState;
}

export interface GameZoneResponse {
  gameId: string;
  playerId: string;
  zone: GameZoneName;
  total: number;
  data: GameCardInstance[];
}

