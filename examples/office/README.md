# Office Example

A four-floor office building with a server room, written in the [spec](../../docs/spec.md) format. 7 racks, 5 groups, 75 devices.

| Folder | What's in it |
|---|---|
| `_index.md` | 11 networks: management, data centre, Kubernetes, DMZ, out-of-band, one per floor, guest Wi-Fi |
| `_internet/` | Two ISP uplinks, primary fibre and backup cable |
| `sr-rack-a/` | Edge routers, HA firewall pair (with the traffic rules), core switches, wireless controller, DMZ switch, web app firewall, web and mail servers |
| `sr-rack-b/` | Top-of-rack switches, three hypervisors running 13 VMs (domain controllers, monitoring, SIEM, Git, CI, a Kubernetes cluster), a GPU server, and `hv-01/monitoring/grafana.md`, a service file |
| `sr-rack-c/` | SAN, backup NAS, tape library, UPS, PDUs, and the out-of-band switch and console server |
| `floor-N-idf/` | Each floor's comms cupboard rack: distribution and access switches |
| `_floor-N/` | Each floor's unracked devices: Wi-Fi APs, printers, plus a badge controller, lab bench, VoIP gateway and boardroom AV |

Most devices use the `ip` shorthand and let IP.MD pick the network from its subnet.

Draw it from the repo root:

```
go run ./cmd/ipmd -o office.svg examples/office
```

Or watch it live:

```
go run ./cmd/ipmd watch examples/office
```
