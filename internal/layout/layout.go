package layout

import (
	"fmt"
	"sort"
	"strings"

	"github.com/xandaworm/ip.md/internal/model"
)

// Point is a position on the canvas.
type Point struct{ X, Y float64 }

// Box is a rectangle. X and Y are the top-left corner.
type Box struct{ X, Y, W, H float64 }

// Group is a rack or group folder drawn as a box around its devices.
type Group struct {
	Container *model.Container
	Box       Box
}

// Route is the line drawn for one edge.
type Route struct {
	Edge     model.Edge
	Points   []Point // start, bends, end
	LabelBox *Box    // where Edge.Label goes, nil if no label
}

// Layout is where everything goes. All coordinates are absolute.
type Layout struct {
	Boxes         map[string]Box // by device ID
	Groups        []Group
	Elevations    []Elevation
	Routes        []Route
	Width, Height float64
}

// Rack elevation geometry: a rack is drawn to scale, one row per unit.
const (
	UnitH  = 22.0 // height of one rack unit
	RulerW = 30.0 // left rail, holds the unit numbers
	RailW  = 10.0 // right rail, where cables leave the rack
	FrameH = 8.0  // frame above the top unit and below unit 1
)

// Elevation is a rack drawn to scale: its numbered units, with the
// rack-mounted devices in their slots. Unit 1 is at the bottom.
type Elevation struct {
	Container *model.Container
	Box       Box // the whole frame, rails included
}

// UnitTop is the y of the top edge of unit u.
func (e Elevation) UnitTop(u int) float64 {
	return e.Box.Y + FrameH + float64(e.Container.Height-u)*UnitH
}

// Mounted reports whether d is drawn in a rack elevation: a physical device
// with a "rack" unit, inside a rack folder.
func Mounted(g *model.Graph, d *model.Device) bool {
	if d.RackUnit < 1 || d.Host != "" {
		return false
	}
	c := g.Container(d.Container)
	return c != nil && c.Kind == model.Rack
}

// SizeFunc reports how big a device's box should be.
type SizeFunc func(d *model.Device) (w, h float64)

// LabelSizeFunc reports how big an edge label is.
type LabelSizeFunc func(text string) (w, h float64)

// GroupLabelH is the room at the top of a group box for its name.
const GroupLabelH = 28

// Compute lays the graph out with ELK's layered algorithm: racks and groups
// become boxes, and hosted devices sit under their host.
func Compute(g *model.Graph, size SizeFunc, labelSize LabelSizeFunc) (*Layout, error) {
	e, err := getEngine()
	if err != nil {
		return nil, err
	}
	var out elkNode
	if err := e.run(toELK(g, size, labelSize), &out); err != nil {
		return nil, err
	}
	return fromELK(g, &out, labelSize)
}

// ELK's JSON graph format: https://eclipse.dev/elk/documentation/tooldevelopers/graphdatastructure/jsonformat.html
type elkNode struct {
	ID            string            `json:"id"`
	X             float64           `json:"x,omitempty"`
	Y             float64           `json:"y,omitempty"`
	Width         float64           `json:"width,omitempty"`
	Height        float64           `json:"height,omitempty"`
	LayoutOptions map[string]string `json:"layoutOptions,omitempty"`
	Children      []*elkNode        `json:"children,omitempty"`
	Ports         []*elkPort        `json:"ports,omitempty"`
	Edges         []*elkEdge        `json:"edges,omitempty"`
}

type elkPort struct {
	ID            string            `json:"id"`
	X             float64           `json:"x"`
	Y             float64           `json:"y"`
	Width         float64           `json:"width"`
	Height        float64           `json:"height"`
	LayoutOptions map[string]string `json:"layoutOptions,omitempty"`
}

type elkEdge struct {
	ID            string            `json:"id"`
	Sources       []string          `json:"sources"`
	Targets       []string          `json:"targets"`
	LayoutOptions map[string]string `json:"layoutOptions,omitempty"`
	Labels        []*elkLabel       `json:"labels,omitempty"`
	Sections      []elkSection      `json:"sections,omitempty"`
}

