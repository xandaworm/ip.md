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
	nodeW     = 220.0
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
	l, err := layout.Compute(g, nodeSize, labelSize)
	if err != nil {
		return err
	}

	var b strings.Builder
	// aria-label, not a <title>: browsers show a <title> as a tooltip over
	// every empty part of the diagram.
	title := "Network diagram"
	if g.Project != nil && g.Project.Name != "" {
		title += ": " + g.Project.Name
	}
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s" font-family="system-ui, -apple-system, 'Segoe UI', sans-serif">`+"\n",
		l.Width, l.Height, l.Width, l.Height, esc(title))
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>` + "\n")

	// Back to front: folders, racks and cards, then edges, then devices.
	for _, gr := range l.Groups {
		writeGroup(&b, gr)
	}
	for _, e := range l.Elevations {
		writeElevation(&b, e)
	}
	for _, c := range l.Cards {
		writeCard(&b, c)
	}
	for _, r := range l.Routes {
		writeRoute(&b, r)
	}
	for _, r := range l.Routes {
		writeLabel(&b, r)
	}
	for _, d := range g.Devices {
		if layout.Mounted(g, d) {
			writeMounted(&b, d, l.Boxes[d.ID])
		} else {
			writeNode(&b, d, l.Boxes[d.ID])
		}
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

// labelSize estimates an edge label's box for 11px text.
func labelSize(text string) (w, h float64) {
	return float64(len([]rune(text)))*6.4 + 10, 16
}

// writeGroup draws a rack (solid border) or an unracked group (dashed).
func writeGroup(b *strings.Builder, g layout.Group) {
	c, bx := g.Container, g.Box
	fill, border := "#f8fafc", `stroke="#cbd5e1" stroke-width="1.5"`
	var sub []string
	if c.Kind == model.Rack {
		fill = "#f1f5f9"
		border = `stroke="#94a3b8" stroke-width="2"`
		sub = append(sub, fmt.Sprintf("%dU", c.Height))
	} else {
		border += ` stroke-dasharray="6 4"`
	}
	if c.Location != "" {
		sub = append(sub, c.Location)
	}
	fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="12" fill="%s" %s/>`+"\n",
		bx.X, bx.Y, bx.W, bx.H, fill, border)
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="12" font-weight="600" letter-spacing="0.06em" fill="#475569">%s`,
		bx.X+14, bx.Y+layout.GroupLabelH/2+8, esc(strings.ToUpper(c.Name)))
	if len(sub) > 0 {
		fmt.Fprintf(b, `<tspan font-weight="400" letter-spacing="0" fill="#94a3b8">  %s</tspan>`, esc(strings.Join(sub, " · ")))
	}
	b.WriteString("</text>\n")
}

func writeLabel(b *strings.Builder, r layout.Route) {
	if r.LabelBox == nil {
		return
	}
	lb := r.LabelBox
	fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="4" fill="#ffffff" stroke="#e2e8f0"/>`+"\n",
		lb.X, lb.Y, lb.W, lb.H)
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="11" text-anchor="middle" fill="#475569">%s</text>`+"\n",
		lb.X+lb.W/2, lb.Y+lb.H/2+4, esc(r.Edge.Label))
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
	// The name may be cut short on the box, so the tooltip has it in full.
	tip := d.ID + " (" + d.Path + ")"
	if d.Name != d.ID {
		tip = d.Name + "\n" + tip
	}
	fmt.Fprintf(b, "<title>%s</title>\n", esc(tip))
	fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="8" fill="%s" stroke="%s" stroke-width="1.5"/>`+"\n",
		box.X, box.Y, box.W, box.H, fill, stroke)

	x := box.X + padX
	y := box.Y + padY + 15
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="14" font-weight="600" fill="#0f172a">%s</text>`+"\n",
		x, y, esc(truncate(d.Name, 24)))

	info := []string{d.Type}
	if d.RackUnit > 0 {
		if d.Height > 1 {
			info = append(info, fmt.Sprintf("U%d-%d", d.RackUnit, d.RackUnit+d.Height-1))
		} else {
			info = append(info, fmt.Sprintf("U%d", d.RackUnit))
		}
	}
	if ip := primaryIP(d); ip != "" {
		info = append(info, ip)
	}
	y += infoLineH + 2
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="12" fill="#475569">%s</text>`+"\n",
		x, y, esc(truncate(strings.Join(info, " · "), 31)))

	y += svcGap
	for _, s := range d.Services {
		y += svcLineH
		text := s.Name
		if len(s.Ports) > 0 {
			text += " :" + strings.Join(s.Ports, ",")
		}
		fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="11" fill="#334155">• %s</text>`+"\n",
			x, y, esc(truncate(text, 31)))
	}
	b.WriteString("</g>\n")
}

// primaryIP is the first interface's address, with a count if there are more.
func primaryIP(d *model.Device) string {
	var static, dhcp []string // a real address is shown before "dhcp"
	for _, ifc := range d.Interfaces {
		switch {
		case ifc.IP == "":
		case strings.EqualFold(ifc.IP, "dhcp"):
			dhcp = append(dhcp, "dhcp")
		default:
			static = append(static, ifc.IP)
		}
	}
	ips := append(static, dhcp...)
	switch len(ips) {
	case 0:
		return ""
	case 1:
		return ips[0]
	default:
		return fmt.Sprintf("%s +%d", ips[0], len(ips)-1)
	}
}

// colors picks a fill and border by device type (docs/spec.md, Properties).
func colors(typ string) (fill, stroke string) {
	switch typ {
	case "router":
		return "#dbeafe", "#3b82f6"
	case "switch", "patch-panel":
		return "#dcfce7", "#22c55e"
	case "firewall":
		return "#fee2e2", "#ef4444"
	case "server":
		return "#ede9fe", "#8b5cf6"
	case "vm", "container":
		return "#fef3c7", "#f59e0b"
	case "nas":
		return "#cffafe", "#06b6d4"
	case "ap":
		return "#fce7f3", "#ec4899"
	case "pdu":
		return "#ffedd5", "#f97316"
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

// writeElevation draws a rack to scale: a dark frame, one row per unit,
// and the unit numbers down the left rail (unit 1 at the bottom).
func writeElevation(b *strings.Builder, e layout.Elevation) {
	bx := e.Box
	slotX, slotW := bx.X+layout.RulerW, bx.W-layout.RulerW-layout.RailW
	fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="6" fill="#334155"/>`+"\n",
		bx.X, bx.Y, bx.W, bx.H)
	for i, band := range e.Bands {
		y := band.Y
		fill := "#f8fafc"
		if band.Free {
			fill = "#e9eef4"
		}
		fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`+"\n",
			slotX, y, slotW, band.H, fill)
		if i > 0 {
			fmt.Fprintf(b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#e2e8f0"/>`+"\n",
				slotX, y, slotX+slotW, y)
		}
		mid := y + band.H/2
		if band.Free {
			// A folded run of empty units: one band, labelled with its range.
			fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="10" text-anchor="middle" fill="#64748b">U%d–%d · %dU free</text>`+"\n",
				slotX+slotW/2, mid+3.5, band.Bottom, band.Top, band.Top-band.Bottom+1)
			fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="12" text-anchor="end" fill="#94a3b8">⋮</text>`+"\n",
				slotX-9, mid+4)
			continue
		}
		fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="10" text-anchor="end" fill="#cbd5e1" font-variant-numeric="tabular-nums">%d</text>`+"\n",
			slotX-7, mid+3.5, band.Top)
		// Mounting holes on the right rail.
		fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="4" height="4" rx="1" fill="#64748b"/>`+"\n",
			slotX+slotW+3, mid-2)
	}
}

