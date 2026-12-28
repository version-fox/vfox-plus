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

// The landscape of the locks: the sky with its sun or moon, its clouds, stars and far birds, the hills in three rows that lean with
// the pointer, the bank with its grass and the keeper's house, the walls of stone behind the water, the mast with its flag, the
// plaque that names the folder, the birds on the towers, the ground and the reeds in front, and the insect that comes to the
// pointer. What each part does is told where it is drawn; where a touch moves it, it is on a spring of lockState (locks_state.go)
// and comes back to where it rests.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sky draws the sky and what is in it: bands that gather the colour of the horizon, the sun or the moon with a halo that breathes,
// the stars of the night, clouds that drift, birds that fly far off, and the motes of the day or the fireflies of the night that
// float in the air.
func (l *lockScene) sky() {
	p, g, c := l.p, &l.g, &l.c
	r := g.r
	span := g.coping - r.Y
	band := span / float32(len(lockSky))
	for i, t := range lockSky {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + band*float32(i), W: r.W, H: band + 1}, mix(c.page, c.horizon, t), 0)
	}
	free := g.coping - r.Y - g.top
	if free < 12 {
		return
	}
	sx, sy := r.X+r.W*0.66+l.parX*14, r.Y+g.top+free*0.3+l.parY*3
	breath := 1 + l.sway(0.07, 0.12, 0)
	if l.night {
		moon := mix(l.cs.OnSurface, l.cs.PrimaryFixedDim, 0.2)
		lockDot(p, sx, sy, 26*breath, moon.Alpha(0.04))
		lockDot(p, sx, sy, 17*breath, moon.Alpha(0.09))
		lockDot(p, sx, sy, 9, moon.Alpha(0.94))
		lockDot(p, sx-2.8, sy-2, 2, shade(moon, 0.14).Alpha(0.7))
		lockDot(p, sx+3, sy+2.6, 1.4, shade(moon, 0.14).Alpha(0.6))
		if lockDrawn(lockStar) {
			for i := range 18 {
				x := r.X + (0.03+0.94*lockNoise(i, 1))*r.W + l.parX*3
				y := r.Y + g.top - 4 + lockNoise(i, 2)*(free-4)*0.9
				a := min(max(0.5+l.sway(0.4, 0.35+0.25*float64(lockNoise(i, 3)), float64(i)*1.9), 0.15), 1)
				lockDot(p, x, y, 0.8+0.9*lockNoise(i, 4), moon.Alpha(a))
				if lockNoise(i, 5) > 0.7 {
					p.Fill(ui.Rect{X: x - 3, Y: y - 0.4, W: 6, H: 0.8}, moon.Alpha(a*0.5), 0.4)
					p.Fill(ui.Rect{X: x - 0.4, Y: y - 3, W: 0.8, H: 6}, moon.Alpha(a*0.5), 0.4)
				}
			}
		}
	} else {
		lockDot(p, sx, sy, 30*breath, c.sun.Alpha(0.06))
		lockDot(p, sx, sy, 21*breath, c.sun.Alpha(0.1))
		lockDot(p, sx, sy, 14, c.sun.Alpha(0.2))
		lockDot(p, sx, sy, 9, c.sun)
	}
	// The clouds drift as far as the picture is awake, and lean with the pointer.
	if lockDrawn(lockCloud) {
		for i := range 3 {
			k := 0.8 + 0.5*lockNoise(i, 80)
			cx := r.X + r.W*(0.18+0.32*float32(i)+0.08*lockNoise(i, 81)) + l.sway(10, 0.043+0.01*float64(i), float64(i)*2.3) + l.parX*7
			cy := r.Y + g.top + free*(0.2+0.12*float32(i%2)+0.1*lockNoise(i, 82))
			cloud := c.light.Alpha(0.55)
			if l.night {
				cloud = l.cs.OnSurface.Alpha(0.07)
			}
			p.Fill(ui.Rect{X: cx - 22*k, Y: cy, W: 46 * k, H: 11 * k}, cloud, 5.5*k)
			p.Fill(ui.Rect{X: cx - 35*k, Y: cy + 3*k, W: 30 * k, H: 9 * k}, cloud, 4.5*k)
			p.Fill(ui.Rect{X: cx + 7*k, Y: cy + 2*k, W: 28 * k, H: 9 * k}, cloud, 4.5*k)
			p.Fill(ui.Rect{X: cx - 12*k, Y: cy - 5*k, W: 24 * k, H: 10 * k}, cloud, 5*k)
		}
	}
	// Birds that fly far off, with their wings that beat.
	if lockDrawn(lockBird) {
		for i := range 3 {
			fi := float64(i)
			bx := r.X + r.W*(0.12+0.3*float32(i)+0.1*lockNoise(i, 60)) + l.sway(34, 0.03+0.01*fi, fi*2.1)
			by := r.Y + g.top + free*(0.28+0.2*lockNoise(i, 61)) + l.sway(5, 0.08, fi)
			flap := l.sway(1.7, 1.6+0.2*fi, fi)
			far := c.bird.Alpha(0.55)
			p.Fill(ui.Rect{X: bx - 5.5, Y: by - flap, W: 5.5, H: 1.5}, far, 0.75)
			p.Fill(ui.Rect{X: bx, Y: by - flap, W: 5.5, H: 1.5}, far, 0.75)
			lockDot(p, bx, by+0.8, 1.1, far)
		}
	}
	// What floats in the air: motes in the light of the day, fireflies that glow and fade in the dark.
	if lockDrawn(lockMote) {
		for i := range 10 {
			x := r.X + (0.04+0.92*lockNoise(i, 13))*r.W + l.sway(9, 0.11+0.05*float64(lockNoise(i, 14)), float64(i)*1.3)
			y := r.Y + g.top + 6 + lockNoise(i, 15)*(g.floor-r.Y-g.top-30) + l.sway(5, 0.17+0.04*float64(lockNoise(i, 16)), float64(i)*0.7)
			if l.night {
				a := min(max(0.55+l.sway(0.45, 0.5+0.1*float64(lockNoise(i, 17)), float64(i)), 0.2), 1)
				lockDot(p, x, y, 5, c.sun.Alpha(a*0.16))
				lockDot(p, x, y, 1.4, c.sun.Alpha(a))
			} else {
				lockDot(p, x, y, 3, c.sun.Alpha(0.1))
				lockDot(p, x, y, 1.1, c.sun.Alpha(0.5))
			}
		}
	}
}

