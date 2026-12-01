# K8s Control Plane

- type: vm
- ip: 10.10.20.10

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| kube-api | https | 6443 |  |  |
| etcd |  | 2379 |  |  |
