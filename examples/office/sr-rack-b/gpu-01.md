# GPU Server

- type: server
- rack: 9
- height: 4
- tags: 8x GPU

## Interfaces
| name | network | ip |
| --- | --- | --- |
| nic1 | dc | 10.10.1.20 |
| ipmi | oob | 10.99.0.40 |

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| inference-api | https |  | san-01/nvme |  |

## Notes
Bare metal, no hypervisor.
