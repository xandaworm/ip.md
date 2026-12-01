# Grafana

- type: service
- app: http
- port: 3000
- depends on: monitoring/prometheus, siem/log-ingest

## Notes
Dashboards for every rack. A service file, so it can carry its own notes.
