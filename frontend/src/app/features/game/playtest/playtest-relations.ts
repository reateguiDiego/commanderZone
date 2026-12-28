import { Card } from '../../../core/models/card.model';
import { GameSnapshot, GameSpecialEntity, GameSpecialEntityTemplate } from '../../../core/models/game.model';
import { basicPlaytestCard, localCardId } from './playtest-deck';
import { record, stringValue } from './playtest-payload';

const TEMPLATES: readonly GameSpecialEntityTemplate[] = [
  'monarch', 'initiative', 'citys_blessing', 'day_night', 'the_ring', 'emblem', 'dungeon',
];

function helperCard(value: unknown, tokens: readonly Card[]): GameSpecialEntity['card'] {
  const raw = record(value);
  const cardId = stringValue(raw?.['scryfallId']);
  const known = tokens.find(card => card.scryfallId === cardId);
  const name = known?.name || stringValue(raw?.['name']);
  if (!name) return null;
  const card = known ?? basicPlaytestCard(name, cardId || localCardId());
  return {
    scryfallId: card.scryfallId, name: card.name, imageUris: card.imageUris,
    cardFaces: card.cardFaces, typeLine: card.typeLine, oracleText: card.oracleText, layout: card.layout,
  };
}

export function applyPlaytestRelationCommand(snapshot: GameSnapshot, type: string, payload: Record<string, unknown>,
  tokens: readonly Card[]): GameSnapshot | null {
  const ownerId = Object.keys(snapshot.players)[0];
  const id = stringValue(payload['id']) || localCardId();
  const createdAt = new Date().toISOString();
  switch (type) {
    case 'arrow.created':
      return { ...snapshot, arrows: [...snapshot.arrows, {
        id, ownerId, createdAt, fromInstanceId: stringValue(payload['fromInstanceId']),
        toInstanceId: stringValue(payload['toInstanceId']), color: stringValue(payload['color']) || 'yellow',
      }] };
    case 'arrow.removed':
      return { ...snapshot, arrows: snapshot.arrows.filter(a => a.id !== payload['id']) };
    case 'attachment.created': {
      const equipmentInstanceId = stringValue(payload['equipmentInstanceId']);
      return { ...snapshot, attachments: [
        ...(snapshot.attachments ?? []).filter(a => a.equipmentInstanceId !== equipmentInstanceId),
        { id, ownerId, createdAt, equipmentInstanceId, attachedToInstanceId: stringValue(payload['attachedToInstanceId']) },
      ] };
    }
    case 'attachment.removed':
      return { ...snapshot, attachments: (snapshot.attachments ?? []).filter(a =>
        a.id !== payload['id'] && a.equipmentInstanceId !== payload['equipmentInstanceId']) };
    case 'battlefield_stack.created': {
      const stackedInstanceId = stringValue(payload['stackedInstanceId']);
      return { ...snapshot, battlefieldStacks: [
        ...(snapshot.battlefieldStacks ?? []).filter(a => a.stackedInstanceId !== stackedInstanceId),
        { id, ownerId, createdAt, stackedInstanceId, stackTopInstanceId: stringValue(payload['stackTopInstanceId']) },
      ] };
    }
    case 'battlefield_stack.removed':
      return { ...snapshot, battlefieldStacks: (snapshot.battlefieldStacks ?? []).filter(a =>
        a.id !== payload['id'] && a.stackedInstanceId !== payload['stackedInstanceId']) };
    case 'stack.card_added': {
      const instanceId = stringValue(payload['instanceId']);
      const card = Object.values(snapshot.players).flatMap(p => Object.values(p.zones).flat())
        .find(c => c.instanceId === instanceId);
      return card ? { ...snapshot, stack: [...snapshot.stack, { id, kind: 'card', card, createdAt }] } : snapshot;
    }
    case 'stack.item_removed':
      return { ...snapshot, stack: snapshot.stack.filter(item => item.id !== (payload['stackId'] ?? payload['id'])) };
    case 'helper.created': {
      const template = TEMPLATES.find(t => t === payload['template']);
      if (!template) return snapshot;
      const ownerPlayerId = stringValue(payload['ownerPlayerId']) || null;
      const entity: GameSpecialEntity = {
        id: stringValue(payload['entityId']) || id, template, ownerPlayerId,
        scope: template === 'monarch' || template === 'initiative' || template === 'day_night' ? 'global' : 'player',
        createdAt, state: record(payload['state']) ?? {},
        card: helperCard(payload['card'], tokens),
      };
      return { ...snapshot, specialEntities: [
        ...(snapshot.specialEntities ?? []).filter(e => e.id !== entity.id
          && !(entity.scope === 'global' && e.scope === 'global' && e.template === template)), entity,
      ] };
    }
    case 'helper.updated':
      return { ...snapshot, specialEntities: (snapshot.specialEntities ?? []).map(e => e.id === payload['entityId']
        ? { ...e, state: { ...e.state, ...record(payload['state']) },
          ...(payload['card'] ? { card: helperCard(payload['card'], tokens) } : {}) } : e) };
    case 'helper.removed':
      return { ...snapshot, specialEntities: (snapshot.specialEntities ?? []).filter(e => e.id !== payload['entityId']) };
    default:
      return null;
  }
}
