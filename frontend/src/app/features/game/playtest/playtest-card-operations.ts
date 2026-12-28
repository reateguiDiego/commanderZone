import { Card } from '../../../core/models/card.model';
import { GameCardInstance, GameCardStatValue, GameSnapshot } from '../../../core/models/game.model';
import { updateGameSnapshotCards, updateGameSnapshotPlayer } from '../game-table/state/core/game-snapshot-mutation';
import { basicPlaytestCard, localCardId, playtestCard } from './playtest-deck';
import { numberValue, positionValue, record, stringList, stringValue, zoneValue } from './playtest-payload';
import { playtestTokenCopyPosition, playtestTokenPosition } from './playtest-token-position';

function updateCard(snapshot: GameSnapshot, id: string, update: (card: GameCardInstance) => GameCardInstance): GameSnapshot {
  for (const [playerId, player] of Object.entries(snapshot.players)) {
    for (const zone of Object.keys(player.zones) as (keyof typeof player.zones)[]) {
      if (!player.zones[zone].some(card => card.instanceId === id)) continue;
      return updateGameSnapshotCards(snapshot, [{ playerId, zone, instanceId: id, update }]);
    }
  }
  return snapshot;
}

function findCard(snapshot: GameSnapshot, id: string): GameCardInstance | undefined {
  return Object.values(snapshot.players).flatMap(player => Object.values(player.zones).flat())
    .find(card => card.instanceId === id);
}

function stat(value: unknown): GameCardStatValue | undefined {
  return value === null || typeof value === 'string' || typeof value === 'number' ? value : undefined;
}

export function applyPlaytestCardCommand(snapshot: GameSnapshot, type: string, payload: Record<string, unknown>,
  tokens: readonly Card[]): GameSnapshot | null {
  const id = stringValue(payload['instanceId']);
  const playerId = stringValue(payload['playerId']);
  switch (type) {
    case 'battlefield.untap_all': {
      const player = snapshot.players[playerId];
      if (!player) return snapshot;
      return updateGameSnapshotPlayer(snapshot, playerId, p => ({
        ...p, zones: { ...p.zones, battlefield: p.zones.battlefield.map(c => ({ ...c, tapped: false, rotation: 0 })) },
      }));
    }
    case 'cards.position.changed': {
      if (!Array.isArray(payload['positions'])) return snapshot;
      return payload['positions'].reduce((next: GameSnapshot, item: unknown) => {
        const entry = record(item);
        const position = positionValue(entry?.['position']);
        return entry && position ? updateCard(next, stringValue(entry['instanceId']), c => ({ ...c, position })) : next;
      }, snapshot);
    }
    case 'card.tapped':
      return updateCard(snapshot, id, c => {
        const tapped = typeof payload['tapped'] === 'boolean' ? payload['tapped'] : !c.tapped;
        return { ...c, tapped, rotation: numberValue(payload['rotation'], tapped ? 90 : 0) };
      });
    case 'card.position.changed': {
      const position = positionValue(payload['position']);
      return position ? updateCard(snapshot, id, c => ({ ...c, position })) : snapshot;
    }
    case 'card.dungeon_marker.changed': {
      const position = positionValue(payload['position']);
      return position ? updateCard(snapshot, id, c => ({ ...c, dungeonMarker: { x: position.x, y: position.y } })) : snapshot;
    }
    case 'card.face_down.changed':
      return updateCard(snapshot, id, c => ({ ...c, faceDown: payload['faceDown'] === true }));
    case 'card.face.changed':
      return updateCard(snapshot, id, c => ({ ...c, activeFaceIndex: numberValue(payload['faceIndex']) }));
    case 'card.face_down.inspected':
      return snapshot;
    case 'card.revealed': {
      let next = snapshot;
      for (const instanceId of stringList(payload['instanceIds']).concat(id ? [id] : [])) {
        next = updateCard(next, instanceId, c => ({
          ...c, revealedTo: payload['stop'] === true || payload['revealed'] === false
            ? [] : [stringValue(payload['to']) || 'all'],
        }));
      }
      return next;
    }
    case 'card.counter.changed':
      return updateCard(snapshot, id, c => {
        const key = stringValue(payload['counter']);
        if (!key) return c;
        const counters = { ...c.counters };
        if (payload['remove'] === true) delete counters[key];
        else counters[key] = Math.max(0, numberValue(payload['value'], (counters[key] ?? 0) + numberValue(payload['delta'])));
        return { ...c, counters };
      });
    case 'card.power_toughness.changed':
      return updateCard(snapshot, id, c => {
        const changes = {
          ...(stat(payload['power']) !== undefined ? { power: stat(payload['power']) } : {}),
          ...(stat(payload['toughness']) !== undefined ? { toughness: stat(payload['toughness']) } : {}),
          ...(stat(payload['loyalty']) !== undefined ? { loyalty: stat(payload['loyalty']) } : {}),
          ...(stat(payload['defense']) !== undefined ? { defense: stat(payload['defense']) } : {}),
          ...(typeof payload['saga'] === 'number' ? { saga: payload['saga'] } : {}),
        };
        const faceIndex = numberValue(payload['faceIndex'], c.activeFaceIndex ?? 0);
        return {
          ...c, ...changes,
          ...(c.faceRuntimeStats ? { faceRuntimeStats: c.faceRuntimeStats.map((face, index) =>
            index === faceIndex ? { ...face, ...changes } : face) } : {}),
        };
      });
    case 'card.token.created':
    case 'card.token_copy.created': {
      const target = stringValue(payload['targetPlayerId']) || playerId;
      if (!snapshot.players[target]) return snapshot;
      const raw = record(payload['card']);
      const name = stringValue(raw?.['name']) || stringValue(payload['name']) || 'Token';
      const templateId = stringValue(raw?.['scryfallId']);
      const known = tokens.find(c => c.scryfallId === templateId);
      const source = type === 'card.token_copy.created' ? findCard(snapshot, id) : undefined;
      if (type === 'card.token_copy.created' && !source) return snapshot;
      const fallback = basicPlaytestCard(name, templateId || 'local-token');
      const base = source ?? playtestCard(known ?? {
        ...fallback, typeLine: stringValue(raw?.['typeLine']) || null,
        oracleText: stringValue(raw?.['oracleText']) || null,
      }, target);
      const quantity = type === 'card.token_copy.created' ? 1 : Math.max(1, Math.min(20, Math.floor(numberValue(payload['quantity'], 1))));
      const cards = Array.from({ length: quantity }, (_, index): GameCardInstance => ({
        ...base, instanceId: localCardId(), ownerId: target, controllerId: target, zone: 'battlefield',
        isToken: true, isTokenCopy: !!source, isCommander: false, tapped: false, faceDown: false,
        counters: {}, position: source ? playtestTokenCopyPosition(source.position)
          : playtestTokenPosition(index, quantity, payload['position']),
      }));
      return updateGameSnapshotPlayer(snapshot, target, p => ({
        ...p, zones: { ...p.zones, battlefield: [...p.zones.battlefield, ...cards] },
      }));
    }
    case 'card.controller.changed': {
      const target = stringValue(payload['targetPlayerId']);
      return snapshot.players[target] ? updateCard(snapshot, id, c => ({ ...c, controllerId: target })) : snapshot;
    }
    default:
      return null;
  }
}