// ridge draws a row of hills that end at the bank, count of them, each between base and base+tall of the room of the sky high and
// moved by shift: the farther the row, the paler and the less it moves.
func (l *lockScene) ridge(colour style.Color, count int, base, tall, shift float32, salt int) {
	p, g := l.p, &l.g
	free := g.coping - g.r.Y - g.top
	for i := range count {
		w := g.r.W / float32(count) * (1.5 + 0.8*lockNoise(i, salt))
		cx := g.r.X + g.r.W*(float32(i)+0.5)/float32(count) + (lockNoise(i, salt+1)-0.5)*40 + shift
		h := free * (base + tall*lockNoise(i, salt+2))
		p.Fill(ui.Rect{X: cx - w/2, Y: g.coping - h, W: w, H: h + 10}, colour, min(w/2, h*1.4))
	}
}

// hills draws the hills in three rows, which lean with the pointer by as much as they are near, and the trees on the nearest.
func (l *lockScene) hills() {
	p, g, c := l.p, &l.g, &l.c
	r := g.r
	free := g.coping - r.Y - g.top
	if free < 24 {
		return
	}
	l.ridge(c.hillFar, min(max(int(r.W/110), 4), 12), 0.24, 0.3, l.parX*4, 5)
	l.ridge(c.hillMid, min(max(int(r.W/90), 5), 14), 0.14, 0.2, l.parX*8, 20)
	near := min(max(int(r.W/70), 6), 20)
	l.ridge(c.hillNear, near, 0.05, 0.14, l.parX*12, 8)
	if !lockDrawn(lockTree) {
		return
	}
	for i := range near {
		if lockNoise(i, 11) < 0.4 {
			continue
		}
		w := r.W / float32(near) * (1.5 + 0.8*lockNoise(i, 8))
		cx := r.X + r.W*(float32(i)+0.5)/float32(near) + (lockNoise(i, 9)-0.5)*40 + l.parX*12
		h := free * (0.05 + 0.14*lockNoise(i, 10))
		tx := cx + (lockNoise(i, 12)-0.5)*w*0.4
		top := g.coping - h
		lean := l.sway(1.4, 0.2+0.05*float64(lockNoise(i, 14)), float64(i))
		trunk := 5 + 5*lockNoise(i, 15)
		p.Fill(ui.Rect{X: tx - 1, Y: top - trunk + 4, W: 2, H: trunk + 2}, c.stoneDark, 1)
		lockDot(p, tx+lean*0.6, top-trunk, 4.6, c.tree)
		lockDot(p, tx-3+lean, top-trunk+2, 3.4, c.leaf)
		lockDot(p, tx+3.4+lean, top-trunk+2.4, 3, c.leaf)
	}
}

