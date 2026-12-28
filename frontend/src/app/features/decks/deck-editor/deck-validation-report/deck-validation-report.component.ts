import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { CommanderValidation, CommanderValidationEntry, DeckCard } from '../../../../core/models/deck.model';
import { DeckValidationStatus } from '../../models/deck-editor.models';
import { validationCardNames, validationMessageKey } from './deck-validation-messages';

@Component({
  selector: 'app-deck-validation-report',
  imports: [LucideAngularModule, RuntimeTranslatePipe],
  templateUrl: './deck-validation-report.component.html',
  styleUrl: './deck-validation-report.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckValidationReportComponent {
  readonly status = input.required<DeckValidationStatus>();
  readonly result = input.required<CommanderValidation | null>();
  readonly cards = input<readonly DeckCard[]>([]);
  readonly retryRequested = output<void>();
  readonly messageKey = validationMessageKey;
  private readonly cardsById = computed(() => new Map(this.cards().map((entry) => [entry.id, entry])));

  cardNames(issue: CommanderValidationEntry): string[] {
    return validationCardNames(issue, this.cardsById());
  }
}
