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

// The water of the locks and what lives in it. Water is a body in tones, and rows of crests on it: rows of overlapping rounded
// pills, each row with its own phase, in front of one another, which are the waves (a path or a gradient over this much of the
// picture would cost many times as much, and allocate). Glints and the light of the caustics play on it, shafts of light go down
// into it, fish swim in it, ducks float on it, lilies lie on it, foam gathers where the chambers fill and drain, the lamps, the
// sun or the moon and the window of the keeper are mirrored in it, and the pointer rings it where it passes.

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// pool draws the water of body i in front of its wall.
func (l *lockScene) pool(i int) {
	p, g, c := l.p, &l.g, &l.c
	x0, x1 := g.edge(i)
	w := x1 - x0
	surf := l.surf[i]
	depth := g.floor - surf
	if depth < 4 {
		return
	}
	body := l.water[i]
	fi := float64(i)
	// The body, in tones: light at the surface, as it is, and darker the deeper, over silt.
	p.Fill(ui.Rect{X: x0, Y: surf, W: w, H: depth}, body, 0)
	p.Fill(ui.Rect{X: x0, Y: surf, W: w, H: min(depth, 14)}, mix(body, c.light, 0.34).Alpha(0.6), 0)
	p.Fill(ui.Rect{X: x0, Y: surf, W: w, H: min(depth, 7)}, mix(body, c.horizon, 0.5).Alpha(0.4), 0)
	if depth > 30 {
		// Five bands, each darker than the one above it, which do not lie on one another: the colour of the deeper water is dearer
		// than the sum of the shades.
		for n, dark := range [5]float32{0.03, 0.051, 0.066, 0.076, 0.083} {
			top := surf + depth*(0.22+0.15*float32(n))
			bottom := min(top+depth*0.15, g.floor)
			if n == 4 {
				bottom = g.floor
			}
			p.Fill(ui.Rect{X: x0, Y: top, W: w, H: bottom - top}, shade(body, dark), 0)
		}
	}
	p.Fill(ui.Rect{X: x0, Y: g.floor - 7, W: w, H: 7}, shade(body, 0.42).Alpha(0.65), 0)
	// The tower on the left throws its shadow on the water; the light falls from the left.
	p.Fill(ui.Rect{X: x0, Y: surf, W: 13, H: depth}, black.Alpha(0.045), 0)
	p.Fill(ui.Rect{X: x0, Y: surf, W: 8, H: depth}, black.Alpha(0.05), 0)
	p.Fill(ui.Rect{X: x0, Y: surf, W: 3, H: depth}, black.Alpha(0.06), 0)
	p.Fill(ui.Rect{X: x1 - 4, Y: surf, W: 4, H: depth}, black.Alpha(0.05), 0)
	// Shafts of light go down into the water from the surface, and sway.
	if depth > 30 && lockDrawn(lockShaft) {
		for n := range 3 {
			fn := float64(n)
			sx := x0 + w*(0.18+0.3*float32(n)) + l.sway(7, 0.05+0.02*fn, fn*2+fi)
			sw := 14 + 9*lockNoise(n+i*3, 38)
			sh := depth * (0.7 + 0.2*lockNoise(n+i*3, 39))
			p.Fill(ui.Rect{X: sx, Y: surf, W: sw, H: sh}, c.light.Alpha(0.05), 0)
			p.Fill(ui.Rect{X: sx + sw*0.25, Y: surf, W: sw * 0.5, H: sh * 0.75}, c.light.Alpha(0.055), 0)
		}
	}
	// The waves: three rows of crests, the nearer the brighter, each moving by itself, and more where the task runs.
	if lockDrawn(lockCrest) {
		chop := 1 + 1.2*l.run
		for row := range 3 {
			fr := float32(row)
			y0 := surf + 3 + fr*6.5
			if y0 > g.floor-12 {
				break
			}
			step := 24 + 9*fr
			pw := 15 + 3*fr
			alpha := (0.38 - 0.1*fr) * (0.7 + 0.3*chop)
			for n := 0; float32(n)*step < w+step; n++ {
				fn := float64(n)
				x := x0 + float32(n)*step + (lockNoise(n+i*31, 20+row)-0.5)*step*0.45 + l.sway(3.2*chop, 0.21+0.05*float64(row), fn*1.7+fi)
				y := y0 + (lockNoise(n+i*31, 24+row)-0.5)*2 + l.sway((1.5-0.35*fr)*chop, 0.33+0.04*float64(row), fn*0.9+float64(row))
				p.Fill(ui.Rect{X: max(x, x0), Y: y, W: min(pw, x1-max(x, x0)), H: 3 - 0.5*fr}, c.light.Alpha(alpha), 1.5)
			}
		}
	}
	p.Fill(ui.Rect{X: x0, Y: surf - 1, W: w, H: 2}, c.light.Alpha(0.5), 1)
	// Glints that come and go on it, and the light of the caustics on the bed.
	if lockDrawn(lockGlint) {
		for n := range 6 {
			k := n + i*7
			gx := x0 + (0.08+0.84*lockNoise(k, 30))*w
			gy := surf + 6 + lockNoise(k, 31)*min(depth*0.55, 52)
			a := max(0.24+l.sway(0.2, 0.4+0.2*float64(lockNoise(k, 32)), float64(n)*2.1), 0.05)
			p.Fill(ui.Rect{X: gx, Y: gy, W: 5 + 5*lockNoise(k, 33), H: 1.5}, c.light.Alpha(a), 0.75)
		}
		if depth > 24 {
			for n := range 4 {
				k := n + i*5
				cx := x0 + (0.1+0.8*lockNoise(k, 34))*w + l.sway(5, 0.12+0.03*float64(n), float64(n)*1.6)
				p.Fill(ui.Rect{X: cx, Y: g.floor - 11 - 7*lockNoise(k, 35), W: 10 + 7*lockNoise(k, 36), H: 2.4}, c.light.Alpha(0.14), 1.2)
			}
		}
	}
	l.fish(i, x0, w, surf, depth)
	l.lilies(i, x0, x1, surf)
	l.ducks(i, x0, x1, surf)
	l.foam(i, x0, x1, surf)
	l.mirror(i, x0, x1, surf, depth)
	l.ripples(x0, x1, surf)
}