// bank draws the bank over the walls: the grass with its tufts and flowers that bend in the wind, the bushes and the tall trees
// along it, and the coping stones, which are mossy in places.
func (l *lockScene) bank() {
	p, g, c := l.p, &l.g, &l.c
	r := g.r
	p.Fill(ui.Rect{X: r.X, Y: g.coping - 8, W: r.W, H: 10}, c.grass, 0)
	p.Fill(ui.Rect{X: r.X, Y: g.coping - 8, W: r.W, H: 2}, c.grassLit.Alpha(0.6), 0)
	l.trees()
	if lockDrawn(lockTuft) {
		for i := 0; float32(i)*13 < r.W; i++ {
			x := r.X + 3 + float32(i)*13
			h := 4 + 7*lockNoise(i, 70)
			bend := l.sway(1.8, 0.3+0.07*float64(lockNoise(i, 71)), float64(i)*0.9)
			p.Fill(ui.Rect{X: x + bend*0.5, Y: g.coping - 8 - h, W: 2, H: h + 1}, c.grassLit, 1)
			p.Fill(ui.Rect{X: x + 3 + bend*0.7, Y: g.coping - 8 - h*0.7, W: 1.6, H: h*0.7 + 1}, c.grass, 0.8)
		}
	}
	if lockDrawn(lockFlower) {
		for i := 0; float32(i)*31 < r.W; i++ {
			x := r.X + 9 + float32(i)*31 + 12*lockNoise(i, 87)
			h := 7 + 5*lockNoise(i, 88)
			bloom := l.cs.Primary
			switch i % 3 {
			case 1:
				bloom = l.cs.Secondary
			case 2:
				bloom = l.cs.PrimaryFixedDim
			}
			bend := l.sway(1.6, 0.35+0.05*float64(lockNoise(i, 89)), float64(i))
			p.Fill(ui.Rect{X: x + bend*0.5, Y: g.coping - 8 - h, W: 1, H: h + 1}, c.grass, 0.5)
			lockDot(p, x+bend, g.coping-8-h, 2.1, mix(bloom, c.light, 0.15))
			lockDot(p, x+bend, g.coping-8-h, 0.8, c.sun)
		}
	}
	p.Fill(ui.Rect{X: r.X, Y: g.coping, W: r.W, H: 7}, c.coping, 0)
	p.Fill(ui.Rect{X: r.X, Y: g.coping, W: r.W, H: 1.6}, c.light.Alpha(0.55), 0)
	p.Fill(ui.Rect{X: r.X, Y: g.coping + 5, W: r.W, H: 2}, c.stoneDark.Alpha(0.45), 0)
	x := r.X + 14
	for i := 0; x < r.X+r.W; i++ {
		p.Fill(ui.Rect{X: x, Y: g.coping, W: 1, H: 7}, c.mortar, 0)
		x += 24 + 14*lockNoise(i, 74)
	}
	if lockDrawn(lockMoss) {
		for i := range 9 {
			mw := 14 + 18*lockNoise(i, 75)
			p.Fill(ui.Rect{X: r.X + lockNoise(i, 76)*(r.W-mw), Y: g.coping + 0.5, W: mw, H: 4 + 2*lockNoise(i, 77)}, c.moss.Alpha(0.7), 2.4)
		}
	}
}

// trees draws the bushes and the tall trees that stand on the bank: poplars that are columns of leaves, which sway at their tops as
// the picture is awake.
func (l *lockScene) trees() {
	p, g, c := l.p, &l.g, &l.c
	r := g.r
	base := g.coping - 8
	if !lockDrawn(lockTree) || base-r.Y-g.top < 50 {
		return
	}
	for i := range 6 {
		x := r.X + r.W*(0.02+0.19*float32(i)+0.06*lockNoise(i, 90)) + l.parX*6
		if i%2 == 1 {
			// A bush.
			w := 20 + 14*lockNoise(i, 91)
			p.Fill(ui.Rect{X: x - w/2, Y: base - 11, W: w, H: 12}, c.bush, 6)
			p.Fill(ui.Rect{X: x - w/2 + 3, Y: base - 14, W: w * 0.6, H: 9}, c.bush, 4.5)
			p.Fill(ui.Rect{X: x - w/2 + 4, Y: base - 13, W: w * 0.4, H: 3}, mix(c.bush, c.light, 0.25), 1.5)
			continue
		}
		h := 36 + 12*lockNoise(i, 92)
		lean := l.sway(2.4, 0.16+0.04*float64(lockNoise(i, 93)), float64(i)*1.3)
		p.Fill(ui.Rect{X: x - 1.4, Y: base - 10, W: 2.8, H: 11}, c.stoneDark, 1)
		for n := range 3 {
			fn := float32(n)
			w := 11 - fn*1.6
			top := base - 10 - (h-10)*(fn+1)/3
			shift := lean * (fn + 1) / 3
			p.Fill(ui.Rect{X: x - w/2 + shift, Y: top, W: w, H: (h-10)/3 + 7}, mix(c.tree, c.leaf, fn*0.3), w/2)
			p.Fill(ui.Rect{X: x - w/2 + shift + 1.5, Y: top + 2, W: w * 0.3, H: (h - 10) / 3}, c.leaf.Alpha(0.5), 1)
		}
	}
}

// houseScale is how large the house of the keeper is: smaller where the picture is narrow.
func (l *lockScene) houseScale() float32 {
	if l.g.narrow {
		return 0.9
	}
	return 1.3
}

// houseAt is where the house of the keeper stands: on the bank over the upper basin, and its base.
func (l *lockScene) houseAt() (x, y float32) {
	return l.g.r.X + l.g.basin*0.34 + 32*l.houseScale(), l.g.coping - 6
}

