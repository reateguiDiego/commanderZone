import { GameCardPosition, GameZoneName } from '../../../core/models/game.model';

const ZONES: readonly GameZoneName[] = ['library', 'hand', 'battlefield', 'graveyard', 'exile', 'command'];

export function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown> : null;
}

export function stringValue(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

export function numberValue(value: unknown, fallback = 0): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : fallback;
}

export function stringList(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : [];
}

export function zoneValue(value: unknown): GameZoneName | null {
  return ZONES.find(zone => zone === value) ?? null;
}

export function positionValue(value: unknown): GameCardPosition | undefined {
  const position = record(value);
  if (!position || typeof position['x'] !== 'number' || typeof position['y'] !== 'number') return undefined;
  const { x, y } = position;
  if (!Number.isFinite(x) || !Number.isFinite(y)) return undefined;
  return position['unit'] === 'ratio' ? { x, y, unit: 'ratio' } : { x, y };
}
