import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { ChangeDetectionStrategy, Component, ElementRef, OnChanges, OnDestroy, computed, inject, input, signal } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { GameCardDungeonMarker, GameCardInstance } from '../../../../../core/models/game.model';
import { CardPreviewAttachmentInfo, CardPreviewCardStateInfo, CardPreviewSourceRect } from '../../models/card-preview.model';
import { CardMarkerRailComponent } from '../game-card-view/card-marker-rail/card-marker-rail.component';
import { DungeonLocationPinComponent } from '../dungeon-location-pin/dungeon-location-pin.component';
import { TooltipComponent } from '../../../../../shared/ui/tooltip/tooltip.component';
import { BattleCounterComponent } from '../game-card-view/battle-counter/battle-counter.component';
import { LoyaltyCounterComponent } from '../game-card-view/loyalty-counter/loyalty-counter.component';
import { SagaCounterComponent } from '../game-card-view/saga-counter/saga-counter.component';
import { dungeonMarkerForCard } from '../../utils/dungeon-marker';
import { isLandscapeCardFace } from '../../../../../shared/utils/card-reading-orientation';
import { PreloadCardAlternateFaceDirective } from '../../../../../shared/directives/preload-card-alternate-face.directive';
import { GameScheduledImageDirective } from '../../directives/game-scheduled-image.directive';

interface BattlefieldRect {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
  readonly width: number;
  readonly height: number;
}

interface PreviewStyle {
  readonly left: number;
  readonly top: number;
  readonly width: number;
  readonly height: number;
}

interface PreviewVisualStyle {
  readonly width: number;
  readonly height: number;
}

