import { Injectable, inject, signal } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';
import { runtimeTranslationFallback } from '../localization/runtime-translate.pipe';
import { DeckBracketEstimate } from '../models/deck-analysis.model';
import { DeckVisibility } from '../models/deck.model';
import { UserAvatar, UserDisplayNameStyle } from '../models/user.model';

export type PageHeaderOwner = object;
export type PageHeaderActionVariant = 'primary' | 'secondary';
export type PageHeaderActionTone = 'default' | 'danger' | 'success' | 'warning';
export type PageHeaderActionTooltipPlacement = 'top' | 'bottom';
export type PageHeaderActionTooltipAlign = 'center' | 'end';

export interface PageHeaderAction {
  id: string;
  label: string;
  isBack?: boolean;
  icon?: string;
  iconOnly?: boolean;
  iconOnlyOnMobile?: boolean;
  tooltip?: string;
  tooltipPlacement?: PageHeaderActionTooltipPlacement;
  tooltipAlign?: PageHeaderActionTooltipAlign;
  disabled?: boolean;
  expanded?: boolean;
  tone?: PageHeaderActionTone;
  counter?: number | string;
  counterLabel?: string;
  variant: PageHeaderActionVariant;
  execute: () => void;
}

export type PageHeaderStatTone = 'neutral' | 'success' | 'warning' | 'info' | 'danger';

export interface PageHeaderStat {
  id: string;
  label: string;
  value: number | string;
  icon?: string;
  tone?: PageHeaderStatTone;
}

export interface PageHeaderTitleWarning {
  icon: string;
  label: string;
  tooltip?: string;
  tone: 'danger';
}

export interface PageHeaderActionFeedback {
  message: string;
  tone: 'success';
}

export interface PageHeaderDeckMetrics {
  likes: number;
  copies: number;
}

export interface PageHeaderDeckMetadataActions {
  updateName: (name: string) => Promise<boolean>;
  toggleVisibility: () => Promise<boolean>;
}

export interface PageHeaderCommanderArt {
  primaryBackground: string;
  secondaryBackground: string | null;
}

export interface PageHeaderPlayerInfo {
  id?: string | null;
  displayName: string;
  avatar?: UserAvatar | null;
  nameStyle?: UserDisplayNameStyle | null;
  username?: string | null;
  canonicalPath?: string | null;
}

export interface PageHeaderState {
  playtest?: () => void;
  title: string;
  eyebrow?: string;
  description?: string;
  context?: string;
  heroRule?: boolean;
  bracket?: DeckBracketEstimate | null;
  titleWarning?: PageHeaderTitleWarning;
  titleActions?: readonly PageHeaderAction[];
  actions?: readonly PageHeaderAction[];
  actionFeedback?: PageHeaderActionFeedback | null;
  deckMetrics?: PageHeaderDeckMetrics | null;
  deckVisibility?: DeckVisibility;
  deckMetadataUpdating?: boolean;
  deckMetadataActions?: PageHeaderDeckMetadataActions | null;
  commanderArt?: PageHeaderCommanderArt | null;
  commanderNames?: readonly string[];
  sharedBy?: PageHeaderPlayerInfo | null;
  sharedByLabel?: string;
  sharedByOwnDeck?: boolean;
  stats?: readonly PageHeaderStat[];
}

@Injectable({ providedIn: 'root' })
export class PageHeaderStore {
  private readonly translate = inject(TranslateService, { optional: true });
  private readonly destroyedOwners = new WeakSet<PageHeaderOwner>();
  private activeOwner: PageHeaderOwner | null = null;

  readonly state = signal<PageHeaderState | null>(null);

  set(header: PageHeaderState, owner?: PageHeaderOwner): void {
    if (owner && this.destroyedOwners.has(owner)) {
      return;
    }

    this.activeOwner = owner ?? null;
    this.state.set({
      ...header,
      title: this.translateText(header.title),
      eyebrow: header.eyebrow ? this.translateText(header.eyebrow) : undefined,
      description: header.description ? this.translateText(header.description) : undefined,
      bracket: header.bracket ? { ...header.bracket } : header.bracket,
      titleWarning: header.titleWarning
        ? {
            ...header.titleWarning,
            label: this.translateText(header.titleWarning.label),
            tooltip: header.titleWarning.tooltip ? this.translateText(header.titleWarning.tooltip) : undefined,
          }
        : undefined,
      titleActions: header.titleActions?.map((action) => ({
        ...action,
        label: this.translateText(action.label),
        tooltip: action.tooltip ? this.translateText(action.tooltip) : undefined,
      })),
      actions: header.actions?.map((action) => ({
        ...action,
        label: this.translateText(action.label),
        tooltip: action.tooltip ? this.translateText(action.tooltip) : undefined,
      })),
      actionFeedback: header.actionFeedback
        ? {
            ...header.actionFeedback,
            message: this.translateText(header.actionFeedback.message),
          }
        : header.actionFeedback,
      deckMetrics: header.deckMetrics ? { ...header.deckMetrics } : header.deckMetrics,
      deckMetadataUpdating: header.deckMetadataUpdating,
      deckMetadataActions: header.deckMetadataActions ? { ...header.deckMetadataActions } : header.deckMetadataActions,
      commanderArt: header.commanderArt ? { ...header.commanderArt } : header.commanderArt,
      commanderNames: header.commanderNames ? [...header.commanderNames] : header.commanderNames,
      sharedBy: header.sharedBy ? { ...header.sharedBy } : header.sharedBy,
      sharedByLabel: header.sharedByLabel ? this.translateText(header.sharedByLabel) : undefined,
      sharedByOwnDeck: header.sharedByOwnDeck,
      stats: header.stats?.map((stat) => ({
        ...stat,
        label: this.translateText(stat.label),
      })),
    });
  }

  clear(owner?: PageHeaderOwner): void {
    if (owner) {
      this.destroyedOwners.add(owner);
      if (this.activeOwner !== owner) {
        return;
      }
    }

    this.activeOwner = null;
    this.state.set(null);
  }

  private translateText(value: string): string {
    const translated = this.translate?.instant(value);
    return typeof translated === 'string' && translated !== value ? translated : runtimeTranslationFallback(value);
  }
}
