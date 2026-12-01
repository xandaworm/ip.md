---
type: switch
ip: 10.99.0.2
connects_to: [console-srv, ups-01, pdu-a, pdu-b]
services: [mgmt-vlan]
---
Separate network for when the main one is down.
