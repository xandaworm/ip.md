---
type: firewall
ip: 10.0.0.2
connects_to: [core-sw-1, core-sw-2, dmz-sw]
services: [ha-standby, ips]
---
HA pair with fw-1. Standby.
