import { GameCommandType, GameSnapshot } from '../../../core/models/game.model';
import { isDungeonCard, isTheRingCard } from '../game-table/utils/gameplay-card-kind';
import { numberValue, record, stringValue, zoneValue } from './playtest-payload';

/** Reuses the table's translated log entries for actions with a gameplay meaning. */
export function appendPlaytestLog(before: GameSnapshot, after: GameSnapshot, type: GameCommandType,
  payload: Record<string, unknown>): GameSnapshot {
  const actorId = Object.keys(after.players)[0];
  if (!actorId) return after;
  const playerId = stringValue(payload['playerId']) || actorId;
  const instanceId = stringValue(payload['instanceId']);
  const card = instanceId ? Object.values(after.players).flatMap(p => Object.values(p.zones).flat())
    .find(c => c.instanceId === instanceId) : undefined;
  const params: Record<string, unknown> = { actorPlayerId: actorId, playerId };
  let key: string;
  switch (type) {
    case 'library.draw':
    case 'library.draw_many':
      params['count'] = Math.min(numberValue(payload['count'], 1), before.players[playerId]?.zones.library.length ?? 0);
      key = params['count'] === 1 ? 'gameLog.library.draw' : 'gameLog.library.drawMany';
      break;
    case 'library.shuffle': key = 'gameLog.library.shuffle'; break;
    case 'library.view':
      params['count'] = numberValue(payload['count'], before.players[playerId]?.zones.library.length ?? 0);
      key = 'gameLog.library.view';
      break;
    case 'library.reveal': key = 'gameLog.library.reveal'; break;
    case 'library.move_top':
      params['count'] = numberValue(payload['count'], 1);
      params['toZone'] = payload['toZone'];
      key = 'gameLog.library.moveTop';
      break;
    case 'library.reorder_top': params['count'] = Array.isArray(payload['instanceIds']) ? payload['instanceIds'].length : 0; key = 'gameLog.library.reorderTop'; break;
    case 'library.play_top_face_down': key = 'gameLog.library.playTopFaceDown'; break;
    case 'library.reveal_top':
      params['count'] = numberValue(payload['count'], 1);
      setRevealAudience(params, payload, actorId);
      key = payload['stop'] === true ? 'gameLog.library.stoppedRevealingTop' : 'gameLog.library.revealTop';
      break;
    case 'library.play_top_revealed':
      setRevealAudience(params, payload, actorId);
      key = payload['enabled'] === true ? 'gameLog.library.playTopRevealed' : 'gameLog.library.stoppedPlayingTopRevealed';
      break;
    case 'dice.rolled':
      params['kind'] = payload['kind'];
      params['result'] = payload['result'];
      key = 'gameLog.dice.rolled';
      break;
    case 'card.moved':
    case 'cards.moved':
    case 'zone.move_all':
      params['fromZone'] = payload['fromZone'];
      params['toZone'] = payload['toZone'];
      params['count'] = Array.isArray(payload['instanceIds']) ? payload['instanceIds'].length : 1;
      params['cardName'] = card?.name;
      if (type === 'card.moved' && payload['fromZone'] === 'command' && payload['toZone'] === 'battlefield' && card?.isCommander) {
        params['commanderInstanceId'] = card.instanceId;
        params['commanderCastCount'] = after.counters?.['commander:' + card.instanceId]?.['casts'] ?? 0;
        key = 'gameLog.commander.cast';
        break;
      }
      key = type === 'card.moved' ? 'gameLog.card.moved' : type === 'cards.moved' ? 'gameLog.card.movedMany' : 'gameLog.zone.movedAll';
      break;
    case 'card.tapped': key = payload['tapped'] === true ? 'gameLog.card.tapped' : 'gameLog.card.untapped'; break;
    case 'card.face_down.changed':
      key = payload['faceDown'] === true ? 'gameLog.card.turnedFaceDown' : 'gameLog.card.turnedFaceUp';
      break;
    case 'card.face_down.inspected': key = 'gameLog.card.faceDownInspected'; break;
    case 'card.face.changed':
      params['cardName'] = stringValue(payload['cardName']) || card?.name || 'A card';
      params['faceName'] = stringValue(payload['faceName']);
      key = 'gameLog.card.faceChanged';
      break;
    case 'card.revealed': {
      const count = Array.isArray(payload['instanceIds']) ? payload['instanceIds'].length || 1 : 1;
      const stopped = payload['revealed'] === false || payload['stop'] === true;
      params['count'] = count;
      params['zone'] = payload['zone'];
      setRevealAudience(params, payload, actorId);
      key = stopped
        ? count === 1 ? 'gameLog.card.stoppedRevealing' : 'gameLog.card.stoppedRevealingMany'
        : count === 1 ? 'gameLog.card.revealed' : 'gameLog.card.revealedMany';
      break;
    }
    case 'card.controller.changed':
      params['targetPlayerId'] = payload['targetPlayerId'];
      key = 'gameLog.card.controllerChanged';
      break;
    case 'battlefield.untap_all':
      params['count'] = before.players[playerId]?.zones.battlefield.filter((entry) => entry.tapped).length ?? 0;
      key = 'gameLog.battlefield.untappedAll';
      break;
    case 'life.changed':
      params['previousLife'] = before.players[playerId]?.life;
      params['life'] = after.players[playerId]?.life;
      key = 'gameLog.life.changed';
      break;
    case 'turn.changed':
      if (before.turn.activePlayerId !== after.turn.activePlayerId || before.turn.number !== after.turn.number) {
        params['previousPlayerId'] = before.turn.activePlayerId;
        params['playerId'] = after.turn.activePlayerId;
        key = 'gameLog.turn.changed';
      } else {
        params['phase'] = after.turn.phase;
        key = 'gameLog.turn.phaseChanged';
      }
      break;
    case 'commander.damage.changed': {
      const target = stringValue(payload['targetPlayerId']);
      const commander = stringValue(payload['commanderInstanceId']);
      params['targetPlayerId'] = target;
      params['previousValue'] = before.players[target]?.commanderDamage?.[commander] ?? 0;
      params['value'] = after.players[target]?.commanderDamage?.[commander] ?? 0;
      key = 'gameLog.commanderDamage.changed';
      break;
    }
    case 'counter.changed': {
      const scope = stringValue(payload['scope']);
      const counter = stringValue(payload['key']);
      params['counter'] = counter;
      params['value'] = payload['value'];
      if (scope.startsWith('commander:') && counter === 'casts') {
        params['commanderInstanceId'] = scope.slice('commander:'.length);
        params['commanderCastCount'] = payload['value'];
        key = 'gameLog.commander.castCounterChanged';
      } else key = 'gameLog.counter.changed';
      break;
    }
    case 'card.counter.changed':
      params['counter'] = payload['counter']; params['value'] = card?.counters?.[stringValue(payload['counter'])] ?? 0;
      key = 'gameLog.cardCounter.changed'; break;
    case 'card.power_toughness.changed': {
      const previous = instanceId ? Object.values(before.players).flatMap(p => Object.values(p.zones).flat())
        .find(c => c.instanceId === instanceId) : undefined;
      params['cardName'] = stringValue(payload['cardName']) || card?.name || 'A card';
      params['previousPower'] = previous?.power ?? '';
      params['previousToughness'] = previous?.toughness ?? '';
      params['power'] = card?.power ?? '';
      params['toughness'] = card?.toughness ?? '';
      params['previousValue'] = previous?.loyalty ?? '';
      params['value'] = card?.loyalty ?? '';
      params['previousDefense'] = previous?.defense ?? '';
      params['defense'] = card?.defense ?? '';
      params['previousChapter'] = previous?.saga ?? '';
      params['chapter'] = card?.saga ?? '';
      const only = (field: string): boolean => field in payload
        && !['power', 'toughness', 'loyalty', 'defense', 'saga'].some(other => other !== field && other in payload);
      key = only('loyalty') ? 'gameLog.cardStats.loyaltyChanged'
        : only('defense') ? 'gameLog.cardStats.defenseChanged'
        : only('saga') ? 'gameLog.cardStats.sagaChanged' : 'gameLog.cardStats.powerToughnessChanged';
      break;
    }
    case 'stack.card_added': key = 'gameLog.stack.cardAdded'; break;
    case 'stack.item_removed': key = 'gameLog.stack.itemRemoved'; break;
    case 'arrow.created': key = 'gameLog.arrow.created'; break;
    case 'arrow.removed': key = 'gameLog.arrow.removed'; break;
    case 'attachment.created': key = 'gameLog.attachment.created'; break;
    case 'attachment.removed': key = 'gameLog.attachment.removed'; break;
    case 'card.token.created':
      params['count'] = numberValue(payload['quantity'], 1);
      params['tokenName'] = stringValue(record(payload['card'])?.['name']) || stringValue(payload['name']) || 'Token';
      {
        const raw = record(payload['card']);
        const name = stringValue(params['tokenName']);
        const typeLine = stringValue(raw?.['typeLine']).toLowerCase();
        const layout = stringValue(raw?.['layout']);
        const card = { name, typeLine, layout, scryfallId: stringValue(raw?.['scryfallId']) };
        if (isTheRingCard(card)) {
          key = 'gameLog.mechanic.ring.created';
        } else if (isDungeonCard(card)) {
          params['cardName'] = name;
          key = 'gameLog.mechanic.dungeon.entered';
        } else if (typeLine.includes('emblem') || layout.toLowerCase() === 'emblem') {
          params['cardName'] = name;
          key = 'gameLog.mechanic.emblem.created';
        } else {
          key = params['count'] === 1 ? 'gameLog.token.created' : 'gameLog.token.createdMany';
        }
      }
      break;
    case 'card.token_copy.created': key = 'gameLog.tokenCopy.created'; break;
    case 'card.dungeon_marker.changed': key = 'gameLog.mechanic.dungeon.advanced'; break;
    case 'helper.created':
    case 'helper.updated':
    case 'helper.removed': {
      const entity = before.specialEntities?.find((item) => item.id === payload['entityId']);
      const template = stringValue(payload['template']) || entity?.template || '';
      const ownerId = stringValue(payload['ownerPlayerId']) || entity?.ownerPlayerId || actorId;
      const cardName = stringValue(record(payload['card'])?.['name']) || entity?.card?.name;
      params['playerId'] = ownerId;
      if (cardName) params['cardName'] = cardName;
      if (type === 'helper.created') {
        const createdKeys: Record<string, string> = {
          monarch: 'gameLog.mechanic.monarch.claimed', initiative: 'gameLog.mechanic.initiative.claimed',
          citys_blessing: 'gameLog.mechanic.citysBlessing.granted', the_ring: 'gameLog.mechanic.ring.created',
          emblem: 'gameLog.mechanic.emblem.created', dungeon: 'gameLog.mechanic.dungeon.entered',
        };
        key = template === 'day_night'
          ? 'gameLog.mechanic.dayNight.' + (record(payload['state'])?.['mode'] === 'night' ? 'startedNight' : 'startedDay')
          : createdKeys[template] ?? 'gameLog.mechanic.helper.created';
      } else if (type === 'helper.updated') {
        key = template === 'dungeon' ? 'gameLog.mechanic.dungeon.advanced'
          : template === 'day_night'
            ? 'gameLog.mechanic.dayNight.' + (record(payload['state'])?.['mode'] === 'night' ? 'setNight' : 'setDay')
            : 'gameLog.mechanic.helper.updated';
      } else {
        const removedKeys: Record<string, string> = {
          monarch: 'gameLog.mechanic.monarch.removed', initiative: 'gameLog.mechanic.initiative.removed',
          citys_blessing: 'gameLog.mechanic.citysBlessing.removed', day_night: 'gameLog.mechanic.dayNight.removed',
          the_ring: 'gameLog.mechanic.ring.removed', emblem: 'gameLog.mechanic.emblem.removed',
          dungeon: 'gameLog.mechanic.dungeon.removed',
        };
        key = removedKeys[template] ?? 'gameLog.mechanic.helper.removed';
      }
      break;
    }
    case 'game.concede': key = 'gameLog.game.concede'; break;
    default: return after;
  }
  return appendLocalLog(after, type, key, params, actorId, card, playerId);
}

