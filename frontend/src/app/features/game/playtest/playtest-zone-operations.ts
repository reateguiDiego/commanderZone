import { GameCardInstance, GameCardPosition, GameSnapshot, GameZoneName } from '../../../core/models/game.model';
import { updateGameSnapshotPlayer } from '../game-table/state/core/game-snapshot-mutation';
import { shuffleItems } from '../../../shared/utils/shuffle-items';
import { stringList, stringValue, zoneValue, numberValue, positionValue } from './playtest-payload';

export function movePlaytestCards(snapshot: GameSnapshot, playerId: string, from: GameZoneName,
  to: GameZoneName, ids: readonly string[], position = 'top', targetId = playerId, faceDown = false,
  battlefieldPosition?: GameCardPosition): GameSnapshot {
  const source = snapshot.players[playerId];
  if (!source || !snapshot.players[targetId]) return snapshot;
  const idSet = new Set(ids);
  const selected = source.zones[from].filter(card => idSet.has(card.instanceId));
  if (!selected.length) return snapshot;
  const byId = new Map(selected.map(card => [card.instanceId, card]));
  const ordered = [...new Set(ids)].flatMap(id => byId.has(id) ? [byId.get(id)!] : []);
  const moved = ordered.filter(card => !card.isToken || to === 'battlefield').map((card, index) => {
    const placed = to === 'battlefield' && battlefieldPosition
      ? { position: { ...battlefieldPosition, x: battlefieldPosition.x + index * (battlefieldPosition.unit === 'ratio' ? 0.012 : 12) } }
      : {};
    if (from === to) return { ...card, ...placed };
    return {
      ...card, zone: to, tapped: false, rotation: 0, faceDown: to === 'battlefield' && faceDown,
      activeFaceIndex: 0, counters: {}, position: undefined, dungeonMarker: undefined,
      power: card.defaultPower ?? card.power, toughness: card.defaultToughness ?? card.toughness,
      loyalty: card.defaultLoyalty ?? card.loyalty, defense: card.defaultDefense ?? card.defense,
      faceRuntimeStats: card.faceRuntimeStats?.map(face => ({
        ...face, power: face.defaultPower, toughness: face.defaultToughness,
        loyalty: face.defaultLoyalty, defense: face.defaultDefense, saga: null,
      })),
      revealedTo: undefined, revealMarker: false, controllerId: targetId, ...placed,
    };
  });
  let next = updateGameSnapshotPlayer(snapshot, playerId, player => ({
    ...player, zones: { ...player.zones, [from]: player.zones[from].filter(card => !idSet.has(card.instanceId)) },
    zoneCounts: undefined, handCount: undefined,
  }));
  next = updateGameSnapshotPlayer(next, targetId, player => {
    const destination = player.zones[to];
    const cards = to === 'library' && position !== 'bottom' ? [...moved, ...destination] : [...destination, ...moved];
    return { ...player, zones: { ...player.zones, [to]: cards }, zoneCounts: undefined, handCount: undefined };
  });
  if (from === 'battlefield' && to !== 'battlefield') {
    next = {
      ...next,
      arrows: next.arrows.filter(a => !idSet.has(a.fromInstanceId) && !idSet.has(a.toInstanceId)),
      attachments: next.attachments?.filter(a => !idSet.has(a.equipmentInstanceId) && !idSet.has(a.attachedToInstanceId)),
      battlefieldStacks: next.battlefieldStacks?.filter(a => !idSet.has(a.stackedInstanceId) && !idSet.has(a.stackTopInstanceId)),
    };
  }
  if (from === 'command' && to === 'battlefield') {
    const counters = { ...next.counters };
    for (const card of moved) {
      if (!card.isCommander) continue;
      const scope = 'commander:' + card.instanceId;
      counters[scope] = { ...counters[scope], casts: (counters[scope]?.['casts'] ?? 0) + 1 };
    }
    next = { ...next, counters };
  }
  return next;
}

