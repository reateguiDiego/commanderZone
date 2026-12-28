import { GameSnapshot } from '../../../../../core/models/game.model';
import { CurrentRoomSummary } from '../../../../../core/models/room.model';
import { UserAvatar } from '../../../../../core/models/user.model';

export interface GameTableRoomInfo {
  readonly room: CurrentRoomSummary;
  readonly ownerName: string | null;
  readonly players: readonly {
    readonly id: string;
    readonly displayName: string;
    readonly avatar: UserAvatar | undefined;
    readonly isHost: boolean;
  }[];
}

export function gameTableRoomInfo(
  room: CurrentRoomSummary | null,
  snapshot: GameSnapshot | null,
): GameTableRoomInfo | null {
  if (!room || !snapshot) {
    return null;
  }

  const players = Object.entries(snapshot.players).map(([playerId, player]) => ({
    id: player.user.id,
    displayName: player.user.displayName,
    avatar: player.user.avatar,
    isHost: room.ownerId ? player.user.id === room.ownerId : playerId === snapshot.ownerId,
  }));

  return {
    room,
    ownerName: players.find((player) => player.isHost)?.displayName ?? null,
    players,
  };
}

export function sameGameTableRoomInfo(left: GameTableRoomInfo | null, right: GameTableRoomInfo | null): boolean {
  if (left === right) {
    return true;
  }
  if (!left || !right || left.room !== right.room || left.players.length !== right.players.length) {
    return false;
  }

  return left.players.every((player, index) => {
    const other = right.players[index];
    return player.id === other.id && player.displayName === other.displayName
      && player.avatar === other.avatar && player.isHost === other.isHost;
  });
}