// house draws the house of the lock-keeper on the bank: walls, a roof of courses, a door, a window that is lit and a chimney whose
// smoke rises, with a fence and the lamp at the door.
func (l *lockScene) house() {
	p, g, c := l.p, &l.g, &l.c
	if g.coping-g.r.Y-g.top < 40 {
		return
	}
	hx, base := l.houseAt()
	k := l.houseScale()
	bw, bh := 46*k, 24*k
	p.Fill(ui.Rect{X: hx - bw/2 + 3*k, Y: base - 1, W: bw + 4*k, H: 4}, black.Alpha(0.1), 2)
	p.Fill(ui.Rect{X: hx - bw/2, Y: base - bh, W: bw, H: bh}, c.houseWall, 2*k)
	p.Fill(ui.Rect{X: hx + bw/2 - 9*k, Y: base - bh, W: 9 * k, H: bh}, black.Alpha(0.07), 2*k)
	p.Fill(ui.Rect{X: hx - bw/2, Y: base - 3*k, W: bw, H: 3 * k}, c.stoneDark.Alpha(0.5), 1)
	p.Fill(ui.Rect{X: hx - bw/2 + 6*k, Y: base - 15*k, W: 8 * k, H: 15 * k}, c.door, 2.5*k)
	lockDot(p, hx-bw/2+12*k, base-7*k, 0.8*k, c.sun)
	// The window, which is lit where the lamp of the keeper is: much so in the dark.
	win := ui.Rect{X: hx + 5*k, Y: base - 18*k, W: 12 * k, H: 10 * k}
	lit := lockUnit(l.lamp[lockGates] * 0.8)
	if lockDrawn(lockLamp) {
		if l.night {
			lockDot(p, win.X+win.W/2, win.Y+win.H/2, 30*k, c.window.Alpha(0.1*lit))
			lockDot(p, win.X+win.W/2, win.Y+win.H/2, 18*k, c.window.Alpha(0.13*lit))
		}
		p.Fill(win, mix(c.houseWall, c.window, 0.25+0.75*lit*kit.Flag(l.night)+0.2*lit), 1.5*k)
	} else {
		p.Fill(win, mix(c.houseWall, c.window, 0.25), 1.5*k)
	}
	p.Fill(ui.Rect{X: win.X + win.W/2 - 0.5, Y: win.Y, W: 1, H: win.H}, c.door.Alpha(0.7), 0)
	p.Fill(ui.Rect{X: win.X, Y: win.Y + win.H/2 - 0.5, W: win.W, H: 1}, c.door.Alpha(0.7), 0)
	p.Fill(ui.Rect{X: win.X - 1.5*k, Y: win.Y + win.H, W: win.W + 3*k, H: 2 * k}, c.stoneLit, 1)
	// The roof, in courses.
	for i := range 4 {
		w := (60 - 13*float32(i)) * k
		p.Fill(ui.Rect{X: hx - w/2, Y: base - bh - 5*k*float32(i+1) + 1, W: w, H: 5.6 * k}, mix(c.roof, c.light, 0.08*float32(i)), 2*k)
	}
	p.Fill(ui.Rect{X: hx - 30*k, Y: base - bh - 3, W: 60 * k, H: 2 * k}, black.Alpha(0.12), 1)
	// The chimney, and its smoke.
	cx, cy := hx+14*k, base-bh-16*k
	p.Fill(ui.Rect{X: cx - 3.5*k, Y: cy, W: 7 * k, H: 14 * k}, mix(c.houseWall, c.stoneDark, 0.5), 1.2)
	p.Fill(ui.Rect{X: cx - 4.5*k, Y: cy - 2*k, W: 9 * k, H: 3 * k}, c.stoneDark, 1.2)
	if lockDrawn(lockSmoke) {
		puff := l.puff
		for i := range 5 {
			fi := float64(i)
			rise := float32(i) * 7 * k * (1 + puff*0.01)
			x := cx + float32(i)*3.2*k + l.sway(3*(0.5+float32(i)*0.3), 0.27+0.06*fi, fi*0.9)
			y := cy - 5*k - rise + l.sway(0.9, 0.5+0.1*fi, fi*0.7)
			lockDot(p, x, y, (2.2+1.1*float32(i))*k*(1+puff*0.01), l.cs.OnSurfaceVariant.Alpha(0.3-0.05*float32(i)))
		}
	}
	// The fence in front of the house, and the lamp over the door.
	for i := range 4 {
		fx := hx - bw/2 - 14*k - float32(i)*5*k
		p.Fill(ui.Rect{X: fx, Y: base - 7*k, W: 2.2 * k, H: 8 * k}, c.woodLit, 1)
	}
	p.Fill(ui.Rect{X: hx - bw/2 - 33*k, Y: base - 5*k, W: 22 * k, H: 1.4 * k}, c.wood, 0.7)
	lx, ly := l.lampAt(lockGates)
	a := min(l.lamp[lockGates], 1.2)
	if lockDrawn(lockLamp) {
		lockDot(p, lx, ly-8*k, 12*k*(0.5+0.5*a), l.colour[lockGates].Alpha(min(0.1*a, 0.3)))
		lockDot(p, lx, ly-8*k, 2.6*k, mix(l.colour[lockGates], c.light, min(a*0.4, 0.5)))
	}
	p.Fill(ui.Rect{X: lx - 0.7, Y: ly - 8*k, W: 1.4, H: 8 * k}, c.stoneDark, 0.6)
}

