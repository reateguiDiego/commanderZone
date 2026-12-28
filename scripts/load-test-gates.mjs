import fs from 'node:fs';
import path from 'node:path';

const json = file => { try { return JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/, '')); } catch { return null; } };
export function normalizeSnapshot(value, detail = null) {
  const pg = value?.postgres ?? value;
  const runtime = value?.runtime ?? null;
  const counters = runtime?.totals ?? runtime?.actor ?? runtime;
  return {
    capturedAt: value?.capturedAt ?? pg?.capturedAt ?? null,
    deadlocks: pg?.database?.deadlocks ?? pg?.deadlocks ?? null,
    connections: pg?.pool?.used ?? detail?.pool?.used ?? null,
    maxConnections: pg?.pool?.max ?? detail?.pool?.max ?? null,
    dbSessions: pg?.database?.sessions ?? pg?.sessions ?? null,
    dbSessionTimeMs: pg?.database?.session_time ?? pg?.sessionTimeMs ?? null,
    dbStatsReset: pg?.database?.stats_reset ?? pg?.statsReset ?? null,
    waitingLocks: pg?.waitingLocks ?? (Array.isArray(pg?.locks) ? pg.locks.filter(l => l.granted === false).reduce((n, l) => n + Number(l.count), 0) : null),
    queueFull: counters?.['actor.queue_full_count'] ?? counters?.queue_full_count ?? null,
    runtimeActors: Array.isArray(runtime?.actors) ? runtime.actors.length : null,
    runtimeQueueDepth: counters?.['actor.queue_depth'] ?? null,
    runtimeQueueCapacity: counters?.['actor.queue_capacity'] ?? null,
    runtimeQueueWaitMs: counters?.['actor.queue_wait_ms'] ?? null,
    runtimeGateway: runtime?.gateway ?? null,
    restarts: value?.restarts ?? (Array.isArray(value?.dockerInspect) ? Object.fromEntries(value.dockerInspect.map(c => [c.Name, c.RestartCount])) : null),
    api: value?.api ?? null,
    php: value?.php ?? { status: 'unavailable' },
    dockerStats: value?.dockerStats ?? [],
  };
}
export function readSnapshot(dir, label) {
  const ps = json(path.join(dir, `server-metrics-${label}.json`));
  // Bash writes a file manifest here; PowerShell embeds the metric values.
  if (ps && !ps.files) return normalizeSnapshot(ps);
  const pg = json(path.join(dir, `postgres-${label}.json`));
  const detail = json(path.join(dir, `postgres-detail-${label}.json`)) ?? json(path.join(dir, `postgres-details-${label}.json`));
  let restarts = null;
  try { restarts = Object.fromEntries(fs.readFileSync(path.join(dir, `restarts-${label}.txt`), 'utf8').trim().split(/\r?\n/).filter(Boolean).map(line => { const [key, value] = line.split('='); return [key, Number(value)]; })); } catch {}
  let dockerStats = [];
  try { dockerStats = fs.readFileSync(path.join(dir, `docker-stats-${label}.ndjson`), 'utf8').trim().split(/\r?\n/).filter(Boolean).map(line => JSON.parse(line)); } catch {}
  return normalizeSnapshot({ capturedAt: pg?.capturedAt, postgres: pg, api: json(path.join(dir, `api-${label}.json`)), runtime: json(path.join(dir, `runtime-${label}.json`)), restarts,
    php: json(path.join(dir, `php-${label}.json`)), dockerStats }, detail);
}
// Gauges (such as idle connections) must not be interpreted as counters.
export function apiInterval(before, after) {
  const previous = before.api;
  const current = after.api;
  if (!previous?.database || !current?.database) return null;
  function subtract(value, baseline) {
    if (typeof value === 'number') {
      const delta = value - (baseline ?? 0);
      return delta >= 0 ? delta : null;
    }
    return Object.fromEntries(Object.entries(value).map(([key, child]) =>
      [key, subtract(child, baseline?.[key])]));
  }
  const database = {};
  for (const key of ['acquireCount', 'emptyAcquireCount', 'canceledAcquireCount', 'acquireDurationMs']) {
    if (Number.isFinite(current.database[key])) {
      database[key] = subtract(current.database[key], previous.database[key]);
    }
  }
  return { from: before.capturedAt, to: after.capturedAt, database,
    routes: subtract(current.routes ?? {}, previous.routes) };
}
export function serverFailures(before, after) {
  const failures = [];
  for (const key of ['deadlocks', 'connections', 'maxConnections', 'queueFull']) {
    if (!Number.isFinite(after[key]) || !Number.isFinite(before[key])) failures.push(`missing critical metric: ${key}`);
  }
  if (!after.restarts || Object.keys(after.restarts).length < 4) failures.push('missing container restart metrics');
  if (after.deadlocks > before.deadlocks) failures.push('new deadlock');
  if (after.queueFull > before.queueFull) failures.push('runtime queue saturated');
  const canceled = before.api?.database?.canceledAcquireCount;
  if (Number.isFinite(canceled)) {
    const current = after.api?.database?.canceledAcquireCount;
    if (!Number.isFinite(current) || current < canceled) failures.push('missing or reset pool counters');
    else if (current > canceled) failures.push('database acquisition canceled');
  }
  for (const [service, count] of Object.entries(after.restarts ?? {})) {
    if (!Number.isFinite(before.restarts?.[service])) failures.push(`missing baseline for ${service}`);
    else if (count > before.restarts[service]) failures.push(`container restarted: ${service}`);
  }
  return failures;
}
export function httpFailures(points) {
  const failures = [];
  const byType = new Map();
  for (const point of points) {
    if (point.metric !== 'cz_navigation_endpoint_ms') continue;
    const type = point.data.tags.traffic_type;
    if (!byType.has(type)) byType.set(type, []);
    byType.get(type).push(point);
  }
  for (const [type, values] of byType) {
    if (values.length < 10) continue;
    const sorted = values.map(p => p.data.value).sort((a,b) => a-b);
    if (sorted[Math.ceil(sorted.length * .95) - 1] > (type === 'deck_analysis' ? 5000 : 2000)) failures.push(`HTTP latency: ${type}`);
  }
  const errors = points.filter(p => p.metric === 'cz_navigation_endpoint_errors');
  if (errors.length >= 10 && errors.reduce((sum,p) => sum + p.data.value, 0) / errors.length > .02) failures.push('HTTP errors above 2%');
  const commandErrors = points.filter(p => p.metric === 'cz_ws_command_error_rate');
  if (commandErrors.length >= 10 && commandErrors.reduce((sum,p) => sum + p.data.value, 0) / commandErrors.length > .02) failures.push('WebSocket command errors above 2%');
  const acks = points.filter(p => p.metric === 'cz_ws_command_ack_ms').map(p => p.data.value).sort((a,b) => a-b);
  if (acks.length >= 10 && acks[Math.ceil(acks.length * .95) - 1] > 2000) failures.push('WebSocket command ack p95 above 2000ms');
  return failures;
}
