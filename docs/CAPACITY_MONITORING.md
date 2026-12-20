# Production capacity monitoring

Create independent external HTTP monitors for `https://www.commanderzone.com` and `https://api.commanderzone.com/healthz`. Configure email contacts in UptimeRobot for info.dev.sunrise@gmail.com, reategui.92@gmail.com and albertaguileraperez@gmail.com, and complete any contact verification required by the service.

Create three Heartbeat monitors named CommanderZone capacity preventive, warning and critical. Configure a heartbeat interval of one minute with a grace period of at least two minutes where supported. Store their private URLs outside Git in `/etc/commanderzone-capacity.env`, as `CZ_HEARTBEAT_PREVENTIVE`, `CZ_HEARTBEAT_WARNING` and `CZ_HEARTBEAT_CRITICAL`. Restrict this file to root. Check the actual account's available monitor types, intervals and notification options before enabling alerts.

The host-side collector runs independently of PHP. It sends a heartbeat only while the corresponding severity is healthy. Five consecutive samples are required to cross a sustained threshold. A runtime queue-full increment triggers critical immediately and holds that level for five minutes. Collector failure or server outage also stops heartbeats. External HTTP alerts distinguish availability loss from capacity alerts. Heartbeat alerts can therefore arrive later than the five-minute evaluation window.

| Metric | Preventive | Warning | Critical |
| --- | ---: | ---: | ---: |
| Recent web users (5-minute presence proxy, excluding active games) | 70 | 85 | 100 |
| Active games (database status, excluding all-disconnected) | 15 | 20 | 25 |
| Host CPU % | 70 | 80 | 90 |
| Host RAM % | 70 | 80 | 90 |
| PHP queued requests | 5 | 10 | 50 |
| PHP processing p95 in ms (minimum 20 samples/minute) | 250 | 350 | 500 |

These are provisional capacity thresholds. PHP processing time excludes queue and network latency. External HTTP response timing and gameplay command p95/p99 need independent probes; the current runtime counter reports the latest command latency per actor, not a population percentile. Queue-full increments can be missed if an actor disappears between samples. Do not treat recent presence as an exact concurrent browser count or the active game threshold as a measured maximum.

Run the collector with a one-minute systemd timer on the production host. For a dry run, invoke `python3 scripts/capacity-monitor.py` without heartbeat variables. It writes local aggregate state to `/var/lib/commanderzone-capacity/state.json`; no account IDs or heartbeat URLs appear in the report. Verify recovery and notification delivery with a dedicated test monitor before enabling the three production heartbeat monitors.

After deploying the files and configuring the private heartbeat URLs:

```bash
install -m 644 scripts/commanderzone-capacity.{service,timer} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now commanderzone-capacity.timer
systemctl start commanderzone-capacity.service
journalctl -u commanderzone-capacity.service -n 10
```
