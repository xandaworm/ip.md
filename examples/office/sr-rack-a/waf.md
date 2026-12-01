# Web App Firewall

- type: firewall
- rack: 9
- ip: 172.16.0.10

## Links
| to | port | to port | label | type |
| --- | --- | --- | --- | --- |
| [[web-01]] | eth1 | eth0 | 10G |  |
| [[web-02]] | eth2 | eth0 | 10G |  |

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| https | https |  | web-01/app, web-02/app | wan |
