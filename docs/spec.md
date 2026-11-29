# IP.MD File Format Specifications (v0.1)

## Overview
Inside a project, each device is described once in its own `.md` file. IP.MD draws different views from the same data.

Everything is plain Markdown: **headings**, **lists**, and **tables**. Links between devices are normal `[[wikilinks]]`.

| View | Display | Built from |
| :---: | :---: | :---: |
| Physical | Racks, devices by rack unit, cables between physical ports | folders, `rack`, `## Links` |
| Logical | Network/VLAN zones, devices and their services, allowed traffic between zones | `## Networks`, `## Interfaces`, `## Services`, `## Rules` |

Commands: `ipmd watch homelab --view physical` / `--view logical`

## Project Layout
```
homelab/                    # project root folder
|――_index.md                # project settings & network definitions (i.e. VLANs)
|――rack1/                   # top level folder defines racks
|   |――_index.md            # describes the rack
|   |――router.md            # .md files are device definitions
|   |――switch.md
|   |――proxmox1.md
|   |――proxmox1/            # folders with the same name as a device define its insides
|       |――vm-ntp.md        # .md files inside a device folder define virtual machines or containers
|       |――vm-dns.md
|――_closet/                 # _ defines a group for unracked devices like modems, clients, cloud, etc.
|   |――_index.md            # describes the group
|   |――isp-modem.md
|――_clients/
|   |――laptop.md
```

**Layout Specifications**
1. Top level folders are racks. Folder names starting with `_` are groups of unracked devices.
2. Each `.md` file is one device. Its name without `.md` is its ID.
3. A folder named after a device ID holds its VMs or containers. Any file inside the folder runs on that device (i.e. `proxmox1.md` and `proxmox1/`).
4. A file named `_index.md` describes the folder it is placed in (project root, rack, or group). It does not represent a device.
5. All IDs must be unique.
6. `README.md` and any non-`.md` file is ignored.

## How a file is read
Every file follows the same pattern:

```markdown
# Display Name            ← H1 heading = the name

- type: server            ← properties: a bullet list of "key: value" right under the H1
- rack: 10
- height: 2

## Interfaces             ← known H2 sections hold data, written as tables or lists
| name | network | ip |
| --- | --- | --- |
| eno1 | servers | 10.0.20.11 |

## Notes                  ← any other heading (or text) is free notes
Anything you like.
```

**Rules for reading**
1. **Name**: the first `# H1` heading. If there is none, the name is the ID.
2. **Properties**: the first bullet list after the H1, one `key: value` per line. Keys are case-insensitive, and `**bold**` keys are allowed (`- **type:** server`).
3. **Sections**: these H2 headings are data (case-insensitive): `## Interfaces`, `## Links`, `## Services`, `## Rules`, and `## Networks` (project `_index.md` only).
4. **Tables**: the header row names the columns. Columns can be in any order, and unknown columns are kept for extensions. Empty cells mean "not set".
5. **Lists in a cell**: separate values with commas (`80, 443`).
6. **References**: other devices can be written as `switch` or `[[switch]]`. Both mean the same thing, and the brackets make them clickable in Obsidian. Don't use `[[switch|alias]]` inside tables, because the `|` breaks the table.
7. **Everything else** (paragraphs, other headings, images) is free notes and is ignored by the renderer in v0.1.

## Project settings & Networks (root `_index.md`)
Networks are defined once in the project's root `_index.md` and referenced by their `id`.

```markdown
# Homelab

- direction: down

## Networks
| id | name | vlan | subnet | color |
| --- | --- | --- | --- | --- |
| mgmt | Management | 10 | 10.0.10.0/24 | |
| servers | Servers | 20 | 10.0.20.0/24 | |
| iot | IoT | 30 | 10.0.30.0/24 | orange |
| wan | Internet | | | |
```

| Column | Required | View | Definition |
| :---: | :---: | :---: | :---: |
| `id` | yes | logical | Referenced by devices and rules |
| `name` | no | logical | Display name |
| `vlan` | no | logical | VLAN tag |
| `subnet` | no | logical | CIDR subnet. IP.MD warns if a device IP is outside it |
| `color` | no | logical | Zone color in the diagram |

Project properties: `direction` (`down` or `right`, layout direction), `default policy` (`deny` default, or `allow`. See Traffic Rules).

## Device file

```markdown
# Proxmox 01

- type: server
- rack: 10
- height: 2

## Interfaces
| name | network | ip |
| --- | --- | --- |
| eno1 | servers | 10.0.20.11 |
| ipmi | mgmt | 10.0.10.11 |

## Links
| to | port | to port | label |
| --- | --- | --- | --- |
| [[switch]] | eno1 | port2 | 10G |

## Services
| name | app | port |
| --- | --- | --- |
| proxmox-ui | https | 8006 |

## Notes
Primary Proxmox hypervisor.
```

**Properties**
| Property | Required | View | Definition |
| :---: | :---: | :---: | :---: |
| `type` | yes | both | `router`, `firewall`, `switch`, `server`, `nas`, `ap`, `vm`, `container`, `service`, `pdu`, `patch-panel`, `other` |
| `id` | no | both | Overrides the default file-name ID |
| `rack` | no | physical | Bottom rack unit the device sits in (1 = bottom) |
| `height` | no | physical | Height in rack units (U). Default 1 |
| `ip` | no | logical | Shorthand for a single interface (see below) |
| `network` | no | logical | Goes with `ip`: the network of that single interface |
| `tags` | no | both | Free labels, comma separated |

The display name comes from the `# H1`, so there is no `name` property.

