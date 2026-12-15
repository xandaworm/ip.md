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

// Route is the line drawn for one edge. Points is empty for edges that
// aren't drawn as lines, such as a VM's link to its host inside a Card.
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
	Cards         []Card
	Routes        []Route
	Width, Height float64
}

// SizeFunc reports how big a device's box should be.
type SizeFunc func(d *model.Device) (w, h float64)

// LabelSizeFunc reports how big an edge label is.
type LabelSizeFunc func(text string) (w, h float64)

// GroupLabelH is the room at the top of a group box for its name.
const GroupLabelH = 28

// Compute lays the graph out with ELK's layered algorithm: racks and groups
// become boxes, rack-mounted devices sit in their rack's elevation, and
// hosted devices sit under their host.
func Compute(g *model.Graph, size SizeFunc, labelSize LabelSizeFunc) (*Layout, error) {
	e, err := getEngine()
	if err != nil {
		return nil, err
	}
	p := newPlan(g, size)
	var out elkNode
	if err := e.run(p.toELK(labelSize), &out); err != nil {
		return nil, err
	}
	return p.fromELK(&out, labelSize)
}

// plan is what is fixed before ELK runs: rack elevations and VM cards are
// single nodes to ELK, with their insides laid out here.
type plan struct {
	g      *model.Graph
	size   SizeFunc
	racks  map[string]*rackGeom // by container ID
	cards  map[string]*cardGeom // by host ID
	cardOf map[string]string    // device ID -> host ID of the card it is in
	skip   map[int]bool         // edges not given to ELK (inside a card)
}

func newPlan(g *model.Graph, size SizeFunc) *plan {
	p := &plan{g: g, size: size, racks: map[string]*rackGeom{}, cards: map[string]*cardGeom{},
		cardOf: map[string]string{}, skip: map[int]bool{}}

	mounted := map[string][]*model.Device{} // rack ID -> its mounted devices
	slotW := map[string]float64{}           // rack ID -> widest mounted device
	children := map[string][]*model.Device{}
	for _, d := range g.Devices {
		if Mounted(g, d) {
			mounted[d.Container] = append(mounted[d.Container], d)
			w, _ := size(d)
			slotW[d.Container] = max(slotW[d.Container], w)
		}
		if d.Host != "" {
			children[d.Host] = append(children[d.Host], d)
		}
	}
	for id, devs := range mounted {
		p.racks[id] = newRack(g.Container(id), devs, slotW[id])
		for _, d := range devs {
			if len(children[d.ID]) > 0 {
				c := newCard(d, children, size)
				p.cards[d.ID] = c
				for _, it := range c.items {
					p.cardOf[it.ID] = d.ID
				}
			}
		}
	}
	return p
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
	cardPrefix  = "card:" // the devices hosted on a mounted device
	portPrefix  = "port:" // where a device in a rack or card meets its cables
	inPrefix    = "in:"   // where a card meets the line from its host
)

