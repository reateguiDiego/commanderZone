import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';
import { AppModalComponent } from '../../../../shared/ui/app-modal/app-modal.component';
import { CzButtonDirective } from '../../../../shared/ui/button/button.directive';
import { type DeckImportResult } from '../../models/deck-editor.models';

@Component({
  selector: 'app-deck-import-modal',
  imports: [FormsModule, LucideAngularModule, RuntimeTranslatePipe, AppModalComponent, CzButtonDirective],
  templateUrl: './deck-import-modal.component.html',
  styleUrl: './deck-import-modal.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckImportModalComponent {
  readonly open = input(false);
  readonly decklist = input('');
  readonly existingCardCount = input(0);
  readonly fileLoading = input(false);
  readonly fileError = input<string | null>(null);
  readonly result = input<DeckImportResult | null>(null);

  readonly decklistChange = output<string>();
  readonly fileSelected = output<Event>();
  readonly importRequested = output<void>();
  readonly closeRequested = output<void>();
  readonly resultClosed = output<void>();
}
