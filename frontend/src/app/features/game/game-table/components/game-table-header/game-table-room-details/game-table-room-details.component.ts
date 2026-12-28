import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { LucideAngularModule } from 'lucide-angular';
import { RuntimeTranslatePipe } from '../../../../../../core/localization/runtime-translate.pipe';
import { RoomMulliganRule } from '../../../../../../core/models/room.model';
import { PlayerAvatarComponent } from '../../../../../../shared/ui/player-avatar/player-avatar.component';
import { formatRoomCodeFromId } from '../../../../../rooms/shared/room-code.util';
import { GameTableRoomInfo } from '../../../state/game-actions/game-table-room-info';

const MULLIGAN_LABELS: Record<RoomMulliganRule, string> = {
  LONDON: 'shared.text.london',
  VANCOUVER: 'shared.text.vancouver',
  PARIS: 'shared.text.paris',
  GENEROUS: 'shared.text.generous',
};

@Component({
  selector: 'app-game-table-room-details',
  imports: [LucideAngularModule, RuntimeTranslatePipe, PlayerAvatarComponent],
  templateUrl: './game-table-room-details.component.html',
  styleUrl: './game-table-room-details.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GameTableRoomDetailsComponent {
  readonly room = input.required<GameTableRoomInfo>();
  readonly roomCode = computed(() => formatRoomCodeFromId(this.room().room.id));
  readonly mulliganLabel = computed(() => MULLIGAN_LABELS[this.room().room.mulliganRule]);
  readonly formatLabel = computed(() => this.room().room.format === 'commander' ? 'shared.text.commander' : null);
  readonly timerDuration = computed(() => formatDuration(this.room().room.timerDurationSeconds ?? 0));
}

function formatDuration(durationSeconds: number): string {
  const seconds = Math.max(0, Math.floor(durationSeconds));
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const remainder = (seconds % 60).toString().padStart(2, '0');
  return hours > 0
    ? `${hours}:${minutes.toString().padStart(2, '0')}:${remainder}`
    : `${minutes}:${remainder}`;
}
