# Plex

- type: service
- app: http
- port: 32400
- depends on: nas/smb, [[pihole]]

## Notes
Plex server for streaming. `port` is written out because Plex doesn't use http's usual 80.
