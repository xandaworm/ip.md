# Homelab Example

A small home network laid out the way [docs/spec.md](../../docs/spec.md) describes it:

- `rack1/`: a 12U rack with the router, switch, a Proxmox server, a NAS and a PDU
- `rack1/proxmox1/`: three VMs running on the Proxmox server, and `vm-media/plex.md`, a service file
- `_closet/` and `_clients/`: unracked devices (the ISP modem; the access point and its wireless clients)
- `_index.md`: the project's networks (VLANs) and settings

Draw it from the repo root:

```
go run ./cmd/ipmd -o homelab.svg examples/homelab
```
