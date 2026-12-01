# Core Switch

- type: switch
- rack: 10
- ip: 10.0.10.2

## Links
| to | port | to port | label | vlans |
| --- | --- | --- | --- | --- |
| [[proxmox1]] | port2 | eno1 | 10G | 10, 20 |
| [[nas]] | port3 | eth0 | 10G | 20 |
| [[ap]] | port8 | eth0 | 1G PoE | 30, 40 |