// wall draws the wall of stone behind the water of body i: blocks in courses that run bond, lit from above, damp at the water and
// mossy, with weeds that hang from the coping. Only what the water does not cover is drawn.
func (l *lockScene) wall(i int) {
	p, g, c := l.p, &l.g, &l.c
	x0, x1 := g.edge(i)
	w := x1 - x0
	top := g.coping + 7
	bottom := l.surf[i] + 4
	if bottom <= top {
		return
	}
	p.Fill(ui.Rect{X: x0, Y: top, W: w, H: bottom - top}, c.mortar, 0)
	const course = 14
	row := 0
	for y := top; y < bottom-1; y += course {
		h := min(course, bottom-y) - 1.4
		x := x0 - float32(row%2)*20
		for b := 0; x < x1; b++ {
			k := b + row*17 + i*131
			bw := 34 + 26*lockNoise(k, 72)
			bx0, bx1 := max(x, x0), min(x+bw-1.6, x1)
			if bx1 > bx0+2 {
				face := mix(shade(c.stone, 0.12), c.stoneLit, 0.7*lockNoise(k, 73))
				p.Fill(ui.Rect{X: bx0, Y: y + 0.7, W: bx1 - bx0, H: h}, face, 1.5)
				p.Fill(ui.Rect{X: bx0 + 1, Y: y + 0.7, W: bx1 - bx0 - 2, H: 1.8}, c.light.Alpha(0.34), 0.7)
				p.Fill(ui.Rect{X: bx0 + 1, Y: y + 0.7 + h - 2.6, W: bx1 - bx0 - 2, H: 2.6}, c.stoneDark.Alpha(0.38), 0.7)
			}
			x += bw
		}
		row++
	}
	// The wall is dark under the coping, where the towers shade it, and damp near the water, and light between.
	for n := range 3 {
		p.Fill(ui.Rect{X: x0, Y: top, W: w, H: 9 - float32(n)*3}, black.Alpha(0.07), 0)
	}
	p.Fill(ui.Rect{X: x0, Y: top + 9, W: w, H: min(bottom-top-9, 22)}, c.light.Alpha(0.08), 0)
	p.Fill(ui.Rect{X: x0, Y: top, W: min(w, 14), H: bottom - top}, black.Alpha(0.07), 0)
	p.Fill(ui.Rect{X: x1 - 8, Y: top, W: 8, H: bottom - top}, black.Alpha(0.06), 0)
	l.ladder(i, x0, top, bottom)
	if lockDrawn(lockMoss) {
		for n := range 4 {
			d := float32(n+1) * 9
			p.Fill(ui.Rect{X: x0, Y: bottom - 4 - d, W: w, H: d}, c.damp.Alpha(0.06), 0)
		}
		p.Fill(ui.Rect{X: x0, Y: bottom - 8, W: w, H: 5}, c.moss.Alpha(0.5), 2.5)
		for n := range 6 {
			mw := 12 + 18*lockNoise(n+i*6, 18)
			mx := x0 + lockNoise(n+i*6, 19)*(w-mw)
			p.Fill(ui.Rect{X: mx, Y: top + 0.5, W: mw, H: 4 + 6*lockNoise(n+i*6, 21)}, c.moss.Alpha(0.8), 2.4)
			if n < 3 && bottom-top > 36 {
				my := top + 16 + lockNoise(n+i*6, 22)*(bottom-top-36)
				p.Fill(ui.Rect{X: mx, Y: my, W: mw * 0.7, H: 5}, c.moss.Alpha(0.55), 2.5)
				p.Fill(ui.Rect{X: mx + 2, Y: my - 2, W: mw * 0.4, H: 4}, c.mossLit.Alpha(0.6), 2)
			}
		}
	}
	l.drips(i, x0, w, top, bottom)
}

// ladder draws the iron ladder that is set into the wall of body i, on the side of its first tower: two rails and the rungs between
// them, from the coping down to the water.
func (l *lockScene) ladder(i int, x0, top, bottom float32) {
	p, g, c := l.p, &l.g, &l.c
	if !lockDrawn(lockIron) || i == 0 || (g.narrow && i == g.n+1) || bottom-top < 34 {
		return
	}
	x := x0 + 24
	iron := mix(l.cs.OnSurfaceVariant, c.stoneDark, 0.5)
	p.Fill(ui.Rect{X: x, Y: top + 2, W: 1.8, H: bottom - top - 8}, iron, 0.9)
	p.Fill(ui.Rect{X: x + 10, Y: top + 2, W: 1.8, H: bottom - top - 8}, iron, 0.9)
	for y := top + 8; y < bottom-8; y += 8 {
		p.Fill(ui.Rect{X: x, Y: y, W: 11.8, H: 1.6}, iron, 0.8)
		p.Fill(ui.Rect{X: x, Y: y + 1.6, W: 11.8, H: 1}, black.Alpha(0.14), 0.5)
	}
}

