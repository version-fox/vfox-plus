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
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The counter rolls the digits of a number that changes (docs/en/dev/design-system.md#the-primitives-of-motion), as the wheels of an
// odometer do: the digit that goes moves up and fades out while the one that comes moves in from below, on the fast spatial spring
// (which overshoots a little, so that the new digit settles) and the fast effects spring (which does not). A number that goes
// down rolls the other way. The places roll one after another, from the right, RollStep apart. The web interface does the same
// with `roll` of mygo/web/src/motion.ts, on the same numbers.

// RollStep is how long after a place of a number that rolls the place to its left sets off.
const RollStep = 25 * time.Millisecond

// RollPlace is a place of a number that rolls, as it is some time after the roll set off.
type RollPlace struct {
	// Old and New are what the place shows before and after the roll, 0 where there is nothing: a number that gets a place
	// has an Old of 0 in it, one that loses a place a New of 0.
	Old, New rune
	// Travel is how far the old character has gone, and how far the new one has come, along its way of one line: from 0 to 1,
	// a little past 1 while the spring overshoots. The old character is Travel lines from where it stood, the new one 1-Travel
	// lines from where it ends, on the other side of its place. A place that does not change is at 1.
	Travel float64
	// Fade is how far the new character is in and the old one out, from 0 to 1, without overshoot. A place that does not change
	// is at 1.
	Fade float64
}

// AppendRoll adds to dst, which it empties first, the places of a number that rolls from the characters from to those of to,
// seconds after it set off, from the left to the right: each place waits RollStep for each place to its right, and then
// follows spatial (its travel) and effects (its fade) from 0 to 1. The numbers are right aligned, whatever their lengths.
func AppendRoll(dst []RollPlace, from, to []rune, seconds float64, spatial, effects Spring) []RollPlace {
	places := max(len(from), len(to))
	dst = dst[:0]
	for i := range places {
		right := places - 1 - i
		var place RollPlace
		if at := len(from) - 1 - right; at >= 0 {
			place.Old = from[at]
		}
		if at := len(to) - 1 - right; at >= 0 {
			place.New = to[at]
		}
		if place.Old == place.New {
			place.Travel, place.Fade = 1, 1
		} else if t := seconds - float64(right)*RollStep.Seconds(); t > 0 {
			place.Travel, place.Fade = spatial.Position(t), effects.Position(t)
		}
		dst = append(dst, place)
	}
	return dst
}

// Roll is AppendRoll of the characters of two texts, in a slice of its own.
func Roll(from, to string, seconds float64, spatial, effects Spring) []RollPlace {
	return AppendRoll(nil, []rune(from), []rune(to), seconds, spatial, effects)
}

// RollDuration is how long a number of places takes to roll, from the moment it sets off to the moment its last place has settled.
func RollDuration(places int, spatial Spring) time.Duration {
	return spatial.SettleTime() + time.Duration(max(places, 1)-1)*RollStep
}

// counting is what a counter holds of the characters that it shows.
type counting struct {
	// from and to are the characters that the roll goes from and to; they are one while the counter rests.
	from, to []rune
	// up says that the characters travel upwards, as they do where the number grows.
	up     bool
	places []RollPlace
	// widths and layouts are what the characters measure and shape to, at the scale of the text that they were made at.
	scale   float32
	widths  map[rune]float32
	layouts map[rune]*ui.TextLayout
	digit   float32
	// measure is the width of a text shaped with attrs; where it is nil, the window shapes it. A test gives the widths of a font that
	// it cannot count on finding, such as one whose digits are not all as wide.
	measure func(text string, attrs s.Attr) float32
}

// counterAttrs are those that a character of a counter is shaped with, to measure it and to draw it: those of a digit
// (digitAttrs) for a digit, and those of the text for any other.
func counterAttrs(style TextStyle, scale float32, ch rune) s.Attr {
	if ch >= '0' && ch <= '9' {
		return digitAttrs(style, scale)
	}
	return textAttrs(style, scale, false)
}

// shaped is the width in dp of ch shaped as the counter shapes it.
func (c *counting) shaped(k Ctx, style TextStyle, scale float32, ch rune) float32 {
	if c.measure != nil {
		return c.measure(string(ch), counterAttrs(style, scale, ch))
	}
	w, _ := k.shape(string(ch), counterAttrs(style, scale, ch), 0)
	return w
}

// width is the width of a character in dp: that of the widest digit for any digit, so that the number keeps its width as its digits
// change, and its own for the others, 0 for none.
func (c *counting) width(k Ctx, style TextStyle, scale float32, ch rune) float32 {
	if ch == 0 {
		return 0
	}
	if scale != c.scale {
		c.scale, c.digit = scale, 0
		clear(c.widths)
		clear(c.layouts)
	}
	if ch >= '0' && ch <= '9' {
		if c.digit == 0 {
			for d := '0'; d <= '9'; d++ {
				c.digit = max(c.digit, c.shaped(k, style, scale, d))
			}
		}
		return c.digit
	}
	w, ok := c.widths[ch]
	if !ok {
		w = c.shaped(k, style, scale, ch)
		c.widths[ch] = w
	}
	return w
}

// total is the width of the places that roll from the characters from to those of to, or of those of to where they are the same:
// each place is as wide as the wider of its two characters.
func (c *counting) total(k Ctx, style TextStyle, scale float32, from, to []rune) float32 {
	var sum float32
	for right := range max(len(from), len(to)) {
		var old, now rune
		if at := len(from) - 1 - right; at >= 0 {
			old = from[at]
		}
		if at := len(to) - 1 - right; at >= 0 {
			now = to[at]
		}
		sum += max(c.width(k, style, scale, old), c.width(k, style, scale, now))
	}
	return sum
}

// glyph is the layout of a character, shaped once for each scale of the text.
func (c *counting) glyph(p *ui.Painter, style TextStyle, ch rune) *ui.TextLayout {
	l, ok := c.layouts[ch]
	if !ok {
		l = p.ShapeText(string(ch), counterAttrs(style, c.scale, ch), 0)
		c.layouts[ch] = l
	}
	return l
}

// rollSpec is what the builder of a text that rolls is told of it: what it shows and what its roll follows, in what style and colour, and how
// a change of it rolls.
type rollSpec[T comparable] struct {
	// value is what the text shows, and source what its roll follows: the value itself, or the value and the theme besides.
	value, source func() T
	// say is what a value says, in the characters that are the places of the text.
	say func(T) string
	// later says that next is beyond last, which has the characters travel upwards: a number that grows, a text that is greater.
	later func(next, last T) bool
	style TextStyle
	// ink is the colour of the characters, which it follows.
	ink func() Color
	// scale gives the scale of the text that the characters are measured and drawn at, from the scale that the theme asks for: that scale
	// itself where nothing caps it.
	scale func(float32) float32
	// fade, where it is not nil, is how strongly the characters are drawn, from 0 to 1, which they follow.
	fade func() float32
	// unregistered says that the text is one piece of a text that the census reads as one, and registers none of its own.
	unregistered bool
}

// grows says that a number is beyond another, which has the digits of a counter travel upwards.
func grows(next, last int) bool { return next > last }

// rolling is the text that rolls the characters of a value as it changes, which is what a counter, the badge of a destination and a short
// token of text are made of: their places, the clock of the places, their width, their picture and the name that the census and assistive
// technology read, which is the value whole. It follows spec.source, draws itself again in each frame that it rolls and in none while it
// rests, and where the theme or the desktop asks for less motion the value changes at once.
func rolling[T comparable](k Ctx, spec rollSpec[T]) ui.Element {
	env, preferences := k.Env, ui.Current().Preferences
	style, ink, scaleOf, fade := spec.style, spec.ink, spec.scale, spec.fade
	words := func() string { return spec.say(spec.value()) }
	last := ui.Untrack(spec.value)
	first := []rune(spec.say(last))
	c := &counting{from: first, to: first, widths: map[rune]float32{}, layouts: map[rune]*ui.TextLayout{}}
	// The seconds since the roll set off, which is the clock of its places; it is at its end while the text rests.
	clock := ui.NewAnimated(0, ui.Animation{Duration: time.Millisecond, Ease: ui.Linear})
	changed := ui.NewSignal(0)
	started := false
	ui.Watch(spec.source, func(v, _ T) {
		if !started {
			started = true
			return
		}
		theme := env.theme.Peek()
		if theme.Still(ui.Untrack(preferences).ReduceMotion) {
			// Nothing moves: the text is the new one in this frame, and it rests.
			c.to = []rune(spec.say(v))
			c.from, last = c.to, v
			clock.Jump(0)
			changed.Set(changed.Peek() + 1)
			return
		}
		old := c.to
		if !ui.Untrack(clock.Settled) {
			// A text that changes while it rolls goes on from what shows: each place is at the character that it is nearer to.
			old = make([]rune, 0, len(c.places))
			for _, place := range c.places {
				shown := place.Old
				if place.Travel >= 0.5 {
					shown = place.New
				}
				if shown != 0 {
					old = append(old, shown)
				}
			}
		}
		c.from, c.to = old, []rune(spec.say(v))
		c.up = spec.later(v, last)
		last = v
		duration := RollDuration(max(len(c.from), len(c.to)), theme.Motion.FastSpatial)
		clock.Jump(0)
		clock.Animate(float32(duration.Seconds()), ui.Animation{Duration: duration, Ease: ui.Linear})
		changed.Set(changed.Peek() + 1)
	})
	box := ui.Box().Style(
		s.NoShrink(true),
		s.Height(func() float32 { return style.Line * scaleOf(k.TextScale()) }),
		s.Width(func() float32 {
			changed.Get()
			from := c.from
			if clock.Settled() {
				from = c.to
			}
			return c.total(k, style, scaleOf(k.TextScale()), from, c.to)
		}),
	)
	box.Label(words)
	var en *entry
	if !spec.unregistered {
		en = k.register(box, Node{Role: RoleText, Size: style.Size, Weight: style.Weight}, liveNode{
			text: words, color: func() s.Color { return ink().In(env.theme.Get()) },
		})
	}
	paints(k, box, en, func(p *ui.Painter, r ui.Rect) {
		theme := env.theme.Peek()
		scale := scaleOf(theme.TextScale)
		from := c.from
		if ui.Untrack(clock.Settled) {
			from = c.to
		}
		c.places = AppendRoll(c.places, from, c.to, float64(clock.Peek()), theme.Motion.FastSpatial, theme.Motion.FastEffects)
		colour := ui.Untrack(ink).In(theme)
		if fade != nil {
			colour = colour.Alpha(clamp01(ui.Untrack(fade)))
		}
		x := r.X
		for _, place := range c.places {
			cell := ui.Rect{X: x, Y: r.Y, W: max(c.width(k, style, scale, place.Old), c.width(k, style, scale, place.New)), H: r.H}
			x += cell.W
			if place.Old == place.New {
				c.paintGlyph(p, style, cell, place.New, 0, colour)
				continue
			}
			up := float32(1)
			if !c.up {
				up = -1
			}
			p.Clip(cell, 0, func() {
				c.paintGlyph(p, style, cell, place.Old, -up*float32(place.Travel)*cell.H, colour.Alpha(float32(1-place.Fade)))
				c.paintGlyph(p, style, cell, place.New, up*(1-float32(place.Travel))*cell.H, colour.Alpha(float32(place.Fade)))
			})
		}
	}, nil)
	// The characters are drawn, not styled: what they follow paints the text again.
	ui.Effect(func() {
		clock.Get()
		changed.Get()
		env.theme.Get()
		ink()
		if fade != nil {
			fade()
		}
		box.Repaint()
	})
	return box
}

// Counter shows the number that value gives, which it follows, in a style and a colour of the scheme, and rolls its digits as it
// changes. It is as wide as its digits, and as high as a line of its style; a number that grows a place or loses one is as wide
// as the longer of the two while it rolls, and takes its width once it has. It is named for assistive technology, and read by the
// census of the screens, by the number itself, whole. It draws itself again in each frame that it rolls, and in none when it
// rests; where the theme or the desktop asks for less motion the number changes at once.
func Counter(k Ctx, value func() int, style TextStyle, color Color) ui.Element {
	return counterOf(k, value, style, func() Color { return color })
}

// counterOf is Counter in a colour that it follows, as the number in the label of a button is, whose colour changes with its state.
func counterOf(k Ctx, value func() int, style TextStyle, ink func() Color) ui.Element {
	return rolling(k, rollSpec[int]{
		value: value, source: value, say: strconv.Itoa, later: grows,
		style: style, ink: ink,
		scale: func(scale float32) float32 { return scale },
	})
}

// paintGlyph draws a character centred in a cell, moved down by shift dp, in a colour; nothing for none or for a colour that cannot
// be seen. Text puts the baseline of a text on a whole pixel, in the way that the text stack of the system does, and that is not the
// same way on each system (Pango takes the pixel above a baseline that is between two, DirectWrite the nearest one, CoreText the pixel
// below): the character is given the place that a label of it would be given, and the stack puts its baseline where it puts the
// baseline of the label, so that the number of a line that rests is drawn on the row of pixels of the text that says the line whole,
// at a text that is twice as large as well. It is moved by whole pixels, which keep that baseline on a pixel: a character that is a few
// hundredths of a pixel from its place, as the tail of a spring is, is in it, and does not come to rest a pixel away from where it was
// a frame before.
func (c *counting) paintGlyph(p *ui.Painter, style TextStyle, cell ui.Rect, ch rune, shift float32, ink s.Color) {
	if ch == 0 || ink.A == 0 {
		return
	}
	l := c.glyph(p, style, ch)
	scale := p.Scale()
	whole := func(v float32) float32 { return float32(math.Round(float64(v*scale))) / scale }
	p.Text(l, cell.X+(cell.W-l.Width)/2, cell.Y+(cell.H-l.Height)/2+whole(shift), ink)
}
