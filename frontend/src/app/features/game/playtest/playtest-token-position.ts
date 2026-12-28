import { GameCardPosition, GameCardRatioPosition } from '../../../core/models/game.model';
import { positionValue } from './playtest-payload';

const clamp = (value: number, min: number, max: number): number => Math.max(min, Math.min(max, value));

/** Matches the runtime's five-column token layout. */
export function playtestTokenPosition(index: number, quantity: number, requested: unknown): GameCardRatioPosition {
  const position = positionValue(requested);
  if (quantity === 1 && position) return normalizePosition(position);
  const columns = Math.min(quantity, 5);
  const rows = Math.ceil(quantity / 5);
  return {
    x: clamp(0.5 + (index % 5 - (columns - 1) / 2) * 0.028, 0.08, 0.92),
    y: clamp(0.5 + (Math.floor(index / 5) - (rows - 1) / 2) * 0.04, 0.12, 0.88),
    unit: 'ratio',
  };
}

export function playtestTokenCopyPosition(source: GameCardPosition | undefined): GameCardRatioPosition {
  const position = normalizePosition(source);
  return { x: clamp(position.x + 0.028, 0.08, 0.92), y: clamp(position.y + 0.04, 0.12, 0.88), unit: 'ratio' };
}

function normalizePosition(position: GameCardPosition | undefined): GameCardRatioPosition {
  return { x: clamp(position?.x ?? 0.5, 0, 1), y: clamp(position?.y ?? 0.5, 0, 1), unit: 'ratio' };
}
