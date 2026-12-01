package model

import (
	"strings"
	"testing"
)

func project() *Project {
	return &Project{
		Path:       "proj",
		Networks:   []*Network{{ID: "servers", Subnet: "10.0.20.0/24"}, {ID: "wide", Subnet: "10.0.0.0/16"}, {ID: "wan"}},
		Containers: []*Container{{ID: "rack1", Kind: Rack, Height: 10}, {ID: "_g", Kind: Group}},
	}
}

func TestBuild(t *testing.T) {
	p := project()
	sw := &Device{ID: "sw", Container: "rack1", RackUnit: 9, Height: 1, Path: "sw.md",
		Links: []Link{{From: "sw", To: "host", Label: "10G"}}}
	host := &Device{ID: "host", Container: "rack1", RackUnit: 1, Height: 2, Path: "host.md",
		Links:      []Link{{From: "host", To: "sw"}}, // same cable written on both ends
		Interfaces: []Interface{{IP: "10.0.20.5"}, {IP: "10.0.9.9"}}}
	vm := &Device{ID: "vm", Host: "host", Container: "rack1", Path: "vm.md",
		Services: []*Service{{Name: "dns", Host: "vm", Path: "vm.md"}, {Name: "web", Host: "vm", DependsOn: []string{"dns", "vm/dns", "sw"}, Path: "vm.md"}}}
	p.Devices = []*Device{sw, host, vm}
	p.Rules = []*Rule{{From: "wan", To: "vm/web", Action: "allow", Path: "sw.md"}}

	g, warns, err := Build(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	cables, hosted := 0, 0
	for _, e := range g.Edges {
		if e.Kind == Cable {
			cables++
		} else {
			hosted++
		}
	}
	if cables != 1 || hosted != 1 {
		t.Errorf("cables=%d hosted=%d, want 1 and 1", cables, hosted)
	}
	// The most specific subnet wins when the network is left out.
	if host.Interfaces[0].Network != "servers" || host.Interfaces[1].Network != "wide" {
		t.Errorf("inferred networks = %q, %q", host.Interfaces[0].Network, host.Interfaces[1].Network)
	}
}

func TestBuildErrors(t *testing.T) {
	p := project()
	p.Devices = []*Device{
		{ID: "a", Path: "a.md", Container: "rack1", RackUnit: 1, Height: 2,
			Links:      []Link{{From: "a", To: "ghost", Path: "a.md"}, {From: "a", To: "a", Path: "a.md"}},
			Interfaces: []Interface{{Network: "nope", IP: "10.0.0.1"}, {Network: "servers", IP: "not-an-ip"}},
			Services:   []*Service{{Name: "x", Path: "a.md", DependsOn: []string{"b/zzz"}}, {Name: "x", Path: "a.md"}}},
		{ID: "b", Path: "b.md", Container: "rack1", RackUnit: 2, Height: 1},  // overlaps a
		{ID: "c", Path: "c.md", Container: "rack1", RackUnit: 10, Height: 2}, // past the top
		{ID: "d", Path: "d.md", Container: "_g", RackUnit: 3},                // rack unit in a group
		{ID: "a", Path: "other/a.md"},                                        // duplicate ID
	}
	p.Rules = []*Rule{{From: "nowhere", To: "a", Action: "maybe", Path: "a.md"}}
	_, _, err := Build(p)
	if err == nil {
		t.Fatal("want errors")
	}
	for _, want := range []string{
		"already used", `"ghost"`, "links to itself", `network "nope"`, "not an IP",
		"listed twice", `has no service "zzz"`, "overlaps", "only 10U", "only for physical devices",
		`rule from "nowhere"`, "allow or deny",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error is missing %q:\n%v", want, err)
		}
	}
}

func TestBuildWarnsOutsideSubnet(t *testing.T) {
	p := project()
	p.Devices = []*Device{{ID: "a", Path: "a.md", Interfaces: []Interface{{Network: "servers", IP: "10.9.9.9", Line: 4}}}}
	_, warns, err := Build(p)
	if err != nil || len(warns) != 1 || !strings.Contains(warns[0], "outside") {
		t.Errorf("warns=%v err=%v", warns, err)
	}
}

func TestAmbiguousService(t *testing.T) {
	p := project()
	p.Devices = []*Device{
		{ID: "a", Path: "a.md", Services: []*Service{{Name: "dns", Path: "a.md"}, {Name: "app", Path: "a.md", DependsOn: []string{"dns"}}}},
		{ID: "b", Path: "b.md", Services: []*Service{{Name: "dns", Path: "b.md"}}},
	}
	_, _, err := Build(p)
	if err == nil || !strings.Contains(err.Error(), "device/service") {
		t.Errorf("err = %v", err)
	}
}
