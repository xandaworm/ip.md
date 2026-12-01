package loader

import "testing"

func TestLoadHomelab(t *testing.T) {
	devs, err := Load("../../examples/homelab")
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]string{} // name -> host
	for _, d := range devs {
		by[d.Name] = d.Host
	}
	if len(devs) != 8 {
		t.Errorf("got %d devices, want 8: %v", len(devs), by)
	}
	if _, ok := by["README"]; ok {
		t.Error("README.md was loaded as a device")
	}
	for _, vm := range []string{"pihole", "jellyfin"} {
		if host, ok := by[vm]; !ok || host != "vm-server" {
			t.Errorf("%s host = %q (found=%v), want vm-server", vm, host, ok)
		}
	}
	if by["switch"] != "" {
		t.Errorf("switch host = %q, want none", by["switch"])
	}
}

func TestLoadEmpty(t *testing.T) {
	if _, err := Load(t.TempDir()); err == nil {
		t.Error("want error for a folder with no devices")
	}
}
