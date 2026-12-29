#!/usr/bin/env python3
"""Host-side capacity samples for external HTTP monitoring."""

import json
import os
from pathlib import Path
import subprocess
import time
import urllib.request


ROOT = Path(__file__).resolve().parents[1]
LEVELS = ('preventive', 'warning', 'critical')
LIMITS = {
    'cpu_percent': (70, 80, 90),
    'memory_percent': (70, 80, 90),
    'runtime_queue_utilization_percent': (70, 85, 95),
    'api_pool_utilization_percent': (70, 85, 95),
}


def command(*args, input_text=None):
    return subprocess.run(args, input=input_text, text=True, capture_output=True,
                          timeout=15, check=True).stdout


def read_cpu():
    fields = list(map(int, Path('/proc/stat').read_text().splitlines()[0].split()[1:9]))
    return [sum(fields), fields[3] + fields[4]]


def sample(previous):
    cpu = read_cpu()
    old_cpu = previous.get('cpu')
    cpu_percent = None
    if old_cpu and cpu[0] > old_cpu[0]:
        cpu_percent = 100 * (1 - (cpu[1] - old_cpu[1]) / (cpu[0] - old_cpu[0]))
    memory = dict((line.split(':')[0], int(line.split()[1])) for line in Path('/proc/meminfo').read_text().splitlines() if line.startswith(('MemTotal:', 'MemAvailable:')))
    memory_percent = 100 * (1 - memory['MemAvailable'] / memory['MemTotal'])
    sql = """SELECT json_build_object(
        'web_recent_users', (SELECT count(*) FROM app_user u WHERE u.last_seen_at >= CURRENT_TIMESTAMP - INTERVAL '5 minutes'
          AND NOT EXISTS (SELECT 1 FROM room_player rp JOIN game g ON g.room_id=rp.room_id WHERE rp.user_id=u.id AND g.status='active' AND g.all_disconnected_since IS NULL)),
        'active_games', (SELECT count(*) FROM game WHERE status='active' AND all_disconnected_since IS NULL));"""
    counts = json.loads(command('docker', 'exec', '-i', 'commanderzone-database-1', 'sh', '-c', 'psql -X -At -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"', input_text=sql))
    api = json.load(urllib.request.urlopen('http://127.0.0.1:8093/metrics', timeout=5))
    db = api['database']
    runtime = json.load(urllib.request.urlopen('http://127.0.0.1:8091/metrics', timeout=5))
    runtime_queue_utilization = max((100 * actor['actor.queue_depth'] / actor['actor.queue_capacity']
                                     for actor in runtime['actors'] if actor['actor.queue_capacity'] > 0), default=0)
    actor_counts = {actor['gameId']: actor['actor.queue_full_count'] for actor in runtime['actors']}
    previous_counts = previous.get('actors', {})
    queue_full = any(count > previous_counts.get(game, 0) for game, count in actor_counts.items()) if 'actors' in previous else False
    canceled = db['canceledAcquireCount']
    pool_canceled = canceled > previous.get('canceled_acquires', canceled)
    values = {**counts, 'cpu_percent': cpu_percent, 'memory_percent': memory_percent,
              'runtime_queue_utilization_percent': runtime_queue_utilization,
              'api_pool_utilization_percent': 100 * db['acquired'] / db['max'],
              }
    baseline = {'cpu': cpu, 'actors': actor_counts, 'canceled_acquires': canceled}
    return values, baseline, queue_full, pool_canceled


def evaluate(history, queue_full, pool_canceled=False):
    # Five consecutive one-minute samples for each threshold; saturation is immediate.
    level = 0
    reasons = []
    if len(history) >= 5 and all(
        s.get('web_recent_users', 0) >= 100 and s.get('active_games', 0) >= 10
        for s in history[-5:]
    ):
        level = 1
        reasons.append('web_recent_users>=100 and active_games>=10')
    for metric, thresholds in LIMITS.items():
        for index, threshold in enumerate(thresholds, 1):
            if len(history) >= 5 and all(isinstance(s.get(metric), (int, float)) and s[metric] >= threshold for s in history[-5:]):
                level = max(level, index)
                reasons.append(f'{metric}>={threshold}')
    if queue_full:
        level = 3
        reasons.append('runtime queue saturation increment')
    if pool_canceled:
        level = 3
        reasons.append('database acquisition canceled')
    return level, reasons


def main():
    state_path = Path(os.environ.get('CZ_CAPACITY_STATE', '/var/lib/commanderzone-capacity/state.json'))
    previous = json.loads(state_path.read_text()) if state_path.exists() else {}
    now = time.time()
    if now - previous.get('timestamp', 0) > 90:
        # A sampling gap invalidates the sustained window, not the counter.
        previous = {key: previous[key] for key in ('canceled_acquires', 'critical_until') if key in previous}
    values, baseline, queue_full, pool_canceled = sample(previous)
    history = [*previous.get('history', []), values][-5:]
    level, reasons = evaluate(history, queue_full, pool_canceled)
    # Keep a transient critical event visible across a five-minute HTTP probe.
    critical_until = max(previous.get('critical_until', 0), now + 360 if queue_full or pool_canceled else 0)
    if critical_until > now:
        level = 3
    state_path.parent.mkdir(parents=True, exist_ok=True)
    temp = state_path.with_suffix('.tmp')
    temp.write_text(json.dumps({**baseline, 'timestamp': now, 'history': history, 'critical_until': critical_until}))
    temp.replace(state_path)
    print(json.dumps({'level': LEVELS[level-1] if level else 'normal', 'reasons': reasons, 'values': values}), flush=True)
    status_path = Path(os.environ.get('CZ_CAPACITY_STATUS', '/var/lib/commanderzone-capacity-public/status.json'))
    publish_status(status_path, now, level)


def publish_status(path, timestamp, level):
    path.parent.mkdir(parents=True, exist_ok=True)
    temp = path.with_suffix('.tmp')
    temp.write_text(json.dumps({'timestamp': timestamp, 'level': level}))
    temp.chmod(0o644)
    temp.replace(path)


if __name__ == '__main__':
    main()
