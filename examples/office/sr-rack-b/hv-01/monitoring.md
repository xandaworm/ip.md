# Monitoring

- type: vm
- ip: 10.10.10.20

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| prometheus | http | 9090 |  |  |
| alertmanager | http | 9093 |  |  |
