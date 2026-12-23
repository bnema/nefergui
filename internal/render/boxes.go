package render

import (
	"encoding/binary"
	"image"
	"math"

	"bnema.dev/nefergui/internal/text"
	"github.com/go-text/typesetting/font"
	"golang.org/x/image/math/fixed"
)

// Box drawing characters and block elements are drawn to the exact cell size
// instead of taken from a font, whose glyphs are often smaller than the cell
// and leave gaps between neighbours.

// boxFace is the atlas face of drawn characters; no font has this ID.
const boxFace = "nefergui:box"

func isBox(r rune) bool { return r >= 0x2500 && r <= 0x259f }

// boxGlyph returns the placement of a drawn character with light lines of the
// given thickness. full is as for cellInsert.
func (p *Preparer) boxGlyph(r rune, m text.CellMetrics, line int) (place text.Placement, full bool) {
	key := text.Key{FaceID: boxFace, Glyph: font.GID(r), Size: fixed.Int26_6(line)}
	binary.LittleEndian.PutUint32(key.Variations[0:], uint32(m.Width))
	binary.LittleEndian.PutUint32(key.Variations[4:], uint32(m.Height))
	binary.LittleEndian.PutUint32(key.Variations[8:], uint32(m.Baseline))
	if place, ok := p.cellLookup(key); ok {
		return place, false
	}
	if p.cellFull {
		return text.Placement{Page: -1}, true
	}
	p.cellRasters++
	b := boxCanvas{image.NewAlpha(image.Rect(0, 0, m.Width, m.Height)), m.Width, m.Height, line}
	b.draw(r)
	return p.cellInsert(key, text.Mask{Alpha: b.img, Origin: image.Pt(0, -m.Baseline)})
}

// boxArms gives the weight of the up, right, down and left arms of U+2500 to
// U+257F: 0 none, 1 light, 2 heavy, 3 double. Dashes, arcs and diagonals are
// "----" and drawn apart.
const boxArms = "0101020210102020--------------------------------" + // 2500
	"0110021001200220" + "0011001200210022" + "1100120021002200" + "1001100220012002" + // 250C
	"11101210211011202120221012202220" + "10111012201110212021201210222022" + // 251C
	"01110112021102120121012202210222" + "11011102120112022101210222012202" + // 252C
	"1111111212111212211111212121211222111122122122121222212222212222" + // 253C
	"----------------" + // 254C
	"03033030" + "031001300330" + "001300310033" + "130031003300" + "100330013003" + // 2550
	"131031303330" + "101330313033" + "031301310333" + "130331013303" + "131331313333" + // 255E
	"----------------------------" + // 256D
	"00011000010000100002200002000020" + "0201102001022010" // 2574

type boxCanvas struct {
	img        *image.Alpha
	w, h, line int
}

func (b *boxCanvas) fill(x0, y0, x1, y1 int, alpha uint8) {
	for y := max(0, y0); y < min(b.h, y1); y++ {
		for x := max(0, x0); x < min(b.w, x1); x++ {
			b.img.Pix[y*b.img.Stride+x] = alpha
		}
	}
}

func (b *boxCanvas) draw(r rune) {
	switch {
	case r >= 0x2580:
		b.block(r)
	case r >= 0x256d && r <= 0x2570:
		b.arc(r)
	case r >= 0x2571 && r <= 0x2573:
		b.diagonal(r)
	default:
		i := int(r-0x2500) * 4
		if arms := boxArms[i : i+4]; arms != "----" {
			b.arms(arms)
			return
		}
		b.dashes(r)
	}
}

// start is where a centered line of thickness t begins on an axis of length n.
func start(n, t int) int { return (n - t) / 2 }

func (b *boxCanvas) heavy() int { return max(2*b.line, b.line+1) }

func (b *boxCanvas) arms(arms string) {
	thick := [4]int{0, b.line, b.heavy(), 3 * b.line}
	var kind [4]byte
	for i := range kind {
		kind[i] = arms[i] - '0'
	}
	// along paints or clears an arm from offset from the center line's near
	// side to the edge. Arms are up, right, down, left.
	along := func(arm, t, from int, alpha uint8) {
		cx, cy := start(b.w, b.line), start(b.h, b.line)
		x, y := start(b.w, t), start(b.h, t)
		switch arm {
		case 0:
			b.fill(x, 0, x+t, cy+b.line-from, alpha)
		case 1:
			b.fill(cx+from, y, b.w, y+t, alpha)
		case 2:
			b.fill(x, cy+from, x+t, b.h, alpha)
		case 3:
			b.fill(0, y, cx+b.line-from, y+t, alpha)
		}
	}
	// Doubles are a band three lines wide with its middle cleared.
	for i, k := range kind {
		if k == 3 {
			from := 0
			if kind[(i+1)%4] == 3 || kind[(i+3)%4] == 3 {
				from = -b.line
			}
			along(i, thick[3], from, 0xff)
		}
	}
	for i, k := range kind {
		if k == 3 {
			from := b.line // keep the end closed
			if kind[(i+1)%4] == 3 || kind[(i+2)%4] == 3 || kind[(i+3)%4] == 3 {
				from = 0
			}
			along(i, b.line, from, 0)
		}
	}
	for i, k := range kind {
		if k != 1 && k != 2 {
			continue
		}
		a, c := kind[(i+1)%4], kind[(i+3)%4]
		from := 0
		switch {
		case a == 3 && c == 3 && kind[(i+2)%4] == 0:
			from = b.line // a tee starts at the nearer strand
		case (a == 3) != (c == 3):
			from = -b.line // a corner reaches the farther strand
		case a == 2 || c == 2:
			// Cover the whole crossing line, which may not be centered on the
			// light one.
			n := b.h
			if i%2 == 1 {
				n = b.w
			}
			from = start(n, b.heavy()) - start(n, b.line)
			if i == 0 || i == 3 {
				from = b.line - b.heavy() - from
			}
		}
		along(i, thick[k], from, 0xff)
	}
}

