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

// The ring of the orbit: the ring itself, which the versions of a plugin are beads of, the beads of the other versions (each carries
// nothing, but that it is one), the route that marches to the seat while the task runs, and the track of the tasks that wait.

import (
	"math"

	"github.com/egoist/mygo/style"
)

// orbitBeadColours are the colours of the bead of the other version of the tone tone, which is lit from above and the left: its body,
// and a lighter colour for the edge that the light falls on.
func (s *painting) orbitBeadColours(v *orbitView, tone int) (body, rim style.Color) {
	cs := s.cs
	if v.dark {
		switch tone {
		case 1:
			body = mix(cs.TertiaryContainer, cs.OnTertiaryContainer, 0.12)
		case 2:
			body = mix(cs.SecondaryContainer, cs.OnSecondaryContainer, 0.12)
		default:
			body = mix(cs.PrimaryContainer, cs.OnPrimaryContainer, 0.12)
		}
		return body, mix(body, white, 0.35)
	}
	// In a light sky the beads are the pastels, which stay clean where the colours mixed with their darks go to mud.
	switch tone {
	case 1:
		body = mix(cs.TertiaryContainer, cs.Tertiary, 0.18)
	case 2:
		body = mix(cs.SecondaryContainer, cs.Secondary, 0.22)
	default:
		body = mix(cs.PrimaryFixedDim, cs.Primary, 0.12)
	}
	return body, mix(body, white, 0.6)
}

// orbitRingBeadCount is how many beads the ring is drawn with.
const orbitRingBeadCount = 96

// orbitBeads paints the ring, as a ring of small beads that shimmer and, behind the bead of a task that runs, are lit by it, and the
// other versions of the plugin, which are beads of it that carry nothing: lit from above and the left, swaying along the ring and
// across it, and leaning to the pointer.
func (s *painting) orbitBeads(v *orbitView) {
	if !orbitDrawn(orbitKindBeads) {
		return
	}
	cs, p := s.cs, s.p
	gather := float64(v.story.gather.x)
	// Where the bead of the task is on the ring, which the ring is lit round while it goes round.
	here := orbitPort + float64(v.story.off.x)
	trail := orbitDrawn(orbitKindTraveller)
	for j := range orbitRingBeadCount {
		angle := float64(j) / orbitRingBeadCount * 2 * math.Pi
		sin, cos := math.Sincos(angle)
		near := 0.5 + 0.5*sin
		shimmer := 0.5 + 0.5*math.Sin(1.7*v.ph+float64(j)*0.55)
		alpha := (0.2 + 0.1*near) * (1 - v.e*0.4*shimmer) * orbitBrighten(v)
		size := float32(1.15+0.5*near) * v.u
		col := s.orbitTone(v, 0)
		if !v.dark {
			col = cs.Primary
			alpha *= 0.8
		}
		if behind := orbitWrap(here - angle); trail && gather > 0.01 && behind > 0 && behind < 1.1 {
			// The ring is lit behind the bead that goes round it.
			light := gather * (1 - behind/1.1)
			alpha += 0.55 * light
			size *= float32(1 + 0.8*light)
		}
		orbitDisc(p, v.c.x+float32(cos)*v.radius, v.c.y+float32(sin)*v.radius, size, col.Alpha(float32(min(alpha, 0.95))))
	}
	for i, bead := range orbitRingBeads {
		along, across, swing := orbitBeadSway(i, v.e, v.ph)
		at := orbitSpot(v.c, v.radius, bead.angle, along, across, swing)
		dx, dy := orbitPull(at.x, at.y, v.q.x, v.q.y, v.w, 0.07, 110*float64(v.u))
		at.x, at.y = at.x+dx, at.y+dy
		size := float32(bead.size) * v.u
		body, rim := s.orbitBeadColours(v, bead.tone)
		lx, ly := s.orbitLight(v, at)
		orbitDisc(p, at.x, at.y+size*0.2, size*1.1, cs.Shadow.Alpha(0.16))
		orbitDisc(p, at.x, at.y, size, rim)
		orbitDisc(p, at.x-lx*0.05*size, at.y-ly*0.05*size, size*0.9, body)
		orbitDisc(p, at.x+lx*size*0.2, at.y+ly*size*0.2, size*0.3, white.Alpha(0.38))
	}
}

