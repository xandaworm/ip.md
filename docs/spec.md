# File format specifications

One Markdown file describes one device. The folder of files describes the network.

## Device file

A device file starts with a frontmatter block between two `---` lines. Anything after the block is free-form notes and is ignored by ip.md.

```markdown
---
name: switch
type: switch
ip: 10.0.0.2
connects_to:
  - nas
  - vm-server
services: [ssh, snmp]
---
8-port managed switch in the rack.
```

Markdown files **without** frontmatter (a `README.md`, notes) are not devices and are skipped.

## Fields

| Field         | Kind   | Required | Meaning |
|---------------|--------|----------|---------|
| `name`        | text   | no       | Unique device name. Defaults to the file name without `.md`. |
| `type`        | text   | no       | What it is. Sets the box color: `router`, `gateway`, `switch`, `firewall`, `server`, `host`, `vm`, `container`, `nas`, `storage`, `access-point`. Anything else is grey. |
| `ip`          | text   | no       | Address shown under the name. |
| `connects_to` | list   | no       | Names of devices **downstream** of this one (router → switch). Each link is drawn once, even if both sides list it. |
| `services`    | list   | no       | What runs on it. One line each in the box. |

Unknown fields are ignored, so files can carry extra data.

### Values

- `key: value`, one per line. Quotes around a value are optional.
- Lists are either inline `[a, b]` or one `- item` per line under an empty `key:`.
- Lines starting with `#` are comments.

## Folders

- **Groups:** every folder (`rack/`, `office/`) is drawn as a labelled box around its devices. Folders inside folders nest (`site/rack-a/`).
- **Hosting:** a folder with the same name as a device file holds the devices running on it. `vm-server/pihole.md` runs on `vm-server.md`, is drawn under it with a dashed line, and sits in the host's group box. A host folder is not drawn as a group of its own.
- Folders starting with `.` are skipped.

## Errors

ip.md stops and lists every problem when:

- two devices share a `name`
- `connects_to` names a device that doesn't exist, or the device itself
- a file has an opening `---` with no closing `---`
- `name`, `type`, or `ip` is given a list
