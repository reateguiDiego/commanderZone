import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { ManaSymbolsComponent } from '../../../shared/mana/mana-symbols/mana-symbols.component';
import { PlaytestSummary } from './playtest-summary';

@Component({
  selector: 'app-playtest-summary',
  imports: [ManaSymbolsComponent],
  templateUrl: './playtest-summary.component.html',
  styleUrl: './playtest-summary.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PlaytestSummaryComponent {
  readonly summary = input.required<PlaytestSummary>();
}