// dashes draws U+2504 to U+250B (three or four dashes) and U+254C to U+254F (two).
func (b *boxCanvas) dashes(r rune) {
	n, i := 2, int(r-0x254c)
	if r < 0x2510 {
		i = int(r - 0x2504)
		n = 3 + i/4
	}
	t := b.line
	if i%2 == 1 {
		t = b.heavy()
	}
	length := b.w
	if i%4 >= 2 {
		length = b.h
	}
	for k := range n {
		from, to := k*length/n, (k+1)*length/n
		gap := max(1, (to-from)/3)
		from, to = from+gap/2, to-(gap-gap/2)
		if i%4 >= 2 {
			x := start(b.w, t)
			b.fill(x, from, x+t, to, 0xff)
		} else {
			y := start(b.h, t)
			b.fill(from, y, to, y+t, 0xff)
		}
	}
}

// shade sets every pixel from its distance to a line of the given thickness.
func (b *boxCanvas) shade(distance func(x, y float64) float64) {
	for y := range b.h {
		for x := range b.w {
			cover := float64(b.line)/2 + 0.5 - distance(float64(x)+0.5, float64(y)+0.5)
			if a := uint8(math.Round(255 * math.Max(0, math.Min(1, cover)))); a > b.img.Pix[y*b.img.Stride+x] {
				b.img.Pix[y*b.img.Stride+x] = a
			}
		}
	}
}

// arc draws a rounded corner between the centers of two edges.
func (b *boxCanvas) arc(r rune) {
	cx := float64(start(b.w, b.line)) + float64(b.line)/2
	cy := float64(start(b.h, b.line)) + float64(b.line)/2
	right := r == 0x256d || r == 0x2570
	down := r == 0x256d || r == 0x256e
	b.shade(func(x, y float64) float64 {
		dx, dy := x-cx, y-cy // towards the arms
		spanX, spanY := float64(b.w)-cx, float64(b.h)-cy
		if !right {
			dx, spanX = -dx, cx
		}
		if !down {
			dy, spanY = -dy, cy
		}
		radius := math.Min(spanX, spanY)
		if dx >= radius {
			return math.Abs(dy)
		}
		if dy >= radius {
			return math.Abs(dx)
		}
		return math.Abs(math.Hypot(dx-radius, dy-radius) - radius)
	})
}

func (b *boxCanvas) diagonal(r rune) {
	w, h := float64(b.w), float64(b.h)
	length := math.Hypot(w, h)
	if r != 0x2572 {
		b.shade(func(x, y float64) float64 { return math.Abs(h*x+w*y-w*h) / length })
	}
	if r != 0x2571 {
		b.shade(func(x, y float64) float64 { return math.Abs(h*x-w*y) / length })
	}
}

// block draws U+2580 to U+259F.
func (b *boxCanvas) block(r rune) {
	w, h := b.w, b.h
	part := func(n, eighths int) int { return int(math.Round(float64(n*eighths) / 8)) }
	switch {
	case r == 0x2580:
		b.fill(0, 0, w, part(h, 4), 0xff)
	case r <= 0x2588:
		b.fill(0, h-part(h, int(r-0x2580)), w, h, 0xff)
	case r <= 0x258f:
		b.fill(0, 0, part(w, int(0x2590-r)), h, 0xff)
	case r == 0x2590:
		b.fill(part(w, 4), 0, w, h, 0xff)
	case r <= 0x2593:
		b.fill(0, 0, w, h, uint8(64*(r-0x2590)))
	case r == 0x2594:
		b.fill(0, 0, w, part(h, 1), 0xff)
	case r == 0x2595:
		b.fill(w-part(w, 1), 0, w, h, 0xff)
	default:
		// Quadrants, as bits: upper left, upper right, lower left, lower right.
		q := [...]uint8{4, 8, 1, 13, 9, 7, 11, 2, 6, 14}[r-0x2596]
		mx, my := part(w, 4), h-part(h, 4)
		for i, rect := range [4][4]int{{0, 0, mx, my}, {mx, 0, w, my}, {0, my, mx, h}, {mx, my, w, h}} {
			if q&(1<<i) != 0 {
				b.fill(rect[0], rect[1], rect[2], rect[3], 0xff)
			}
		}
	}
}
