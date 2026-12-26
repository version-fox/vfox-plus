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

package screens

// The code that was read flies into the field (docs/en/dev/design-system.md#phone-app): as the camera reads a pairing link, or the
// photo that it took is read, a disc of the colour of the brand with the icon of the code in it pops in where the frame of the preview
// was, goes along a bent way to the icon of the field of the link, shrinking as it goes, and is gone as it lands, where the link is
// put in the field and the dialog that asks to trust the computer opens. The disc moves by a pose that three springs of the kit give
// it (the fast spatial spring pops it, which overshoots; the default one flies it; the fast effects one takes it away, which does
// not): it lays nothing out, makes no layer and asks for frames only while it moves. Where the theme or the system asks for less
// motion there is no flight, and the link is in the field at once, as it was.

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The flight, in dp and seconds: the size of the disc, how far its way bends to one side, how long after the pop the flight begins, the
// share of the way at which the disc has landed (the default spatial spring goes a little past its end and comes back, and waits
// for nothing that the eye does not see), and how much of its size the disc has left as it lands.
const (
	flightDisc  = 40
	flightBow   = 36
	flightDelay = 120 * time.Millisecond
	flightLands = 0.96
	flightLeft  = 0.55
)

// The place of the icon of the field of the link that the disc lands on, from the top left corner of the field, in dp: the centre of
// the icon, which the field draws at the start of its first line.
const (
	flightIconX = 28
	flightIconY = 28
)

// codeFlight is a flight of the code that was read: from where the frame of the preview was to where the field of the link is, both
// as the centre of what the disc starts from and lands on, in the window, and what comes as it lands.
type codeFlight struct {
	from, to ui.Point
	landed   func()
	// disc is the disc that flies, once the form shows it: the tests read where it is.
	disc ui.Element
}

// flightOf is the flight of the code from the frame of the preview of p to its field, which calls landed as it lands, or nil where
// nothing flies: the window moves nothing, the preview has no frame, as a picture that was chosen has none, or the field is not on the
// screen. The place of both is read once, as the code is read.
func (p *pairReading) flightOf(landed func()) *codeFlight {
	if p.moves == nil || !p.moves() {
		return nil
	}
	frame, field := p.frame.Bounds(), p.field.Bounds()
	if frame.W <= 0 || frame.H <= 0 || field.W <= 0 || field.H <= 0 {
		return nil
	}
	return &codeFlight{
		from:   ui.Point{X: frame.X + frame.W/2, Y: frame.Y + frame.H/2},
		to:     ui.Point{X: field.X + flightIconX, Y: field.Y + flightIconY},
		landed: landed,
	}
}

// pairFlightLayer is the layer of the form that the disc flies in, over what the form holds, which takes no touch: it covers the
// form, clips what flies in it to the form, and holds the disc of the flight that there is, and nothing else.
func (r *Root) pairFlightLayer(k kit.Ctx, p *pairReading) {
	layer := ui.Box().Key("codeFlight").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Overflow(s.Clip))
	layer.PassThrough(true)
	p.layer = layer
	layer.Children(func() {
		ui.DynamicOn(p.flying.Get, func(flight *codeFlight) {
			if flight != nil {
				r.pairFly(k, p, flight)
			}
		})
	})
}

// pairFly is the disc of one flight.
func (r *Root) pairFly(k kit.Ctx, p *pairReading, flight *codeFlight) {
	cs := k.Colors()
	theme := ui.Untrack(k.Theme)
	// Where the layer is in the window, which the disc is placed from: its top left corner is where the disc starts from.
	origin := p.layer.LayoutBounds()
	left, top := flight.from.X-origin.X-flightDisc/2, flight.from.Y-origin.Y-flightDisc/2
	dx, dy := flight.to.X-flight.from.X, flight.to.Y-flight.from.Y
	// The way bends to the side away from the field's, so that the disc goes round and does not cross the form in a line.
	bow := float32(flightBow)
	if dx > 0 {
		bow = -bow
	}
	pop := ui.NewAnimated(0, theme.Motion.FastSpatial.Anim())
	fly := ui.NewAnimated(0, theme.Motion.DefaultSpatial.Anim())
	vanish := ui.NewAnimated(1, theme.Motion.FastEffects.Anim())
	pose := func() s.Transform {
		along := fly.Get()
		bent := min(max(along, 0), 1)
		size := max(pop.Get(), 0) * (1 - (1-flightLeft)*bent) * max(vanish.Get(), 0)
		// A scale of 0 is no scale: the disc that is not there yet is a speck.
		return s.Transform{
			X:     dx*along + bow*float32(math.Sin(math.Pi*float64(bent))),
			Y:     dy * along,
			Scale: max(size, 0.001),
		}
	}
	flight.disc = ui.Box().Key("codeDisc").Style(
		s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(flightDisc), s.Height(flightDisc), s.NoShrink(true),
		s.Radius(kit.CornerFull), k.Background(cs.Primary), s.Align(s.Center), s.Justify(s.Center), ui.LivePose(pose),
	).Children(func() {
		kit.Icon(k, "qrCode", 24, cs.OnPrimary, 0)
	})
	// It sets off in the frame after the one that shows it where it starts: it pops, and the flight begins a moment after.
	ui.OnFrame(func(ui.Frame) bool {
		pop.Set(1)
		along := theme.Motion.DefaultSpatial.Anim()
		along.Delay = flightDelay
		fly.Animate(1, along)
		return false
	})
	// As it has landed the link is put in the field, and the dialog that asks opens; the disc goes into the icon, and is taken away
	// once it has.
	landed := ui.NewSignal(false)
	ui.Watch(func() bool { return fly.Get() >= flightLands }, func(near, _ bool) {
		if !near || landed.Peek() {
			return
		}
		vanish.Set(0)
		landed.Set(true)
		flight.landed()
	})
	ui.Watch(func() bool { return landed.Get() && vanish.Settled() && fly.Settled() }, func(gone, _ bool) {
		if gone && p.flying.Peek() == flight {
			p.flying.Set(nil)
		}
	})
}
