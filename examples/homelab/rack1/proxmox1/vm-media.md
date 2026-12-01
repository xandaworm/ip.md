# Media

- type: vm
- ip: 10.0.20.20

## Services
| name | app | depends on | expose |
| --- | --- | --- | --- |
| reverse-proxy | https | [[plex]] | wan |
