---
type: switch
ip: 10.0.0.12
connects_to: [tor-sw-a, tor-sw-b, f1-dist, f2-dist, f3-dist, f4-dist]
services: [vlan-routing, vrrp-backup]
---
Stacked with core-sw-1.
