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

// The sky of the orbit: the lights behind it, the clouds and stars, the dust and the beaded rings that spread across a wide picture
// with the moons that go round them and the tasks of the family that ended, which are small in the sky. None of it says anything of
// the task but its colour: it is what the picture is made of, and what a picture at rest has to be more than a ring.

import (
	"math"

	"github.com/egoist/mygo/style"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// orbitNebula paints the light behind the orbit: the colour of what became of the task, which swells with the pulse of the seat while
// the picture is awake, and the light of the pointer on the ground.
func (s *painting) orbitNebula(v *orbitView) {
	cs, p, c := s.cs, s.p, v.cast
	col, alpha := orbitAccent(v, cs), float32(0.2)
	switch {
	case c.done:
		alpha = 0.26
	case c.cancelled:
		alpha = 0.1
	case !c.has:
		alpha = 0.16
	}
	if !v.dark {
		alpha *= 1.3
	}
	swell := orbitSwell(v.ph)
	alpha += float32(v.e * (0.06 + 0.05*swell))
	// The lights are as wide as the eye sees them: a glow costs the software renderer by its area, and the last of its radius is of
	// less light than a step of the colours.
	if orbitDrawn(orbitKindNebula) {
		v.sky.glow(p, v.c.x, v.c.y, v.radius*0.86*(1+0.05*float32(v.e*swell)), alpha*1.1, col)
		// A second light, off to the side, of the colour next to it.
		other := orbitPick(v, cs.Tertiary, cs.TertiaryContainer)
		if c.done || c.failed {
			other = orbitPick(v, cs.Secondary, cs.SecondaryContainer)
		}
		v.sky.glow(p, v.c.x+v.radius*0.62, v.c.y-v.radius*0.3, v.radius*0.5, 0.13+float32(v.e)*0.05, other)
	}
	// The pointer is a light of its own on the ground, where the picture is awake and it is near.
	if v.w > 0.01 && orbitDrawn(orbitKindPointer) {
		v.sky.glow(p, v.q.x, v.q.y, 48*v.u, float32(v.w)*0.2, orbitPick(v, cs.Primary, cs.PrimaryFixedDim))
	}
}

// orbitCloudTone is the colour of a cloud of light of the tone tone: the primary one, the tertiary one or the secondary one, in a
// light sky those of the containers.
func (s *painting) orbitCloudTone(v *orbitView, tone int) style.Color {
	cs := s.cs
	switch tone {
	case 1:
		return orbitPick(v, cs.Tertiary, cs.TertiaryContainer)
	case 2:
		return orbitPick(v, cs.Secondary, cs.SecondaryContainer)
	}
	return orbitPick(v, cs.Primary, cs.PrimaryFixedDim)
}

// orbitClouds paints the clouds of light of a plane of the sky (0 behind the ring, 1 in front of it): soft lights that spread the sky
// across the picture, whatever its width, and drift as it is awake. The nearer plane moves more against the pointer, and the clouds of
// it are drawn to it.
func (s *painting) orbitClouds(v *orbitView, plane int) {
	if !orbitDrawn(orbitKindClouds) {
		return
	}
	r, p := s.r, s.p
	look := orbitLook(v)
	// How large the clouds are as the picture is wider than a phone: a little smaller, for a light costs the software renderer by
	// its area (a wide picture has most of it to cover), and the sides of it are sky, too, which the rings, the stars and the moons
	// spread across it.
	wide := float32(1 - 0.28*clamp01(float64(r.W-360)/920))
	boost := 1.0
	if !v.dark {
		boost = 1.9
	}
	for _, cloud := range orbitClouds {
		if cloud.plane != plane {
			continue
		}
		x := r.X + float32(cloud.x)*r.W
		y := v.c.y - float32(cloud.up)*v.radius
		if v.e > 0 {
			x += float32(v.e * float64(6+10*float64(plane)) * float64(v.u) * math.Sin(cloud.rate*v.ph+cloud.phase))
			y += float32(v.e * 5 * float64(v.u) * math.Cos(0.8*cloud.rate*v.ph+cloud.phase*1.3))
			x -= float32(look.x * float64(8+14*float64(plane)) * float64(v.u) * v.w)
			y -= float32(look.y * float64(5+8*float64(plane)) * float64(v.u) * v.w)
			if plane == 1 {
				dx, dy := orbitPull(x, y, v.q.x, v.q.y, v.w, 0.06, 120*float64(v.u))
				x, y = x+dx, y+dy
			}
		}
		alpha := cloud.alpha * boost * (1 + 0.22*v.e*math.Sin(0.6*v.ph+cloud.phase))
		v.sky.glow(p, x, y, float32(cloud.reach)*v.u*wide, float32(min(alpha, 0.6)), s.orbitCloudTone(v, cloud.tone))
	}
}

// orbitStars paints the stars, which twinkle and drift, move against the pointer by their depth, and are drawn to it.
func (s *painting) orbitStars(v *orbitView) {
	if !orbitDrawn(orbitKindStars) {
		return
	}
	r, p := s.r, s.p
	top, height := r.Y+8, r.H-v.bottom-16
	look := orbitLook(v)
	chip := len(s.f.spec.Pipeline.Queue) > 0
	for _, star := range orbitSkyStars() {
		kind := orbitDepths[star.depth]
		x := r.X + float32(star.x)*r.W
		y := top + float32(star.y)*height
		// What the chip of the tasks that wait covers has no star.
		if chip && x > r.X+r.W-96 && y < r.Y+44 {
			continue
		}
		alpha := kind.alpha
		if v.e > 0 {
			drift := v.e * kind.drift * float64(v.u)
			x += float32(drift * math.Sin(0.31*v.ph+star.phase))
			y += float32(drift * 0.7 * math.Cos(0.27*v.ph+star.phase*1.3))
			// Against the pointer, as the nearer the more.
			x -= float32(look.x * kind.parallax * float64(v.u) * v.w)
			y -= float32(look.y * kind.parallax * float64(v.u) * v.w * 0.6)
			dx, dy := orbitPull(x, y, v.q.x, v.q.y, v.w, 0.07*float64(star.depth+1), 80*float64(v.u))
			x, y = x+dx, y+dy
			alpha *= 1 - v.e*kind.twinkle*0.5*(1-math.Sin(v.ph*(0.9+0.35*float64(star.depth))+star.phase*2))
		}
		size := float32(star.size) * v.u
		strength := float32(min(alpha*orbitBrighten(v), 0.95))
		if v.dark {
			col := s.orbitTone(v, star.tone)
			if star.depth > 0 {
				// The nearer are out of focus a little: a soft disc round each.
				orbitDisc(p, x, y, size*2.7, col.Alpha(strength*0.2))
			}
			orbitDisc(p, x, y, size, col.Alpha(strength))
		} else {
			s.orbitSpark(v, x, y, size, strength, star.tone)
		}
		if star.depth == 2 && orbitDrawn(orbitKindGlints) {
			// The nearest glint: a small cross that flares as the star twinkles.
			flare := math.Pow(max(math.Sin(v.ph*1.1+star.phase*2), 0), 4) * v.e
			reach := size * float32(1.5+1.6*flare)
			cross := s.orbitTone(v, star.tone).Alpha(strength * 0.5)
			if !v.dark {
				cross = white.Alpha(min(strength*0.9, 0.9))
			}
			p.Fill(uiRect(x-reach, y-0.4*v.u, 2*reach, 0.8*v.u), cross, 0.4*v.u)
			p.Fill(uiRect(x-0.4*v.u, y-reach, 0.8*v.u, 2*reach), cross, 0.4*v.u)
		}
	}
}

// orbitDust paints the rings of dust, which are ellipses round the middle: the half of them behind it before the ring is drawn and
// the half before it after, so that the rings go round the orbit. The specks shimmer, and each ring sways a little.
func (s *painting) orbitDust(v *orbitView, front bool) {
	if !orbitDrawn(orbitKindDust) {
		return
	}
	rings := orbitDust()
	for ring, kind := range orbitDustRings {
		rx := min(kind.rx*float64(v.radius), float64(s.r.W)/2-10)
		ry := kind.ry * float64(v.radius)
		sway := v.e * kind.sway * math.Sin(0.5*v.ph+float64(ring)*1.7)
		tiltSin, tiltCos := math.Sincos(kind.tilt)
		for _, speck := range rings[ring] {
			angle := speck.angle + sway + v.e*0.012*math.Sin(0.9*v.ph+speck.phase)
			sin, cos := math.Sincos(angle)
			if (sin >= 0) != front {
				continue
			}
			x, y := rx*cos, ry*sin
			px := float64(v.c.x) + x*tiltCos - y*tiltSin
			py := float64(v.c.y) + x*tiltSin + y*tiltCos
			// Nearer specks are larger and brighter.
			near := 0.5 + 0.5*sin
			alpha := (0.26 + 0.44*near) * (1 - v.e*0.55*0.5*(1-math.Sin(0.8*v.ph+speck.phase))) * orbitBrighten(v)
			// What is over the middle is not a speck of the rings but of the seat: the rings go behind its light.
			shown := clamp01((math.Hypot(px-float64(v.c.x), py-float64(v.c.y))/float64(v.radius) - 0.46) / 0.14)
			if shown == 0 {
				continue
			}
			dx, dy := orbitPull(float32(px), float32(py), v.q.x, v.q.y, v.w, 0.1, 70*float64(v.u))
			size := float32(speck.size*(0.8+0.4*near)) * v.u
			strength := float32(min(alpha, 0.95) * shown)
			if v.dark {
				orbitDisc(s.p, float32(px)+dx, float32(py)+dy, size, s.orbitTone(v, speck.tone).Alpha(strength))
			} else {
				s.orbitSpark(v, float32(px)+dx, float32(py)+dy, size*0.8, strength, speck.tone)
			}
		}
	}
}

// orbitRings paints the beaded rings of the sky, which are ellipses round the middle that spread with the width of the picture, the
// half of them behind the ring before it is drawn and the half before it after, and the moons that go round them and the tasks
// that ended, which rest on them.
func (s *painting) orbitRings(v *orbitView, front bool) {
	if orbitDrawn(orbitKindRings) {
		s.orbitRingBeads(v, front)
	}
	s.orbitMoons(v, front)
	s.orbitEchoes(v, front)
}

// orbitRingBeads paints the beads of the rings of the sky: small lights that shimmer, with a larger lamp at every eighth.
func (s *painting) orbitRingBeads(v *orbitView, front bool) {
	r, p := s.r, s.p
	limit := r.Y + r.H - v.bottom
	for i, ring := range orbitSkyRings {
		rx, ry := v.skyRing(i)
		tiltSin, tiltCos := math.Sincos(ring.tilt)
		sway := v.e * 0.02 * math.Sin(0.4*v.ph+float64(i)*2.1)
		for j := range ring.beads {
			angle := float64(j)/float64(ring.beads)*2*math.Pi + sway
			x, y, depth := orbitEllipse(v.c, rx, ry, angle, tiltSin, tiltCos)
			if (depth >= 0) != front || x < r.X-4 || x > r.X+r.W+4 || y > limit {
				continue
			}
			// What is over the middle is not a bead of the rings but of the seat.
			shown := clamp01((math.Hypot(float64(x-v.c.x), float64(y-v.c.y))/float64(v.radius) - 0.5) / 0.14)
			if shown == 0 {
				continue
			}
			near := 0.5 + 0.5*depth
			shimmer := 0.5 + 0.5*math.Sin(1.3*v.ph+float64(j)*0.7+float64(i))
			alpha := (0.2 + 0.34*near) * (1 - v.e*0.5*shimmer) * orbitBrighten(v)
			size := float32(1.25+0.9*near) * v.u
			lamp := j%8 == 0
			if lamp {
				size *= 1.8
			}
			dx, dy := orbitPull(x, y, v.q.x, v.q.y, v.w, 0.08, 70*float64(v.u))
			x, y = x+dx, y+dy
			col := s.orbitTone(v, i)
			strength := float32(min(alpha, 0.95) * shown)
			if lamp {
				orbitDisc(p, x, y, size*2.6, col.Alpha(strength*0.22))
			}
			orbitDisc(p, x, y, size, col.Alpha(strength))
		}
	}
}

// orbitMoonColours are the colours of a moon of the tone tone, and of the edge of it: in a dark sky the light colours of the
// scheme, in a light one the containers, with the colour on them for the edge.
func (s *painting) orbitMoonColours(v *orbitView, tone int) (body, edge style.Color) {
	cs := s.cs
	if v.dark {
		switch tone {
		case 1:
			return cs.Tertiary, cs.TertiaryContainer
		case 2:
			return cs.Secondary, cs.SecondaryContainer
		}
		return cs.PrimaryFixedDim, cs.PrimaryContainer
	}
	switch tone {
	case 1:
		return cs.TertiaryContainer, cs.Tertiary
	case 2:
		return cs.SecondaryContainer, cs.Secondary
	}
	return cs.PrimaryContainer, cs.Primary
}

// orbitMoons paints the moons, which go round their rings while the picture is awake, are drawn along them by the pointer, and are
// sent off by a task that came in: each rests where the table says (orbitMoons) and goes there on a spring of its own.
func (s *painting) orbitMoons(v *orbitView, front bool) {
	if !orbitDrawn(orbitKindMoons) {
		return
	}
	p := s.p
	for i, moon := range orbitMoons {
		ring := orbitSkyRings[moon.ring]
		rx, ry := v.skyRing(moon.ring)
		tiltSin, tiltCos := math.Sincos(ring.tilt)
		angle := moon.angle + float64(v.story.moons[i].x) + v.e*moon.reach*math.Sin(moon.rate*v.ph+moon.phase)
		x, y, depth := orbitEllipse(v.c, rx, ry, angle, tiltSin, tiltCos)
		if (depth >= 0) != front || x < v.r.X-20 || x > v.r.X+v.r.W+20 {
			continue
		}
		dx, dy := orbitPull(x, y, v.q.x, v.q.y, v.w, 0.06, 90*float64(v.u))
		at := point{x + dx, y + dy}
		near := 0.5 + 0.5*depth
		// The shape is filled at one size and scaled into place, so that its mask is the same wherever the moon is.
		base := float32(moon.size) * v.u * 1.1
		k := float32(0.85 + 0.3*near)
		size := base / 1.1 * k
		body, edge := s.orbitMoonColours(v, moon.tone)
		// A halo of the colour of its edge, a rim that is the shape again a little larger and under it, and the body.
		orbitDisc(p, at.x, at.y, size*2.3, edge.Alpha(0.16))
		turn := v.e * (0.4 + 0.15*float64(i)) * v.ph
		v.sky.shapeAt(p, orbitMoonShapes[i].Cubics, at, base, k, turn, edge.Alpha(0.7))
		v.sky.shapeAt(p, orbitMoonShapes[i].Cubics, point{at.x - 0.05*size, at.y - 0.07*size}, base*0.89, k, turn, body)
		lx, ly := s.orbitLight(v, at)
		orbitDisc(p, at.x+lx*size*0.2, at.y+ly*size*0.2, size*0.3, white.Alpha(0.4))
	}
}

// orbitEchoTint is the colour of what became of a task that ended: the tertiary one for one that came through, the error one for
// one that failed and the outline for one that was cancelled, none where it is none of them.
func (s *painting) orbitEchoTint(status string) (col style.Color, ok bool) {
	cs := s.cs
	switch status {
	case scene.StatusSucceeded:
		return cs.Tertiary, true
	case scene.StatusFailed:
		return cs.Error, true
	case scene.StatusCancelled:
		return cs.Outline, true
	}
	return col, false
}

// orbitEchoes paints the tasks of the family that ended before the one that is shown, small in the sky: the shape and the colours of
// their plugin, a light in the colour of what became of each, and a dot of it.
func (s *painting) orbitEchoes(v *orbitView, front bool) {
	if !orbitDrawn(orbitKindEchoes) {
		return
	}
	cs, p, echoes := s.cs, s.p, v.cast.echoes
	for i := range min(len(echoes), len(orbitEchoSlots)) {
		slot := orbitEchoSlots[i]
		ring := orbitSkyRings[slot.ring]
		rx, ry := v.skyRing(slot.ring)
		tiltSin, tiltCos := math.Sincos(ring.tilt)
		angle := slot.angle + v.e*0.05*math.Sin(0.4*v.ph+float64(i)*1.9)
		x, y, depth := orbitEllipse(v.c, rx, ry, angle, tiltSin, tiltCos)
		if (depth >= 0) != front || x < v.r.X-20 || x > v.r.X+v.r.W+20 {
			continue
		}
		dx, dy := orbitPull(x, y, v.q.x, v.q.y, v.w, 0.05, 90*float64(v.u))
		at := point{x + dx, y + dy}
		k := float32(0.9 + 0.2*(0.5+0.5*depth))
		size := 15 * v.u * k
		tint, ok := s.orbitEchoTint(echoes[i].Status)
		background, _ := kit.AvatarColorsIn(cs, echoes[i].Sdk)
		if ok {
			orbitDisc(p, at.x, at.y, size*1.9, tint.Alpha(0.16))
		}
		v.sky.shapeAt(p, kit.DecorativeShape(echoes[i].Sdk).Cubics, at, 15*v.u, k, 0, background.Alpha(0.62))
		if ok {
			orbitDisc(p, at.x+size*0.4, at.y+size*0.4, size*0.46, cs.SurfaceContainerLow.Alpha(0.9))
			orbitDisc(p, at.x+size*0.4, at.y+size*0.4, size*0.3, tint)
		}
	}
}