// fish draws the shadows of the fish that swim in body i, back and forth by the clock, with their tails on the side that they come
// from, and that flee from the pointer: one in each basin, and a second in the upper.
func (l *lockScene) fish(i int, x0, w, surf, depth float32) {
	p, g, st := l.p, &l.g, l.st
	if !lockDrawn(lockFish) || depth < 28 {
		return
	}
	for n := range lockFishes {
		body := 0
		if n == 1 {
			body = g.n + 1
		}
		if body != i {
			continue
		}
		fn := float64(n)
		hz := 0.13 + 0.02*fn
		home := x0 + w*(0.3+0.25*lockNoise(n, 37))
		target := float32(0)
		if l.look.known && l.look.x > x0 && l.look.x < x0+w && l.look.y > surf-6 && l.look.y < g.floor {
			if d := home - l.look.x; math.Abs(float64(d)) < 110 {
				target = float32(math.Copysign(1, float64(d))) * (1 - float32(math.Abs(float64(d)))/110) * 44
			}
		}
		flee := st.ease(lkFish+n, target, l.motion.DefaultSpatial)
		fx := home + l.sway(w*0.22, hz, fn*2.3) + flee
		fy := surf + depth*(0.5+0.12*float32(n)) + l.sway(3, 0.2, fn)
		dir := l.sway(1, hz, fn*2.3+math.Pi/2)
		shadow := black.Alpha(0.22)
		p.Fill(ui.Rect{X: fx - 8, Y: fy - 2.6, W: 16, H: 5.2}, shadow, 2.6)
		p.Fill(ui.Rect{X: fx - 9*dir - 2.5, Y: fy - 2.2 - dir*0.8, W: 5.5, H: 4.4}, shadow, 2.2)
	}
}

