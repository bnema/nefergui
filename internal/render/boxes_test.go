package render

import (
	"image"
	"strings"
	"testing"
)

func boxPicture(r rune, w, h, line int) string {
	b := boxCanvas{image.NewAlpha(image.Rect(0, 0, w, h)), w, h, line}
	b.draw(r)
	var s strings.Builder
	for y := range h {
		for x := range w {
			if b.img.Pix[y*b.img.Stride+x] > 127 {
				s.WriteByte('#')
			} else {
				s.WriteByte('.')
			}
		}
		s.WriteByte('\n')
	}
	return s.String()
}

func TestBoxPictures(t *testing.T) {
	tests := []struct {
		r    rune
		want string
	}{
		{'┌', ".......\n.......\n.......\n...####\n...#...\n...#...\n...#...\n"},
		{'╔', ".......\n.......\n..#####\n..#....\n..#.###\n..#.#..\n..#.#..\n"},
		{'╬', "..#.#..\n..#.#..\n###.###\n.......\n###.###\n..#.#..\n..#.#..\n"},
		{'╒', ".......\n.......\n...####\n...#...\n...####\n...#...\n...#...\n"},
		{'╤', ".......\n.......\n#######\n.......\n#######\n...#...\n...#...\n"},
		{'╠', "..#.#..\n..#.#..\n..#.###\n..#....\n..#.###\n..#.#..\n..#.#..\n"},
		{'▚', "####...\n####...\n####...\n....###\n....###\n....###\n....###\n"},
	}
	for _, tt := range tests {
		if got := boxPicture(tt.r, 7, 7, 1); got != tt.want {
			t.Errorf("%c =\n%swant\n%s", tt.r, got, tt.want)
		}
	}
}

func TestHeavyCornersAreClosed(t *testing.T) {
	const want = "...##...\n...##...\n...##...\n#####...\n#####...\n........\n........\n........\n"
	if got := boxPicture('┛', 8, 8, 1); got != want {
		t.Errorf("┛ =\n%swant\n%s", got, want)
	}
}

// TestBoxLinesReachEdges checks that every arm touches its edge of the cell, at
// the place where the neighbour continues it, for odd and even cell sizes.
func TestBoxLinesReachEdges(t *testing.T) {
	if len(boxArms) != 128*4 {
		t.Fatalf("%d arms, want %d", len(boxArms), 128*4)
	}
	for _, size := range [][3]int{{7, 15, 1}, {10, 20, 1}, {13, 26, 2}, {20, 41, 3}} {
		w, h, line := size[0], size[1], size[2]
		for r := rune(0x2500); r < 0x2580; r++ {
			arms := boxArms[(r-0x2500)*4:][:4]
			switch r {
			case '╭':
				arms = "0110"
			case '╮':
				arms = "0011"
			case '╯':
				arms = "1001"
			case '╰':
				arms = "1100"
			}
			if arms == "----" {
				continue
			}
			b := boxCanvas{image.NewAlpha(image.Rect(0, 0, w, h)), w, h, line}
			b.draw(r)
			x, y := start(w, line), start(h, line)
			for i, at := range [4]image.Point{{X: x, Y: 0}, {X: w - 1, Y: y}, {X: x, Y: h - 1}, {X: 0, Y: y}} {
				if arms[i] == '3' { // the strands are beside the center line
					if i%2 == 0 {
						at.X -= line
					} else {
						at.Y -= line
					}
				}
				if got := b.img.AlphaAt(at.X, at.Y).A > 200; got != (arms[i] != '0') {
					t.Errorf("%c at %dx%d: arm %d drawn = %v, want %v", r, w, h, i, got, !got)
				}
			}
		}
	}
}
