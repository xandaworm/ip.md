package layout

import (
	"fmt"
	"math"
	"reflect"
	"sort"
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
	// U12-11 and U9-7 are short gaps and keep a row per unit; U4-1 folds.
	if math.Abs(e.Box.H-(2*FrameH+8*UnitH+FreeH)) > 0.01 {
		t.Errorf("elevation height %v: want 8 unit rows and one folded band", e.Box.H)
	}
	if last := e.Bands[len(e.Bands)-1]; !last.Free || last.Top != 4 || last.Bottom != 1 {
		t.Errorf("last band = %+v, want U1-4 folded", last)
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

func TestCardHoldsHostedDevices(t *testing.T) {
	l := compute(t, &model.Project{
		Containers: []*model.Container{{ID: "rack1", Kind: model.Rack, Height: 42}},
		Devices: []*model.Device{
			{ID: "hv", Container: "rack1", RackUnit: 1, Height: 2},
			{ID: "vm1", Container: "rack1", Host: "hv"},
			{ID: "vm2", Container: "rack1", Host: "hv", Links: link("vm2", "out")},
			{ID: "app", Container: "rack1", Host: "vm2"}, // nested: a container on a VM
			{ID: "out"},
		},
	})
	if len(l.Cards) != 1 {
		t.Fatalf("cards = %+v", l.Cards)
	}
	c := l.Cards[0]
	if c.Host.ID != "hv" || len(c.Devices) != 3 || c.Devices[2].ID != "app" {
		t.Errorf("card = %+v, want hv's vm1, vm2, app", c)
	}
	vm1, vm2, app := l.Boxes["vm1"], l.Boxes["vm2"], l.Boxes["app"]
	for id, b := range map[string]Box{"vm1": vm1, "vm2": vm2, "app": app} {
		if !inside(b, c.Box) {
			t.Errorf("%s %+v is not inside the card %+v", id, b, c.Box)
		}
	}
	if !(vm1.Y < vm2.Y && vm2.Y < app.Y) || app.X <= vm2.X {
		t.Errorf("want a column, with app indented under vm2: vm1=%+v vm2=%+v app=%+v", vm1, vm2, app)
	}
	drawn := 0
	for _, r := range l.Routes {
		if r.Edge.Kind == model.Hosted && len(r.Points) > 0 {
			drawn++
		}
		if r.Edge.From == "vm2" && r.Edge.To == "out" {
			if start := r.Points[0]; math.Abs(start.Y-(vm2.Y+vm2.H/2)) > 1 {
				t.Errorf("vm2's cable starts at %+v, want its row at y=%v", start, vm2.Y+vm2.H/2)
			}
		}
	}
	if drawn != 1 {
		t.Errorf("%d hosting lines drawn, want 1 from hv to the card", drawn)
	}
	// 42U with 2 used: the other 40 units fold into one band.
	if e := l.Elevations[0]; len(e.Bands) != 3 || !e.Bands[0].Free || e.Bands[0].Top != 42 || e.Bands[0].Bottom != 3 {
		t.Errorf("bands = %+v", e.Bands)
	}
}

func TestShelfOrdersCardsByHostUnit(t *testing.T) {
	devs := []*model.Device{}
	for _, h := range []struct {
		id   string
		unit int
	}{{"hv-a", 9}, {"hv-b", 1}, {"hv-c", 5}} { // file order differs from unit order
		devs = append(devs, &model.Device{ID: h.id, Container: "rack1", RackUnit: h.unit, Height: 2})
		for i := 0; i < 2; i++ {
			devs = append(devs, &model.Device{ID: fmt.Sprintf("%s-vm%d", h.id, i), Container: "rack1", Host: h.id})
		}
	}
	l := compute(t, &model.Project{
		Containers: []*model.Container{{ID: "rack1", Kind: model.Rack, Height: 12}},
		Devices:    devs,
	})
	if len(l.Cards) != 3 {
		t.Fatalf("cards = %+v", l.Cards)
	}
	sort.Slice(l.Cards, func(i, j int) bool { return l.Cards[i].Box.X < l.Cards[j].Box.X })
	var got []string
	for _, c := range l.Cards {
		got = append(got, c.Host.ID)
	}
	if want := []string{"hv-b", "hv-c", "hv-a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("cards left to right = %v, want %v (lowest host first)", got, want)
	}
}

func TestStackPacksGroupDevices(t *testing.T) {
	var devs []*model.Device
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("ap%d", i)
		devs = append(devs, &model.Device{ID: id, Container: "_floor", Links: link(id, "sw")})
	}
	devs = append(devs, &model.Device{ID: "sw"})
	l := compute(t, &model.Project{
		Containers: []*model.Container{{ID: "_floor", Kind: model.Group}},
		Devices:    devs,
	})
	xs, ys := map[float64]bool{}, map[float64]bool{}
	for i := 0; i < 5; i++ {
		b := l.Boxes[fmt.Sprintf("ap%d", i)]
		xs[b.X], ys[b.Y] = true, true
	}
	if len(xs) != 2 || len(ys) != 3 {
		t.Errorf("5 devices should make a 2-column, 3-row grid; got %d columns, %d rows: %+v", len(xs), len(ys), l.Boxes)
	}
	// Each cable meets its device at the outer side of the device's column.
	for _, r := range l.Routes {
		b := l.Boxes[r.Edge.From]
		end := r.Points[0]
		if math.Abs(end.Y-(b.Y+b.H/2)) > 1 || (math.Abs(end.X-b.X) > 1 && math.Abs(end.X-(b.X+b.W)) > 1) {
			t.Errorf("%s's cable starts at %+v, want a side of %+v at mid-height", r.Edge.From, end, b)
		}
	}
}
