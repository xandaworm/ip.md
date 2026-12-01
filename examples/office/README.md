# Office Example

A four-floor office building with a server room. 76 devices.

| Folder | What's in it |
|---|---|
| `isp-a.md`, `isp-b.md` | Two internet uplinks, primary and backup |
| `server-room/edge/` | Two BGP edge routers, an HA firewall pair, the VPN gateway |
| `server-room/dmz/` | Isolated DMZ: web application firewall, two web servers, mail gateway |
| `server-room/core/` | Stacked core switches and the wireless controller |
| `server-room/compute/` | Two top-of-rack switches, three hypervisors running 13 VMs (domain controllers, monitoring, SIEM, Git, CI, a Kubernetes cluster), and a bare-metal GPU server |
| `server-room/storage/` | SAN, backup NAS, and a tape library for offsite copies |
| `server-room/oob/` | Out-of-band management network: console server, UPS, PDUs |
| `floors/floor-1/` … `floor-4/` | A distribution switch per floor, access switches, Wi-Fi APs, printers, plus a badge controller, a hardware lab, a VoIP gateway and boardroom AV |

Most files leave out `name`, so the device takes its file name.

Draw it from the repo root:

```
go run ./cmd/ipmd -o office.svg examples/office
```

Or watch it live:

```
go run ./cmd/ipmd serve examples/office
```
