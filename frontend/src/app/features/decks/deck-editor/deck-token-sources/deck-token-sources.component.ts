import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { DeckTokenSource } from '../../../../core/models/deck.model';
import { RuntimeTranslatePipe } from '../../../../core/localization/runtime-translate.pipe';

@Component({
  selector: 'app-deck-token-sources',
  imports: [RuntimeTranslatePipe],
  templateUrl: './deck-token-sources.component.html',
  styleUrl: './deck-token-sources.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DeckTokenSourcesComponent {
  readonly sources = input.required<readonly DeckTokenSource[]>();
}
