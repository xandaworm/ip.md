# Mail Gateway

- type: server
- rack: 12
- ip: 172.16.0.25

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| smtp |  | 25 |  | wan |
| spam-filter |  |  |  |  |