export function appendPlaytestMulliganLog(snapshot: GameSnapshot, action: 'take' | 'keep' | 'scry', destination: 'TOP' | 'BOTTOM'): GameSnapshot {
  const actorId = Object.keys(snapshot.players)[0];
  if (!actorId) return snapshot;
  const keys = { take: 'gameLog.mulligan.taken', keep: 'gameLog.mulligan.kept', scry: 'gameLog.mulligan.scryConfirmed' };
  const type = action === 'scry' ? 'mulligan.scry.confirm' : 'mulligan.' + action;
  return appendLocalLog(snapshot, type, keys[action], {
    actorPlayerId: actorId, ...(action === 'scry' ? { choice: destination } : {}),
  }, actorId);
}

function setRevealAudience(params: Record<string, unknown>, payload: Record<string, unknown>, actorId: string): void {
  const target = stringValue(payload['to']);
  const viewers = Array.isArray(payload['viewers'])
    ? payload['viewers'].filter((value): value is string => typeof value === 'string') : [];
  const recipients = viewers.length ? viewers : target && target !== 'all' ? [target] : [];
  // The local table has one player, so revealing to that player is public to the table.
  params['revealAudience'] = !recipients.length || recipients.includes(actorId) ? 'all' : 'players';
  if (params['revealAudience'] === 'players') params['recipientPlayerIds'] = recipients;
}

function appendLocalLog(after: GameSnapshot, type: string, key: string, params: Record<string, unknown>,
  actorId: string, card?: GameSnapshot['players'][string]['zones']['hand'][number], playerId = actorId): GameSnapshot {
  return { ...after, eventLog: [...after.eventLog, {
    id: 'local-log-' + after.version, type, i18nKey: key, params, actorId,
    displayName: after.players[actorId]?.user.displayName, createdAt: after.updatedAt,
    subject: { kind: 'player', playerId: actorId },
    ...(card ? { cardInstanceId: card.instanceId, cardPlayerId: playerId, cardZone: zoneValue(card.zone) ?? undefined } : {}),
  }] };
}
