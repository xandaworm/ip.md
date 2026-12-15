package layout

import "github.com/xandaworm/ip.md/internal/model"

// Stacks: the loose devices of a group folder (access points, printers,
// clients) are packed into a small grid instead of one long row, each with
// its own cables arriving at the side of its cell.
const (
	StackGap  = 12.0 // between cells
	stackMin  = 2    // stack groups with at least this many loose devices
	stackWide = 4    // from this many devices, use two columns
)

type stackGeom struct {
	items []*model.Device
	boxes []Box // relative to the stack's top-left corner
	cols  int
	w, h  float64
}

func newStack(items []*model.Device, size SizeFunc) *stackGeom {
	s := &stackGeom{items: items, cols: 1}
	if len(items) >= stackWide {
		s.cols = 2
	}
	colW := make([]float64, s.cols)
	for i, d := range items {
		w, _ := size(d)
		colW[i%s.cols] = max(colW[i%s.cols], w)
	}
	y := 0.0
	for row := 0; row*s.cols < len(items); row++ {
		x, rowH := 0.0, 0.0
		for c := 0; c < s.cols && row*s.cols+c < len(items); c++ {
			d := items[row*s.cols+c]
			w, h := size(d)
			s.boxes = append(s.boxes, Box{X: x, Y: y, W: w, H: h})
			x += colW[c] + StackGap
			rowH = max(rowH, h)
		}
		y += rowH + StackGap
	}
	for _, w := range colW {
		s.w += w + StackGap
	}
	s.w -= StackGap
	s.h = y - StackGap
	return s
}

// side is where cables meet item i: the outer side of its column.
func (s *stackGeom) side(i int) (x float64, side string) {
	if s.cols > 1 && i%s.cols == 0 {
		return 0, "WEST"
	}
	return s.w, "EAST"
}