func (p *plan) toELK(labelSize LabelSizeFunc) *elkNode {
	g := p.g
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
	port := func(id string, x, y float64, side string) *elkPort {
		return &elkPort{ID: id, X: x, Y: y, LayoutOptions: map[string]string{"elk.port.side": side}}
	}

	// A rack is one fixed-size node with a port per device at its height,
	// so ELK places the rack as a whole and routes cables to the right
	// slot. A card is the same, with one more port on top for its host.
	nodes := map[string]bool{}
	for _, d := range g.Devices {
		switch {
		case Mounted(g, d):
			r := p.racks[d.Container]
			id := rackPrefix + d.Container
			if !nodes[id] {
				nodes[id] = true
				w, h := r.size()
				n := &elkNode{ID: id, Width: w, Height: h,
					LayoutOptions: map[string]string{"elk.portConstraints": "FIXED_POS"}}
				for _, m := range g.Devices {
					if m.Container == d.Container && Mounted(g, m) {
						b := r.slot(m)
						n.Ports = append(n.Ports, port(portPrefix+m.ID, w, b.Y+b.H/2, "EAST"))
					}
				}
				addTo(d.Container, n)
			}
		case p.cardOf[d.ID] != "":
			host := p.cardOf[d.ID]
			id := cardPrefix + host
			if !nodes[id] {
				nodes[id] = true
				c := p.cards[host]
				n := &elkNode{ID: id, Width: c.w, Height: c.h,
					LayoutOptions: map[string]string{"elk.portConstraints": "FIXED_POS"}}
				n.Ports = append(n.Ports, port(inPrefix+host, c.w/2, 0, "NORTH"))
				for i, it := range c.items {
					b := c.boxes[i]
					n.Ports = append(n.Ports, port(portPrefix+it.ID, c.w, b.Y+b.H/2, "EAST"))
				}
				addTo(c.host.Container, n)
			}
		default:
			w, h := p.size(d)
			addTo(d.Container, &elkNode{ID: devPrefix + d.ID, Width: w, Height: h})
		}
	}

	end := func(id string) string {
		if d := g.Device(id); d != nil && (Mounted(g, d) || p.cardOf[id] != "") {
			return portPrefix + id
		}
		return devPrefix + id
	}
	linked := map[string]bool{} // cards already joined to their host
	for i, e := range g.Edges {
		ee := &elkEdge{
			ID:      fmt.Sprintf("e%d", i),
			Sources: []string{end(e.From)},
			Targets: []string{end(e.To)},
		}
		if e.Kind == model.Hosted {
			if host := p.cardOf[e.To]; host != "" {
				// One line from the host to its card stands for them all.
				if e.From != host || linked[host] {
					p.skip[i] = true
					continue
				}
				linked[host] = true
				ee.Targets = []string{inPrefix + host}
			}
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

func (p *plan) fromELK(root *elkNode, labelSize LabelSizeFunc) (*Layout, error) {
	g := p.g
	l := &Layout{Boxes: map[string]Box{}, Width: root.Width, Height: root.Height}

	var place func(n *elkNode)
	place = func(n *elkNode) {
		switch {
		case strings.HasPrefix(n.ID, devPrefix):
			l.Boxes[strings.TrimPrefix(n.ID, devPrefix)] = Box{X: n.X, Y: n.Y, W: n.Width, H: n.Height}
		case strings.HasPrefix(n.ID, rackPrefix):
			r := p.racks[strings.TrimPrefix(n.ID, rackPrefix)]
			l.Elevations = append(l.Elevations, r.placed(n.X, n.Y))
			for _, d := range g.Devices {
				if d.Container == r.c.ID && Mounted(g, d) {
					b := r.slot(d)
					l.Boxes[d.ID] = Box{X: n.X + b.X, Y: n.Y + b.Y, W: b.W, H: b.H}
				}
			}
		case strings.HasPrefix(n.ID, cardPrefix):
			c := p.cards[strings.TrimPrefix(n.ID, cardPrefix)]
			l.Cards = append(l.Cards, Card{Host: c.host, Box: Box{X: n.X, Y: n.Y, W: c.w, H: c.h}, Devices: c.items})
			for i, d := range c.items {
				b := c.boxes[i]
				l.Boxes[d.ID] = Box{X: n.X + b.X, Y: n.Y + b.Y, W: b.W, H: b.H}
			}
		case strings.HasPrefix(n.ID, groupPrefix):
			id := strings.TrimPrefix(n.ID, groupPrefix)
			l.Groups = append(l.Groups, Group{Container: g.Container(id), Box: Box{X: n.X, Y: n.Y, W: n.Width, H: n.Height}})
			for _, c := range n.Children {
				place(c)
			}
		}
	}
	for _, n := range root.Children {
		place(n)
	}

	edges := map[string]*elkEdge{}
	for _, e := range root.Edges {
		edges[e.ID] = e
	}
	for i, me := range g.Edges {
		r := Route{Edge: me}
		if p.skip[i] {
			l.Routes = append(l.Routes, r)
			continue
		}
		e := edges[fmt.Sprintf("e%d", i)]
		if e == nil {
			return nil, fmt.Errorf("elk: edge %s -> %s missing from layout", me.From, me.To)
		}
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