// writeCard draws the frame around the devices hosted on a rack-mounted
// device, in the host's colour, titled with its name.
func writeCard(b *strings.Builder, c layout.Card) {
	_, stroke := colors(c.Host.Type)
	bx := c.Box
	fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="10" fill="#ffffff" stroke="%s" stroke-width="1.5" stroke-dasharray="6 4"/>`+"\n",
		bx.X, bx.Y, bx.W, bx.H, stroke)
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="11" font-weight="600" letter-spacing="0.06em" fill="#475569">%s`,
		bx.X+12, bx.Y+19, esc(strings.ToUpper(truncate("on "+c.Host.Name, 22))))
	fmt.Fprintf(b, `<tspan font-weight="400" letter-spacing="0" fill="#94a3b8">  %s</tspan></text>`+"\n", esc(guests(c.Devices)))
}

// guests counts a card's devices: "3 VMs", "2 containers" or "4 guests".
func guests(ds []*model.Device) string {
	kind := ""
	for i, d := range ds {
		if i == 0 {
			kind = d.Type
		} else if d.Type != kind {
			kind = ""
			break
		}
	}
	n := len(ds)
	switch {
	case kind == "vm" && n == 1:
		return "1 VM"
	case kind == "vm":
		return fmt.Sprintf("%d VMs", n)
	case kind == "container" && n == 1:
		return "1 container"
	case kind == "container":
		return fmt.Sprintf("%d containers", n)
	case n == 1:
		return "1 guest"
	default:
		return fmt.Sprintf("%d guests", n)
	}
}

