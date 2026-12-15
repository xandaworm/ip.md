package loader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xandaworm/ip.md/internal/model"
)

func TestLoadHomelab(t *testing.T) {
	p, err := Load("../../examples/homelab")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Homelab" || len(p.Networks) != 5 || p.Direction != "down" {
		t.Errorf("project = %q, %d networks, %q", p.Name, len(p.Networks), p.Direction)
	}

	by := map[string]*model.Device{}
	for _, d := range p.Devices {
		by[d.ID] = d
	}
	if len(p.Devices) != 12 { // plex.md is a service, not a device
		t.Errorf("got %d devices, want 12", len(p.Devices))
	}
	if by["README"] != nil {
		t.Error("README.md was loaded")
	}

	pm := by["proxmox1"]
	if pm.Name != "Proxmox 01" || pm.Container != "rack1" || pm.RackUnit != 5 || pm.Height != 2 || len(pm.Interfaces) != 2 {
		t.Errorf("proxmox1 = %+v", pm)
	}
	if vm := by["vm-dns"]; vm.Host != "proxmox1" || vm.Container != "rack1" {
		t.Errorf("vm-dns host=%q container=%q", vm.Host, vm.Container)
	}

	// The service file lands on the VM whose folder it is in.
	media := by["vm-media"]
	var plex *model.Service
	for _, s := range media.Services {
		if s.ID == "plex" {
			plex = s
		}
	}
	if plex == nil || plex.Host != "vm-media" || strings.Join(plex.Ports, ",") != "32400" || plex.Protocol != "tcp" {
		t.Errorf("plex = %+v", plex)
	}

	// Default apps fill in port and protocol.
	if s := by["nas"].Services[0]; s.Name != "smb" || s.Ports[0] != "445" {
		t.Errorf("nas smb = %+v", s)
	}

	var rack, closet *model.Container
	for _, c := range p.Containers {
		switch c.ID {
		case "rack1":
			rack = c
		case "_closet":
			closet = c
		}
	}
	if rack == nil || rack.Kind != model.Rack || rack.Name != "Main Rack" || rack.Height != 12 {
		t.Errorf("rack1 = %+v", rack)
	}
	if closet == nil || closet.Kind != model.Group || closet.Name != "Network Closet" {
		t.Errorf("_closet = %+v", closet)
	}
	if len(p.Rules) != 5 || p.Rules[4].Action != "deny" || p.Rules[0].Ports[0] != "53" {
		t.Errorf("rules = %+v", p.Rules)
	}
}

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "rack1/a.md", "# A\n")                    // missing type
	write(t, dir, "rack1/b.md", "# B\n\n- type: toaster\n") // unknown type
	write(t, dir, "rack1/c.md", "# C\n\n- type: vm\n- ip: 1.2.3.4\n\n## Interfaces\n| network |\n| --- |\n| x |\n")
	write(t, dir, "rack1/stray/d.md", "# D\n\n- type: vm\n")            // folder not named after a device
	write(t, dir, "rack1/svc.md", "# S\n\n- type: service\n")           // service outside a host folder
	write(t, dir, "rack1/e.md", "# E\n\n- type: server\n- rack: two\n") // bad number
	_, err := Load(dir)
	if err == nil {
		t.Fatal("want errors")
	}
	for _, want := range []string{"missing \"- type", "unknown type \"toaster\"", "not both", "named after a device", "inside the folder", "whole number"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error is missing %q:\n%v", want, err)
		}
	}
}

func TestLoadEmpty(t *testing.T) {
	if _, err := Load(t.TempDir()); err == nil {
		t.Error("want error for a folder with no devices")
	}
}

// Parse errors carry "path:line:" like every other error, in file order.
func TestLoadParseErrorLocation(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "rack1/a.md", "# A\n\n- type: server\n\n## Links\n| to |\n| --- |\n| x | y |\n")
	_, err := Load(dir)
	want := filepath.Join(dir, "rack1", "a.md") + ":8: row has 2 cells"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want it to contain %q", err, want)
	}
}

func TestSectionErrorsInFileOrder(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "rack1/h.md", "# H\n\n- type: server\n")
	write(t, dir, "rack1/h/s.md", "# S\n\n- type: service\n\n## Rules\n- a\n\n## Links\n- b\n\n## Interfaces\n- c\n")
	for i := 0; i < 5; i++ {
		_, err := Load(dir)
		msg := err.Error()
		r, l, n := strings.Index(msg, "## rules"), strings.Index(msg, "## links"), strings.Index(msg, "## interfaces")
		if r < 0 || !(r < l && l < n) {
			t.Fatalf("errors not in file order:\n%s", msg)
		}
	}
}
