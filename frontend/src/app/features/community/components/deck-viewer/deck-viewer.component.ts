import {
  ChangeDetectionStrategy,
  Component,
  computed,
  HostListener,
  inject,
  input,
  output,
} from '@angular/core';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { Card } from '../../../../core/models/card.model';
import { Deck } from '../../../../core/models/deck.model';
import { type DeckCosmeticsSectionState, type DeckEditorViewMode } from '../../../decks/models/deck-editor.models';
import { DeckCardSpoilerViewComponent } from '../../../decks/deck-editor/deck-card-spoiler-view/deck-card-spoiler-view.component';
import { DeckCardTextViewComponent } from '../../../decks/deck-editor/deck-card-text-view/deck-card-text-view.component';
import {
  CommunityDeckCardAction,
  CommunityDeckCardActionEvent,
  CommunityDeckViewerStore,
} from './community-deck-viewer.store';
import { CommonCardMenuComponent } from '../../../../shared/ui/common-card-menu/common-card-menu.component';
import { DeviceProfileService } from '../../../../shared/services/device-profile.service';
import { CardFaceImageComponent } from '../../../../shared/components/card-face-image/card-face-image.component';
import { isLandscapeCardFace } from '../../../../shared/utils/card-reading-orientation';
import { TabListComponent, type TabListItem } from '../../../../shared/ui/tab-list/tab-list.component';
import { DeckViewModePreferenceService } from '../../../decks/services/deck-view-mode-preference.service';

@Component({
  selector: 'app-deck-viewer',
  imports: [
    RuntimeTranslatePipe,
    DeckCardTextViewComponent,
    DeckCardSpoilerViewComponent,
    TabListComponent,
    CommonCardMenuComponent,
    CardFaceImageComponent,
  ],
  templateUrl: './deck-viewer.component.html',
  styleUrl: './deck-viewer.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckViewerComponent {
  readonly deck = input.required<Deck>();
  readonly cardActionsEnabled = input(true);
  readonly cosmetics = computed<DeckCosmeticsSectionState>(() => ({
    backgroundName: this.deck().backgroundName ?? null,
    sleevesName: this.deck().sleevesName ?? null,
    saving: false,
  }));
  readonly cardActionSelected = output<CommunityDeckCardActionEvent>();
  readonly store = inject(CommunityDeckViewerStore);
  private readonly device = inject(DeviceProfileService);
  private readonly viewModePreference = inject(DeckViewModePreferenceService);
  readonly viewMode = computed<DeckEditorViewMode>(() =>
    this.viewModePreference.mode() ?? (this.shouldDefaultToSpoilerView() ? 'spoiler' : 'text'),
  );
  readonly viewModeTabItems: readonly TabListItem[] = [
    { id: 'text', label: 'shared.text.text', icon: 'list' },
    { id: 'spoiler', label: 'shared.text.spoiler', icon: 'image' },
  ];

  @HostListener('document:click')
  handleDocumentClick(): void {
    this.store.closeContextMenu();
  }

  @HostListener('document:pointerdown', ['$event'])
  handleDocumentPointerDown(event: PointerEvent): void {
    const target = event.target;
    if (!(target instanceof HTMLElement)) {
      this.store.closeContextMenu();
      return;
    }

    if (
      target.closest('app-common-card-menu') ||
      target.closest('.deck-card-row') ||
      target.closest('.spoiler-card')
    ) {
      return;
    }

    this.store.closeContextMenu();
  }

  @HostListener('window:scroll')
  @HostListener('window:resize')
  closeContextMenuOnViewportChange(): void {
    this.store.closeContextMenu();
  }

  @HostListener('document:keydown.escape')
  closeContextMenuFromKeyboard(): void {
    this.store.closeContextMenu();
  }

  selectViewMode(value: DeckEditorViewMode): void {
    this.viewModePreference.remember(value);
  }

  selectViewModeTab(value: string): void {
    if (value === 'text' || value === 'spoiler') {
      this.selectViewMode(value);
    }
  }

  isBattlePreviewCard(card: Card): boolean {
    return isLandscapeCardFace(card, this.store.isFaceFlipped(card) ? 1 : 0);
  }

  handleContextAction(action: CommunityDeckCardAction): void {
    if (!this.cardActionsEnabled()) {
      this.store.closeContextMenu();
      return;
    }

    const menu = this.store.contextMenu();
    if (!menu) {
      return;
    }

    this.store.closeContextMenu();
    this.cardActionSelected.emit({ action, card: menu.card });
  }

  private shouldDefaultToSpoilerView(): boolean {
    return !this.device.hasHover() && !this.device.isDesktopLayout();
  }
}