// writeMounted draws a device in its rack slot. A 1U device gets one line
// (name, then address on the right); taller ones get the full details as
// far as they fit.
func writeMounted(b *strings.Builder, d *model.Device, box layout.Box) {
	fill, stroke := colors(d.Type)
	b.WriteString("<g>\n")
	fmt.Fprintf(b, "<title>%s</title>\n", esc(fmt.Sprintf("%s\n%s · %s (%s)", d.Name, unitSpan(d), d.ID, d.Path)))
	fmt.Fprintf(b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="3" fill="%s" stroke="%s" stroke-width="1.5"/>`+"\n",
		box.X, box.Y, box.W, box.H, fill, stroke)

	x, right := box.X+8, box.X+box.W-8
	ip := primaryIP(d)
	if d.Height == 1 {
		y := box.Y + box.H/2 + 4
		room := box.W - 16
		if ip != "" {
			room -= textW(ip, 6.4) + 10
			fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="11" text-anchor="end" fill="#475569">%s</text>`+"\n",
				right, y, esc(ip))
		}
		fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="12" font-weight="600" fill="#0f172a">%s</text>`+"\n",
			x, y, esc(truncate(d.Name, int(room/7.2))))
		b.WriteString("</g>\n")
		return
	}

	y := box.Y + 15
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="12" font-weight="600" fill="#0f172a">%s</text>`+"\n",
		x, y, esc(truncate(d.Name, int((box.W-16)/7.2))))
	info := []string{d.Type}
	if ip != "" {
		info = append(info, ip)
	}
	y += 15
	fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="11" fill="#475569">%s</text>`+"\n",
		x, y, esc(truncate(strings.Join(info, " · "), 33)))
	for i, s := range d.Services {
		if y+14 > box.Y+box.H-4 {
			break
		}
		y += 14
		text := s.Name
		if len(s.Ports) > 0 {
			text += " :" + strings.Join(s.Ports, ",")
		}
		if left := len(d.Services) - i; y+14 > box.Y+box.H-4 && left > 1 {
			text = fmt.Sprintf("+%d more services", left)
		}
		fmt.Fprintf(b, `<text x="%.1f" y="%.1f" font-size="11" fill="#334155">• %s</text>`+"\n",
			x, y, esc(truncate(text, 31)))
	}
	b.WriteString("</g>\n")
}

func unitSpan(d *model.Device) string {
	if d.Height > 1 {
		return fmt.Sprintf("U%d-%d", d.RackUnit, d.RackUnit+d.Height-1)
	}
	return fmt.Sprintf("U%d", d.RackUnit)
}

// textW estimates the width of text at charW pixels per character.
func textW(s string, charW float64) float64 { return float64(len([]rune(s))) * charW }