type elkLabel struct {
	Text   string  `json:"text"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type elkSection struct {
	StartPoint Point   `json:"startPoint"`
	EndPoint   Point   `json:"endPoint"`
	BendPoints []Point `json:"bendPoints,omitempty"`
}

const (
	devPrefix   = "dev:"
	groupPrefix = "group:"
	rackPrefix  = "rack:" // a rack elevation, inside its group
	portPrefix  = "port:" // where a mounted device's cables leave its rack
)

// elevationSize is the frame of a rack whose slots are slotW wide.
func elevationSize(c *model.Container, slotW float64) (w, h float64) {
	return RulerW + slotW + RailW, 2*FrameH + float64(c.Height)*UnitH
}

// slotBox is where a mounted device sits, relative to its elevation.
func slotBox(c *model.Container, d *model.Device, slotW float64) Box {
	top := d.RackUnit + d.Height - 1
	return Box{
		X: RulerW,
		Y: FrameH + float64(c.Height-top)*UnitH + 1, // 1px gap between neighbours
		W: slotW,
		H: float64(d.Height)*UnitH - 2,
	}
}

func toELK(g *model.Graph, size SizeFunc, labelSize LabelSizeFunc) *elkNode {
	dir := "DOWN"
	if g.Project != nil && g.Project.Direction == "right" {
		dir = "RIGHT"
	}
	root := &elkNode{
		ID: "root",
		LayoutOptions: map[string]string{
			"elk.algorithm":         "layered",
			"elk.direction":         dir,
			"elk.hierarchyHandling": "INCLUDE_CHILDREN",
			"elk.edgeRouting":       "ORTHOGONAL",
			"elk.json.shapeCoords":  "ROOT",
			"elk.json.edgeCoords":   "ROOT",
			"elk.padding":           "[top=24,left=24,bottom=24,right=24]",
			"elk.edgeLabels.inline": "true",
			// Keep file order for top-level devices. ELK rejects these
			// options on nested groups under INCLUDE_CHILDREN, so group
			// boxes are still ordered to minimise crossings.
			"elk.layered.considerModelOrder.strategy":              "NODES_AND_EDGES",
			"elk.layered.crossingMinimization.forceNodeModelOrder": "true",
		},
	}
	setSpacing(root)

	groups := map[string]*elkNode{}
	if g.Project != nil {
		for _, c := range g.Project.Containers {
			n := &elkNode{
				ID: groupPrefix + c.ID,
				LayoutOptions: map[string]string{
					"elk.padding": fmt.Sprintf("[top=%d,left=16,bottom=16,right=16]", GroupLabelH+12),
				},
			}
			setSpacing(n) // nested graphs don't inherit spacing
			groups[c.ID] = n
		}
	}

	// Racks with mounted devices become one fixed-size elevation node each,
	// with a port per device at its height. ELK places the rack as a whole
	// and routes cables to the ports; the slots inside are fixed.
	slotW := map[string]float64{} // rack ID -> widest mounted device
	for _, d := range g.Devices {
		if Mounted(g, d) {
			w, _ := size(d)
			slotW[d.Container] = max(slotW[d.Container], w)
		}
	}
	elevs := map[string]*elkNode{}

	added := map[string]bool{}
	addTo := func(container string, n *elkNode) {
		parent := groups[container]
		if parent == nil {
			root.Children = append(root.Children, n)
			return
		}
		parent.Children = append(parent.Children, n)
		if !added[container] {
			added[container] = true
			root.Children = append(root.Children, parent)
		}
	}
	for _, d := range g.Devices {
		if !Mounted(g, d) {
			w, h := size(d)
			addTo(d.Container, &elkNode{ID: devPrefix + d.ID, Width: w, Height: h})
			continue
		}
		c := g.Container(d.Container)
		en := elevs[c.ID]
		if en == nil {
			w, h := elevationSize(c, slotW[c.ID])
			en = &elkNode{ID: rackPrefix + c.ID, Width: w, Height: h,
				LayoutOptions: map[string]string{"elk.portConstraints": "FIXED_POS"}}
			elevs[c.ID] = en
			addTo(c.ID, en)
		}
		b := slotBox(c, d, slotW[c.ID])
		en.Ports = append(en.Ports, &elkPort{
			ID: portPrefix + d.ID, X: en.Width, Y: b.Y + b.H/2,
			LayoutOptions: map[string]string{"elk.port.side": "EAST"},
		})
	}

	end := func(id string) string {
		if d := g.Device(id); d != nil && Mounted(g, d) {
			return portPrefix + id
		}
		return devPrefix + id
	}
	for i, e := range g.Edges {
		ee := &elkEdge{
			ID:      fmt.Sprintf("e%d", i),
			Sources: []string{end(e.From)},
			Targets: []string{end(e.To)},
		}
		if e.Kind == model.Hosted {
			// Keep hosted devices straight under their host.
			ee.LayoutOptions = map[string]string{"elk.layered.priority.straightness": "10"}
		}
		if e.Label != "" && !inRack(g, e) { // in-rack labels are placed in fromELK
			w, h := labelSize(e.Label)
			ee.Labels = []*elkLabel{{Text: e.Label, Width: w, Height: h}}
		}
		root.Edges = append(root.Edges, ee)
	}
	return root
}

func setSpacing(n *elkNode) {
	n.LayoutOptions["elk.spacing.nodeNode"] = "40"
	n.LayoutOptions["elk.layered.spacing.nodeNodeBetweenLayers"] = "60"
	n.LayoutOptions["elk.spacing.edgeNode"] = "20"
	n.LayoutOptions["elk.spacing.edgeLabel"] = "4"
}

func fromELK(g *model.Graph, root *elkNode, labelSize LabelSizeFunc) (*Layout, error) {
	l := &Layout{Boxes: map[string]Box{}, Width: root.Width, Height: root.Height}

	for _, c := range root.Children {
		b := Box{X: c.X, Y: c.Y, W: c.Width, H: c.Height}
		switch {
		case strings.HasPrefix(c.ID, devPrefix):
			l.Boxes[strings.TrimPrefix(c.ID, devPrefix)] = b
		case strings.HasPrefix(c.ID, groupPrefix):
			id := strings.TrimPrefix(c.ID, groupPrefix)
			l.Groups = append(l.Groups, Group{Container: g.Container(id), Box: b})
			for _, d := range c.Children {
				if strings.HasPrefix(d.ID, rackPrefix) {
					l.addElevation(g, g.Container(id), d)
					continue
				}
				l.Boxes[strings.TrimPrefix(d.ID, devPrefix)] = Box{X: d.X, Y: d.Y, W: d.Width, H: d.Height}
			}
		}
	}

	edges := map[string]*elkEdge{}
	for _, e := range root.Edges {
		edges[e.ID] = e
	}
	for i, me := range g.Edges {
		e := edges[fmt.Sprintf("e%d", i)]
		if e == nil {
			return nil, fmt.Errorf("elk: edge %s -> %s missing from layout", me.From, me.To)
		}
		r := Route{Edge: me}
		for _, s := range e.Sections {
			r.Points = append(r.Points, s.StartPoint)
			r.Points = append(r.Points, s.BendPoints...)
			r.Points = append(r.Points, s.EndPoint)
		}
		switch {
		case len(e.Labels) > 0:
			lb := e.Labels[0]
			r.LabelBox = &Box{X: lb.X, Y: lb.Y, W: lb.Width, H: lb.Height}
		case me.Label != "" && inRack(g, me):
			r.LabelBox = loopLabel(r.Points, me.Label, labelSize)
		}
		l.Routes = append(l.Routes, r)
	}
	spreadLoopLabels(g, l.Routes)
	for _, r := range l.Routes { // a moved label can stick out past the edge
		if r.LabelBox != nil {
			l.Width = max(l.Width, r.LabelBox.X+r.LabelBox.W+8)
		}
	}

	for _, d := range g.Devices {
		if _, ok := l.Boxes[d.ID]; !ok {
			return nil, fmt.Errorf("elk: device %q missing from layout", d.ID)
		}
	}
	return l, nil
}

// addElevation records a laid-out rack and the boxes of its devices.
func (l *Layout) addElevation(g *model.Graph, c *model.Container, n *elkNode) {
	e := Elevation{Container: c, Box: Box{X: n.X, Y: n.Y, W: n.Width, H: n.Height}}
	l.Elevations = append(l.Elevations, e)
	slotW := n.Width - RulerW - RailW
	for _, d := range g.Devices {
		if d.Container == c.ID && Mounted(g, d) {
			b := slotBox(c, d, slotW)
			b.X += n.X
			b.Y += n.Y
			l.Boxes[d.ID] = b
		}
	}
}

// inRack reports whether an edge joins two devices mounted in the same rack.
// ELK draws it as a loop out of the rack's side and stacks the labels of
// such loops far from them, so their labels are placed by loopLabel instead.
func inRack(g *model.Graph, e model.Edge) bool {
	a, b := g.Device(e.From), g.Device(e.To)
	return a != nil && b != nil && a.Container == b.Container && Mounted(g, a) && Mounted(g, b)
}

// loopLabel puts a label just right of a loop's outermost vertical segment,
// halfway along it.
func loopLabel(pts []Point, text string, labelSize LabelSizeFunc) *Box {
	if len(pts) < 2 {
		return nil
	}
	best := -1
	for i := 0; i+1 < len(pts); i++ {
		if pts[i].X == pts[i+1].X && (best < 0 || pts[i].X > pts[best].X) {
			best = i
		}
	}
	w, h := labelSize(text)
	if best < 0 { // no vertical segment; use the middle of the route
		m := pts[len(pts)/2]
		return &Box{X: m.X + 4, Y: m.Y - h/2, W: w, H: h}
	}
	a, b := pts[best], pts[best+1]
	return &Box{X: a.X + 4, Y: (a.Y+b.Y)/2 - h/2, W: w, H: h}
}

// spreadLoopLabels moves in-rack labels that overlap sideways, so each stays
// at the height of its own loop.
func spreadLoopLabels(g *model.Graph, routes []Route) {
	var boxes []*Box
	for _, r := range routes {
		if r.LabelBox != nil && inRack(g, r.Edge) {
			boxes = append(boxes, r.LabelBox)
		}
	}
	sort.SliceStable(boxes, func(i, j int) bool { return boxes[i].Y < boxes[j].Y })
	for i, b := range boxes {
		for moved := true; moved; {
			moved = false
			for _, p := range boxes[:i] {
				if overlaps(*b, *p) {
					b.X = p.X + p.W + 3
					moved = true
				}
			}
		}
	}
}

func overlaps(a, b Box) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}
