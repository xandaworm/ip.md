# Firewall 2 (standby)

- type: firewall
- rack: 4

## Interfaces
| name | network | ip |
| --- | --- | --- |
| outside | wan | dhcp |
| inside | mgmt | 10.0.0.2 |

## Links
| to | port | to port | label | type |
| --- | --- | --- | --- | --- |
| [[core-sw-1]] | inside | te2/1 | 40G |  |
| [[core-sw-2]] | inside2 | te2/1 | 40G |  |

## Notes
HA standby. Takes over in under a second.