// drips draws the drops that fall from the coping of the wall of body i, each from its own place and at its own pace, and the ring
// that each makes in the water. They fall as the picture is awake.
func (l *lockScene) drips(i int, x0, w, top, bottom float32) {
	p, c := l.p, &l.c
	if !lockDrawn(lockDrip) || l.f.energy <= 0 || l.f.still {
		return
	}
	for n := range 2 {
		k := n + i*2
		x := x0 + (0.15+0.7*lockNoise(k, 23))*w
		fall := math.Mod(l.tau/(2*math.Pi)*(0.35+0.2*float64(lockNoise(k, 24)))+float64(lockNoise(k, 25)), 1)
		if fall > 0.82 {
			// It has landed, and rings the water.
			t := float32((fall - 0.82) / 0.18)
			reach := 2 + 7*t
			p.Border(ui.Rect{X: x - reach, Y: bottom - 4.4, W: 2 * reach, H: 2.4}, c.light.Alpha(0.6*(1-t)), 1, 1.2)
			continue
		}
		y := top + (bottom-top-4)*float32(fall*fall/0.6724)
		lockDot(p, x, y, 1.2, c.light.Alpha(0.85*lockUnit(float32(l.f.energy))))
		p.Fill(ui.Rect{X: x - 0.5, Y: y - 4, W: 1, H: 4}, c.light.Alpha(0.35), 0.5)
	}
}

// mastAt is where the mast of the flag stands, and how high it is, on the bank over the lower basin.
func (l *lockScene) mastAt() (x, top float32) {
	g := &l.g
	x = g.pier[g.n] + (g.r.X+g.r.W-g.pier[g.n])*0.72
	return x, g.coping - 8 - min(max(g.coping-g.r.Y-g.top-14, 40), 70)
}

// flags draws the mast on the bank over the lower basin, and the flag on it, which goes up as the task succeeds and waves, and the
// bunting that hangs between the mast and the tower, which comes with it.
func (l *lockScene) flags() {
	p, g, c, cs := l.p, &l.g, &l.c, l.cs
	mx, top := l.mastAt()
	base := g.coping - 8
	p.Fill(ui.Rect{X: mx - 1.3, Y: top, W: 2.6, H: base - top}, c.woodLit, 1.2)
	p.Fill(ui.Rect{X: mx - 4, Y: base - 3, W: 8, H: 4}, c.stoneDark, 2)
	lockDot(p, mx, top-1.5, 2.4, c.sun)
	if !lockDrawn(lockFlag) {
		return
	}
	// The flag rides up the mast on its spring, which takes it a little over the top before it settles.
	height := (base - top) * (0.14 + 0.78*l.flag)
	fy := base - height - 9
	size := 10 + 7*lockUnit(l.flag)
	spread := 0.2 + 0.8*lockUnit(l.flag)
	for s := range 6 {
		fs := float64(s)
		x := mx + 1.3 + float32(s)*4.4*spread
		wave := l.sway(1.7+0.2*float32(s), 0.8+0.15*fs, fs*0.9)
		h := size * (1 - 0.1*float32(s))
		col := mix(cs.Primary, cs.Tertiary, l.done)
		p.Fill(ui.Rect{X: x, Y: fy + wave*float32(s)/5, W: 4.8 * spread, H: h}, col, 1)
		p.Fill(ui.Rect{X: x, Y: fy + wave*float32(s)/5 + h*0.64, W: 4.8 * spread, H: h * 0.36}, mix(col, c.light, 0.35), 1)
	}
	// The bunting: flags on a line from the top of the mast to the last tower, which hang as many as there are room for.
	if l.done < 0.02 {
		return
	}
	x0, y0 := g.pier[g.n]+lockPier/2+2, g.coping-34
	x1, y1 := mx, top+3
	n := min(max(int((x1-x0)/14), 4), 12)
	for i := 1; i < n; i++ {
		t := float32(i) / float32(n)
		x := x0 + (x1-x0)*t
		y := y0 + (y1-y0)*t + 9*t*(1-t)*4
		sway := l.sway(1.2, 0.6+0.07*float64(i), float64(i)*0.8)
		colour := cs.Primary
		switch i % 4 {
		case 1:
			colour = cs.Tertiary
		case 2:
			colour = cs.Secondary
		case 3:
			colour = cs.PrimaryFixedDim
		}
		h := 8 * l.done
		p.Fill(ui.Rect{X: x - 2.6 + sway*0.4, Y: y, W: 5.2, H: h}, colour.Alpha(l.done), 1.6)
		lockDot(p, x, y, 0.9, c.stoneDark.Alpha(l.done))
	}
}