interface CollisionRect {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

type CardPreviewMode = 'vertical' | 'horizontal';

const PREVIEW_WIDTH = 288;
const PREVIEW_WITH_ATTACHMENTS_WIDTH = 270;
const PREVIEW_GAP = 14;
const PREVIEW_MARGIN = 12;
const PREVIEW_ASPECT_RATIO = 1.397;
const DETAIL_INFO_ESTIMATED_HEIGHT = 104;

@Component({
  selector: 'app-card-preview-overlay',
  imports: [
    RuntimeTranslatePipe,
    LucideAngularModule,
    CardMarkerRailComponent,
    DungeonLocationPinComponent,
    BattleCounterComponent,
    LoyaltyCounterComponent,
    SagaCounterComponent,
    TooltipComponent,
    GameScheduledImageDirective,
    PreloadCardAlternateFaceDirective,
  ],
  templateUrl: './card-preview-overlay.component.html',
  styleUrl: './card-preview-overlay.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CardPreviewOverlayComponent implements OnChanges, OnDestroy {
  private readonly element = inject<ElementRef<HTMLElement>>(ElementRef);
  readonly card = input.required<GameCardInstance>();
  readonly image = input.required<string | null>();
  readonly dungeonMarkerOverride = input<GameCardDungeonMarker | null>(null);
  readonly sourceRect = input<CardPreviewSourceRect | null>(null);
  readonly avoidRect = input<CollisionRect | null>(null);
  readonly battlefieldRect = input.required<BattlefieldRect>();
  readonly useViewportPosition = input(false);
  readonly attachmentInfo = input<CardPreviewAttachmentInfo | null>(null);
  readonly cardStateInfo = input<CardPreviewCardStateInfo | null>(null);
  readonly revealLabel = input<string | null>(null);
  readonly showFaceDownPill = input(false);
  readonly hasAttachmentDetails = computed(() => {
    const info = this.attachmentInfo();

    return info !== null && (info.attachedTo !== null || info.attachedCards.length > 0);
  });
  readonly hasDetailInfo = computed(() =>
    this.attachmentInfo() !== null || this.cardStateInfo() !== null || this.revealLabel() !== null || this.showFaceDownPill(),
  );
  readonly dungeonMarker = computed(() => this.dungeonMarkerOverride() ?? dungeonMarkerForCard(this.card()));
  readonly faceFlipAnimating = signal(false);
  readonly battlePreviewRotated = computed(() => {
    const card = this.card();
    return !card.faceDown && isLandscapeCardFace(card, card.activeFaceIndex ?? 0);
  });
  readonly previewMode = computed<CardPreviewMode>(() => (this.battlePreviewRotated() ? 'horizontal' : 'vertical'));

  readonly previewStyle = computed(() => this.computePreviewStyle());
  readonly previewVisualStyle = computed(() => this.computePreviewVisualStyle());
  readonly dungeonPinSize = computed(() => {
    const width = this.previewVisualStyle().width;

    return `${Math.round(Math.max(34, Math.min(58, width * 0.19)))}px`;
  });

  private previousFaceInstanceId: string | null = null;
  private previousActiveFaceIndex: number | null = null;
  private faceFlipTimer: number | null = null;
  private readonly faceFlipAnimationMs = 620;

  ngOnChanges(): void {
    this.syncFaceFlipAnimation();
  }

  ngOnDestroy(): void {
    this.clearFaceFlipTimer();
  }

  private computePreviewStyle(): PreviewStyle {
    const visualStyle = this.computePreviewVisualStyle();
    const field = this.previewBounds();
    const hasDetailInfo = this.hasDetailInfo();
    const width = visualStyle.width;
    const height = visualStyle.height + (hasDetailInfo ? DETAIL_INFO_ESTIMATED_HEIGHT : 0);

    if (this.useViewportPosition()) {
      return this.computeViewportPreviewStyle(field, width, height);
    }

    const defaultLeft = field.right - width - PREVIEW_MARGIN;
    const left = clamp(defaultLeft, field.left + PREVIEW_MARGIN, field.right - width - PREVIEW_MARGIN);
    const centeredTop = field.top + (field.height - height) / 2;
    const defaultTop = clamp(centeredTop, field.top + PREVIEW_MARGIN, field.bottom - height - PREVIEW_MARGIN);
    const candidate = { left, top: defaultTop, right: left + width, bottom: defaultTop + height };
    const obstacles = [this.sourceRect(), this.avoidRect()].filter((rect): rect is CollisionRect => rect !== null);
    const obstacle = this.firstOverlappingObstacle(candidate, obstacles);

    if (!obstacle) {
      return { left, top: defaultTop, width, height };
    }

    for (const rect of obstacles) {
      const belowTop = rect.bottom + PREVIEW_GAP;
      if (belowTop + height <= field.bottom - PREVIEW_MARGIN && !this.overlapsAny(styleRect(left, belowTop, width, height), obstacles)) {
        return { left, top: belowTop, width, height };
      }
    }

    for (const rect of obstacles) {
      const aboveTop = rect.top - height - PREVIEW_GAP;
      if (aboveTop >= field.top + PREVIEW_MARGIN && !this.overlapsAny(styleRect(left, aboveTop, width, height), obstacles)) {
        return { left, top: aboveTop, width, height };
      }
    }

    const aboveTop = obstacle.top - height - PREVIEW_GAP;
    return {
      left,
      top: clamp(aboveTop, field.top + PREVIEW_MARGIN, field.bottom - height - PREVIEW_MARGIN),
      width,
      height,
    };
  }

  private computePreviewVisualStyle(): PreviewVisualStyle {
    const field = this.previewBounds();
    const maxWidth = this.hasDetailInfo() ? PREVIEW_WITH_ATTACHMENTS_WIDTH : PREVIEW_WIDTH;
    const verticalWidth = Math.min(maxWidth, Math.max(160, field.width - PREVIEW_MARGIN * 2));
    const verticalHeight = verticalWidth * PREVIEW_ASPECT_RATIO;

    return this.previewMode() === 'horizontal'
      ? { width: verticalHeight, height: verticalWidth }
      : { width: verticalWidth, height: verticalHeight };
  }

  private computeViewportPreviewStyle(field: BattlefieldRect, width: number, height: number): PreviewStyle {
    const left = clamp(
      field.right - width - PREVIEW_MARGIN,
      field.left + PREVIEW_MARGIN,
      field.right - width - PREVIEW_MARGIN,
    );
    const centeredTop = field.top + (field.height - height) / 2;
    const defaultTop = clamp(centeredTop, field.top + PREVIEW_MARGIN, field.bottom - height - PREVIEW_MARGIN);
    const sourceRect = this.sourceRect();

    if (!sourceRect) {
      return { left, top: defaultTop, width, height };
    }

    const center = defaultTop + height / 2;
    const preferredTop = sourceRect.top >= center
      ? sourceRect.top - height - PREVIEW_GAP
      : sourceRect.bottom + PREVIEW_GAP;
    const top = clamp(preferredTop, field.top + PREVIEW_MARGIN, field.bottom - height - PREVIEW_MARGIN);
    const candidate = styleRect(left, top, width, height);
    const avoidRect = this.avoidRect();

    if (!avoidRect || !rectsOverlap(candidate, avoidRect)) {
      return { left, top, width, height };
    }

    const alternateTop = sourceRect.top >= center
      ? sourceRect.bottom + PREVIEW_GAP
      : sourceRect.top - height - PREVIEW_GAP;
    const clampedAlternateTop = clamp(
      alternateTop,
      field.top + PREVIEW_MARGIN,
      field.bottom - height - PREVIEW_MARGIN,
    );
    const alternate = styleRect(left, clampedAlternateTop, width, height);

    return !rectsOverlap(alternate, avoidRect)
      ? { left, top: clampedAlternateTop, width, height }
      : { left, top, width, height };
  }

  private previewBounds(): BattlefieldRect {
    const battlefieldRect = this.battlefieldRect();
    const viewport = this.element.nativeElement.ownerDocument.defaultView;

    if (!this.useViewportPosition() || !viewport) {
      return battlefieldRect;
    }

    const width = viewport.innerWidth;
    const height = viewport.innerHeight;

    return width > 0 && height > 0
      ? { left: 0, top: 0, right: width, bottom: height, width, height }
      : battlefieldRect;
  }

  private firstOverlappingObstacle(
    candidate: CollisionRect,
    obstacles: readonly CollisionRect[],
  ): CollisionRect | null {
    return obstacles.find((obstacle) => rectsOverlap(candidate, obstacle)) ?? null;
  }

  private overlapsAny(candidate: CollisionRect, obstacles: readonly CollisionRect[]): boolean {
    return obstacles.some((obstacle) => rectsOverlap(candidate, obstacle));
  }

  private syncFaceFlipAnimation(): void {
    const currentCard = this.card();
    const activeFaceIndex = currentCard.activeFaceIndex ?? 0;
    const isSameCard = this.previousFaceInstanceId === currentCard.instanceId;
    const faceChanged = isSameCard
      && this.previousActiveFaceIndex !== null
      && this.previousActiveFaceIndex !== activeFaceIndex;

    if (faceChanged) {
      this.startFaceFlipAnimation();
    }

    this.previousFaceInstanceId = currentCard.instanceId;
    this.previousActiveFaceIndex = activeFaceIndex;
  }

  private startFaceFlipAnimation(): void {
    this.clearFaceFlipTimer();
    this.faceFlipAnimating.set(true);
    this.faceFlipTimer = window.setTimeout(() => {
      this.faceFlipAnimating.set(false);
      this.faceFlipTimer = null;
    }, this.faceFlipAnimationMs);
  }

  private clearFaceFlipTimer(): void {
    if (this.faceFlipTimer !== null) {
      window.clearTimeout(this.faceFlipTimer);
      this.faceFlipTimer = null;
    }
    this.faceFlipAnimating.set(false);
  }
}

function styleRect(left: number, top: number, width: number, height: number): CollisionRect {
  return {
    left,
    top,
    right: left + width,
    bottom: top + height,
  };
}

function rectsOverlap(
  a: { left: number; top: number; right: number; bottom: number },
  b: { left: number; top: number; right: number; bottom: number },
): boolean {
  return a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;
}

function clamp(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, value));
}
