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

// The orbit: the picture of the family of the use (docs/en/dev/design-system.md#the-orbit), which switches the version of a plugin that
// is in use. The middle of the sky is the seat of the version in use, and the ring round it is where the other versions go, each a
// bead that carries nothing. The task is the bead that carries its plugin (its shape, its colours, its initial) and, in the caption
// under the ring, its version: it waits on the ring, goes round it while the task runs with a route of light to the seat, and when
// the task ends it trades places with what is in the seat, along two arcs, or does not (orbit_story.go). The scope of the task, where
// it acts, reads in the sky when the bead has taken the seat: a wide ring round the whole picture for the user, a frame and a folder
// tab round the seat for one folder, and where the task has not made it so, as a dashed ghost.
//
// It draws what the parcel says and nothing else: its operation, plugin, version, status and scope, the tasks that wait and those that
// ended. It claims no progress and no stage, which vfox does not report: while the task runs the bead only goes round and gathers,
// and the route only marches.
//
// It is lit still when it rests, and moves while it is awake (kit.Awake): the stars twinkle and drift at three depths, the clouds of
// light and the rings of the sky drift, the moons go round their rings, the beads of the ring sway, the seat breathes, and the pointer
// is a mass that draws the light, the stars and the moons to it. What happens once has a spring of its own (the trade of places, the
// bloom of the whole sky as a version comes in, the shake of a failure, the shock of a press). Everything that moves by itself moves
// by the energy and the phase of the clock, so that the orbit at rest is the same whatever touched it (orbit_sky.go). It draws with
// discs and gradients, which cost the processor of a computer and a phone alike no masks, and the few shapes that it fills it fills
// at the origin, moved by a transform, so that their masks are the same wherever they are; it allocates nothing of its own in a frame.

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// orbitView is what the parts of one frame of the orbit share: where it is, how awake it is, what it is the picture of and where the
// parts of its story are.
type orbitView struct {
	sky   *orbitSky
	story *orbitStory
	cast  orbitCast
	r     ui.Rect
	c     point
	// radius is the radius of the ring, and u the unit of the sizes of the orbit: the radius over 108.
	radius, u float32
	// e and ph are the energy and the phase of the clock of the picture, and w how much the pointer acts: how near it is, as far as
	// the picture is awake. q is where its mass is, in the window.
	e, ph, w float64
	q        point
	// bottom is the room under the ring for its name.
	bottom float32
	// dark says that the scheme is a dark one (orbitDark).
	dark bool
	// since is how long ago the task ended, in seconds, and a long time where it did before the picture saw anything.
	since float64
	// travel is how far the trade of places has come as it is drawn (the spring's, and the lunge of a task that failed), bRing and
	// aRing where the bead of the task and the occupant of the seat rest on the ring, bAt and aAt where they are, and bSize and aSize
	// how large.
	travel       float64
	bRing, aRing point
	bAt, aAt     point
	bSize, aSize float32
	// shake is how far the middle is shaken, in dp.
	shake float32
}

// orbit draws the orbit.
func (s *painting) orbit() {
	f, cs, r, p := s.f, s.cs, s.r, s.p
	bottom := (labelRoom + 14) * f.text
	// The radius of the ring: as large as fits under the chip of the tasks that wait and over the name.
	radius := max(min((r.H-bottom-28)/2-6, r.W*0.3, 108), 40)
	c := point{r.X + r.W/2, r.Y + (r.H-bottom)/2 + 6}
	sky := orbitSkyOf(f.wake)
	sky.begin(s.now, f.still, p.Hovered(), p.Pressed(), c, r)
	e := float64(f.energy)
	v := orbitView{sky: sky, story: &sky.story, cast: orbitCastOf(f), r: r, c: c, radius: radius, u: radius / 108, e: e, ph: s.spin,
		w: e * float64(sky.near), q: point{sky.fx, sky.fy}, bottom: bottom, dark: orbitDark(cs.SurfaceContainerLow)}
	sky.moving = v.story.step(sky, v.cast, f.still, s.spin, s.now)
	v.since = orbitSince(s.now, v.story.endedAt)
	v.place(s)
	if v.stepMoons(f.still) {
		sky.moving = true
	}

	s.orbitNebula(&v)
	s.orbitBloomSky(&v)
	s.orbitClouds(&v, 0)
	s.orbitStars(&v)
	s.orbitDust(&v, false)
	s.orbitRings(&v, false)
	s.orbitTrack(&v, false)
	s.orbitSatellites(&v, false)
	s.orbitScope(&v)
	s.orbitBeads(&v)
	s.orbitRoute(&v)
	s.orbitSeat(&v)
	s.orbitDust(&v, true)
	s.orbitRings(&v, true)
	s.orbitTrack(&v, true)
	s.orbitSatellites(&v, true)
	s.orbitClouds(&v, 1)
	s.orbitBloom(&v)
	s.orbitPressShock(&v)
	s.queued(r.X+r.W-12, r.Y+22)
	s.orbitCaption(&v)
	if sky.moving {
		p.RepaintNext()
	}
}

