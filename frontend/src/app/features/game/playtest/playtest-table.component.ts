import { ChangeDetectionStrategy, Component } from '@angular/core';
import { GameTableComponent } from '../game-table/game-table.component';

@Component({
  selector: 'app-playtest-table',
  imports: [GameTableComponent],
  templateUrl: './playtest-table.component.html',
  styleUrl: './playtest-table.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PlaytestTableComponent {}
