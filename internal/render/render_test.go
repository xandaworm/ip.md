package render

import (
	"strings"
	"testing"

	"github.com/xandaworm/ip.md/internal/model"
)

func TestSVG(t *testing.T) {
	g, _, err := model.Build(&model.Project{
		Containers: []*model.Container{{ID: "rack1", Name: "Main Rack", Kind: model.Rack, Height: 42, Location: "Closet"}},
		Devices: []*model.Device{
			{ID: "router", Name: "Router", Type: "router", Container: "rack1", RackUnit: 3, Height: 2,
				Interfaces: []model.Interface{{IP: "dhcp"}, {IP: "10.0.0.1"}},
				Links:      []model.Link{{From: "router", To: "ab", Label: "10G"}}},
			{ID: "ab", Name: "a<b", Type: "vm", Host: "router",
				Services: []*model.Service{{Name: "ssh", Ports: []string{"22"}}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	if err := SVG(&b, g); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"<svg", "Router", "router · 10.0.0.1 +1", "U3-4 · router", "a&lt;b", "• ssh :22",
		"<path", "MAIN RACK", `role="img"`, ">3</text>", "a&lt;b\nab (", "Network diagram", "U5–42 · 38U free", "ON ROUTER", "1 VM", "42U · Closet", ">10G<", "stroke-dasharray", "</svg>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("SVG is missing %q", want)
		}
	}
}
