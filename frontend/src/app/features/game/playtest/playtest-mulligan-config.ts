import { GameMulliganConfig, MulliganRule } from '../../../core/models/game.model';
import { record } from './playtest-payload';

export const DEFAULT_PLAYTEST_MULLIGAN: GameMulliganConfig = { rule: 'LONDON', firstMulliganFree: true };
export const PLAYTEST_MULLIGAN_RULES: readonly MulliganRule[] = ['LONDON', 'VANCOUVER', 'PARIS', 'GENEROUS'];

export function playtestMulliganConfig(value: unknown): GameMulliganConfig | null {
  const config = record(value);
  const rule = PLAYTEST_MULLIGAN_RULES.find(candidate => candidate === config?.['rule']);
  return rule && typeof config?.['firstMulliganFree'] === 'boolean'
    ? { rule, firstMulliganFree: config['firstMulliganFree'] } : null;
}
