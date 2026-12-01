# File Server

- type: vm
- ip: 10.10.10.30

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| shares | smb |  | san-01/iscsi |  |
