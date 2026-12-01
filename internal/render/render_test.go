package render

import (
	"strings"
	"testing"

	"github.com/xandaworm/ip.md/internal/model"
)

func TestSVG(t *testing.T) {
	g, err := model.Build([]*model.Device{
		{Name: "router", Type: "router", IP: "10.0.0.1", ConnectsTo: []string{"a<b"}},
		{Name: "a<b", Services: []string{"ssh"}, Group: "rack"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	if err := SVG(&b, g); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"<svg", "router", "10.0.0.1", "a&lt;b", "• ssh", "<path", "RACK", "</svg>"} {
		if !strings.Contains(out, want) {
			t.Errorf("SVG is missing %q", want)
		}
	}
	if strings.Contains(out, ">a<b<") {
		t.Error("name was not escaped")
	}
}
