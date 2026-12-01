# Edge Router 1

- type: router
- rack: 1

## Interfaces
| name | network | ip |
| --- | --- | --- |
| wan0 | wan | 203.0.113.2 |
| mgmt | mgmt | 10.0.0.3 |

## Links
| to | port | to port | label | type |
| --- | --- | --- | --- | --- |
| [[fw-1]] | lan0 | outside | 10G |  |
| [[fw-2]] | lan1 | outside | 10G |  |

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| bgp |  | 179 |  |  |
