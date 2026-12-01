# Core Switch 2

- type: switch
- rack: 6
- ip: 10.0.0.12

## Links
| to | port | to port | label | type |
| --- | --- | --- | --- | --- |
| [[tor-sw-a]] | te1/10 | uplink2 | 100G |  |
| [[tor-sw-b]] | te1/11 | uplink2 | 100G |  |
| [[f1-dist]] | te1/20 | uplink2 | 10G fibre | fiber |
| [[f2-dist]] | te1/21 | uplink2 | 10G fibre | fiber |
| [[f3-dist]] | te1/22 | uplink2 | 10G fibre | fiber |
| [[f4-dist]] | te1/23 | uplink2 | 10G fibre | fiber |

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| vrrp-backup |  |  |  |  |