// plaque draws the plaque on the wall of the lower basin, which says the folder that the versions are moved to: a plate that
// hangs from the coping on two chains and swings where a press knocks it, with the sign of the folder before its name, which is
// cut in its middle where there is no room. A ring of light spreads from it as the task succeeds, and stays as a glow.
func (l *lockScene) plaque() {
	s, f, p, g, c, cs := l.painting, l.f, l.p, &l.g, &l.c, l.cs
	if !f.has || f.parcel.Target == "" {
		return
	}
	x0, x1 := g.edge(g.n + 1)
	room := max(x1-x0-22, min(g.r.W*0.42, 130))
	if l.surf[g.n+1]-g.coping < 52 {
		return
	}
	swing := l.sign
	face := ui.Span{Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(11.5*f.text), style.FontWeight(600))}
	icons := 14 * f.text
	span := lockMiddle(p, f.parcel.Target, face, room-icons-14)
	w, h := measure(p, span)
	height := max(h+10, 24*f.text)
	middle := min((x0+x1)/2, g.r.X+g.r.W-8-(w+icons+22)/2)
	plate := ui.Rect{X: middle - (w+icons+22)/2 + swing*0.22, Y: g.coping + 20, W: w + icons + 22, H: height}
	chains := lockUnit(l.done + 0.6)
	for _, cx := range [2]float32{plate.X + 7, plate.X + plate.W - 7} {
		p.Fill(ui.Rect{X: cx - 0.6 - swing*0.1, Y: g.coping + 7, W: 1.2, H: 14}, c.stoneDark.Alpha(chains), 0.6)
	}
	// The glow of the success: rings of light that spread over the water and the wall, and stay, soft, where it is over.
	cx, cy := plate.X+plate.W/2, plate.Y+plate.H/2
	if l.done > 0.02 {
		for n := range 3 {
			reach := (28 + 26*float32(n)) * (0.8 + 0.2*l.done)
			p.Border(ui.Rect{X: cx - reach*1.5, Y: cy - reach*0.5, W: reach * 3, H: reach}, cs.Tertiary.Alpha(0.2*l.done/float32(n+1)), 1.6, reach/2)
		}
		if since := elapsed(s.now, f.ended).Seconds(); !f.still && since < 1.4 {
			t := float32(since / 1.4)
			reach := 30 + 150*(1-(1-t)*(1-t))
			p.Border(ui.Rect{X: cx - reach*1.4, Y: cy - reach*0.45, W: reach * 2.8, H: reach * 0.9}, cs.Tertiary.Alpha(0.6*(1-t)), 2.2*(1-t)+0.6, reach*0.45)
		}
	}
	p.Fill(ui.Rect{X: plate.X + 1.5, Y: plate.Y + 2.5, W: plate.W, H: plate.H}, black.Alpha(0.14), 6)
	p.Fill(plate, cs.SurfaceContainerHighest, 6)
	p.Border(plate, cs.Outline.Alpha(0.35), 1, 6)
	icon(p, "folder", plate.X+10+icons/2, plate.Y+plate.H/2, icons, mix(cs.OnSurfaceVariant, cs.Tertiary, l.done))
	write(p, span, plate.X+14+icons, plate.Y+(plate.H-h)/2, cs.OnSurface)
	if l.night {
		lockDot(p, plate.X+plate.W/2, plate.Y+plate.H+4, 22, c.sun.Alpha(0.07))
	}
}

// birds draws the birds on the towers: a bird sits on its tower, nods, and hops as the pointer comes near it or as a press lands
// near, and lands again with a squat on its spring.
func (l *lockScene) birds() {
	p, c, st := l.p, &l.c, l.st
	if !lockDrawn(lockBird) {
		return
	}
	for i := range lockBirds {
		x, y := l.birdAt(i)
		target := kit.Flag(!st.rest && st.t >= st.from[i] && st.t < st.until[i]) * (12 + 4*lockNoise(i, 50))
		hop := st.ease(lkBird+i, target, l.motion.FastSpatial)
		nod := l.sway(0.7, 0.9+0.2*float64(i), float64(i)*2)
		// A bird that has landed squats a little, as the spring goes under where it rests.
		squat := min(hop, 0) * -0.5
		by := y - max(hop, 0)
		flap := float32(0)
		if hop > 1.5 && !st.rest {
			flap = float32(math.Sin(l.tau*7+float64(i))) * min(hop/6, 1) * 2.2
		}
		p.Fill(ui.Rect{X: x - 2.2, Y: by - 3, W: 1, H: 3}, c.bird, 0.5)
		p.Fill(ui.Rect{X: x + 0.8, Y: by - 3, W: 1, H: 3}, c.bird, 0.5)
		p.Fill(ui.Rect{X: x - 5, Y: by - 8.4 + squat, W: 10, H: 6.2 - squat}, c.bird, 3.1)
		p.Fill(ui.Rect{X: x - 9, Y: by - 7.4 + squat, W: 5.4, H: 2.4}, c.bird, 1.2)
		p.Fill(ui.Rect{X: x - 3.8, Y: by - 7.6 + squat + flap, W: 6.4, H: 3}, c.wing, 1.5)
		p.Fill(ui.Rect{X: x + 2, Y: by - 12.4 + squat + nod, W: 5.4, H: 5.4}, c.bird, 2.7)
		p.Fill(ui.Rect{X: x + 6.8, Y: by - 10.4 + squat + nod, W: 3, H: 1.6}, c.beak, 0.8)
		lockDot(p, x+5, by-10+squat+nod, 0.6, c.light)
	}
}

// ground draws the ground that the water lies on: soil with its stones, where the picture ends.
func (l *lockScene) ground() {
	p, g, c := l.p, &l.g, &l.c
	r := g.r
	p.Fill(ui.Rect{X: r.X, Y: g.floor, W: r.W, H: g.soil + 1}, c.soil, 0)
	p.Fill(ui.Rect{X: r.X, Y: g.floor, W: r.W, H: 3}, shade(c.soil, 0.25).Alpha(0.7), 0)
	p.Fill(ui.Rect{X: r.X, Y: g.floor + 3, W: r.W, H: 1.4}, c.light.Alpha(0.12), 0)
	for i := 0; float32(i)*22 < r.W; i++ {
		x := r.X + 6 + float32(i)*22 + 10*lockNoise(i, 78)
		w := 5 + 8*lockNoise(i, 79)
		p.Fill(ui.Rect{X: x, Y: g.floor + 6 + 12*lockNoise(i, 83), W: w, H: w * 0.6}, mix(c.soil, c.light, 0.18+0.2*lockNoise(i, 84)), w*0.3)
	}
}

