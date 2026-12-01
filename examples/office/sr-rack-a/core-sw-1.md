# Core Switch 1

- type: switch
- rack: 5
- ip: 10.0.0.11

## Links
| to | port | to port | label | type |
| --- | --- | --- | --- | --- |
| [[tor-sw-a]] | te1/10 | uplink1 | 100G |  |
| [[tor-sw-b]] | te1/11 | uplink1 | 100G |  |
| [[f1-dist]] | te1/20 | uplink1 | 10G fibre | fiber |
| [[f2-dist]] | te1/21 | uplink1 | 10G fibre | fiber |
| [[f3-dist]] | te1/22 | uplink1 | 10G fibre | fiber |
| [[f4-dist]] | te1/23 | uplink1 | 10G fibre | fiber |
| [[oob-sw]] | mgmt0 | port1 | 1G |  |
| [[wlc]] | te1/30 | port1 | 10G |  |

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| vrrp-primary |  |  |  |  |
