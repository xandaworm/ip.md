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

The full format is in [docs/spec.md](docs/spec.md). Racks and groups are drawn as boxes around their devices, VMs hang under their host, and links show their labels. Layout is done by [ELK](https://github.com/kieler/elkjs), which runs inside the binary, so no Node install is needed.

## Usage

Requires [Go](https://go.dev/dl/) 1.27 or newer (`brew install go` on macOS). Run the commands from the repo root.

Draw an SVG:

```
go run ./cmd/ipmd -o homelab.svg examples/homelab
```

Leave out `-o` to print the SVG to stdout.

Live preview (redraws in the browser every time you save a file):

```
go run ./cmd/ipmd watch examples/homelab --view physical
```

Then open http://localhost:8080. Use `--addr` to pick another port. `--view physical` is the default; the logical view (networks and traffic rules) is planned for v0.2.

The preview opens zoomed to fit the whole diagram:

| Action | How |
|---|---|
| Zoom | Scroll wheel or trackpad pinch (zooms toward the cursor) |
| Pan | Click and drag |
| Zoom in at a spot | Double-click (Shift + double-click zooms out) |
| Fit / actual size | **Fit** and **100%** buttons, or keys `0` and `1` |

If a file has an error, the page shows it with the file and line, and keeps the last good diagram until you fix it. Every problem is reported at once: unknown link targets, undefined networks, overlapping rack units, broken `depends on` references, and so on.

To build a standalone binary instead of using `go run`:

```
go build -o ipmd ./cmd/ipmd
./ipmd watch examples/homelab
```

## Examples

| Folder | What it shows |
|---|---|
| [examples/homelab/](examples/homelab/) | The layout from the spec: one rack, a Proxmox server with three VMs and a service file, networks, firewall rules |
| [examples/office/](examples/office/) | A four-floor office with a server room: 7 racks, 75 devices, HA firewalls, a DMZ, hypervisors, a Kubernetes cluster, storage, and out-of-band management |

## Planned features

- Physical view with devices drawn by rack unit and cables between ports (v0.1)
- Logical view: networks, services, and allowed traffic between zones (v0.2)
- Extension support

## License

[MIT](LICENSE). The bundled elkjs in [internal/layout/elkjs/](internal/layout/elkjs/) is under the [Eclipse Public License 2.0](internal/layout/elkjs/LICENSE.md).