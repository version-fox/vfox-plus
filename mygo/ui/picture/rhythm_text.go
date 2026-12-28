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

package picture

// The words and the icons of the rhythm (rhythm.go). The picture says little: the plugin and the version of each removal, how the one
// that plays stands, how many wait and the line that vfox said. What it says is set in a few styles, and a style is built by
// allocations: a frame that built the style of each of its dozen words would allocate more than all the rest of it. So the styles are
// made at their first use and kept with the memory of the picture (rhythmScratch), as are the drawings of the icons, whose lookup
// builds the names of their files.

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// rhythmStyle is a style of text that the rhythm keeps: the size and the weight that it was made for, and whether it is set in the
// monospaced family.
type rhythmStyle struct {
	size   float32
	weight int
	mono   bool
	attr   style.Attr
}

// keptStyles is how many styles a picture keeps: the words of a frame come in a dozen sizes and weights at the most, and a word that is
// cut to fit takes a size of its own for each room that it fits in, of which a window has a few.
const keptStyles = 24

// styleOf is the style of a text of size dp in weight (400 where it is 0), in the family of the interface or the monospaced one. It is
// made at its first use, and kept after it; when more styles are asked for than are kept, the oldest is made again.
func (sc *rhythmScratch) styleOf(size float32, weight int, mono bool) style.Attr {
	for i := range sc.styles[:sc.styled] {
		if e := &sc.styles[i]; e.size == size && e.weight == weight && e.mono == mono {
			return e.attr
		}
	}
	families := kit.UIFamilies
	if mono {
		families = kit.MonoFamilies
	}
	attrs := [...]style.Attr{style.Font(families), style.FontSize(size), style.FontWeight(style.Weight(max(weight, 400)))}
	made := rhythmStyle{size: size, weight: weight, mono: mono, attr: style.Of(attrs[:]...)}
	if sc.styled < len(sc.styles) {
		sc.styles[sc.styled] = made
		sc.styled++
		return made.attr
	}
	sc.styles[sc.evict%len(sc.styles)] = made
	sc.evict++
	return made.attr
}

// span is text of size dp in weight, as one run of the kept style.
func (h *hall) span(text string, size float32, weight int, mono bool) ui.Span {
	return ui.Span{Text: text, Style: h.sc.styleOf(size, weight, mono)}
}

// label draws a line of text centred at (x, y).
func (h *hall) label(text string, x, y, size float32, weight int, col style.Color) {
	span := h.span(text, size, weight, false)
	w, ht := measure(h.p, span)
	write(h.p, span, x-w/2, y-ht/2, col)
}

// say writes text at (x, y), aligned by align (0 starts there, 0.5 is centred, 1 ends there), between left and right, cut to fit; size
// is in dp before the scale of the text.
func (h *hall) say(text string, x, y, size float32, weight int, col style.Color, align, left, right float32) {
	span := h.span(text, size*h.f.text, weight, false)
	w, ht := measure(h.p, span)
	for w > right-left && len([]rune(span.Text)) > 4 {
		span.Text = shorten(text, len([]rune(span.Text))-2)
		w, ht = measure(h.p, span)
	}
	x = max(min(x-w*align, right-w), left)
	write(h.p, span, x, y-ht/2, col)
}

// mono writes a line in the monospaced font, centred at (x, y) and cut to fit.
func (h *hall) mono(text string, x, y float32, col style.Color) {
	span := h.span(text, 11*h.f.text, 0, true)
	room := h.r.W - 32
	w, ht := measure(h.p, span)
	if w > room {
		runes := len([]rune(text))
		span.Text = shorten(text, max(int(float32(runes)*room/w)-1, 4))
		w, ht = measure(h.p, span)
	}
	write(h.p, span, x-w/2, y-ht/2, col)
}

// fitting is a text and the size that it is set in.
type fitting struct {
	text string
	size float32
}

// fit is text that is at most room wide: set at size where it fits, smaller (down to four fifths of size, in steps of a half dp) where it
// nearly does, and cut where it does not.
func (h *hall) fit(text string, size float32, weight int, room float32) fitting {
	w, _ := measure(h.p, h.span(text, size, weight, false))
	if w <= room-4 {
		return fitting{text, size}
	}
	small := max(float32(int(size*(room-4)/w*2))/2, float32(int(size*0.8*2))/2)
	span := h.span(text, small, weight, false)
	shown := text
	for runes := len([]rune(text)); runes > 4; runes-- {
		span.Text = shown
		if w, _ := measure(h.p, span); w <= room-4 {
			break
		}
		shown = shorten(text, runes-1)
	}
	return fitting{shown, small}
}

// queuedChip is what the chip of the removals that wait says, and its size; none without any. The text is that of the host.
func (h *hall) queuedChip() (span ui.Span, size, text ui.Rect, ok bool) {
	n := len(h.f.spec.Pipeline.Queue)
	if n == 0 || h.f.spec.Queued == nil {
		return span, size, text, false
	}
	span = h.span(h.f.spec.Queued(n), 11*h.f.text, 600, false)
	w, ht := measure(h.p, span)
	return span, ui.Rect{W: w + 18*h.f.text, H: max(ht, 23*h.f.text)}, ui.Rect{W: w, H: ht}, true
}

// beside is where text beside the chip of the removals that wait, which ends at x, has to end: before it, or at x without a chip.
func (h *hall) beside(x float32) float32 {
	if _, size, _, ok := h.queuedChip(); ok {
		return x - size.W - 8
	}
	return x
}

// chip writes how many removals wait, in a chip that ends at x.
func (h *hall) chip(x, y float32) {
	span, size, text, ok := h.queuedChip()
	if !ok {
		return
	}
	box := ui.Rect{X: x - size.W, Y: y - size.H/2, W: size.W, H: size.H}
	h.p.Fill(box, h.cs.SurfaceContainerHigh, size.H/2)
	write(h.p, span, box.X+(size.W-text.W)/2, y-text.H/2, h.cs.OnSurfaceVariant)
}

// storyGlyph draws the icon of a story centred at (x, y), size dp wide, in col.
func (h *hall) storyGlyph(story rhythmStory, x, y, size float32, col style.Color) {
	if size <= 0 {
		return
	}
	svg := h.sc.icons[story]
	if svg == nil {
		svg = kit.IconSVG(storyIcon(story), true)
		h.sc.icons[story] = svg
	}
	if svg != nil {
		h.p.Icon(svg, ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, col)
	}
}
