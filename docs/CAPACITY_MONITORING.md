# Production capacity monitoring

Create external HTTP monitors for `https://www.commanderzone.com` and `https://api.commanderzone.com/healthz`. Enable email to info.dev.sunrise@gmail.com and push notifications in the UptimeRobot mobile app.

Create three HTTP monitors with five-minute intervals for `https://api.commanderzone.com/capacity/preventive`, `/capacity/warning` and `/capacity/critical` (same API origin). Each returns HTTP 200 below its threshold and 503 when exceeded, or when the latest sample is missing or older than 150 seconds. Higher severity also triggers lower thresholds. Responses expose only health status and are not cacheable.

The host collector runs independently of PHP. Five consecutive samples are required to cross a sustained threshold. A runtime queue-full increment triggers critical immediately and holds that level for six minutes so five-minute polling can observe it. A collector or server outage also triggers external alerts.

| Metric | Preventive | Warning | Critical |
| --- | ---: | ---: | ---: |
| Recent web users (5-minute presence proxy, excluding active games) | 70 | 85 | 100 |
| Active games (database status, excluding all-disconnected) | 15 | 20 | 25 |
| Host CPU % | 70 | 80 | 90 |
| Host RAM % | 70 | 80 | 90 |
| PHP queued requests | 5 | 10 | 50 |
| PHP processing p95 in ms (minimum 20 samples/minute) | 250 | 350 | 500 |

These are provisional capacity thresholds. PHP processing time excludes queue and network latency. External HTTP response timing and gameplay command p95/p99 need independent probes; the current runtime counter reports the latest command latency per actor, not a population percentile. Queue-full increments can be missed if an actor disappears between samples. Do not treat recent presence as an exact concurrent browser count or the active game threshold as a measured maximum.

Run the collector with a one-minute systemd timer. It writes internal state to `/var/lib/commanderzone-capacity/state.json` and publishes only timestamp and severity atomically to `/var/lib/commanderzone-capacity-public/status.json`. The production Compose override mounts the public directory read-only into the API.

After deploying the files, install or refresh the existing units on the host:

```bash
install -d -m 755 /var/lib/commanderzone-capacity-public
install -m 644 scripts/commanderzone-capacity.{service,timer} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now commanderzone-capacity.timer
systemctl start commanderzone-capacity.service
journalctl -u commanderzone-capacity.service -n 10
```

Verify all three URLs return 200 when healthy before creating the external monitors. Test alert and recovery delivery before relying on notifications.

The runtime queue utilization sample uses the busiest active actor's queue depth divided by its capacity. Sustained utilization at 70%, 85%, and 95% triggers preventive, warning and critical levels respectively. The existing immediate queue-full alarm remains active. Actor latency sample count, cumulative duration and maximum are available in the internal runtime metrics; these are cumulative actor-lifetime measurements, with the existing latest-latency field retained for compatibility.