// reeds draws the clumps of reeds in front of the water: blades of upright pieces that bend towards their tips, with a cattail
// among them, which sway as the picture is awake, which the pointer pushes away as it comes near them and which a press knocks, on
// a spring that takes them past their lean and back.
func (l *lockScene) reeds() {
	p, g, c, st := l.p, &l.g, &l.c, l.st
	const pieces = 7
	if !lockDrawn(lockReed) {
		return
	}
	for ci := range lockClumps {
		x, h := l.reedAt(ci)
		target := float32(0)
		switch {
		case l.look.known:
			if dx := x - l.look.x; math.Abs(float64(dx)) < 110 && l.look.y > g.floor-130 {
				target = float32(math.Copysign(1, float64(dx))) * (1 - float32(math.Abs(float64(dx)))/110) * 18
			}
		case l.look.held:
			target = 3 * (float32(ci%2)*2 - 1)
		}
		lean := st.ease(lkReed+ci, target, l.motion.FastSpatial)
		for b := range 4 {
			fb := float64(b)
			bx := x + (float32(b)-1.5)*4.6 + (lockNoise(ci*4+b, 42)-0.5)*3
			bh := h * (0.7 + 0.3*lockNoise(ci*4+b, 43))
			bend := lean*0.8 + l.sway(2.6, 0.27+0.05*fb, float64(ci)*1.7+fb*0.9)
			colour := c.reed
			if b%2 == 1 {
				colour = c.reedLit
			}
			piece := bh / pieces
			var tipX, tipY float32
			for k := 1; k <= pieces; k++ {
				t := float32(k) / pieces
				w := 3 - 1.4*t
				tipX, tipY = bx+bend*t*t, g.floor+2-float32(k)*piece
				p.Fill(ui.Rect{X: tipX - w/2, Y: tipY, W: w, H: piece + 0.8}, colour, w/2)
			}
			if b == 1 || b == 2 && ci%2 == 0 {
				p.Fill(ui.Rect{X: tipX - 1.7, Y: tipY - 6, W: 3.4, H: 9}, c.reedHead, 1.7)
			}
		}
	}
}

// wisp draws the insect that perches on the tip of a reed, and comes to the pointer where it is over the picture: a dragonfly in the
// light of the day, whose wings beat, and a firefly in the dark, which glows.
func (l *lockScene) wisp() {
	p, c := l.p, &l.c
	if !lockDrawn(lockWisp) {
		return
	}
	hx, hy := l.wispHome()
	x, y := hx+l.wispX+l.sway(2.5, 0.7, 0.3), hy+l.wispY+l.sway(2, 0.9, 1.4)
	if l.night {
		a := min(max(0.7+l.sway(0.3, 1.1, 0), 0.3), 1)
		lockDot(p, x, y, 9, c.sun.Alpha(0.12*a))
		lockDot(p, x, y, 4.4, c.sun.Alpha(0.28*a))
		lockDot(p, x, y, 1.9, c.sun.Alpha(a))
		return
	}
	body := mix(l.cs.Tertiary, black, 0.1)
	beat := l.sway(2.2, 7, 0)
	wing := c.light.Alpha(0.7)
	p.Fill(ui.Rect{X: x - 9, Y: y - 3.2 - beat, W: 8, H: 2.2}, wing, 1.1)
	p.Fill(ui.Rect{X: x + 1, Y: y - 3.2 - beat, W: 8, H: 2.2}, wing, 1.1)
	p.Fill(ui.Rect{X: x - 8, Y: y - 0.4 + beat, W: 7, H: 2}, wing.Alpha(0.5), 1)
	p.Fill(ui.Rect{X: x + 1, Y: y - 0.4 + beat, W: 7, H: 2}, wing.Alpha(0.5), 1)
	p.Fill(ui.Rect{X: x - 6, Y: y - 1.2, W: 12, H: 2.4}, body, 1.2)
	lockDot(p, x+6.4, y-0.4, 1.8, mix(body, l.cs.Primary, 0.4))
}

// halo draws the light that the pointer carries: a pool of soft rings round the place where it is, in the colour of the sun, over the
// water, the walls and the boats, which comes up as the pointer comes and goes out as it leaves, and lags a little behind it.
func (l *lockScene) halo() {
	p, c := l.p, &l.c
	if l.glow < 0.02 || !lockDrawn(lockHalo) {
		return
	}
	a := l.glow
	if l.night {
		a *= 1.4
	}
	for n := range 4 {
		fn := float32(n)
		reach := (74 - 16*fn) * (1 + l.sway(0.07, 0.5+0.11*float64(n), float64(n)*1.3))
		p.Fill(ui.Rect{X: l.glowX - reach, Y: l.glowY - reach*0.7, W: 2 * reach, H: 1.4 * reach}, c.sun.Alpha(a*(0.05+0.02*fn)), reach*0.7)
	}
	lockDot(p, l.glowX, l.glowY, 2.6, c.light.Alpha(0.5*a))
}
