package layout

import (
	"fmt"
	"path"
	"strings"

	"github.com/xandaworm/ip.md/internal/model"
)

// Point is a position on the canvas.
type Point struct{ X, Y float64 }

// Box is a rectangle. X and Y are the top-left corner.
type Box struct{ X, Y, W, H float64 }

// Group is a folder drawn as a box around its devices.
type Group struct {
	Path  string // "rack" or "site/rack-a"
	Label string // last part of Path
	Depth int    // 0 for top-level folders
	Box   Box
}

// Route is the line drawn for one edge.
type Route struct {
	Edge   model.Edge
	Points []Point // start, bends, end
}

// Layout is where everything goes. All coordinates are absolute.
type Layout struct {
	Boxes         map[string]Box // by device name
	Groups        []Group        // outermost first, so they can be drawn in order
	Routes        []Route
	Width, Height float64
}

// SizeFunc reports how big a device's box should be.
type SizeFunc func(d *model.Device) (w, h float64)

// Label room at the top of a group box.
const GroupLabelH = 28

// Compute lays the graph out with ELK's layered algorithm: edges point
// down, folders become nested boxes, and hosted devices sit under their host.
func Compute(g *model.Graph, size SizeFunc) (*Layout, error) {
	e, err := getEngine()
	if err != nil {
		return nil, err
	}
	var out elkNode
	if err := e.run(toELK(g, size), &out); err != nil {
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
	Sections      []elkSection      `json:"sections,omitempty"`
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

func toELK(g *model.Graph, size SizeFunc) *elkNode {
	root := &elkNode{
		ID: "root",
		LayoutOptions: map[string]string{
			"elk.algorithm":         "layered",
			"elk.direction":         "DOWN",
			"elk.hierarchyHandling": "INCLUDE_CHILDREN",
			"elk.edgeRouting":       "ORTHOGONAL",
			"elk.json.shapeCoords":  "ROOT",
			"elk.json.edgeCoords":   "ROOT",
			"elk.padding":           "[top=24,left=24,bottom=24,right=24]",
			// Keep file order for top-level devices. ELK rejects these
			// options on nested groups under INCLUDE_CHILDREN, so group
			// boxes are still ordered to minimise crossings.
			"elk.layered.considerModelOrder.strategy":              "NODES_AND_EDGES",
			"elk.layered.crossingMinimization.forceNodeModelOrder": "true",
		},
	}
	setSpacing(root)

	groups := map[string]*elkNode{"": root}
	var groupFor func(p string) *elkNode
	groupFor = func(p string) *elkNode {
		if n, ok := groups[p]; ok {
			return n
		}
		parentPath := path.Dir(p)
		if parentPath == "." {
			parentPath = ""
		}
		parent := groupFor(parentPath)
		n := &elkNode{
			ID: groupPrefix + p,
			LayoutOptions: map[string]string{
				"elk.padding": fmt.Sprintf("[top=%d,left=16,bottom=16,right=16]", GroupLabelH+12),
			},
		}
		setSpacing(n) // spacing isn't inherited by nested groups
		parent.Children = append(parent.Children, n)
		groups[p] = n
		return n
	}

	for _, d := range g.Devices {
		w, h := size(d)
		parent := groupFor(d.Group)
		parent.Children = append(parent.Children, &elkNode{ID: devPrefix + d.Name, Width: w, Height: h})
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
		root.Edges = append(root.Edges, ee)
	}
	return root
}

func setSpacing(n *elkNode) {
	n.LayoutOptions["elk.spacing.nodeNode"] = "40"
	n.LayoutOptions["elk.layered.spacing.nodeNodeBetweenLayers"] = "60"
	n.LayoutOptions["elk.spacing.edgeNode"] = "20"
}

func fromELK(g *model.Graph, root *elkNode) (*Layout, error) {
	l := &Layout{Boxes: map[string]Box{}, Width: root.Width, Height: root.Height}

	var walk func(n *elkNode, depth int)
	walk = func(n *elkNode, depth int) {
		for _, c := range n.Children {
			b := Box{X: c.X, Y: c.Y, W: c.Width, H: c.Height}
			switch {
			case strings.HasPrefix(c.ID, devPrefix):
				l.Boxes[strings.TrimPrefix(c.ID, devPrefix)] = b
			case strings.HasPrefix(c.ID, groupPrefix):
				p := strings.TrimPrefix(c.ID, groupPrefix)
				l.Groups = append(l.Groups, Group{Path: p, Label: path.Base(p), Depth: depth, Box: b})
				walk(c, depth+1)
			}
		}
	}
	walk(root, 0)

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
		l.Routes = append(l.Routes, r)
	}

	for _, d := range g.Devices {
		if _, ok := l.Boxes[d.Name]; !ok {
			return nil, fmt.Errorf("elk: device %q missing from layout", d.Name)
		}
	}
	return l, nil
}
