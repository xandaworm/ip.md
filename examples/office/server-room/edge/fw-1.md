---
type: firewall
ip: 10.0.0.1
connects_to: [core-sw-1, core-sw-2, dmz-sw, vpn-gw]
services: [ha-active, ips]
---
HA pair with fw-2. Active.
