# K8s Worker 1

- type: vm
- ip: 10.10.20.21

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| ingress | https |  | k8s-cp-1/kube-api |  |
