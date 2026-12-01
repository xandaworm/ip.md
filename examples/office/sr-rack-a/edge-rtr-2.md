# Edge Router 2

- type: router
- rack: 2

## Interfaces
| name | network | ip |
| --- | --- | --- |
| wan0 | wan | 198.51.100.2 |
| mgmt | mgmt | 10.0.0.4 |

## Links
| to | port | to port | label | type |
| --- | --- | --- | --- | --- |
| [[fw-1]] | lan1 | outside2 | 10G |  |
| [[fw-2]] | lan0 | outside2 | 10G |  |

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| bgp |  | 179 |  |  |
