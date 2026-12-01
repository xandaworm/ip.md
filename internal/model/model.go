package model

import (
	"errors"
	"fmt"
)

// Device is one .md file: a single piece of hardware or a VM.
type Device struct {
	Name       string
	Type       string
	IP         string
	ConnectsTo []string // names of devices downstream of this one
	Services   []string
	Host       string // name of the device this one runs on ("" if none)
	Group      string // folder it sits in, like "rack" or "site/rack-a" ("" at the top)
	Path       string // source file, for error messages
}

// EdgeKind says what an edge means.
type EdgeKind int

const (
	// Link is a network connection from connects_to.
	Link EdgeKind = iota
	// Hosted means From runs To (a server running a VM).
	Hosted
)

// Edge joins two devices by name.
type Edge struct {
	From, To string
	Kind     EdgeKind
}

// Graph is every device and how they relate.
type Graph struct {
	Devices []*Device
	Edges   []Edge
	byName  map[string]*Device
}

// Device returns the device with the given name, or nil.
func (g *Graph) Device(name string) *Device { return g.byName[name] }

// Build checks the devices and turns them into a graph. It reports every
// duplicate name and unknown connects_to reference at once.
func Build(devices []*Device) (*Graph, error) {
	g := &Graph{Devices: devices, byName: map[string]*Device{}}
	var errs []error

	for _, d := range devices {
		if prev, dup := g.byName[d.Name]; dup {
			errs = append(errs, fmt.Errorf("device name %q is used twice (%s and %s)", d.Name, prev.Path, d.Path))
			continue
		}
		g.byName[d.Name] = d
	}

	seen := map[[2]string]bool{} // links are undirected for de-duplication
	for _, d := range devices {
		if d.Host != "" {
			g.Edges = append(g.Edges, Edge{From: d.Host, To: d.Name, Kind: Hosted})
		}
		for _, to := range d.ConnectsTo {
			if to == d.Name {
				errs = append(errs, fmt.Errorf("%s: %q connects to itself", d.Path, d.Name))
				continue
			}
			if g.byName[to] == nil {
				errs = append(errs, fmt.Errorf("%s: connects_to %q, but no device has that name", d.Path, to))
				continue
			}
			key := [2]string{d.Name, to}
			if key[0] > key[1] {
				key[0], key[1] = key[1], key[0]
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			g.Edges = append(g.Edges, Edge{From: d.Name, To: to, Kind: Link})
		}
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return g, nil
}
