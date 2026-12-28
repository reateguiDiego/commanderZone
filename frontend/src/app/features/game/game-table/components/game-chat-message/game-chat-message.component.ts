import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { RuntimeTranslatePipe } from '../../../../../core/localization/runtime-translate.pipe';
import { ChatMessage, ChatReactionType } from '../../../../../core/models/game.model';

export interface GameChatReactionOption {
  readonly type: ChatReactionType;
  readonly label: string;
  readonly emoji: string;
}

export interface GameChatReactionToggle {
  readonly event: MouseEvent;
  readonly message: ChatMessage;
  readonly reaction: ChatReactionType;
}

interface ReactionUsersTooltip {
  readonly users: string;
  readonly left: number;
  readonly top: number;
  readonly width: number;
}

interface ReactionOverlayPosition {
  readonly right: number;
  readonly top: number;
}

const REACTION_OVERLAY_PADDING = 8;
const REACTION_BUTTON_WIDTH_REM = 2.05;
const REACTION_OVERLAY_GAP_REM = 0.1;
const REACTION_OVERLAY_PADDING_REM = 0.18;
const REACTION_OVERLAY_HEIGHT_REM = 2.5;

@Component({
  selector: 'app-game-chat-message',
  imports: [RuntimeTranslatePipe],
  templateUrl: './game-chat-message.component.html',
  styleUrl: './game-chat-message.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GameChatMessageComponent {
  readonly message = input.required<ChatMessage>();
  readonly activityEntryId = input<string | null>(null);
  readonly isHighlighted = input(false);
  readonly isEvaporating = input(false);
  readonly playerColor = input.required<(playerId: string | null | undefined) => string>();
  readonly logTime = input.required<(createdAt: string) => string>();
  readonly canReact = input.required<(message: ChatMessage) => boolean>();
  readonly reactionOptions = input<readonly GameChatReactionOption[]>([]);
  readonly hasOwnReaction =
    input.required<(message: ChatMessage, reaction: ChatReactionType) => boolean>();
  readonly reactionCount =
    input.required<(message: ChatMessage, reaction: ChatReactionType) => number>();
  readonly reactionUsers =
    input.required<(message: ChatMessage, reaction: ChatReactionType) => string>();
  readonly hasAnyReaction = input.required<(message: ChatMessage) => boolean>();
  readonly shouldShowReactionUsers =
    input.required<(message: ChatMessage, reaction: ChatReactionType) => boolean>();
  readonly canReport = input<(message: ChatMessage) => boolean>(() => false);

  readonly reactionToggled = output<GameChatReactionToggle>();
  readonly reportRequested = output<ChatMessage>();
  protected readonly reactionOverlayDismissed = signal(false);
  protected readonly reactionOverlay = signal<ReactionOverlayPosition | null>(null);
  protected readonly reactionUsersTooltip = signal<ReactionUsersTooltip | null>(null);

  showReactionOverlay(event: MouseEvent): void {
    this.reactionOverlayDismissed.set(false);
    this.reactionUsersTooltip.set(null);
    this.positionReactionOverlay(event.currentTarget);
  }

  hideReactionOverlay(): void {
    this.reactionOverlay.set(null);
  }

  toggleReaction(event: MouseEvent, reaction: ChatReactionType): void {
    this.reactionOverlayDismissed.set(true);
    this.reactionOverlay.set(null);
    this.reactionUsersTooltip.set(null);
    this.reactionToggled.emit({ event, message: this.message(), reaction });
  }

  requestReport(event: MouseEvent): void {
    event.stopPropagation();
    this.reactionOverlay.set(null);
    this.reactionUsersTooltip.set(null);
    if (this.canReport()(this.message())) {
      this.reportRequested.emit(this.message());
    }
  }

  showReactionUsers(event: MouseEvent, reaction: ChatReactionType): void {
    if (!this.shouldShowReactionUsers()(this.message(), reaction)) {
      this.reactionUsersTooltip.set(null);
      return;
    }

    const target = this.eventElement(event.currentTarget);
    this.reactionOverlay.set(null);
    const messageBody = target?.closest<HTMLElement>('.chat-message-body');
    if (!target || !messageBody) {
      this.reactionUsersTooltip.set(null);
      return;
    }

    const viewportPadding = 12;
    const viewport = target.ownerDocument.defaultView ?? window;
    const bodyBounds = messageBody.getBoundingClientRect();
    const targetBounds = target.getBoundingClientRect();
    const fixedLayerBounds = this.fixedLayerBounds(target);
    const width = Math.min(
      Math.max(0, bodyBounds.width - 6.4),
      Math.max(0, viewport.innerWidth - viewportPadding * 2),
    );
    const left = Math.min(
      Math.max(viewportPadding, bodyBounds.left + 3.2),
      Math.max(viewportPadding, viewport.innerWidth - viewportPadding - width),
    );
    const below = targetBounds.bottom + 4.48;
    const tooltipHeight = (Number.parseFloat(viewport.getComputedStyle(target.ownerDocument.documentElement).fontSize) || 16) * 3;
    const top = this.isPopout(target) && below + tooltipHeight > viewport.innerHeight - viewportPadding
      ? Math.max(viewportPadding, targetBounds.top - tooltipHeight - 4.48)
      : below;

    this.reactionUsersTooltip.set({
      users: this.reactionUsers()(this.message(), reaction),
      left: left - (fixedLayerBounds?.left ?? 0),
      top: top - (fixedLayerBounds?.top ?? 0),
      width,
    });
  }

  hideReactionUsers(event: MouseEvent): void {
    this.reactionUsersTooltip.set(null);
    if (!this.reactionOverlayDismissed()) {
      this.positionReactionOverlay(event.currentTarget);
    }
  }

  private positionReactionOverlay(anchor: EventTarget | null): void {
    const entry = this.eventElement(anchor)?.closest<HTMLElement>('.chat-entry');
    const messageBody = entry?.querySelector<HTMLElement>('.chat-message-body');
    const message = this.message();
    if (!entry || !messageBody || (!this.canReact()(message) && !this.canReport()(message))) {
      this.reactionOverlay.set(null);
      return;
    }

    const bodyBounds = messageBody.getBoundingClientRect();
    const viewport = entry.ownerDocument.defaultView ?? window;
    const fixedLayerBounds = this.fixedLayerBounds(entry);
    if (this.isPopout(entry)) {
      const rootFontSize = Number.parseFloat(viewport.getComputedStyle(entry.ownerDocument.documentElement).fontSize) || 16;
      const buttonCount = (this.canReact()(message) ? this.reactionOptions().length : 0)
        + (this.canReport()(message) ? 1 : 0);
      const width = rootFontSize * (
        buttonCount * REACTION_BUTTON_WIDTH_REM
        + Math.max(0, buttonCount - 1) * REACTION_OVERLAY_GAP_REM
        + 2 * REACTION_OVERLAY_PADDING_REM
      ) + 2;
      const height = rootFontSize * REACTION_OVERLAY_HEIGHT_REM;
      const right = Math.max(REACTION_OVERLAY_PADDING, Math.min(
        viewport.innerWidth - bodyBounds.right,
        Math.max(REACTION_OVERLAY_PADDING, viewport.innerWidth - width - REACTION_OVERLAY_PADDING),
      ));
      const below = bodyBounds.bottom + 4;
      const top = below + height <= viewport.innerHeight - REACTION_OVERLAY_PADDING
        ? below
        : Math.max(REACTION_OVERLAY_PADDING, bodyBounds.top - height - 4);
      this.reactionOverlay.set({ right, top });
      return;
    }

    const fixedLayerRight = fixedLayerBounds?.right ?? viewport.innerWidth;
    const fixedLayerTop = fixedLayerBounds?.top ?? 0;

    this.reactionOverlay.set({
      right: Math.max(0, fixedLayerRight - bodyBounds.right),
      top: bodyBounds.bottom - fixedLayerTop,
    });
  }

  private eventElement(target: EventTarget | null): HTMLElement | null {
    return target && 'nodeType' in target && target.nodeType === 1 ? target as HTMLElement : null;
  }

  private isPopout(element: HTMLElement): boolean {
    return element.ownerDocument.body.classList.contains('gameplay-popout-window');
  }

  private fixedLayerBounds(element: HTMLElement): DOMRect | null {
    // The expanded panel is transformed on the table. In a popout it uses the viewport.
    if (this.isPopout(element)) return null;
    return element.closest<HTMLElement>('.floating-expanded-content')?.getBoundingClientRect() ?? null;
  }
}
