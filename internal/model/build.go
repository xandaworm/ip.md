package model

import (
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"sort"
	"strings"
)

// Build checks every cross-reference in the project and turns it into a
// drawable graph. It reports every problem at once. Warnings are things
// worth fixing that don't stop the diagram (an IP outside its subnet).
func Build(p *Project) (g *Graph, warnings []string, err error) {
	b := &builder{p: p, g: &Graph{Project: p, Devices: p.Devices, byID: map[string]*Device{}, cByID: map[string]*Container{}}}
	b.ids()
	b.networks()
	b.racks()
	b.links()
	b.services()
	b.rules()
	if len(b.errs) > 0 {
		return nil, b.warns, errors.Join(b.errs...)
	}
	return b.g, b.warns, nil
}

type builder struct {
	p     *Project
	g     *Graph
	errs  []error
	warns []string

	nets     map[string]*Network
	prefixes map[string]netip.Prefix
	svcFiles map[string]*Service
}

func (b *builder) errf(path string, line int, format string, args ...any) {
	loc := path
	if line > 0 {
		loc = fmt.Sprintf("%s:%d", path, line)
	}
	b.errs = append(b.errs, fmt.Errorf("%s: %s", loc, fmt.Sprintf(format, args...)))
}

// ids: every device and service file needs a unique ID.
func (b *builder) ids() {
	seen := map[string]string{} // id -> path
	for _, c := range b.p.Containers {
		b.g.cByID[c.ID] = c
	}
	for _, d := range b.p.Devices {
		if prev, dup := seen[d.ID]; dup {
			b.errf(d.Path, 0, "ID %q is already used by %s", d.ID, prev)
			continue
		}
		seen[d.ID] = d.Path
		b.g.byID[d.ID] = d
	}
	b.svcFiles = map[string]*Service{}
	for _, s := range b.p.ServiceFiles {
		if prev, dup := seen[s.ID]; dup {
			b.errf(s.Path, 0, "ID %q is already used by %s", s.ID, prev)
			continue
		}
		seen[s.ID] = s.Path
		b.svcFiles[s.ID] = s
	}
	for _, d := range b.p.Devices {
		if d.Host != "" {
			b.g.Edges = append(b.g.Edges, Edge{From: d.Host, To: d.ID, Kind: Hosted})
		}
	}
}

// networks: unique IDs, valid subnets, and every interface on a real network.
func (b *builder) networks() {
	b.nets = map[string]*Network{}
	b.prefixes = map[string]netip.Prefix{}
	root := filepath.Join(b.p.Path, "_index.md")
	for _, n := range b.p.Networks {
		if b.nets[n.ID] != nil {
			b.errf(root, n.Line, "network %q is defined twice", n.ID)
			continue
		}
		b.nets[n.ID] = n
		if n.Subnet != "" {
			pfx, err := netip.ParsePrefix(n.Subnet)
			if err != nil {
				b.errf(root, n.Line, "network %q: subnet %q is not a CIDR like 10.0.20.0/24", n.ID, n.Subnet)
				continue
			}
			b.prefixes[n.ID] = pfx.Masked()
		}
	}

	for _, d := range b.p.Devices {
		for i := range d.Interfaces {
			ifc := &d.Interfaces[i]
			addr, addrErr := netip.ParseAddr(ifc.IP)
			isDHCP := strings.EqualFold(ifc.IP, "dhcp")
			if ifc.IP != "" && !isDHCP && addrErr != nil {
				b.errf(d.Path, ifc.Line, "%q is not an IP address (or \"dhcp\")", ifc.IP)
				continue
			}
			if ifc.Network == "" {
				// ip shorthand without network: pick the subnet that holds it.
				if addrErr == nil {
					ifc.Network = b.networkFor(addr)
				}
				continue
			}
			if b.nets[ifc.Network] == nil {
				b.errf(d.Path, ifc.Line, "network %q is not defined in the root _index.md%s", ifc.Network, b.suggestNetworks())
				continue
			}
			if pfx, ok := b.prefixes[ifc.Network]; ok && addrErr == nil && !pfx.Contains(addr) {
				b.warns = append(b.warns, fmt.Sprintf("%s:%d: %s is outside network %q (%s)", d.Path, ifc.Line, ifc.IP, ifc.Network, pfx))
			}
		}
	}
}

func (b *builder) networkFor(addr netip.Addr) string {
	best, bestBits := "", -1
	for _, n := range b.p.Networks {
		if pfx, ok := b.prefixes[n.ID]; ok && pfx.Contains(addr) && pfx.Bits() > bestBits {
			best, bestBits = n.ID, pfx.Bits()
		}
	}
	return best
}

func (b *builder) suggestNetworks() string {
	if len(b.p.Networks) == 0 {
		return " (it has no ## Networks table)"
	}
	ids := make([]string, len(b.p.Networks))
	for i, n := range b.p.Networks {
		ids[i] = n.ID
	}
	return " (known: " + strings.Join(ids, ", ") + ")"
}

