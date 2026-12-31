import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../core/localization/runtime-translate.pipe';
import { MTGIconComponent } from '../../mtg/mtg-icon/mtg-icon.component';
import { ManaSymbolsComponent } from '../../mana/mana-symbols/mana-symbols.component';
import { CardPreviewItem } from './card-preview-section.models';

import { primaryCardPreviewTypeLabel, resolveCardPreviewTypeIcon } from '../../utils/card-preview-item';

type PreviewItem = Omit<CardPreviewItem, 'scryfallId'>;

@Component({
  selector: 'app-card-preview-section',
  imports: [RouterLink, LucideAngularModule, RuntimeTranslatePipe, ManaSymbolsComponent, MTGIconComponent],
  templateUrl: './card-preview-section.component.html',
  styleUrl: './card-preview-section.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[class.compact]': 'compact()',
    '[class.small-screen-text-mode]': 'smallScreenTextMode()',
    '[class.mobile-header-only]': 'mobileHeaderOnly()',
  },
})
export class CardPreviewSectionComponent {
  readonly title = input.required<string>();
  readonly subtitle = input<string | null>(null);
  readonly viewMoreLabel = input('shared.text.viewMore');
  readonly viewMoreLink = input<string | readonly unknown[] | null>(null);
  readonly footerNote = input<string | null>(null);
  readonly linkItems = input(false);
  readonly items = input<readonly PreviewItem[]>([]);
  readonly showRank = input(false);
  readonly icon = input('trophy');
  readonly ariaLabel = input<string | null>(null);
  readonly compact = input(false);
  readonly smallScreenTextMode = input(false);
  readonly mobileHeaderOnly = input(false);
  readonly typeDisplayMode = input<'full' | 'primary'>('full');

  resolveTypeIcon(item: PreviewItem): string | null {
    return resolveCardPreviewTypeIcon(item);
  }

  formatTimesPlayed(value: number | null | undefined): string {
    return typeof value === 'number' && Number.isFinite(value)
      ? new Intl.NumberFormat().format(Math.trunc(value))
      : '';
  }

  displayCardType(item: PreviewItem): string | null {
    const typeLabel = this.typeDisplayMode() === 'primary'
      ? primaryCardPreviewTypeLabel(item)
      : (item.cardType?.trim() || null);

    return this.trimCardTypeSubtype(typeLabel);
  }

  private trimCardTypeSubtype(value: string | null): string | null {
    const typeLabel = value?.trim() ?? '';
    if (typeLabel === '') {
      return null;
    }

    return typeLabel.split('//')[0]?.trim() || typeLabel;
  }
}