// orbitCaption says what the task is under the ring: its title, in the words of the tasks, and how it stands.
func (s *painting) orbitCaption(v *orbitView) {
	c := v.cast
	if !c.has {
		return
	}
	spec := s.f.spec
	title := c.parcel.Sdk + " " + c.parcel.Version
	if spec.Title != nil {
		title = spec.Title(c.parcel)
	}
	if status := spec.Status.Of(c.parcel.Status); status != "" {
		title += " · " + status
	}
	s.text(title, v.c.x, s.r.Y+s.r.H-v.bottom/2-4, 12, 600, s.cs.OnSurface, 0.5)
}

// uiRect is the rectangle of the width w and the height h at (x, y).
func uiRect(x, y, w, h float32) ui.Rect { return ui.Rect{X: x, Y: y, W: w, H: h} }

// orbitDisc fills the disc of the diameter size at (x, y).
func orbitDisc(p *ui.Painter, x, y, size float32, col style.Color) {
	if col.A == 0 || size <= 0 {
		return
	}
	p.Fill(ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, col, size/2)
}

// glow paints a soft light of col around (x, y), out to radius, which is alpha strong at its middle.
func (k *orbitSky) glow(p *ui.Painter, x, y, radius, alpha float32, col style.Color) {
	if alpha < 0.004 || radius < 1 {
		return
	}
	k.stops[0] = ui.GradientStop{Color: col.Alpha(alpha), At: 0}
	k.stops[1] = ui.GradientStop{Color: col.Alpha(alpha * 0.38), At: 0.45}
	k.stops[2] = ui.GradientStop{Color: col.Alpha(0), At: 1}
	p.FillRadialGradient(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius},
		ui.RadialGradient{Stops: k.stops[:3], Radius: radius}, radius)
}

// shock paints a ring of light of col, width wide and alpha strong, of the radius radius around (x, y).
func (k *orbitSky) shock(p *ui.Painter, x, y, radius, width, alpha float32, col style.Color) {
	if alpha < 0.004 || radius < 0.5 {
		return
	}
	reach := radius + width
	inner := max((radius-width)/reach, 0)
	k.stops[0] = ui.GradientStop{Color: col.Alpha(0), At: 0}
	k.stops[1] = ui.GradientStop{Color: col.Alpha(0), At: inner}
	k.stops[2] = ui.GradientStop{Color: col.Alpha(alpha), At: radius / reach}
	k.stops[3] = ui.GradientStop{Color: col.Alpha(0), At: 1}
	p.FillRadialGradient(ui.Rect{X: x - reach, Y: y - reach, W: 2 * reach, H: 2 * reach},
		ui.RadialGradient{Stops: k.stops[:4], Radius: reach}, reach)
}

// shapeAt fills the shape of cubics, size dp across, with its middle at c, scaled by scale and turned by rot radians: the path of the
// shape is at the origin, and a transform puts it in place, so that its mask is the same wherever it is and however large (the
// glyph atlas of the toolkit grows with the masks that it is asked for, docs/en/dev/memory.md#motion-and-memory).
func (k *orbitSky) shapeAt(p *ui.Painter, cubics []shapes.Cubic, c point, size, scale float32, rot float64, col style.Color) {
	if col.A == 0 || size <= 0 || scale <= 0 {
		return
	}
	if k.fill == nil {
		k.fill = k.fillShape
	}
	k.shape = orbitShapeToFill{p: p, cubics: cubics, rect: ui.Rect{X: -size / 2, Y: -size / 2, W: size, H: size}, col: col}
	turn := ui.Rotation(float32(math.Mod(rot, 2*math.Pi) * 180 / math.Pi)).Then(ui.Scaling(scale, scale)).Then(ui.Translation(c.x, c.y))
	turned(p, turn, 0, 0, k.fill)
	// The sky lets go of the painter and of the outline, which are not its own.
	k.shape = orbitShapeToFill{}
}

// orbitFrac is the part of x after its point.
func orbitFrac(x float64) float64 { return x - math.Floor(x) }

// orbitLerp is the number between a and b, with t from 0 (a) to 1 (b), and beyond them as a spring that overshoots goes.
func orbitLerp(a, b, t float64) float64 { return a + (b-a)*t }

