# Firewall 1 (active)

- type: firewall
- rack: 3

## Interfaces
| name | network | ip |
| --- | --- | --- |
| outside | wan | dhcp |
| inside | mgmt | 10.0.0.1 |
| dmz | dmz | 172.16.0.1 |

## Links
| to | port | to port | label | type |
| --- | --- | --- | --- | --- |
| [[core-sw-1]] | inside | te1/1 | 40G |  |
| [[core-sw-2]] | inside2 | te1/1 | 40G |  |
| [[dmz-sw]] | dmz | port1 | 10G |  |
| [[fw-2]] | ha | ha | HA sync |  |

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| vpn | wireguard |  |  | wan |
| ips |  |  |  |  |

## Rules
| from | to | app | port | protocol | action | note |
| --- | --- | --- | --- | --- | --- | --- |
| wan | waf/https | https |  |  |  | Public sites |
| wan | mail-gw/smtp |  | 25 | tcp |  | Inbound mail |
| wan | fw-1/vpn | wireguard |  |  |  | Remote staff |
| corp-f1 | dc |  |  |  |  |  |
| corp-f2 | dc |  |  |  |  |  |
| corp-f3 | dc |  |  |  |  |  |
| corp-f4 | dc |  |  |  |  |  |
| corp-f2 | k8s | https |  |  |  | Engineers reach cluster ingress |
| dc | wan |  |  |  |  |  |
| guest | wan |  |  |  |  | Guests get internet only |
| guest | dc |  |  |  | deny |  |
| dmz | dc |  |  |  | deny | DMZ never reaches inside |

## Notes
HA pair with fw-2. Rules live here; fw-2 mirrors them.
