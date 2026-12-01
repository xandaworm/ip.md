---
type: switch
ip: 10.0.0.11
connects_to: [tor-sw-a, tor-sw-b, f1-dist, f2-dist, f3-dist, f4-dist, oob-sw, wlc-01]
services: [vlan-routing, vrrp-primary]
---
Stacked with core-sw-2.