// orbitPick is the colour of a light of the colour colour: in a dark sky the colour itself, and in a light one that of its
// container, which is clean where the colour itself is dark and goes muddy over a light ground, as dirt does.
func orbitPick(v *orbitView, colour, container style.Color) style.Color {
	if v.dark {
		return colour
	}
	return container
}

// orbitAccent is the colour of what became of the task: the primary one while it waits and runs, and, as it ends, the one that
// says how, which the colour of the sky goes over in a third of a second. A use that came in is tertiary, an unuse that let go
// secondary, a failure the error one, and a task that was cancelled has none but the outline.
func orbitAccent(v *orbitView, cs *kit.Palette) style.Color {
	base := orbitPick(v, cs.Primary, cs.PrimaryFixedDim)
	c := v.cast
	var end style.Color
	switch {
	case c.failed:
		end = orbitPick(v, cs.Error, cs.ErrorContainer)
	case c.cancelled:
		end = cs.Outline
	case c.done && c.unuse:
		end = orbitPick(v, cs.Secondary, cs.SecondaryContainer)
	case c.done:
		end = orbitPick(v, cs.Tertiary, cs.TertiaryContainer)
	default:
		return base
	}
	return mix(base, end, float32(clamp01(v.since/0.35)))
}

// orbitTone is the colour of a tone of a star, a speck or a bead of the sky: in a dark sky they are light, and in a light one they
// are the containers of the scheme, as sparks of pastel are, which stay clean over a light ground where the colours themselves go
// brown (the halo of a star there, a white core in it).
func (s *painting) orbitTone(v *orbitView, tone int) style.Color {
	cs := s.cs
	if v.dark {
		switch tone {
		case 1:
			return cs.PrimaryFixedDim
		case 2:
			return cs.Tertiary
		}
		return cs.OnSurface
	}
	switch tone {
	case 1:
		return cs.TertiaryContainer
	case 2:
		return cs.SecondaryContainer
	}
	return cs.PrimaryFixedDim
}

// orbitBrighten is how much more of their light the stars and the dust have in a light sky, where they are on a light ground.
func orbitBrighten(v *orbitView) float64 {
	if v.dark {
		return 1
	}
	return 1.7
}

// orbitSpark paints a spark of the sky of the tone tone at (x, y), size dp across and strong: a light one with its own light round
// it in a dark sky, and in a light one a white core in a halo of the colour of its tone, which reads over a light ground where a
// dot of the colour alone is dust.
func (s *painting) orbitSpark(v *orbitView, x, y, size float32, strength float32, tone int) {
	p := s.p
	col := s.orbitTone(v, tone)
	if v.dark {
		orbitDisc(p, x, y, size*2.7, col.Alpha(strength*0.2))
		orbitDisc(p, x, y, size, col.Alpha(strength))
		return
	}
	orbitDisc(p, x, y, size*3.1, col.Alpha(min(strength*0.85, 0.9)))
	orbitDisc(p, x, y, size*1.15, white.Alpha(min(strength*1.4, 0.95)))
}

// orbitLookAt is where the pointer is from the middle of the orbit, in radii of the ring, from -1.6 to 1.6 in each direction.
type orbitLookAt struct{ x, y float64 }

// orbitLook is where the pointer's mass is from the middle, in radii of the ring.
func orbitLook(v *orbitView) orbitLookAt {
	return orbitLookAt{
		min(max(float64(v.q.x-v.c.x)/float64(v.radius), -1.6), 1.6),
		min(max(float64(v.q.y-v.c.y)/float64(v.radius), -1.6), 1.6),
	}
}

// orbitLight is the direction of the light that falls on what is at at, as a unit vector towards it: from above and the left, and
// turned to the pointer where it is near.
func (s *painting) orbitLight(v *orbitView, at point) (float32, float32) {
	lx, ly := -0.55, -0.83
	if v.w > 0.01 {
		vx, vy := float64(v.q.x-at.x), float64(v.q.y-at.y)
		if dist := math.Hypot(vx, vy); dist > 1 {
			near := min(0.8*v.w*math.Exp(-math.Pow(dist/(170*float64(v.u)), 2)), 0.8)
			lx, ly = lx*(1-near)+vx/dist*near, ly*(1-near)+vy/dist*near
			length := math.Hypot(lx, ly)
			lx, ly = lx/length, ly/length
		}
	}
	return float32(lx), float32(ly)
}

// The lunge of a task that failed, and the times of its end: orbitLungeReach is how far along its way the bead goes, a share of the
// trade, before it is thrown back, and orbitLungeLen how long it takes to get there.
const (
	orbitLungeReach = 0.42
	orbitLungeLen   = 0.3
)

