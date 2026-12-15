package layout

import (
	"math"
	"testing"

	"github.com/xandaworm/ip.md/internal/model"
)

func size(*model.Device) (float64, float64) { return 100, 50 }
func labelSize(string) (float64, float64)   { return 40, 16 }

func compute(t *testing.T, p *model.Project) *Layout {
	t.Helper()
	g, _, err := model.Build(p)
	if err != nil {
		t.Fatal(err)
	}
	l, err := Compute(g, size, labelSize)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func link(from string, to ...string) []model.Link {
	var ls []model.Link
	for _, t := range to {
		ls = append(ls, model.Link{From: from, To: t, Label: "10G"})
	}
	return ls
}

func TestChainGoesDown(t *testing.T) {
	l := compute(t, &model.Project{Devices: []*model.Device{
		{ID: "c"},
		{ID: "b", Links: link("b", "c")},
		{ID: "a", Links: link("a", "b")},
	}})
	if !(l.Boxes["a"].Y < l.Boxes["b"].Y && l.Boxes["b"].Y < l.Boxes["c"].Y) {
		t.Errorf("want a above b above c, got %+v", l.Boxes)
	}
	for _, r := range l.Routes {
		if len(r.Points) < 2 || r.LabelBox == nil {
			t.Errorf("route %+v has no points or label", r)
		}
	}
}

func TestDirectionRight(t *testing.T) {
	l := compute(t, &model.Project{Direction: "right", Devices: []*model.Device{
		{ID: "a", Links: link("a", "b")}, {ID: "b"},
	}})
	if l.Boxes["b"].X <= l.Boxes["a"].X {
		t.Errorf("want b right of a, got %+v", l.Boxes)
	}
}

func TestHostedSitsUnderHost(t *testing.T) {
	l := compute(t, &model.Project{Devices: []*model.Device{
		{ID: "sw", Links: link("sw", "a", "b", "host")},
		{ID: "a"}, {ID: "b"}, {ID: "host"},
		{ID: "vm", Host: "host"},
	}})
	host, vm := l.Boxes["host"], l.Boxes["vm"]
	if vm.Y <= host.Y {
		t.Errorf("vm (y=%v) is not below host (y=%v)", vm.Y, host.Y)
	}
	if d := math.Abs((vm.X + vm.W/2) - (host.X + host.W/2)); d > 1 {
		t.Errorf("vm is %vpx off-centre from host", d)
	}
}

func TestContainersHoldTheirDevices(t *testing.T) {
	l := compute(t, &model.Project{
		Containers: []*model.Container{{ID: "rack1", Name: "Main", Kind: model.Rack, Height: 42}, {ID: "_closet", Kind: model.Group}},
		Devices: []*model.Device{
			{ID: "modem", Container: "_closet", Links: link("modem", "r")},
			{ID: "r", Container: "rack1", Links: link("r", "s")},
			{ID: "s", Container: "rack1"},
			{ID: "loose"},
		},
	})
	if len(l.Groups) != 2 {
		t.Fatalf("groups = %+v", l.Groups)
	}
	for _, g := range l.Groups {
		for id, b := range l.Boxes {
			want := false
			switch g.Container.ID {
			case "rack1":
				want = id == "r" || id == "s"
			case "_closet":
				want = id == "modem"
			}
			if inside(b, g.Box) != want {
				t.Errorf("%s inside %s = %v, want %v", id, g.Container.ID, !want, want)
			}
		}
	}
}

func inside(b, g Box) bool {
	return b.X >= g.X && b.Y >= g.Y && b.X+b.W <= g.X+g.W && b.Y+b.H <= g.Y+g.H
}

func TestCycle(t *testing.T) {
	l := compute(t, &model.Project{Devices: []*model.Device{
		{ID: "a", Links: link("a", "b")},
		{ID: "b", Links: link("b", "c")},
		{ID: "c", Links: link("c", "a")},
	}})
	if len(l.Boxes) != 3 {
		t.Fatalf("got %d boxes, want 3", len(l.Boxes))
	}
}

func TestRackElevation(t *testing.T) {
	l := compute(t, &model.Project{
		Containers: []*model.Container{{ID: "rack1", Kind: model.Rack, Height: 12}},
		Devices: []*model.Device{
			{ID: "sw", Container: "rack1", RackUnit: 10, Height: 1, Links: link("sw", "srv", "out")},
			{ID: "srv", Container: "rack1", RackUnit: 5, Height: 2},
			{ID: "loose", Container: "rack1"}, // in the rack folder, but no unit
			{ID: "out"},
		},
	})
	if len(l.Elevations) != 1 {
		t.Fatalf("elevations = %+v", l.Elevations)
	}
	e := l.Elevations[0]
	sw, srv := l.Boxes["sw"], l.Boxes["srv"]
	if !inside(sw, e.Box) || !inside(srv, e.Box) || inside(l.Boxes["loose"], e.Box) {
		t.Errorf("mounted devices should be inside the elevation, others outside: %+v", l.Boxes)
	}
	if !(sw.Y < srv.Y) {
		t.Errorf("U10 should be above U5: sw=%+v srv=%+v", sw, srv)
	}
	if math.Abs(srv.H-2*sw.H-2) > 0.01 {
		t.Errorf("a 2U box should be twice a 1U box: %v vs %v", srv.H, sw.H)
	}
	if got, want := sw.Y-1, e.UnitTop(10); math.Abs(got-want) > 0.01 {
		t.Errorf("sw top = %v, want unit 10 at %v", got, want)
	}
	if math.Abs(e.Box.H-(2*FrameH+12*UnitH)) > 0.01 {
		t.Errorf("elevation height %v is not to scale", e.Box.H)
	}
	// Cables leave the rack at the device's own height.
	for _, r := range l.Routes {
		if r.Edge.From == "sw" && r.Edge.To == "out" {
			start, mid := r.Points[0], sw.Y+sw.H/2
			if math.Abs(start.Y-mid) > 1 || start.X < sw.X+sw.W {
				t.Errorf("cable starts at %+v, want the rack's side at y=%v", start, mid)
			}
		}
		if r.Edge.From == "sw" && r.Edge.To == "srv" && (r.LabelBox == nil || r.LabelBox.X < e.Box.X+e.Box.W) {
			t.Errorf("in-rack label should sit beside the rack: %+v", r.LabelBox)
		}
	}
}
