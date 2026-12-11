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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// labelOptions are the options of a label.
type labelOptions struct {
	lines      int
	center     bool
	mono       bool
	selectable bool
	scaleCap   float32
	// capOf is a cap of the scale that a binding follows, in place of scaleCap.
	capOf func() float32
	// weight is a weight that a binding follows, in place of the weight of the style.
	weight    func() int
	breakable bool
	heading   bool
	initial   bool
	excerpt   bool
}

// LabelOption changes how a label lays out its text.
type LabelOption func(*labelOptions)

// Lines limits the label to a number of lines, and ends the last with an
// ellipsis.
func Lines(n int) LabelOption { return func(o *labelOptions) { o.lines = n } }

// Centered centres the lines of the label.
func Centered() LabelOption { return func(o *labelOptions) { o.center = true } }

// Monospace draws the label in the monospaced font.
func Monospace() LabelOption { return func(o *labelOptions) { o.mono = true } }

// ScaleCap keeps the label from growing with the text scale of the system beyond that scale: what has a room that does not
// grow with the text, such as the label of a destination of the navigation bar, is read at 130 % at the most.
func ScaleCap(scale float32) LabelOption { return func(o *labelOptions) { o.scaleCap = scale } }

// scaleCapOf is ScaleCap of a scale that a binding follows, for a label whose room changes with the theme and the window.
func scaleCapOf(scale func() float32) LabelOption {
	return func(o *labelOptions) { o.capOf = scale }
}

// weightOf draws the label in the weight that weight gives, which it follows: the label of the destination that is
// selected is bolder.
func weightOf(weight func() int) LabelOption { return func(o *labelOptions) { o.weight = weight } }

// Breakable lets a word that is longer than the room the label has break at any character, where it would stick out of what
// holds it or be cut: a name, an address, a path or a link is one word that has no space to break at. Words that can break at a
// space still do, and only a word that cannot fit a line of its own is broken. What holds the label has to leave it that room:
// a container that is a flex item has to be told MinWidth(0), as its least width is that of the longest word.
func Breakable() LabelOption { return func(o *labelOptions) { o.breakable = true } }

// Heading says that the label is the title of a group or of a card, which is copy and not data: the census counts it where it says that a
// text is cut, whatever its size, and a name, which a title of a row may be, is not.
func Heading() LabelOption { return func(o *labelOptions) { o.heading = true } }

// initialScaleCap is the largest scale of the text at which the letters of an avatar are read: its shape does not grow with the
// text, and two letters at 200 % are wider than it is.
const initialScaleCap = 1.3

// InitialText says that the text is the initial of a name in an avatar, not copy: a name may be cut short without being a
// budget failure, so the census does not hold it to the size of the shape that holds it. It grows with the text to 130 % at
// the most, as what has a room that does not grow, so that the letters stay on the shape.
func InitialText() LabelOption {
	return func(o *labelOptions) { o.initial, o.scaleCap = true, initialScaleCap }
}

// Excerpt says that the label shows the start of data that is read in full elsewhere, such as a message of vfox that the
// task has in full: it may be cut short without being a budget failure.
func Excerpt() LabelOption { return func(o *labelOptions) { o.excerpt = true } }

// Selectable lets the user select the text and copy it.
func Selectable() LabelOption { return func(o *labelOptions) { o.selectable = true } }

// Label is text in a style and a colour. It wraps at the width it is given. text is a string, or a function, signal or memo
// of one, which the label follows; color a Color of the scheme, or a function giving one. The size of the text follows the
// text scale of the theme.
func Label[T Text, C Ink](k Ctx, text T, style TextStyle, color C, options ...LabelOption) ui.Element {
	var o labelOptions
	for _, option := range options {
		option(&o)
	}
	env := k.Env
	words, ink := textOf(text), inkOf(color)
	scaleOf := func() float32 {
		scale := env.theme.Get().TextScale
		switch {
		case o.capOf != nil:
			scale = min(scale, o.capOf())
		case o.scaleCap > 0:
			scale = min(scale, o.scaleCap)
		}
		return scale
	}
	e := ui.Text(words)
	attrs := []s.Attr{
		s.FontSize(func() float32 { return style.Size * scaleOf() }),
		s.FontWeight(s.Weight(style.Weight)),
		s.FixedLineHeight(func() float32 { return style.Line * scaleOf() }),
		s.TextColor(func() s.Color { return ink().In(env.theme.Get()) }),
	}
	if o.weight != nil {
		attrs = append(attrs, s.FontWeight(func() s.Weight { return s.Weight(o.weight()) }))
	}
	if Tracking != 0 {
		attrs = append(attrs, s.LetterSpacing(func() float32 { return Tracking * style.Size * scaleOf() }))
	}
	if o.mono {
		attrs = append(attrs, s.Font(MonoFamilies))
	}
	if o.breakable {
		// The width that a text asks for is that of its longest word, which a box that is aligned to the start of its parent is
		// as wide as: the box is held to the width of its parent, and the line breaks inside the word.
		attrs = append(attrs, s.MinWidth(0), s.MaxWidth(s.Percent(100)))
	}
	switch {
	case o.lines == 1:
		attrs = append(attrs, s.SingleLine(true))
	case o.lines > 1:
		attrs = append(attrs, s.MaxLines(o.lines))
	}
	if o.center {
		attrs = append(attrs, s.TextAlign(s.Center))
	}
	e.Style(attrs...)
	if o.selectable {
		e.Selectable()
	}
	n := Node{Role: RoleText, Size: style.Size, Weight: style.Weight, Mono: o.mono, Heading: o.heading, Initial: o.initial, Excerpt: o.excerpt}
	if o.lines > 1 {
		n.Lines = o.lines
	}
	en := k.register(e, n, liveNode{text: words, color: func() s.Color { return ink().In(env.theme.Get()) }})
	if en != nil && o.lines >= 1 {
		lines := o.lines
		en.measure = func(p *ui.Painter, r ui.Rect, n *Node) {
			attrs := textAttrs(style, ui.Untrack(scaleOf), o.mono)
			if lines == 1 {
				n.Natural = p.ShapeText(n.Text, attrs, 0).Width
				return
			}
			n.Needs = len(p.ShapeText(n.Text, attrs, r.W).Lines)
		}
	}
	paints(k, e, en, nil, nil)
	return e
}

// Line is a label of a single line of text that never wraps; it ends with an
// ellipsis when it is too long.
func Line[T Text, C Ink](k Ctx, text T, style TextStyle, color C, options ...LabelOption) ui.Element {
	return Label(k, text, style, color, append([]LabelOption{Lines(1)}, options...)...)
}
