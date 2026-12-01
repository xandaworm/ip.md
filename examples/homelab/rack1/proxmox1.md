# Proxmox 01

- type: server
- rack: 5
- height: 2

## Interfaces
| name | network | ip |
| --- | --- | --- |
| eno1 | servers | 10.0.20.11 |
| ipmi | mgmt | 10.0.10.11 |

## Services
| name | app | port |
| --- | --- | --- |
| proxmox-ui | https | 8006 |

## Notes
Primary Proxmox hypervisor.
