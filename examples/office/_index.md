# Office HQ

- direction: down
- default policy: deny

## Networks
| id | name | vlan | subnet | color |
| --- | --- | --- | --- | --- |
| wan | Internet |  |  |  |
| mgmt | Network management | 10 | 10.0.0.0/24 |  |
| dc | Data centre | 20 | 10.10.0.0/16 |  |
| k8s | Kubernetes | 22 | 10.10.20.0/24 | purple |
| dmz | DMZ | 30 | 172.16.0.0/24 | red |
| oob | Out-of-band | 99 | 10.99.0.0/24 |  |
| corp-f1 | Floor 1 | 101 | 10.21.0.0/16 |  |
| corp-f2 | Floor 2 | 102 | 10.22.0.0/16 |  |
| corp-f3 | Floor 3 | 103 | 10.23.0.0/16 |  |
| corp-f4 | Floor 4 | 104 | 10.24.0.0/16 |  |
| guest | Guest Wi-Fi | 200 | 10.30.0.0/16 | orange |