export function applyPlaytestZoneCommand(snapshot: GameSnapshot, type: string, payload: Record<string, unknown>): GameSnapshot | null {
  const playerId = stringValue(payload['playerId']);
  const player = snapshot.players[playerId];
  const from = zoneValue(payload['fromZone']);
  const to = zoneValue(payload['toZone']);
  if (type === 'card.moved' || type === 'cards.moved' || type === 'zone.move_all') {
    if (!player || !from || !to) return snapshot;
    const ids = type === 'zone.move_all' ? player.zones[from].map(c => c.instanceId)
      : type === 'card.moved' ? [stringValue(payload['instanceId'])] : stringList(payload['instanceIds']);
    return movePlaytestCards(snapshot, playerId, from, to, payload['randomOrder'] === true ? shuffleItems(ids) : ids, stringValue(payload['position']),
      stringValue(payload['targetPlayerId']) || playerId, payload['faceDown'] === true, positionValue(payload['position']));
  }
  if (type === 'zone.changed') {
    const zone = zoneValue(payload['zone']);
    if (!player || !zone || !Array.isArray(payload['cards'])) return snapshot;
    const ids = payload['cards'].map((c: unknown) =>
      typeof c === 'object' && c !== null && 'instanceId' in c ? stringValue(c.instanceId) : '');
    const original = player.zones[zone];
    const lookup = new Map(original.map(card => [card.instanceId, card]));
    if (ids.length !== original.length || new Set(ids).size !== ids.length || ids.some(id => !lookup.has(id))) return snapshot;
    const cards: GameCardInstance[] = ids.map(id => lookup.get(id)!);
    return updateGameSnapshotPlayer(snapshot, playerId, p => ({ ...p, zones: { ...p.zones, [zone]: cards } }));
  }
  if (!type.startsWith('library.')) return null;
  if (!player) return snapshot;
  const library = player.zones.library;
  const count = Math.max(1, Math.floor(numberValue(payload['count'], 1)));
  if (type === 'library.draw' || type === 'library.draw_many') {
    return movePlaytestCards(snapshot, playerId, 'library', 'hand', library.slice(0, count).map(c => c.instanceId));
  }
  if (type === 'library.move_top' && to) {
    return movePlaytestCards(snapshot, playerId, 'library', to, library.slice(0, count).map(c => c.instanceId),
      stringValue(payload['position']) || 'top', stringValue(payload['targetPlayerId']) || playerId,
      false, positionValue(payload['position']));
  }
  if (type === 'library.play_top_face_down') {
    return movePlaytestCards(snapshot, playerId, 'library', 'battlefield', library.slice(0, 1).map(c => c.instanceId), 'top', playerId, true);
  }
  if (type === 'library.shuffle') {
    return updateGameSnapshotPlayer(snapshot, playerId, p => ({
      ...p, zones: { ...p.zones, library: shuffleItems(library) },
      libraryShuffleRevision: (p.libraryShuffleRevision ?? 0) + 1,
      playTopLibraryRevealed: false, topLibraryRevealMarker: false, topLibraryRevealedTo: [], revealedLibraryTo: [],
    }));
  }
  if (type === 'library.reorder_top') {
    const ids = stringList(payload['instanceIds']);
    const top = library.slice(0, ids.length);
    const lookup = new Map(top.map(card => [card.instanceId, card]));
    if (new Set(ids).size !== ids.length || ids.some(id => !lookup.has(id))) return snapshot;
    return updateGameSnapshotPlayer(snapshot, playerId, p => ({
      ...p, zones: { ...p.zones, library: [...ids.map(id => lookup.get(id)!), ...library.slice(ids.length)] },
    }));
  }
  if (type === 'library.play_top_revealed' || type === 'library.reveal_top') {
    const target = stringValue(payload['to']) || 'all';
    return updateGameSnapshotPlayer(snapshot, playerId, p => type === 'library.play_top_revealed'
      ? { ...p, playTopLibraryRevealed: payload['enabled'] === true }
      : { ...p, topLibraryRevealMarker: payload['stop'] !== true, topLibraryRevealedTo: payload['stop'] === true ? [] : [target] });
  }
  if (type === 'library.reveal') {
    const target = stringValue(payload['to']);
    return updateGameSnapshotPlayer(snapshot, playerId, p => ({ ...p, revealedLibraryTo: target ? [target] : [] }));
  }
  return snapshot;
}