**Shorthand** for devices on one network. Use properties instead of an `## Interfaces` table:
```markdown
# Pi-hole

- type: vm
- ip: 10.0.20.10
- network: servers
```
If `network` is left out, IP.MD picks the network whose subnet contains the IP. Using both `ip` and `## Interfaces` on one device is an error.

## Interfaces
Which networks a device sits on.

```markdown
## Interfaces
| name | network | ip |
| --- | --- | --- |
| eno1 | servers | 10.0.20.11 |
| ipmi | mgmt | dhcp |
```

| Column | Required | Definition |
| :---: | :---: | :---: |
| `name` | no | Interface label |
| `network` | yes | Network `id` from the root `_index.md` |
| `ip` | no | IP address, or `dhcp` |

## Links (physical connections)
Write each link once, on either end. IP.MD treats it as two-way.

```markdown
## Links
| to | port | to port | label | type | vlans |
| --- | --- | --- | --- | --- | --- |
| [[switch]] | eno1 | port2 | 10G | ethernet | 10, 20 |
| [[nas]] | eno2 | eth1 | 10G direct | | |
```

| Column | Required | Definition |
| :---: | :---: | :---: |
| `to` | yes | The other device |
| `port` | no | Port on THIS device |
| `to port` | no | Port on the OTHER device |
| `label` | no | Text on the line |
| `type` | no | `ethernet` (default), `fiber`, `wifi`, `vpn` |
| `vlans` | no | VLANs carried (trunk), shown as a label in the physical view |

**Shorthand**: when you don't need ports, use a plain list:
```markdown
## Links
- [[switch]]
- [[router]]
```

## Services
A service is something running on a device (DNS, NTP, web apps, etc.).

#### Small services
Written as a table on the host:

```markdown
## Services
| name | app | port | protocol | url | depends on | expose |
| --- | --- | --- | --- | --- | --- | --- |
| pihole | dns | | | http://10.0.20.10/admin | | |
| reverse-proxy | https | | | | [[plex]] | wan |
```

#### Big services
Large services get their own `.md` file with `type: service`, inside the host's folder:

```
|――proxmox1/
|   |――vm-media.md    # md file for a VM
|   |――vm-media/      # folder for the VM
|       |――plex.md    # service file
```

```markdown
# Plex

- type: service
- app: http
- port: 32400
- depends on: nas/smb, [[pihole]]

## Notes
Plex server for streaming.
```
Here `port` is written out because Plex doesn't use http's usual 80.

#### Service fields (table columns, or properties in a service file)
| Field | Required | View | Definition |
| :---: | :---: | :---: | :---: |
| `name` | table: yes / file: no | logical | Unique on the host. A service file uses its `# H1` / file name |
| `app` | no | logical | Common app (`dns`, `http`, `https`, `smb`, `nfs`, `ssh`...). Sets the label and fills in `port`/`protocol` |
| `port` | no | logical | Number or list: `80, 443` |
| `protocol` | no | logical | `tcp` or `udp` |
| `url` | no | logical | Preview link |
| `expose` | no | logical | Network the service is reachable from, like `wan` for internet-exposed apps |
| `depends on` | no | logical | Services this one needs. `device/service` for a table service, or `[[file]]` / the name for a service file |

**Referencing services**: a service in a table is `device/service` (`nas/smb`). A service file can be referenced by its name (`pihole`) or as a wikilink (`[[plex]]`). A bare name works if it is unique in the project.

#### Default apps
Well-known apps IP.MD recognizes. Anything written explicitly overrides these.

| `app` | Port | Protocol |
| :---: | :---: | :---: |
| `http` | 80 | tcp |
| `https` | 443 | tcp |
| `dns` | 53 | tcp + udp |
| `ssh` | 22 | tcp |
| `smb` | 445 | tcp |
| `dhcp` | 67 | udp |
| `nfs` | 2049 | tcp + udp |
| `wireguard` | 51820 | udp |

## Traffic Rules
Rules describe allowed traffic, usually written on the router/firewall device that enforces them.

```markdown
## Rules
| from | to | app | port | protocol | action | note |
| --- | --- | --- | --- | --- | --- | --- |
| iot | vm-dns/pihole | dns | | | allow | IoT may only use DNS |
| servers | wan | | | | | |
| wan | vm-media/reverse-proxy | https | | | | Port-forward |
```

- Rules are all one way (`from` starts the connection; replies are implied).
- Traffic between different networks is **denied by default** unless a rule allows it. Traffic within one network is always allowed. (Project property `default policy: allow` changes this.)
- Deny rules override allow rules.
- An empty `port` / `protocol` means any.
- An empty `action` means allow.
- `app` fills in `port` and `protocol` from the default apps table.

| Column | Required | View | Definition |
| :---: | :---: | :---: | :---: |
| `from` | yes | logical | Source: network ID, device ID, or `device/service` |
| `to` | yes | logical | Destination: same kinds as `from` |
| `app` | no | logical | Default app, fills in `port`/`protocol` |
| `port` | no | logical | Traffic port(s) |
| `protocol` | no | logical | `tcp` or `udp` |
| `action` | no | logical | `allow` or `deny` |
| `note` | no | logical | Label/note for the rule |

## `_index.md` in racks and groups
#### Rack
```markdown
# Main Rack

- height: 42
- location: Storage Room

Notes about the rack go here (power circuit, UPS...).
```
`height` is the total rack units (default 42).

#### Group (unracked)
```markdown
# Network Closet

- location: Network Room
```

Without an `_index.md`, a rack or group is named after its folder (without the `_`).


## Scope
- v0.1: Parse everything (logical and physical elements), render the physical view
- v0.2: Render the logical view