// orbitLunge is how far the bead of a task that failed has gone at the age t of its end, as a share of the trade of places, from 0:
// it throws itself at the seat for orbitLungeLen and is thrown back past where it was, and settles there, on the spring of the fast
// spatial motion.
func orbitLunge(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t < orbitLungeLen {
		return orbitLungeReach * math.Sin(math.Pi/2*t/orbitLungeLen)
	}
	return orbitLungeReach * (1 - kit.Expressive.FastSpatial.Position(t-orbitLungeLen))
}

// place puts the bead of the task and the occupant of the seat where the story has them: the trade of places along two arcs, the
// bead on the ring where it waits or goes round, and the lean of both to the pointer. The occupant is shaken in the middle where a
// task failed.
func (v *orbitView) place(s *painting) {
	st, c, u := v.story, v.cast, float64(v.u)
	t := float64(st.travel.x)
	if c.failed && !s.f.still {
		// A use throws the bead at the seat, an unuse throws it out of it; each is thrown back.
		dir := 1.0
		if c.unuse {
			dir = -1
		}
		t += dir * orbitLunge(v.since)
	}
	v.travel = t
	gather := float64(st.gather.x)
	breath := 0.5 + 0.5*math.Sin(2.1*v.ph)
	ring := float64(v.radius) * (1 - 0.09*gather*breath*v.e)
	sin, cos := math.Sincos(orbitPort + float64(st.off.x))
	v.bRing = point{v.c.x + float32(ring*cos), v.c.y + float32(ring*sin)}
	v.aRing = orbitSpot(v.c, v.radius, orbitSeat, v.e*3.5*math.Cos(1.2*v.ph+0.8), v.e*2*math.Sin(1.2*v.ph+0.8), 0)
	v.bAt = orbitArc(v.bRing, v.c, 0.32, t)
	v.aAt = orbitArc(v.c, v.aRing, -0.32, t)
	r := float64(v.radius)
	v.bSize = float32(min(max(orbitLerp(0.34*r, 0.82*r, t), 0.2*r), 0.96*r))
	v.aSize = float32(min(max(orbitLerp(0.52*r, 0.24*r, t), 0.18*r), 0.62*r))
	for _, at := range []*point{&v.bAt, &v.aAt} {
		dx, dy := orbitPull(at.x, at.y, v.q.x, v.q.y, v.w, 0.05, 120*u)
		at.x, at.y = at.x+dx, at.y+dy
	}
	if c.failed && !s.f.still && v.since < orbitShakeLen {
		shake := math.Sin(v.since*48) * (1 - v.since/orbitShakeLen) * 5 * u
		v.shake = float32(shake)
	}
}

// orbitSeatOf is the weight that a part has in the middle, from 0 to 1: what the seat shakes, and what the corona and the halo are
// of. The occupant has the weight of what the bead has not, and the bead the share of the trade that it has come.
func orbitSeatOf(travel float64) (occupant, bead float64) {
	b := min(max(travel, 0), 1)
	return 1 - b, b
}

// stepMoons moves the moons: each is drawn along its ring towards the pointer, as far as it is near and the picture awake, and is
// sent off along it by a task that came in, and each goes home on a spring of its own. It says whether one has not come to rest.
func (v *orbitView) stepMoons(still bool) (moving bool) {
	st, k := v.story, v.sky
	if still {
		for i := range st.moons {
			st.moons[i].jump(0)
		}
		return false
	}
	// The kick of a use that came in: each moon is thrown along its ring, alternately the one way and the other.
	if v.cast.done && !v.cast.unuse && !st.endedAt.IsZero() && st.kicked != st.endedAt {
		st.kicked = st.endedAt
		for i := range st.moons {
			st.moons[i].v += float32(orbitKick[i])
		}
	}
	rests := true
	for i := range st.moons {
		moon := orbitMoons[i]
		rx, ry := v.skyRing(moon.ring)
		towards := math.Atan2(float64(v.q.y-v.c.y)/ry, float64(v.q.x-v.c.x)/rx)
		target := orbitMoonTarget(moon.angle, towards, v.w)
		rests = st.moons[i].step(orbitMoonSp, target, k.dt) && rests
	}
	return !rests
}

// skyRing is the ellipse of sky ring i: how far across and up it reaches, in dp.
func (v *orbitView) skyRing(i int) (rx, ry float64) {
	ring := orbitSkyRings[i]
	rx = max(ring.share*float64(v.r.W)/2, ring.floor*float64(v.radius))
	return rx, rx * ring.flat
}
