# IP.MD

**Network diagrams as code in Markdown**

IP.MD turns a set of Markdown files into a network diagram.
(Early Development)

## How it works

```
homelab/
|――_index.md          # project settings and networks (VLANs)
|――rack1/             # top-level folders are racks
|   |――_index.md      # describes the rack
|   |――router.md      # each .md file is one device
|   |――switch.md
|   |――proxmox1.md
|   |――proxmox1/      # a folder named after a device holds what runs on it
|       |――vm-dns.md
|――_closet/           # "_" folders are groups of unracked devices
|   |――isp-modem.md
```

Each `.md` file describes one device in plain Markdown: the `# H1` is its name, a bullet list holds its properties, and `##` sections hold tables of interfaces, links, services and firewall rules.

```markdown
# Proxmox 01

- type: server
- rack: 5
- height: 2

## Interfaces
| name | network | ip |
| --- | --- | --- |
| eno1 | servers | 10.0.20.11 |

## Links
| to | port | to port | label |
| --- | --- | --- | --- |
| [[switch]] | eno1 | port2 | 10G |
```

The full format is in [docs/spec.md](docs/spec.md). Racks are drawn as rack elevations: one numbered row per unit (U1 at the bottom), each device in its own slots at its real height, and cables leaving the rack at the device they plug into. Runs of 4 or more empty units fold into one band ("U13–42 · 30U free"). The VMs and containers on a racked server are stacked in one card next to the rack, joined to the server by a single line. Devices in a rack folder without a `rack` unit sit beside the rack. The loose devices of a group (access points, printers, clients) are packed into a grid of one or two columns rather than one long row. Groups are drawn as dashed boxes around their devices, and links show their labels. Layout is done by [ELK](https://github.com/kieler/elkjs).

## Install

**Prebuilt binary:** download the archive for your OS from the [releases page](https://github.com/xandaworm/ip.md/releases), unpack it, and put `ipmd` (`ipmd.exe` on Windows) somewhere on your `PATH`.

**With Go:** requires [Go](https://go.dev/doc/install) 1.27 or newer. Run `go install github.com/xandaworm/ip.md/cmd/ipmd@latest`.

Check it worked with `ipmd --version`.

## Usage

**Live Preview**
`ipmd watch my-network`, `my-network` is your project root. You can try it with one of the [examples](examples/)

**Save an SVG**
`ipmd -o my-network-diagram.svg my-network`. Exclusion of `-o` results in the SVG written to stdout.

**Check the files**
`ipmd check my-network` reports every error in the files without drawing anything, and exits non-zero if there are any. It's fast enough for CI or a pre-commit hook. Add `--strict` to fail on warnings too (an IP outside its network's subnet, say).

**Views**
`--view physical` is the default setting, `--view logical` is a planned addition

## Development

Run from the repo root with `go run`:

```
go run ./cmd/ipmd watch examples/homelab
go run ./cmd/ipmd -o homelab.svg examples/homelab
```
Build a standalone binary (ipmd.exe on Windows, ipmd elsewhere):

```
go build ./cmd/ipmd
```

## Examples

| Folder | What it shows |
|---|---|
| [examples/homelab/](examples/homelab/) | The layout from the spec: one rack, a Proxmox server with three VMs and a service file, networks, firewall rules |
| [examples/office/](examples/office/) | A four-floor office with a server room: 7 racks, 75 devices, HA firewalls, a DMZ, hypervisors, a Kubernetes cluster, storage, and out-of-band management |

## Planned features

- Physical view: devices drawn by rack unit (done); cables between individual ports (v0.1)
- Logical view: networks, services, and allowed traffic between zones (v0.2)
- Extension support

## License

[MIT](LICENSE). The bundled elkjs in [internal/layout/elkjs/](internal/layout/elkjs/) is under the [Eclipse Public License 2.0](internal/layout/elkjs/LICENSE.md).