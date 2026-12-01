---
type: firewall
ip: 172.16.0.10
connects_to: [web-01, web-02]
services: [tls-termination, waf]
---
Public-facing reverse proxy.