// racks: rack units fit in the rack and don't overlap.
func (b *builder) racks() {
	used := map[string][]*Device{} // rack ID -> devices with a unit
	for _, d := range b.p.Devices {
		if d.RackUnit == 0 {
			continue
		}
		c := b.g.cByID[d.Container]
		if c == nil || c.Kind != Rack || d.Host != "" {
			b.errf(d.Path, 0, "\"rack\" is only for physical devices inside a rack folder")
			continue
		}
		if top := d.RackUnit + d.Height - 1; top > c.Height {
			b.errf(d.Path, 0, "sits in units %d-%d, but rack %q is only %dU", d.RackUnit, top, c.ID, c.Height)
			continue
		}
		used[c.ID] = append(used[c.ID], d)
	}
	for _, devs := range used {
		sort.Slice(devs, func(i, j int) bool { return devs[i].RackUnit < devs[j].RackUnit })
		for i := 1; i < len(devs); i++ {
			prev, cur := devs[i-1], devs[i]
			if prevTop := prev.RackUnit + prev.Height - 1; cur.RackUnit <= prevTop {
				b.errf(cur.Path, 0, "rack unit %d overlaps %q (units %d-%d)", cur.RackUnit, prev.ID, prev.RackUnit, prevTop)
			}
		}
	}
}

// links: both ends exist; a link written on both ends is drawn once.
func (b *builder) links() {
	seen := map[string]bool{}
	for _, d := range b.p.Devices {
		for _, l := range d.Links {
			if l.To == d.ID {
				b.errf(l.Path, l.Line, "%q links to itself", d.ID)
				continue
			}
			if b.g.byID[l.To] == nil {
				b.errf(l.Path, l.Line, "links to %q, but no device has that ID", l.To)
				continue
			}
			a, z := l.From+"\x00"+l.Port, l.To+"\x00"+l.ToPort
			if a > z {
				a, z = z, a
			}
			// Without ports, one link per pair of devices.
			key := a + "\x01" + z
			if l.Port == "" && l.ToPort == "" {
				x, y := l.From, l.To
				if x > y {
					x, y = y, x
				}
				key = x + "\x01" + y
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			b.g.Edges = append(b.g.Edges, Edge{From: l.From, To: l.To, Kind: Cable, Label: l.Label})
		}
	}
}

// services: unique names per host; "depends on" points at something real.
func (b *builder) services() {
	for _, d := range b.p.Devices {
		names := map[string]bool{}
		for _, s := range d.Services {
			if s.ID != "" {
				continue // service files are checked by ID
			}
			if names[s.Name] {
				b.errf(s.Path, s.Line, "service %q is listed twice on %q", s.Name, d.ID)
			}
			names[s.Name] = true
		}
	}
	for _, d := range b.p.Devices {
		for _, s := range d.Services {
			for _, dep := range s.DependsOn {
				if msg := b.resolve(dep, false); msg != "" {
					b.errf(s.Path, s.Line, "service %q depends on %q: %s", s.Name, dep, msg)
				}
			}
		}
	}
}

// rules: "from" and "to" are networks, devices, or services.
func (b *builder) rules() {
	for _, r := range b.p.Rules {
		for _, end := range []struct{ col, ref string }{{"from", r.From}, {"to", r.To}} {
			if msg := b.resolve(end.ref, true); msg != "" {
				b.errf(r.Path, r.Line, "rule %s %q: %s", end.col, end.ref, msg)
			}
		}
		if a := strings.ToLower(r.Action); a != "" && a != "allow" && a != "deny" {
			b.errf(r.Path, r.Line, "action %q should be allow or deny", r.Action)
		}
	}
}

// resolve checks a reference: "device/service", a service file ID, a device
// ID, a unique service name, or (for rules) a network ID. It returns "" if
// it resolves, or why not.
func (b *builder) resolve(ref string, allowNetwork bool) string {
	if dev, svc, ok := strings.Cut(ref, "/"); ok {
		d := b.g.byID[dev]
		if d == nil {
			return fmt.Sprintf("no device %q", dev)
		}
		for _, s := range d.Services {
			if s.Name == svc || s.ID == svc {
				return ""
			}
		}
		return fmt.Sprintf("%q has no service %q", dev, svc)
	}
	if allowNetwork && b.nets[ref] != nil {
		return ""
	}
	if b.svcFiles[ref] != nil || b.g.byID[ref] != nil {
		return ""
	}
	var hosts []string
	for _, d := range b.p.Devices {
		for _, s := range d.Services {
			if s.Name == ref {
				hosts = append(hosts, d.ID)
			}
		}
	}
	switch len(hosts) {
	case 1:
		return ""
	case 0:
		what := "device or service"
		if allowNetwork {
			what = "network, device or service"
		}
		return "no " + what + " has that name"
	default:
		return fmt.Sprintf("more than one service has that name (on %s); write it as device/service", strings.Join(hosts, ", "))
	}
}