// orbitRoute paints the route of a task that runs: dots that march between the bead of the task on the ring and the seat, to it for a
// use and from it for an unuse. It says that something is on its way and nothing of how far: the dots go round again and again.
func (s *painting) orbitRoute(v *orbitView) {
	g := float64(v.story.gather.x)
	if g < 0.02 || !orbitDrawn(orbitKindTraveller) {
		return
	}
	const dots = 7
	from, to := v.bRing, v.c
	if v.cast.unuse {
		from, to = v.c, v.bRing
	}
	col := orbitAccent(v, s.cs)
	if v.dark {
		col = mix(col, white, 0.25)
	} else {
		col = s.cs.Primary
	}
	// The ends of the route are the edges of what it joins: it begins and ends outside them.
	for j := range dots {
		t := orbitFrac(0.9*v.ph + float64(j)/dots)
		reach := 0.2 + 0.58*t
		fade := math.Sin(math.Pi * t)
		x := from.x + (to.x-from.x)*float32(reach)
		y := from.y + (to.y-from.y)*float32(reach)
		orbitDisc(s.p, x, y, float32(1.5+1.9*fade)*v.u, col.Alpha(float32(0.85*g*fade)))
	}
}

// orbitSatelliteRx is how far across the ellipse of the tasks that wait reaches.
func (s *painting) orbitSatelliteRx(radius float32) float32 {
	return max(min(radius*1.85, s.r.W/2-28), radius+20)
}

// orbitOrbiting is how many of the tasks that wait go round the track.
const orbitOrbiting = 4

// orbitTrack paints the track that the tasks that wait go round, in beads: the half behind the ring before it is drawn, the half
// before it after.
func (s *painting) orbitTrack(v *orbitView, front bool) {
	if len(v.cast.others) == 0 || !orbitDrawn(orbitKindTrack) {
		return
	}
	const beads = 40
	rx, ry := float64(s.orbitSatelliteRx(v.radius)), float64(v.radius)*0.42
	for j := range beads {
		angle := float64(j) / beads * 2 * math.Pi
		sin, cos := math.Sincos(angle)
		if (sin >= 0) != front {
			continue
		}
		alpha := 0.2 + 0.1*sin
		if v.e > 0 {
			// A light that runs along the track.
			alpha += v.e * 0.22 * math.Pow(0.5+0.5*math.Sin(angle*2-v.ph*1.6), 3)
		}
		col := s.orbitTone(v, 0)
		if !v.dark {
			col = s.cs.Primary
		}
		orbitDisc(s.p, v.c.x+float32(cos*rx), v.c.y+float32(sin*ry), (1.5+0.5*float32(sin))*v.u, col.Alpha(float32(min(alpha*orbitBrighten(v), 0.9))))
	}
}

// orbitSatellites draws the tasks that wait on their way round the ring: those behind it before the ring is drawn, and those before it
// after. They swing along their track, and the nearer ones are larger.
func (s *painting) orbitSatellites(v *orbitView, front bool) {
	if !orbitDrawn(orbitKindSatellites) {
		return
	}
	waiting := v.cast.others
	n := min(len(waiting), orbitOrbiting)
	rx, ry := s.orbitSatelliteRx(v.radius), v.radius*0.42
	for i := range n {
		angle := 0.6 + float64(i)*2*math.Pi/float64(n)
		angle += v.e * 0.5 * math.Sin(0.55*v.ph+float64(i)*1.9)
		sin, cos := math.Sincos(angle)
		if (sin >= 0) != front {
			continue
		}
		at := point{v.c.x + float32(cos)*rx, v.c.y + float32(sin)*ry}
		if v.e > 0 {
			at.y += float32(v.e * 3 * math.Sin(1.3*v.ph+float64(i)*2.3) * float64(v.u))
			dx, dy := orbitPull(at.x, at.y, v.q.x, v.q.y, v.w, 0.1, 90*float64(v.u))
			at.x, at.y = at.x+dx, at.y+dy
		}
		// Nearer ones are larger.
		size := 24 * s.f.text
		k := float32(20+4*sin) / 24
		// A soft shadow under each.
		orbitDisc(s.p, at.x, at.y+size*k*0.42, size*k*0.9, s.cs.Shadow.Alpha(0.1))
		s.grownAvatar(waiting[i].Sdk, at, size, k, 0, 1)
	}
}
