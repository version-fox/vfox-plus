// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package picture_test

import (
	"fmt"
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The text of a pill of the map is painted from the layout that the pill is sized and placed by, so it is in the middle
// of the pill: it is the same as that text painted from its own layout, on the same ground, from the whole pixel that
// write starts it on. Painted by RichText, which
// lays the text out again, in mygo 1.0 in a line a pixel higher with its baseline a pixel lower, the words of the map
// sat below the middle of their pills and of the grounds of their names, on the desktop and on the phone.
func TestTheTextOfAPillIsWhereThePillMeasuredIt(t *testing.T) {
	const text, below = "29.1.3 +1", 120
	for _, scale := range []float32{1, 1.3, 2} {
		var box mui.Rect
		d := draw(t, 300, 300, false, true, func(k kit.Ctx) {
			mui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *mui.Painter, _ mui.Rect) {
				cs := &k.Env.Theme().Colors
				var x, y float32
				box, x, y = picture.Pill(p, cs, text, 150, 60, scale)
				// The same text from its own layout, on the same ground, lower.
				ground := box
				ground.Y += below
				p.Fill(ground, cs.SecondaryContainer, ground.H/2)
				span := picture.PillSpan(text, scale)
				x = float32(math.Round(float64(x*p.Scale()))) / p.Scale()
				p.Text(p.ShapeText(span.Text, span.Style, 0), x, y+below, cs.OnSecondaryContainer)
			})
		})
		img := d.picture(fmt.Sprintf("pill-text-%v", scale))
		if box.W == 0 {
			t.Fatalf("text %v: no pill is painted", scale)
		}
		if n := differsBelow(img, box, below); n != 0 {
			t.Errorf("text %v: %d pixels of the pill at %v differ from its text painted where the pill measured it", scale, n, box)
		}
	}
}

// differsBelow counts the pixels of the rectangle r of img that differ from those by pixels lower.
func differsBelow(img image.Image, r mui.Rect, by int) int {
	count := 0
	x0, x1 := int(math.Floor(float64(r.X))), int(math.Ceil(float64(r.X+r.W)))
	y0, y1 := int(math.Floor(float64(r.Y))), int(math.Ceil(float64(r.Y+r.H)))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r1, g1, b1, _ := img.At(x, y).RGBA()
			r2, g2, b2, _ := img.At(x, y+by).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				count++
			}
		}
	}
	return count
}
