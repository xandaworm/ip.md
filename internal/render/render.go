package render

import (
	"fmt"
	"html"
	"io"
	"math"
	"strings"

	"github.com/xandaworm/ip.md/internal/layout"
	"github.com/xandaworm/ip.md/internal/model"
)

const (
	nodeW     = 200.0
	padX      = 12.0
	padY      = 10.0
	nameLineH = 20.0
	infoLineH = 16.0
	svcGap    = 6.0
	svcLineH  = 15.0
	cornerR   = 8.0 // rounding on edge bends
)

// SVG lays out the graph and writes it as an SVG document.
func SVG(w io.Writer, g *model.Graph) error {
	l, err := layout.Compute(g, nodeSize)
	if err != nil {
		return err
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" font-family="system-ui, -apple-system, 'Segoe UI', sans-serif">`+"\n",
		l.Width, l.Height, l.Width, l.Height)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>` + "\n")

	// Back to front: folders, then edges, then devices.
	for _, gr := range l.Groups {
		writeGroup(&b, gr)
	}
	for _, r := range l.Routes {
		writeRoute(&b, r)
	}
	for _, d := range g.Devices {
		writeNode(&b, d, l.Boxes[d.Name])
	}

	b.WriteString("</svg>\n")
	_, err = io.WriteString(w, b.String())
	return err
}

func nodeSize(d *model.Device) (w, h float64) {
	h = padY + nameLineH + infoLineH + padY
	if n := len(d.Services); n > 0 {
		h += svcGap + float64(n)*svcLineH
	}
	return nodeW, h
}

func writeGroup(b *strings.Builder, g layout.Group) {
	fill := "#f8fafc"
	if g.Depth%2 == 1 {
		fill = "#f1f5f9" // nested folders a shade darker
	}
	bx := g.Box
	fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="12" fill="%s" stroke="#cbd5e1" stroke-width="1.5"/>`+"\n",
		bx.X, bx.Y, bx.W, bx.H, fill)
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="12" font-weight="600" letter-spacing="0.06em" fill="#64748b">%s</text>`+"\n",
		bx.X+14, bx.Y+layout.GroupLabelH/2+8, esc(strings.ToUpper(g.Label)))
}

func writeRoute(b *strings.Builder, r layout.Route) {
	if len(r.Points) < 2 {
		return
	}
	style := `stroke="#64748b" stroke-width="1.5"`
	if r.Edge.Kind == model.Hosted {
		style = `stroke="#94a3b8" stroke-width="1.5" stroke-dasharray="5 4"`
	}
	fmt.Fprintf(b, `<path d="%s" fill="none" stroke-linejoin="round" %s/>`+"\n", roundedPath(r.Points), style)
}

// roundedPath joins points with straight lines and rounds each bend.
func roundedPath(pts []layout.Point) string {
	var s strings.Builder
	fmt.Fprintf(&s, "M%.1f %.1f", pts[0].X, pts[0].Y)
	for i := 1; i < len(pts)-1; i++ {
		prev, cur, next := pts[i-1], pts[i], pts[i+1]
		r := math.Min(cornerR, math.Min(dist(prev, cur), dist(cur, next))/2)
		a := toward(cur, prev, r)
		c := toward(cur, next, r)
		fmt.Fprintf(&s, " L%.1f %.1f Q%.1f %.1f %.1f %.1f", a.X, a.Y, cur.X, cur.Y, c.X, c.Y)
	}
	last := pts[len(pts)-1]
	fmt.Fprintf(&s, " L%.1f %.1f", last.X, last.Y)
	return s.String()
}

func dist(a, b layout.Point) float64 { return math.Hypot(b.X-a.X, b.Y-a.Y) }

// toward moves from a toward b by d.
func toward(a, b layout.Point, d float64) layout.Point {
	l := dist(a, b)
	if l == 0 {
		return a
	}
	return layout.Point{X: a.X + (b.X-a.X)*d/l, Y: a.Y + (b.Y-a.Y)*d/l}
}

func writeNode(b *strings.Builder, d *model.Device, box layout.Box) {
	fill, stroke := colors(d.Type)
	b.WriteString("<g>\n")
	fmt.Fprintf(b, "<title>%s</title>\n", esc(d.Name+" ("+d.Path+")"))
	fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="8" fill="%s" stroke="%s" stroke-width="1.5"/>`+"\n",
		box.X, box.Y, box.W, box.H, fill, stroke)

	x := box.X + padX
	y := box.Y + padY + 15
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="14" font-weight="600" fill="#0f172a">%s</text>`+"\n",
		x, y, esc(truncate(d.Name, 22)))

	var info []string
	for _, s := range []string{d.Type, d.IP} {
		if s != "" {
			info = append(info, s)
		}
	}
	y += infoLineH + 2
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="12" fill="#475569">%s</text>`+"\n",
		x, y, esc(truncate(strings.Join(info, " · "), 28)))

	y += svcGap
	for _, s := range d.Services {
		y += svcLineH
		fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="11" fill="#334155">• %s</text>`+"\n",
			x, y, esc(truncate(s, 28)))
	}
	b.WriteString("</g>\n")
}

// colors picks a fill and border by device type.
func colors(typ string) (fill, stroke string) {
	switch strings.ToLower(typ) {
	case "router", "gateway":
		return "#dbeafe", "#3b82f6"
	case "switch":
		return "#dcfce7", "#22c55e"
	case "firewall":
		return "#fee2e2", "#ef4444"
	case "server", "host":
		return "#ede9fe", "#8b5cf6"
	case "vm", "container":
		return "#fef3c7", "#f59e0b"
	case "nas", "storage":
		return "#cffafe", "#06b6d4"
	case "access-point", "ap", "wifi":
		return "#fce7f3", "#ec4899"
	default:
		return "#f1f5f9", "#94a3b8"
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func esc(s string) string { return html.EscapeString(s) }