// lilies draws the pads that lie on the water of the basins, with a flower on one of them, which bob a little as the water moves.
func (l *lockScene) lilies(i int, x0, x1, surf float32) {
	p, g, c, cs := l.p, &l.g, &l.c, l.cs
	if !lockDrawn(lockLily) || (i != 0 && i != g.n+1) {
		return
	}
	pads := 3
	if g.narrow {
		pads = 2
	}
	for n := range pads {
		fn := float64(n)
		// They lie at the far end of the basin, where the boats do not.
		end := x0 + 14 + float32(n)*(x1-x0)*0.13
		if i == g.n+1 {
			end = x1 - 18 - float32(n)*(x1-x0)*0.12
		}
		x := end + l.sway(1.6, 0.18+0.03*fn, fn*2+float64(i))
		y := surf + 1.2 + 0.8*lockNoise(n+i*3, 85) + l.sway(0.5, 0.4+0.07*fn, fn)
		pw := 14 + 6*lockNoise(n+i*3, 86)
		p.Fill(ui.Rect{X: x - pw/2, Y: y - 1.5, W: pw, H: 4.2}, black.Alpha(0.12), 2.1)
		p.Fill(ui.Rect{X: x - pw/2, Y: y - 2.2, W: pw, H: 4}, c.moss, 2)
		p.Fill(ui.Rect{X: x - pw/2 + 1.5, Y: y - 2.2, W: pw - 3, H: 1.3}, c.mossLit.Alpha(0.8), 0.7)
		if n == 0 {
			p.Fill(ui.Rect{X: x - 3, Y: y - 6, W: 6, H: 4.4}, cs.Primary.Alpha(0.9), 2.2)
			p.Fill(ui.Rect{X: x - 1.4, Y: y - 7.2, W: 2.8, H: 3.4}, mix(cs.PrimaryContainer, c.light, 0.4), 1.4)
			lockDot(p, x, y-4.6, 0.9, c.sun)
		}
	}
}

// ducks draws the ducks that float in the basins, a pair at the far end of each: a body that rides the water, a head with its
// beak, a wing and a tail, with the ring that it makes. They paddle a little, flee from the pointer and come back.
func (l *lockScene) ducks(i int, x0, x1, surf float32) {
	p, g, c, cs, st := l.p, &l.g, &l.c, l.cs, l.st
	if !lockDrawn(lockDuck) || g.basin < 90 || (i != 0 && i != g.n+1) {
		return
	}
	for n := range 2 {
		d := n
		dir := float32(1)
		home := x0 + 30 + float32(n)*30
		if i == g.n+1 {
			d = n + 2
			dir = -1
			home = x1 - 30 - float32(n)*30
		}
		fd := float64(d)
		target := float32(0)
		if l.look.known && math.Abs(float64(l.look.y-surf)) < 60 {
			if dx := home - l.look.x; math.Abs(float64(dx)) < 120 {
				target = float32(math.Copysign(1, float64(dx))) * (1 - float32(math.Abs(float64(dx)))/120) * 30
			}
		}
		flee := st.ease(lkDuck+d, target, l.motion.DefaultSpatial)
		x := home + flee + l.sway(6, 0.11+0.02*fd, fd*1.9)
		bob := l.sway(0.8, 0.5+0.06*fd, fd)
		y := surf - 3.6 + bob
		body := mix(c.light, cs.SecondaryContainer, 0.35)
		// The ring that it makes, and its reflection.
		p.Border(ui.Rect{X: x - 13, Y: surf - 0.6, W: 26, H: 4}, c.light.Alpha(0.4), 1, 2)
		p.Fill(ui.Rect{X: x - 8, Y: surf + 3, W: 16, H: 3}, body.Alpha(0.2), 1.5)
		p.Fill(ui.Rect{X: x - 8, Y: y - 1, W: 16, H: 7.4}, body, 3.7)
		p.Fill(ui.Rect{X: x - 4.5, Y: y + 0.4, W: 9, H: 3.6}, mix(body, c.wing, 0.5), 1.8)
		p.Fill(ui.Rect{X: x - 10.2*dir - 2.2, Y: y - 3.4, W: 4.4, H: 4.8}, body, 2)
		hx := x + 8*dir
		lockDot(p, hx, y-4.6, 3.3, cs.Tertiary)
		p.Fill(ui.Rect{X: hx + dir*3.6 - 1.8, Y: y - 4.4, W: 3.6, H: 1.8}, cs.PrimaryFixedDim, 0.9)
		lockDot(p, hx+dir*0.6, y-5.4, 0.6, black)
	}
}

// foam draws the foam that gathers on the water at the two towers of body i: a little where the water rests, and more where the
// chamber at the tower fills or drains, and the wake of a boat that goes through it.
func (l *lockScene) foam(i int, x0, x1, surf float32) {
	p, g, c, st := l.p, &l.g, &l.c, l.st
	if !lockDrawn(lockFoam) {
		return
	}
	left, right := float32(0.35), float32(0.35)
	if i >= 1 && i <= g.n {
		flow := st.v[lkFill+i-1].v
		left += lockUnit(flow/2) * 0.65
		right += lockUnit(-flow/2) * 0.65
	}
	for n := range 3 {
		fn := float32(n)
		width := 10 - 2.6*fn
		off := fn * 6.5
		bob := l.sway(0.9, 0.7+0.1*float64(n), float64(n+i))
		if i > 0 {
			p.Fill(ui.Rect{X: x0 + 1 + off, Y: surf - 2 + bob, W: width, H: 3.2}, c.light.Alpha(0.55*left*(1-0.2*fn)), 1.6)
		}
		if i <= g.n {
			p.Fill(ui.Rect{X: x1 - 1 - off - width, Y: surf - 2 - bob, W: width, H: 3.2}, c.light.Alpha(0.55*right*(1-0.2*fn)), 1.6)
		}
	}
}

