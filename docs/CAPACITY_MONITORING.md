# Production capacity monitoring

Create external HTTP monitors for `https://www.commanderzone.com` and `https://api.commanderzone.com/healthz`. Enable email to info.dev.sunrise@gmail.com and push notifications in the UptimeRobot mobile app.

Create three HTTP monitors with five-minute intervals for `https://api.commanderzone.com/capacity/preventive`, `/capacity/warning` and `/capacity/critical` (same API origin). Each returns HTTP 200 below its threshold and 503 when exceeded, or when the latest sample is missing or older than 150 seconds. Higher severity also triggers lower thresholds. Responses expose only health status and are not cacheable.

The host collector samples once per minute. Sustained thresholds require five consecutive qualifying samples. A new PostgreSQL pool acquisition cancellation or runtime queue-full increment triggers critical on the next sample. The collector holds critical for six minutes after the latest event so the five-minute HTTP probe can observe it. The first pool counter reading establishes a baseline. A lower counter establishes a new baseline after a restart.

| Metric | Preventive | Warning | Critical |
| --- | ---: | ---: | ---: |
| Recent web users and active games together | 100 users and 10 games | — | — |
| Host CPU % | 70 | 80 | 90 |
| Host RAM % | 70 | 80 | 90 |
| API PostgreSQL pool utilization % | 70 | 85 | 95 |
| Busiest runtime actor queue utilization % | 70 | 85 | 95 |

For the combined demand alert, both counts must meet their threshold in each of the five samples. Recent web users are a five-minute activity estimate excluding players in active games. Active games exclude games where everyone has disconnected. Either count alone is informational. Connection readiness p95 is measured by the mixed k6 test. A sustained warning at 1.5 seconds requires production percentile telemetry. Queue-full increments can be missed if an actor disappears between samples.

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

The runtime queue utilization sample uses the busiest active actor's queue depth divided by its capacity. Actor latency sample count, cumulative duration and maximum are available in the internal runtime metrics; these are cumulative actor-lifetime measurements, with the existing latest-latency field retained for compatibility.
