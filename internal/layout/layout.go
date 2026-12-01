package layout

import (
	"fmt"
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
	return fromELK(g, &out)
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
	Edges         []*elkEdge        `json:"edges,omitempty"`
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
)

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

	added := map[string]bool{}
	for _, d := range g.Devices {
		w, h := size(d)
		dn := &elkNode{ID: devPrefix + d.ID, Width: w, Height: h}
		if parent := groups[d.Container]; parent != nil {
			parent.Children = append(parent.Children, dn)
			if !added[d.Container] {
				added[d.Container] = true
				root.Children = append(root.Children, parent)
			}
		} else {
			root.Children = append(root.Children, dn)
		}
	}

	for i, e := range g.Edges {
		ee := &elkEdge{
			ID:      fmt.Sprintf("e%d", i),
			Sources: []string{devPrefix + e.From},
			Targets: []string{devPrefix + e.To},
		}
		if e.Kind == model.Hosted {
			// Keep hosted devices straight under their host.
			ee.LayoutOptions = map[string]string{"elk.layered.priority.straightness": "10"}
		}
		if e.Label != "" {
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

func fromELK(g *model.Graph, root *elkNode) (*Layout, error) {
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
		if len(e.Labels) > 0 {
			lb := e.Labels[0]
			r.LabelBox = &Box{X: lb.X, Y: lb.Y, W: lb.Width, H: lb.Height}
		}
		l.Routes = append(l.Routes, r)
	}

	for _, d := range g.Devices {
		if _, ok := l.Boxes[d.ID]; !ok {
			return nil, fmt.Errorf("elk: device %q missing from layout", d.ID)
		}
	}
	return l, nil
}
