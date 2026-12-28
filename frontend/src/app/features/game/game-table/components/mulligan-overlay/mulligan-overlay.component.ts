import {
  AfterViewChecked,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  NgZone,
  OnDestroy,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import {
  BottomOrderMode,
  GameCardInstance,
  GameMulliganConfig,
  GamePhase,
  GamePlayerMulliganState,
  MulliganPlayerStatus,
  MulliganRule,
} from '../../../../../core/models/game.model';
import { GameplayErrorPayload, GameplayMulliganPublicPlayerState } from '../../../../../core/models/game-realtime.model';
import { GameCardViewComponent } from '../game-card-view/game-card-view.component';
import { MulliganOverlayAnimations } from './mulligan-overlay.animations';
import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { CzButtonDirective } from '../../../../../shared/ui/button/button.directive';
import { CloseButtonComponent } from '../../../../../shared/ui/close-button/close-button.component';
import { activeCardFaceIndex, canShowAlternateFaceToggle, nextCardFaceIndex } from '../../utils/double-faced-card';
import { calculateMulliganState } from '../../utils/mulligan-rules';

type ScryDestination = 'TOP' | 'BOTTOM';
type MulliganStatusCandidate = MulliganPlayerStatus | string | null | undefined;

interface MulliganRuleDescriptionLine {
  readonly key: string;
}

@Component({
  selector: 'app-mulligan-overlay',
  imports: [GameCardViewComponent, LucideAngularModule, RuntimeTranslatePipe, CzButtonDirective, CloseButtonComponent],
  templateUrl: './mulligan-overlay.component.html',
  styleUrl: './mulligan-overlay.component.scss',
  host: { '[class.playtest]': 'playtest()' },
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MulliganOverlayComponent implements AfterViewChecked, OnDestroy {
  readonly playtest = input(false);
  readonly gamePhase = input<GamePhase | null>(null);
  readonly config = input<GameMulliganConfig | null>(null);
  readonly currentPlayerId = input<string | null>(null);
  readonly currentMulligan = input<GamePlayerMulliganState | null>(null);
  readonly hand = input<readonly GameCardInstance[]>([]);
  readonly publicPlayers = input<readonly GameplayMulliganPublicPlayerState[]>([]);
  readonly pending = input(false);
  readonly error = input<GameplayErrorPayload | null>(null);
  readonly ownerBackgroundImage = input<string | null>(null);
  readonly cardImage = input.required<(card: GameCardInstance) => string | null>();

  readonly take = output<void>();
  readonly keep = output<readonly string[]>();
  readonly scryConfirmed = output<ScryDestination>();

  readonly dismissed = signal(false);
  readonly selectedBottomIds = signal<readonly string[]>([]);
  readonly facePreviewIndexes = signal<Readonly<Record<string, number>>>({});
  readonly effectiveSelectedBottomIds = computed(() =>
    this.mustBottomEntireHand()
      ? this.hand().map((card) => card.instanceId)
      : this.selectedBottomIds(),
  );
  readonly selectedBottomIdSet = computed(() => new Set(this.effectiveSelectedBottomIds()));
  readonly isOpen = computed(() => this.gamePhase() === 'MULLIGAN' && !this.dismissed());
  readonly rule = computed<MulliganRule>(() => this.config()?.rule ?? this.currentMulligan()?.rule ?? 'LONDON');
  readonly bottomOrderMode = computed<BottomOrderMode>(() => this.currentMulligan()?.bottomOrderMode ?? 'NONE');
  readonly status = computed<MulliganPlayerStatus>(() => this.normalizeStatus(this.currentMulligan()?.status));
  readonly bottomSelectionCount = computed(() => this.currentMulligan()?.bottomSelectionCount ?? 0);
  readonly canTakeAnotherMulligan = computed(() => {
    const mulligan = this.currentMulligan();
    // Runtime patches provide the effective count but may omit the derived availability flag.
    const allowedByRule = calculateMulliganState({
      rule: this.rule(),
      firstMulliganFree: false,
      mulligansTaken: mulligan?.effectiveMulligans ?? 0,
    }).canTakeAnotherMulligan;

    return mulligan?.canTakeAnotherMulligan !== false && allowedByRule;
  });
  readonly mulliganLimitReached = computed(() =>
    this.status() === 'DECIDING' && !this.canTakeAnotherMulligan(),
  );
  readonly mustBottomEntireHand = computed(() => {
    const bottomSelectionCount = this.bottomSelectionCount();
    const handLength = this.hand().length;
    const drawCount = this.currentMulligan()?.drawCount ?? handLength;

    return bottomSelectionCount > 0
      && handLength > 0
      && bottomSelectionCount === handLength
      && bottomSelectionCount === drawCount;
  });
  readonly selectedCountParams = computed(() => ({
    selected: this.effectiveSelectedBottomIds().length,
    total: this.bottomSelectionCount(),
  }));
  readonly acceptDisabled = computed(() => {
    const bottomSelectionCount = this.bottomSelectionCount();

    return this.pending()
      || !this.canSubmitBottomSelection()
      || (bottomSelectionCount > 0 && this.effectiveSelectedBottomIds().length !== bottomSelectionCount);
  });
  readonly takeDisabled = computed(() =>
    this.pending()
      || this.status() !== 'DECIDING'
      || !this.canTakeAnotherMulligan(),
  );
  readonly keepActionLabelKey = computed(() =>
    this.bottomSelectionCount() > 0
      ? 'game.mulliganOverlay.actions.keepWithBottom'
      : 'game.mulliganOverlay.actions.keepHand',
  );
  readonly firstMulliganFreeLabelKey = computed<string | null>(() => {
    const mulligan = this.currentMulligan();
    const firstMulliganFree = this.config()?.firstMulliganFree ?? mulligan?.firstMulliganFree;

    if (typeof firstMulliganFree === 'boolean') {
      return firstMulliganFree
        ? 'shared.text.firstMulliganIsFree'
        : 'shared.text.firstMulliganIsNotFree';
    }

    if (!mulligan || mulligan.mulligansTaken <= 0) {
      return null;
    }

    return mulligan.mulligansTaken > mulligan.effectiveMulligans
      ? 'shared.text.firstMulliganIsFree'
      : 'shared.text.firstMulliganIsNotFree';
  });
  readonly otherPlayers = computed(() => {
    const currentPlayerId = this.currentPlayerId();

    return this.publicPlayers().filter((player) => player.playerId !== currentPlayerId);
  });
  readonly ruleDescriptionKey = computed(() => this.descriptionKeyForRule(this.rule()));
  readonly ruleDescription = computed<readonly MulliganRuleDescriptionLine[]>(() => [{ key: this.ruleDescriptionKey() }]);
  readonly scryCard = computed(() => this.currentMulligan()?.scryCard ?? null);
  readonly ownerBackgroundImageCss = computed(() => {
    const image = this.ownerBackgroundImage()?.trim();

    return image ? `url("${image}")` : 'none';
  });

  private readonly animations = new MulliganOverlayAnimations(
    inject<ElementRef<HTMLElement>>(ElementRef),
    inject(NgZone),
  );

  constructor() {
    effect(() => {
      if (this.gamePhase() !== 'MULLIGAN' && this.dismissed()) {
        this.dismissed.set(false);
      }

      const validHandIds = new Set(this.hand().map((card) => card.instanceId));
      const scryCard = this.scryCard();
      if (scryCard) {
        validHandIds.add(scryCard.instanceId);
      }
      const bottomSelectionCount = this.bottomSelectionCount();
      const validSelection = this.selectedBottomIds()
        .filter((instanceId) => validHandIds.has(instanceId))
        .slice(0, bottomSelectionCount);
      const validFacePreviewIndexes = Object.fromEntries(
        Object.entries(this.facePreviewIndexes()).filter(([instanceId]) => validHandIds.has(instanceId)),
      );

      if (!this.canSubmitBottomSelection() || bottomSelectionCount === 0) {
        if (this.selectedBottomIds().length > 0) {
          this.selectedBottomIds.set([]);
        }
      } else if (!sameStringArray(validSelection, this.selectedBottomIds())) {
        this.selectedBottomIds.set(validSelection);
      }

      if (!sameNumberRecord(validFacePreviewIndexes, this.facePreviewIndexes())) {
        this.facePreviewIndexes.set(validFacePreviewIndexes);
      }
    });
  }

  ngAfterViewChecked(): void {
    if (!this.isOpen()) {
      this.facePreviewIndexes.set({});
      this.animations.resetTransientState();
      return;
    }

    this.animations.syncHand(this.status() === 'DECIDING' ? this.handAnimationKey() : '');
  }

  ngOnDestroy(): void {
    this.animations.destroy();
  }

  ruleLabelKey(rule: MulliganRule = this.rule()): string {
    const labels: Record<MulliganRule, string> = {
      LONDON: 'shared.text.london',
      VANCOUVER: 'shared.text.vancouver',
      PARIS: 'shared.text.paris',
      GENEROUS: 'shared.text.generous',
    };

    return labels[rule];
  }

  statusLabelKey(status: MulliganStatusCandidate): string {
    const labels: Record<MulliganPlayerStatus, string> = {
      DECIDING: 'game.mulliganOverlay.status.deciding',
      SCRYING: 'game.mulliganOverlay.status.scrying',
      READY: 'game.mulliganOverlay.status.ready',
    };

    return labels[this.normalizeStatus(status)];
  }

  normalizedStatus(status: MulliganStatusCandidate): MulliganPlayerStatus {
    return this.normalizeStatus(status);
  }

  selectedCard(card: GameCardInstance): boolean {
    return this.selectedBottomIdSet().has(card.instanceId);
  }

  bottomCardActionLabelKey(card: GameCardInstance): string {
    return this.selectedCard(card)
      ? 'game.mulliganOverlay.actions.removeFromBottom'
      : 'game.mulliganOverlay.actions.putOnBottom';
  }

  bottomCardActionDisabled(card: GameCardInstance): boolean {
    return this.pending()
      || this.mustBottomEntireHand()
      || !this.canSelectBottomCards()
      || (!this.selectedCard(card) && this.effectiveSelectedBottomIds().length >= this.bottomSelectionCount());
  }

  toggleBottomSelection(event: MouseEvent, card: GameCardInstance): void {
    event.preventDefault();
    event.stopPropagation();

    this.toggleBottomCard(card);
  }

  toggleBottomSelectionFromButton(event: MouseEvent, card: GameCardInstance): void {
    event.preventDefault();
    event.stopPropagation();

    this.toggleBottomCard(card);
  }

  takeMulligan(): void {
    if (this.pending() || this.status() !== 'DECIDING' || !this.canTakeAnotherMulligan()) {
      return;
    }

    this.selectedBottomIds.set([]);
    this.facePreviewIndexes.set({});
    this.animations.animateHandExit();
    this.take.emit();
  }

  acceptMulligan(): void {
    if (this.acceptDisabled() || !this.canSubmitBottomSelection()) {
      return;
    }

    const selectedBottomIds = this.bottomSelectionCount() > 0 ? this.effectiveSelectedBottomIds() : [];
    if (selectedBottomIds.length > 0) {
      this.animations.animateSelectedCardsToLibrary(selectedBottomIds, this.rule());
    }

    this.keep.emit(selectedBottomIds);
  }

  confirmScry(destination: ScryDestination): void {
    if (this.pending() || this.status() !== 'SCRYING') {
      return;
    }

    this.scryConfirmed.emit(destination);
  }

  dismiss(): void {
    if (this.canKeepInitialHandOnDismiss()) {
      this.keep.emit([]);
    }

    this.dismissed.set(true);
  }

  stopCardClick(event: MouseEvent): void {
    event.preventDefault();
    event.stopPropagation();
  }

  previewCard(card: GameCardInstance): GameCardInstance {
    const faceIndex = this.facePreviewIndexes()[card.instanceId];

    return faceIndex === undefined ? card : { ...card, activeFaceIndex: faceIndex };
  }

  canShowFaceToggle(card: GameCardInstance): boolean {
    return card.hidden !== true
      && card.faceDown !== true
      && canShowAlternateFaceToggle(card);
  }

  lookAtOtherFace(event: Event, card: GameCardInstance): void {
    this.stopFaceToggleEvent(event);
    const nextFaceIndex = nextCardFaceIndex(card, this.facePreviewIndexes()[card.instanceId] ?? activeCardFaceIndex(card));
    if (nextFaceIndex === null) {
      return;
    }

    this.facePreviewIndexes.update((indexes) => ({ ...indexes, [card.instanceId]: nextFaceIndex }));
    this.animations.animateFaceFlip(card.instanceId);
  }

  resetFacePreview(card: GameCardInstance): void {
    if (this.facePreviewIndexes()[card.instanceId] === undefined) {
      return;
    }

    this.facePreviewIndexes.update((indexes) => {
      const { [card.instanceId]: _removed, ...rest } = indexes;

      return rest;
    });
    this.animations.animateFaceFlip(card.instanceId);
  }

  stopFaceToggleEvent(event: Event): void {
    event.preventDefault();
    event.stopPropagation();
  }

  stopFaceTogglePointer(event: PointerEvent): void {
    event.stopPropagation();
    if (event.button === 0) {
      event.preventDefault();
    }
  }

  private canSelectBottomCards(): boolean {
    return this.canSubmitBottomSelection()
      && !this.mustBottomEntireHand()
      && this.bottomSelectionCount() > 0
      && (this.rule() === 'LONDON' || this.rule() === 'GENEROUS');
  }

  private canSubmitBottomSelection(): boolean {
    return this.status() === 'DECIDING';
  }

  private canKeepInitialHandOnDismiss(): boolean {
    return !this.pending()
      && this.status() === 'DECIDING'
      && this.bottomSelectionCount() === 0
      && this.currentMulligan()?.mulligansTaken === 0;
  }

  private toggleBottomCard(card: GameCardInstance): void {
    if (this.pending() || !this.canSelectBottomCards() || this.mustBottomEntireHand()) {
      return;
    }

    const selected = this.effectiveSelectedBottomIds();
    if (selected.includes(card.instanceId)) {
      this.selectedBottomIds.set(selected.filter((instanceId) => instanceId !== card.instanceId));
      return;
    }

    if (selected.length >= this.bottomSelectionCount()) {
      return;
    }

    this.selectedBottomIds.set([...selected, card.instanceId]);
  }

  private handAnimationKey(): string {
    return this.hand().map((card) => card.instanceId).join('|');
  }

  private descriptionKeyForRule(rule: MulliganRule): string {
    return `shared.text.mulliganDescriptions.${rule.toLowerCase()}`;
  }

  private normalizeStatus(status: MulliganStatusCandidate): MulliganPlayerStatus {
    return status === 'SCRYING' || status === 'READY' ? status : 'DECIDING';
  }
}

function sameStringArray(left: readonly string[], right: readonly string[]): boolean {
  return left.length === right.length && left.every((value, index) => value === right[index]);
}

function sameNumberRecord(left: Readonly<Record<string, number>>, right: Readonly<Record<string, number>>): boolean {
  const leftEntries = Object.entries(left);

  return leftEntries.length === Object.keys(right).length
    && leftEntries.every(([key, value]) => right[key] === value);
}
