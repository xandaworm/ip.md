# IP.MD

**Network diagrams as code in Markdown**

IP.MD turns a set of Markdown files into a network diagram.
(Early Development)

## How it works

```
network/
|――rack/
|   |――router.md
|   |――switch.md
|   |――vm-server.md
|   |――vm-server/
|       |――vm.md
```

Each `.md` file describes a singular device and its information (name, type, IP, connections, and services). IP.MD reads the folder, lays it out, and draws an SVG. The file format is in [docs/spec.md](docs/spec.md).

```markdown
---
name: switch
type: switch
ip: 10.0.0.2
connects_to: [nas, vm-server]
services: [ssh]
---
```

Folders like `rack/` are drawn as boxes around their devices, and devices in `vm-server/` hang under `vm-server.md`. Layout is done by [ELK](https://github.com/kieler/elkjs), which runs inside the binary, so no Node install is needed.

## Usage

Requires [Go](https://go.dev/dl/) 1.27 or newer (`brew install go` on macOS). Run the commands from the repo root.

Draw an SVG:

```
go run ./cmd/ipmd -o homelab.svg examples/homelab
```

Leave out `-o` to print the SVG to stdout.

Live preview (redraws in the browser every time you save a file):

```
go run ./cmd/ipmd serve examples/homelab
```

Then open http://localhost:8080. Use `-addr` to pick another port.

The preview opens zoomed to fit the whole diagram:

| Action | How |
|---|---|
| Zoom | Scroll wheel or trackpad pinch (zooms toward the cursor) |
| Pan | Click and drag |
| Zoom in at a spot | Double-click (Shift + double-click zooms out) |
| Fit / actual size | **Fit** and **100%** buttons, or keys `0` and `1` |

If a file has an error, the page shows it and keeps the last good diagram until you fix it.

To build a standalone binary instead of using `go run`:

```
go build -o ipmd ./cmd/ipmd
./ipmd serve examples/homelab
```

## Examples

| Folder | What it shows |
|---|---|
| [examples/homelab/](examples/homelab/) | A small home network: 8 devices, one rack, a VM server with two VMs |
| [examples/office/](examples/office/) | A four-floor office with a server room: 76 devices, HA firewalls, a DMZ, hypervisors, a Kubernetes cluster, storage, and out-of-band management |

## Planned features

- Service mapping
- Extension support

## License

[MIT](LICENSE). The bundled elkjs in [internal/layout/elkjs/](internal/layout/elkjs/) is under the [Eclipse Public License 2.0](internal/layout/elkjs/LICENSE.md).