// mirror draws what the water mirrors: the lamps of the towers at its two ends, the sun or the moon, in streaks that narrow, and
// the window of the keeper.
func (l *lockScene) mirror(i int, x0, x1, surf, depth float32) {
	p, g, c := l.p, &l.g, &l.c
	if !lockDrawn(lockMirror) || depth < 22 {
		return
	}
	for _, side := range [2]int{i - 1, i} {
		if side < 0 || side > g.n || !lockDrawn(lockLamp) {
			continue
		}
		a := min(l.lamp[side], 1.2)
		if a < 0.3 {
			continue
		}
		lx := x0 + 15
		if side == i {
			lx = x1 - 15
		}
		for n := range 4 {
			fn := float32(n)
			p.Fill(ui.Rect{X: lx - 5 + fn*0.6 + l.sway(1.2, 0.5, float64(n+side)), Y: surf + 3 + fn*6, W: 10 - 2*fn, H: 2}, l.colour[side].Alpha(0.34*a*(1-0.22*fn)), 1)
		}
	}
	sx := g.r.X + g.r.W*0.66 + l.parX*14
	if sx > x0+6 && sx < x1-6 {
		colour := c.sun
		if l.night {
			colour = mix(l.cs.OnSurface, l.cs.PrimaryFixedDim, 0.2)
		}
		for n := range 5 {
			fn := float32(n)
			p.Fill(ui.Rect{X: sx - 11 + fn*2 + l.sway(1.6, 0.31+0.05*float64(n), float64(n)), Y: surf + 3 + fn*7, W: 22 - fn*4, H: 2.2}, colour.Alpha(0.3-0.045*fn), 1.1)
		}
	}
	if hx, _ := l.houseAt(); i == 0 && l.night && hx > x0 && hx < x1 {
		for n := range 3 {
			fn := float32(n)
			p.Fill(ui.Rect{X: hx + 5 - fn*1.5 + l.sway(1.2, 0.4, float64(n)), Y: surf + 4 + fn*6, W: 10 - fn*2, H: 2}, c.window.Alpha(0.32*lockUnit(l.lamp[lockGates])*(1-0.25*fn)), 1)
		}
	}
}

// ripples draws the rings that the pointer made on the water that lies from x0 to x1: flat rings that widen and fade, and for a press
// the drops of water that it threw.
func (l *lockScene) ripples(x0, x1, surf float32) {
	p, f, st, c := l.p, l.f, l.st, &l.c
	for n := range st.drops {
		d := &st.drops[n]
		if !d.live || d.x < x0 || d.x > x1 {
			continue
		}
		age := f.phase - d.born
		if age < 0 || age > lockLife {
			d.live = false
			continue
		}
		u := float32(age / lockLife)
		reach := d.reach * (1 - (1-u)*(1-u))
		a := (1 - u) * float32(math.Sqrt(float64(1-u))) * 0.95
		y := surf + 4 + reach*0.13
		p.Border(ui.Rect{X: d.x - reach, Y: y - reach*0.26, W: 2 * reach, H: reach * 0.52}, c.light.Alpha(a), 1.5, reach*0.26)
		if reach > 8 {
			inner := reach * 0.58
			p.Border(ui.Rect{X: d.x - inner, Y: y - inner*0.26, W: 2 * inner, H: inner * 0.52}, c.light.Alpha(a*0.7), 1.3, inner*0.26)
		}
		if d.splash && age < 0.5 {
			t := float32(age / 0.5)
			for k := range 7 {
				fk := float32(k) - 3
				hx := d.x + fk*6*(0.4+t)
				hy := surf - 26*(1-(2*t-1)*(2*t-1))*(1-0.12*float32(math.Abs(float64(fk))))
				lockDot(p, hx, hy, 1.8-t, c.light.Alpha(0.85*(1-t)))
			}
		}
	}
}
