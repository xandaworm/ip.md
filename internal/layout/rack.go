package layout

import "github.com/xandaworm/ip.md/internal/model"

// Rack elevation geometry: a rack is drawn to scale, one row per unit,
// except that long runs of empty units are folded into one short band.
const (
	UnitH   = 22.0 // height of one rack unit
	RulerW  = 30.0 // left rail, holds the unit numbers
	RailW   = 10.0 // right rail, where cables leave the rack
	FrameH  = 8.0  // frame above the top band and below the bottom one
	FreeH   = 24.0 // height of a folded run of empty units
	minFold = 4    // fold runs of at least this many empty units
)

// Band is one row of a rack elevation: a single unit, or a folded run of
// empty units.
type Band struct {
	Top, Bottom int     // units, inclusive; Top >= Bottom
	Y, H        float64 // position and height
	Free        bool    // a folded run of empty units
}

// Elevation is a rack drawn to scale: its numbered units, with the
// rack-mounted devices in their slots. Unit 1 is at the bottom.
type Elevation struct {
	Container *model.Container
	Box       Box    // the whole frame, rails included
	Bands     []Band // top to bottom
}

// UnitTop is the y of the top edge of unit u's band.
func (e Elevation) UnitTop(u int) float64 {
	for _, b := range e.Bands {
		if u <= b.Top && u >= b.Bottom {
			return b.Y
		}
	}
	return e.Box.Y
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

// rackGeom is a rack's elevation before it is placed: coordinates are
// relative to the elevation's top-left corner.
type rackGeom struct {
	c     *model.Container
	slotW float64
	bands []Band
}

func newRack(c *model.Container, devs []*model.Device, slotW float64) *rackGeom {
	used := make([]bool, c.Height+1)
	for _, d := range devs {
		for u := d.RackUnit; u < d.RackUnit+d.Height && u <= c.Height; u++ {
			used[u] = true
		}
	}
	r := &rackGeom{c: c, slotW: slotW}
	y := FrameH
	for u := c.Height; u >= 1; {
		if !used[u] {
			n := 0
			for u-n >= 1 && !used[u-n] {
				n++
			}
			if n >= minFold {
				r.bands = append(r.bands, Band{Top: u, Bottom: u - n + 1, Y: y, H: FreeH, Free: true})
				y += FreeH
				u -= n
				continue
			}
		}
		r.bands = append(r.bands, Band{Top: u, Bottom: u, Y: y, H: UnitH})
		y += UnitH
		u--
	}
	return r
}

func (r *rackGeom) size() (w, h float64) {
	h = 2 * FrameH
	if n := len(r.bands); n > 0 {
		last := r.bands[n-1]
		h = last.Y + last.H + FrameH
	}
	return RulerW + r.slotW + RailW, h
}

func (r *rackGeom) unitTop(u int) float64 {
	return Elevation{Container: r.c, Bands: r.bands}.UnitTop(u)
}

// slot is where a mounted device sits, with a 1px gap from its neighbours.
func (r *rackGeom) slot(d *model.Device) Box {
	top := r.unitTop(d.RackUnit + d.Height - 1)
	bottom := r.unitTop(d.RackUnit) + UnitH
	return Box{X: RulerW, Y: top + 1, W: r.slotW, H: bottom - top - 2}
}

// placed returns the elevation at (x, y), with absolute bands.
func (r *rackGeom) placed(x, y float64) Elevation {
	w, h := r.size()
	e := Elevation{Container: r.c, Box: Box{X: x, Y: y, W: w, H: h}}
	for _, b := range r.bands {
		b.Y += y
		e.Bands = append(e.Bands, b)
	}
	return e
}

// Card geometry: the devices hosted on a rack-mounted device (its VMs and
// containers) are stacked in one card beside the rack, instead of spread
// out one by one.
const (
	CardHeadH  = 30.0 // room for the card's title
	CardPad    = 10.0
	CardGap    = 10.0 // between devices in a card
	CardIndent = 16.0 // per level of nesting (a container on a VM)
)

// Card is the column of devices hosted on one rack-mounted device.
type Card struct {
	Host    *model.Device
	Box     Box
	Devices []*model.Device // in drawing order, nested ones after their host
}

type cardGeom struct {
	host  *model.Device
	items []*model.Device
	boxes []Box // relative to the card's top-left corner
	w, h  float64
}

// newCard stacks everything hosted on host, depth first.
func newCard(host *model.Device, children map[string][]*model.Device, size SizeFunc) *cardGeom {
	c := &cardGeom{host: host}
	y, maxX := CardHeadH, 0.0
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, d := range children[parent] {
			w, h := size(d)
			x := CardPad + float64(depth)*CardIndent
			c.items = append(c.items, d)
			c.boxes = append(c.boxes, Box{X: x, Y: y, W: w, H: h})
			y += h + CardGap
			maxX = max(maxX, x+w)
			walk(d.ID, depth+1)
		}
	}
	walk(host.ID, 0)
	c.w = maxX + CardPad
	c.h = y - CardGap + CardPad
	return c
}
