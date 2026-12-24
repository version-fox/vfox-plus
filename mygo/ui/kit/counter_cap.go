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
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CountedMost is the largest count that a capped counter says in digits: a larger one is said as 999+, as the badge of a destination
// of the navigation does.
const CountedMost = 999

// countWords is what a capped counter says of a count: its digits, and 999+ for one beyond CountedMost.
func countWords(n int) string {
	if n > CountedMost {
		return strconv.Itoa(CountedMost) + "+"
	}
	return strconv.Itoa(n)
}

// CounterCapped is Counter for what has a room that does not grow with the text of the system, as the badge of a destination of the
// navigation has: its digits are as large as the text scale of the system makes them, and no larger than scaleCap (ScaleCap of a
// label), and its height and its width follow that size; a count beyond CountedMost is said as 999+. It rolls the digits as Counter
// does (the places, their travel and their fade are those of AppendRoll), and is as expensive: nothing at rest, a frame in each
// frame that it rolls. fade, where it is not nil, is how strongly the digits are drawn, from 0 to 1, which they follow: the badge of
// a destination has them come with the pill that grows under them (a digit is drawn at the size of its text and never scaled, since
// text under a scale makes a font for each of the sizes that it passes through, docs/en/dev/memory.md#motion-and-memory).
func CounterCapped(k Ctx, value func() int, style TextStyle, color Color, scaleCap float32, fade func() float32) ui.Element {
	env, preferences := k.Env, ui.Current().Preferences
	capped := func(scale float32) float32 {
		if scaleCap > 0 {
			return min(scale, scaleCap)
		}
		return scale
	}
	words := func() string { return countWords(value()) }
	first := []rune(countWords(ui.Untrack(value)))
	c := &counting{
		from: first, to: first, value: ui.Untrack(value),
		widths: map[rune]float32{}, layouts: map[rune]*ui.TextLayout{},
	}
	// The seconds since the roll set off, which is the clock of its places; it is at its end while the counter rests.
	clock := ui.NewAnimated(0, ui.Animation{Duration: time.Millisecond, Ease: ui.Linear})
	changed := ui.NewSignal(0)
	started := false
	ui.Watch(func() int { env.theme.Get(); return value() }, func(v, _ int) {
		if !started {
			started = true
			return
		}
		theme := env.theme.Peek()
		if theme.Still(ui.Untrack(preferences).ReduceMotion) {
			// Nothing moves: the number is the new one in this frame, and the counter rests.
			c.to = []rune(countWords(v))
			c.from, c.value = c.to, v
			clock.Jump(0)
			changed.Set(changed.Peek() + 1)
			return
		}
		old := c.to
		if !ui.Untrack(clock.Settled) {
			// A number that changes while it rolls goes on from what shows: each place is at the character that it is nearer to.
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
		c.from, c.to = old, []rune(countWords(v))
		c.up = v > c.value
		c.value = v
		duration := RollDuration(max(len(c.from), len(c.to)), theme.Motion.FastSpatial)
		clock.Jump(0)
		clock.Animate(float32(duration.Seconds()), ui.Animation{Duration: duration, Ease: ui.Linear})
		changed.Set(changed.Peek() + 1)
	})
	box := ui.Box().Style(
		s.NoShrink(true),
		s.Height(func() float32 { return style.Line * capped(k.TextScale()) }),
		s.Width(func() float32 {
			changed.Get()
			from := c.from
			if clock.Settled() {
				from = c.to
			}
			return c.total(k, style, capped(k.TextScale()), from, c.to)
		}),
	)
	box.Label(words)
	en := k.register(box, Node{Role: RoleText, Size: style.Size, Weight: style.Weight}, liveNode{
		text: words, color: func() s.Color { return color.In(env.theme.Get()) },
	})
	paints(k, box, en, func(p *ui.Painter, r ui.Rect) {
		theme := env.theme.Peek()
		scale := capped(theme.TextScale)
		from := c.from
		if ui.Untrack(clock.Settled) {
			from = c.to
		}
		c.places = AppendRoll(c.places, from, c.to, float64(clock.Peek()), theme.Motion.FastSpatial, theme.Motion.FastEffects)
		ink := k.Now(color)
		if fade != nil {
			ink = ink.Alpha(clamp01(ui.Untrack(fade)))
		}
		x := r.X
		for _, place := range c.places {
			cell := ui.Rect{X: x, Y: r.Y, W: max(c.width(k, style, scale, place.Old), c.width(k, style, scale, place.New)), H: r.H}
			x += cell.W
			if place.Old == place.New {
				c.paintGlyph(p, style, cell, place.New, 0, ink)
				continue
			}
			up := float32(1)
			if !c.up {
				up = -1
			}
			p.Clip(cell, 0, func() {
				c.paintGlyph(p, style, cell, place.Old, -up*float32(place.Travel)*cell.H, ink.Alpha(float32(1-place.Fade)))
				c.paintGlyph(p, style, cell, place.New, up*(1-float32(place.Travel))*cell.H, ink.Alpha(float32(place.Fade)))
			})
		}
	}, nil)
	// The digits are drawn, not styled: what they follow paints the counter again.
	ui.Effect(func() {
		clock.Get()
		changed.Get()
		env.theme.Get()
		if fade != nil {
			fade()
		}
		box.Repaint()
	})
	return box
}
