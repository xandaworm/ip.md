package layout

import (
	"math"
	"testing"

	"github.com/xandaworm/ip.md/internal/model"
)

func size(*model.Device) (float64, float64) { return 100, 50 }

func compute(t *testing.T, devs ...*model.Device) *Layout {
	t.Helper()
	g, err := model.Build(devs)
	if err != nil {
		t.Fatal(err)
	}
	l, err := Compute(g, size)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestChainGoesDown(t *testing.T) {
	l := compute(t,
		&model.Device{Name: "c"},
		&model.Device{Name: "b", ConnectsTo: []string{"c"}},
		&model.Device{Name: "a", ConnectsTo: []string{"b"}},
	)
	if !(l.Boxes["a"].Y < l.Boxes["b"].Y && l.Boxes["b"].Y < l.Boxes["c"].Y) {
		t.Errorf("want a above b above c, got %+v", l.Boxes)
	}
	if len(l.Routes) != 2 || len(l.Routes[0].Points) < 2 {
		t.Errorf("routes = %+v", l.Routes)
	}
}

func TestCycle(t *testing.T) {
	l := compute(t,
		&model.Device{Name: "a", ConnectsTo: []string{"b"}},
		&model.Device{Name: "b", ConnectsTo: []string{"c"}},
		&model.Device{Name: "c", ConnectsTo: []string{"a"}},
	)
	if len(l.Boxes) != 3 {
		t.Fatalf("got %d boxes, want 3", len(l.Boxes))
	}
}

func TestHostedSitsUnderHost(t *testing.T) {
	l := compute(t,
		&model.Device{Name: "sw", ConnectsTo: []string{"a", "b", "host"}},
		&model.Device{Name: "a"}, &model.Device{Name: "b"}, &model.Device{Name: "host"},
		&model.Device{Name: "vm", Host: "host"},
	)
	host, vm := l.Boxes["host"], l.Boxes["vm"]
	if vm.Y <= host.Y {
		t.Errorf("vm (y=%v) is not below host (y=%v)", vm.Y, host.Y)
	}
	if d := math.Abs((vm.X + vm.W/2) - (host.X + host.W/2)); d > 1 {
		t.Errorf("vm is %vpx off-centre from host", d)
	}
}

func TestGroupsContainMembers(t *testing.T) {
	l := compute(t,
		&model.Device{Name: "out", ConnectsTo: []string{"in1"}},
		&model.Device{Name: "in1", Group: "site/rack", ConnectsTo: []string{"in2"}},
		&model.Device{Name: "in2", Group: "site/rack"},
	)
	if len(l.Groups) != 2 || l.Groups[0].Path != "site" || l.Groups[1].Path != "site/rack" {
		t.Fatalf("groups = %+v", l.Groups)
	}
	if l.Groups[1].Label != "rack" || l.Groups[1].Depth != 1 {
		t.Errorf("inner group = %+v", l.Groups[1])
	}
	for _, g := range l.Groups {
		for _, n := range []string{"in1", "in2"} {
			if !inside(l.Boxes[n], g.Box) {
				t.Errorf("%s %+v is outside group %s %+v", n, l.Boxes[n], g.Path, g.Box)
			}
		}
		if inside(l.Boxes["out"], g.Box) {
			t.Errorf("out is inside group %s", g.Path)
		}
	}
}

func inside(b, g Box) bool {
	return b.X >= g.X && b.Y >= g.Y && b.X+b.W <= g.X+g.W && b.Y+b.H <= g.Y+g.H
}

func TestNoOverlap(t *testing.T) {
	l := compute(t,
		&model.Device{Name: "root", ConnectsTo: []string{"x", "y", "z"}},
		&model.Device{Name: "x"}, &model.Device{Name: "y"}, &model.Device{Name: "z"},
	)
	for a, ba := range l.Boxes {
		for b, bb := range l.Boxes {
			if a < b && ba.X < bb.X+bb.W && bb.X < ba.X+ba.W && ba.Y < bb.Y+bb.H && bb.Y < ba.Y+ba.H {
				t.Errorf("%s and %s overlap", a, b)
			}
		}
	}
}
