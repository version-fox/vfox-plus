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

package kit

import (
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The font families of the interface. mygo draws text with the text engine of
// the desktop, which finds these through fontconfig: the sans-serif font of the
// desktop is the font of Material 3 on Linux (Ubuntu Sans on Ubuntu), and what
// it lacks, such as Chinese, comes from the next family and then from the
// fonts the system chooses. They are variables so that a test can put the fonts
// that the system chooses in their place, and see that the screens do not
// depend on the width of Ubuntu Sans; nothing else writes them.
var (
	// UIFamilies is the font of the interface.
	UIFamilies = "Ubuntu Sans, Ubuntu, Noto Sans, sans-serif"
	// MonoFamilies is the monospaced font.
	MonoFamilies = "Ubuntu Sans Mono, Ubuntu Mono, Noto Sans Mono, monospace"
)

// Tracking is the width, in em, that is added after every character of the text of the interface, and is 0 where nothing asks for it.
// A test sets it to see that the screens hold in a text that is wider than the fonts it is drawn in, as a translation is, or a font
// that no system sets its interface in; nothing else writes it. The labels draw with it, and what measures a text, to make room for
// it, measures with it (Measure), so that the widths that the layouts decide by are those that are drawn.
var Tracking float32

// textAttrs is the font of a text of the style, at the scale of the text: its family, size, weight and tracking.
func textAttrs(style TextStyle, scale float32, mono bool) s.Attr {
	family := UIFamilies
	if mono {
		family = MonoFamilies
	}
	size := style.Size * scale
	return s.Of(s.Font(family), s.FontSize(size), s.FontWeight(s.Weight(style.Weight)), s.LetterSpacing(Tracking*size))
}

// digitAttrs are the attributes of a digit of a counter: those of the text (textAttrs), with the figures of the font that are all
// as wide (the OpenType feature tnum) where the font has them, as the counters of the web interface have (font-variant-numeric:
// tabular-nums): a digit then takes the room of any other, on the system font of macOS too, whose figures are proportional.
func digitAttrs(style TextStyle, scale float32) s.Attr {
	return s.Of(textAttrs(style, scale, false), s.FontFeatures("tnum"))
}

// Measure is the width and the height in dp of text set in the style at the scale of the text, in the room of width dp
// (no limit for 0), as the labels set it: with the tracking that a test asks for. It shapes outside any window, in mygo's
// shared text system, which a test may measure with; what the interface lays out by is measured with Ctx.Measure.
func Measure(text string, style TextStyle, scale float32, width float32) (w, h float32) {
	l := ui.ShapeText(text, textAttrs(style, scale, false), width)
	return l.Width, l.Height
}

// Measure is Measure for the window of the environment, which shapes the text in its own text system and language, as it
// draws it (ui.Context.ShapeText). In an application that system is the shared one; a Tester of mygo has one of its own, with
// the language of its window, where a text can be wider than in the shared one (a "sans-serif" that is a Chinese font for the
// language of the process and a Latin one for that of the window), and a layout that was measured in the shared one would cut
// it. It reads no signal: a binding that measures what follows the theme reads the scale itself (Ctx.TextScale).
func (k Ctx) Measure(text string, style TextStyle, scale float32, width float32) (w, h float32) {
	return k.shape(text, textAttrs(style, scale, false), width)
}

// MeasureMono is Ctx.Measure in the monospaced font.
func (k Ctx) MeasureMono(text string, style TextStyle, scale float32, width float32) (w, h float32) {
	return k.shape(text, textAttrs(style, scale, true), width)
}

// MiddleCut is path as it shows on one line of width dp, in the monospaced font in style: whole where it fits, else
// with its middle left out for "…", which keeps its start and the name of what it leads to. A width of 0 or less, as before
// the layout, cuts nothing, and a path without a separator before its name is left to the line, which ends it with "…".
func (k Ctx) MiddleCut(path string, style TextStyle, width float32) string {
	scale := k.TextScale()
	fits := func(text string) bool {
		w, _ := k.MeasureMono(text, style, scale, 0)
		return w <= width
	}
	name := strings.LastIndexAny(strings.TrimRight(path, `/\`), `/\`)
	if width <= 0 || name <= 0 || fits(path) {
		return path
	}
	head, tail := []rune(path[:name]), "…"+path[name:]
	// The longest start that fits beside the name.
	n := sort.Search(len(head), func(n int) bool { return !fits(string(head[:n+1]) + tail) })
	return string(head[:n]) + tail
}

// shape is the size of text with attrs in the room of width dp, shaped by the window of the environment, or outside any
// window, as in a test of a component, in mygo's shared text system. A memo may measure while no view of the window is made,
// where ui.Current has no window to give: the environment keeps the one that it made.
func (k Ctx) shape(text string, attrs s.Attr, width float32) (w, h float32) {
	l := k.layout(text, attrs, width)
	return l.Width, l.Height
}

// layout is text laid out with attrs in the room of width dp, as shape has it, for what reads where its characters are set (the carets of
// the layout) and not only how large it is.
func (k Ctx) layout(text string, attrs s.Attr, width float32) *ui.TextLayout {
	if k.Env != nil && k.Env.ctx != nil {
		return k.Env.ctx.ShapeText(text, attrs, width)
	}
	return ui.ShapeText(text, attrs, width)
}
