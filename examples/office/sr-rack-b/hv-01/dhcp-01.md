# DHCP / IPAM

- type: vm
- ip: 10.10.10.12

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| dhcp | dhcp |  | dc-01/dns |  |
