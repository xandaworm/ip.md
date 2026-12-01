# Router

- type: router
- rack: 11

## Interfaces
| name | network | ip |
| --- | --- | --- |
| wan0 | wan | dhcp |
| lan.10 | mgmt | 10.0.10.1 |
| lan.20 | servers | 10.0.20.1 |
| lan.30 | iot | 10.0.30.1 |
| lan.40 | clients | 10.0.40.1 |

## Links
| to | port | to port | label |
| --- | --- | --- | --- |
| [[switch]] | lan | port1 | 10G trunk |

## Services
| name | app | expose |
| --- | --- | --- |
| dhcp | dhcp | |
| vpn | wireguard | wan |

## Rules
| from | to | app | port | protocol | action | note |
| --- | --- | --- | --- | --- | --- | --- |
| iot | vm-dns/pihole | dns | | | | IoT may only use DNS |
| clients | servers | | | | | |
| servers | wan | | | | | |
| wan | vm-media/reverse-proxy | https | | | | Port-forward |
| iot | clients | | | | deny | Keep IoT off laptops |

## Notes
Inter-VLAN routing and the firewall live here.
