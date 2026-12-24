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

// The picture of the work that the application runs as tasks, which no person chooses: the family of the task that it shows
// chooses it (families.go). The installations on their way have the conveyor (conveyor.go), which shows the installation that
// runs, or else the one that ended last, at the stage that vfox said it reached, with how far its download has come and how many
// wait; the other families have an orbit (orbit.go), a loom (loom.go), locks (locks.go) and a rhythm (rhythm.go), which show the
// task of their family that runs, or else the one that ended last, with its status, the last line of vfox and its error, and no
// stages. What moves moves while the picture is awake (kit.Awake, docs/en/dev/design-system.md#awake-on-touch): as it is shown, while
// the pointer is over it or the keyboard touches it, while something runs and for a tail after the last of that; at rest
// nothing is drawn again, and with less motion nothing moves.

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// Mode is a picture of the overview that shows work of one family (FamilyModes).
type Mode string

// The pictures, one for each family of work.
const (
	ModeConveyor Mode = "conveyor"
	ModeOrbit    Mode = "orbit"
	ModeLoom     Mode = "loom"
	ModeLocks    Mode = "locks"
	ModeRhythm   Mode = "rhythm"
)

// Modes are the pictures, in the order of the families that they show (scene.Families).
var Modes = [...]Mode{ModeConveyor, ModeOrbit, ModeLoom, ModeLocks, ModeRhythm}

// ParseMode is the mode of that name, or the conveyor where there is none.
func ParseMode(name string) Mode {
	for _, mode := range Modes {
		if string(mode) == name {
			return mode
		}
	}
	return ModeConveyor
}

// stageCount is how many stages an installation has: those of the stations of the
// conveyor and its end.
const stageCount = scene.StationDone + 1

// stageIcons are the icons of the stages.
var stageIcons = [stageCount]string{"search", "install", "verified", "unpack", "succeeded"}

const (
	// failedTime is how long a failure moves, and doneTime how long the
	// celebration of an installation that succeeded does.
	failedTime = binDelay + binTime
	doneTime   = confettiTime
	// labelRoom is the room in dp of a line of a picture, before its text scales
	// it.
	labelRoom = 18
)

// ActivitySpec describes the picture of the work that the application runs as tasks. What a picture of a family receives, and
// what it must not make up, is the contract of the pictures of the functions (docs/en/dev/design-system.md#the-pictures-of-the-functions):
//
//   - Pipeline holds the parcels of its family and no others: the one that runs, those that wait, the oldest first, and the three
//     latest that ended, the newest first (scene.Pipeline.Of). Each parcel says what it does (Operation, with Sdk and Version, and
//     Target for a migration), where it runs (Environment), how it stands (Status), the last line of vfox (Line) and what it said
//     of a failure (Error). The parcel that is shown is Pipeline.Shown: the one that runs, or else the one that ended last.
//   - Title names a parcel in the words of the tasks ("Use go@1.24"), and Status says how a task stands in them.
//   - Only the family of the installations has stages (Words, scene.Parcel.Station) and a download that comes along
//     (Parcel.Progress). vfox says no more than a line or two of the others at their end, and a picture of them shows no stage and
//     no progress that it was not told: it moves while the task runs, and shows what became of it.
type ActivitySpec struct {
	// ID identifies the picture among its siblings between builds.
	ID string
	// Family is the family of the work that the picture shows (scene.Choose says it with Pipeline), which chooses the picture
	// (FamilyModes): the picture of another family is another picture, which remembers nothing of the one before. The conveyor,
	// which is that of the installations, where it is none.
	Family scene.Family
	// Mode is the picture, where it is not that of Family: the tests and the harness say it, the hosts leave it out.
	Mode Mode
	// Pipeline is the parcels of Family, which the picture shows.
	Pipeline scene.Pipeline
	// Words name the stages of an installation, and write how far a download has come.
	Words StageWords
	// Title names a parcel of the picture in the words of the tasks, such as "Use go@1.24" or "Move installed versions to
	// /data/sdks" (the titles of the list of the tasks); nil says nothing.
	Title func(scene.Parcel) string
	// Status says how a task stands, in the words of the tasks.
	Status StatusWords
	// Queued says how many tasks wait.
	Queued func(int) string
	// Shelf names where the versions that are installed are.
	Shelf string
	// Description names the picture for assistive technology (Says).
	Description string
	// OnClick runs when the picture is clicked.
	OnClick func()
	// Height is the height of the picture in dp; 300 by default, and 260 where it
	// is narrow.
	Height float32
	// Sideways turns the conveyor sideways only, as a finger drags it, so that a
	// swipe up or down on it scrolls what holds it.
	Sideways bool
	// Tail is how long the picture keeps moving after the last touch, with its energy easing to zero (kit.Awake): kit.DesktopTail
	// by default, and kit.PhoneTail on the phone.
	Tail time.Duration
}

// ActivityValue is what Activity takes: an ActivitySpec, which it reads once, or a function giving one, which it follows.
type ActivityValue interface {
	ActivitySpec | func() ActivitySpec
}

// activityState is what the picture remembers of the installations that it showed.
type activityState struct {
	task    int
	station int
	status  string
	// since is when the parcel reached its station, and ended when its task
	// ended; zero for what happened before the picture was first drawn, whose
	// motion is over.
	since, ended time.Time
	seen         bool
	// line and progress are what vfox said last, whose changes the rhythm shows
	// as notes.
	line     string
	progress float64
	notes    []note
	// next says that another parcel took the place of the one that was shown, which starts at the queue, closed and
	// empty, as the picture next paints.
	next bool
}

// shownParcel is what the picture follows of the parcel that it shows, which it remembers as it changes.
type shownParcel struct {
	has           bool
	task, station int
	status, line  string
	progress      float64
	active        bool
}

// shownOf is what the picture follows of the parcel that pipeline shows.
func shownOf(pipeline scene.Pipeline) shownParcel {
	parcel, has := pipeline.Shown()
	if !has {
		return shownParcel{station: scene.StationResolve}
	}
	return shownParcel{
		has: true, task: parcel.Task, station: parcel.Station(), status: parcel.Status, line: parcel.Line,
		progress: progressOf(parcel), active: parcel.Active(),
	}
}

// note remembers what changed of the parcel that the picture shows, at now.
func (m *activityState) note(shown shownParcel, now time.Time) {
	if shown.has && (shown.task != m.task || !m.seen) {
		next := m.seen
		*m = activityState{task: shown.task, station: shown.station, status: shown.status, seen: true,
			line: shown.line, progress: shown.progress, next: next}
		if next {
			m.since = now
		}
	}
	if shown.station != m.station {
		m.station, m.since = shown.station, now
	}
	if shown.status != m.status {
		m.status = shown.status
		if !shown.active {
			m.ended = now
		}
	}
	if shown.has && shown.active && (shown.line != m.line || shown.progress != m.progress) {
		m.line, m.progress = shown.line, shown.progress
		m.notes = addNote(m.notes, note{lane: shown.station, born: now})
	}
}

// frame is what one painting of the picture draws: the installation, the places
// on their springs and the time.
type frame struct {
	spec                             ActivitySpec
	parcel                           scene.Parcel
	has                              bool
	station                          int
	failed, done, cancelled, running bool
	// The springs: how far the download has come, how far the parcel failed, the
	// station it is at, and for each stage whether it runs, is over or failed.
	fill, errored, at float32
	on, over, bad     [stageCount]float32
	// Those of the conveyor.
	x, lid, gone, tile, yaw float32
	// text scales the text of the picture.
	text float32
	// since and ended are the moments of the state; still stops what moves with
	// the time.
	since, ended time.Time
	still        bool
	notes        []note
	// energy, phase and awake are what the clock of the picture says (kit.Awake, docs/en/dev/design-system.md#awake-on-touch):
	// how awake the picture is, from 0, at rest, to 1, while it is touched or something runs; the clock of what moves by itself,
	// in seconds, which advances as fast as the energy says and so slows to a stop as the picture settles; and whether the
	// picture asks for another frame. What moves by itself, such as a wave, a wheel that turns or a boat that sways, moves by
	// the phase and by as much as the energy lets it: sin(phase·rate)·amplitude·energy, which comes to rest at its middle.
	energy float32
	phase  float64
	awake  bool
	// wake is the clock itself, which the frame asks for the next frame of the picture with.
	wake *kit.Awake
}

// Activity is the picture of the work that the application runs as tasks: the conveyor of the installations, which turns when it
// is dragged, or the picture of another family (FamilyModes). It follows spec, given as a function: the work of another family
// is another picture, which remembers nothing of the one before and comes in on its own entrance, rising into the place of the
// one that went (at once with less motion), and the work of the same family stays in the picture that shows it.
func Activity[A ActivityValue](k kit.Ctx, spec A) ui.Element {
	get := valueOf[ActivitySpec](spec)
	follows := isFunc[ActivitySpec](spec)
	holder := ui.Column().Style(style.Width(style.Fill))
	return holder.Children(func() {
		if !follows {
			activity(k, get, get().mode(), false)
			return
		}
		shown := false
		ui.DynamicOn(func() Mode { return get().mode() }, func(mode Mode) {
			came := shown
			shown = true
			// What is as large as a picture rises as it comes and does not fade: a fade makes a layer as large as the picture
			// (docs/en/dev/design-system.md#motion). The picture that the page is made with is in place from the first frame.
			room := ui.Column().Style(style.Width(style.Fill))
			if theme := ui.Untrack(k.Theme); came && !theme.Still(ui.Untrack(ui.Current().Preferences).ReduceMotion) {
				rise := ui.NewAnimated(pictureRise, theme.Motion.DefaultSpatial.RiseAnim())
				room.Style(ui.LivePose(func() style.Transform { return style.Transform{Y: rise.Get()} }))
				// It sets off in the frame after the one that shows it where it starts.
				ui.OnFrame(func(ui.Frame) bool {
					rise.Set(0)
					return false
				})
			}
			room.Children(func() { activity(k, get, mode, true) })
		})
	})
}

// activity is the picture of the work of mode, which spec says, and follows where follows is set.
func activity(k kit.Ctx, spec func() ActivitySpec, mode Mode, follows bool) {
	c := ui.Current()
	first := ui.Untrack(spec)
	el := canvas(k).Style(style.Width(style.Fill)).Focusable().FocusRing(false).Label(func() string { return spec().Description })
	if first.ID != "" {
		// Each mode has its own element, so that what one remembers is no other's.
		el.Key(first.ID + " " + string(mode))
	}
	var (
		memory activityState
		moving springs
		t      turn
	)
	// The picture is awake on touch: the clock gives it its energy and its phase, and it asks for frames while it is awake. What
	// touches it touches the clock, and the picture is paused while the window is hidden or is not in use. What the pictures of the
	// modes do as they appear (the parcels that come in, the notes that fall on, the stars that come out) goes by their age, and takes
	// as long as the longest entrance there is: they name it, where a region that says nothing has kit.EntranceDefault. What they
	// do after a touch (the light that the pointer cast, the ring that a press sent out) settles by itself, which takes the tail of
	// the clock: only what touches them in the first frames is the window arriving, and any touch after that has the tail follow.
	wake := k.NewAwake(kit.AwakeSpec{Tail: first.Tail, Entrance: kit.EntranceBurst, Arrival: kit.EntranceArrival})
	touched := &touch{el: el, wake: wake, now: c.Now}
	touched.attach()
	touched.follow(c)
	// Where the pointer is and what it does tells the picture of the mode, which draws it leaning to the pointer, lighting what
	// the pointer touches and answering a press: the events of the element, which the clock of the picture is woken by.
	switch mode {
	case ModeConveyor:
		watchPointer(el, wake, c.Now)
	case ModeOrbit:
		trackOrbit(el, wake)
	case ModeLoom:
		watchLoom(el, wake, c.Now)
	case ModeLocks:
		watchLocks(el, wake, c.Now)
	case ModeRhythm:
		watchRhythm(el, wake)
	}
	conveyor := mode == ModeConveyor
	grabbing := ui.NewSignal(false)
	el.Style(style.Cursor(func() style.CursorShape {
		switch {
		case conveyor && grabbing.Get():
			return style.CursorGrabbing
		case conveyor:
			return style.CursorGrab
		case spec().OnClick != nil:
			return style.CursorPointer
		}
		return 0
	}))
	// What the picture remembers changes as the parcel that it shows does, at the time of the change, which touches the picture.
	remember := func(shown, _ shownParcel) {
		now := c.Now()
		memory.note(shown, now)
		wake.Poke(kit.TouchState, now)
		el.Repaint()
	}
	if follows {
		ui.Watch(func() shownParcel { return shownOf(spec().Pipeline) }, remember)
	} else {
		remember(shownOf(first.Pipeline), shownParcel{})
	}
	if conveyor {
		t.attach(el, turnLimits{yaw: yawRange}, first.Sideways, c.Now, func() {
			grabbing.Set(t.grabbed())
			el.Repaint()
		})
	}
	el.OnClick(func() {
		click := ui.Untrack(spec).OnClick
		if turned := conveyor && !t.takesClick(c.Now()); click == nil || turned {
			return
		}
		click()
	})
	// A change of the spec, of the desktop's wish for less motion or of the focus paints the picture again.
	ui.Effect(func() {
		if follows {
			spec()
		}
		c.Preferences()
		el.Repaint()
	})
	height := func() float32 {
		if h := spec().Height; h != 0 {
			return h
		}
		if c.Size().Get().Width < narrowPicture {
			return 260
		}
		return 300
	}
	el.Style(style.Height(height))
	present(k, el, func() string { return spec().Description }, first.OnClick != nil, func(p *ui.Painter, r ui.Rect) {
		s := ui.Untrack(spec)
		s.Mode = mode
		theme := ui.Untrack(k.Theme)
		now := p.Now()
		still := theme.Still(p.ReduceMotion())
		moving.begin(now, still)
		if memory.next {
			// Another parcel starts at the queue, closed and empty, rather than where
			// the one before it ended.
			memory.next = false
			moving.jump("x", float32(queueX))
			for _, key := range []string{"fill", "lid", "gone", "errored", "tile", "at"} {
				moving.jump(key, 0)
			}
		}
		parcel, has := s.Pipeline.Shown()
		station := scene.StationResolve
		if has {
			station = parcel.Station()
		}
		f := &frame{
			spec: s, parcel: parcel, has: has, station: station, since: memory.since, ended: memory.ended, still: still,
			text: min(max(theme.TextScale, 1), textLimit), notes: memory.notes, wake: wake,
			failed:    has && parcel.Status == scene.StatusFailed,
			done:      has && parcel.Status == scene.StatusSucceeded,
			cancelled: has && parcel.Status == scene.StatusCancelled,
			running:   has && parcel.Status == scene.StatusRunning,
		}
		// An installation that runs holds the picture awake, at full energy, until it ends; the tail of the picture begins then.
		wake.Hold(kit.TouchState, f.running, now)
		pulse := wake.Advance(now, still)
		f.energy, f.phase, f.awake = pulse.Energy, pulse.Phase, pulse.Awake
		progress := float32(0)
		switch {
		case !has:
		case station > scene.StationDownload && !f.failed:
			progress = 1
		case parcel.Progress != nil:
			progress = float32(*parcel.Progress)
		}
		motion := &theme.Motion
		f.fill = moving.to("fill", progress, motion.DefaultEffects)
		f.errored = moving.to("errored", kit.Flag(f.failed), motion.DefaultEffects)
		f.at = moving.to("at", float32(station), motion.SlowSpatial)
		for i := range stageCount {
			key := string(rune('0' + i))
			running := f.running && i == station
			f.on[i] = moving.to("on"+key, kit.Flag(running), motion.FastSpatial)
			f.over[i] = moving.to("over"+key, kit.Flag(has && (f.done || i < station)), motion.FastSpatial)
			f.bad[i] = moving.to("bad"+key, kit.Flag(f.failed && i == min(station, scene.StationUnpack)), motion.FastSpatial)
		}
		if conveyor {
			target := queueX
			switch {
			case has && f.done:
				target = stationX[3]
			case has:
				target = stationX[min(station, 3)]
			}
			f.x = moving.to("x", float32(target), motion.SlowSpatial)
			f.lid = moving.to("lid", kit.Flag(station >= scene.StationUnpack && !f.failed), motion.DefaultSpatial)
			f.gone = moving.to("gone", kit.Flag(f.done), motion.DefaultSpatial)
			f.tile = moving.to("tile", kit.Flag(f.done), motion.FastSpatial)
			f.yaw, _ = t.angles(&moving, motion.DefaultSpatial)
		}
		f.draw(p, r, theme)
		if moving.moving {
			p.RepaintNext()
		}
	})
}

// progressOf is how far the download of a parcel has come, or -1 before vfox
// said.
func progressOf(p scene.Parcel) float64 {
	if p.Progress == nil {
		return -1
	}
	return *p.Progress
}

// painting is what the modes draw with: the frame, the painter, the theme and the time.
type painting struct {
	f     *frame
	p     *ui.Painter
	r     ui.Rect
	theme *kit.Theme
	cs    *kit.Palette
	now   time.Time
	// spin is the clock of what moves by itself, in seconds: the phase of the clock of the picture (frame.phase), which advances
	// as fast as the picture is awake, so that a wheel slows to a stop as the picture settles. What swings by it swings as far as
	// the energy lets it (frame.energy).
	spin float64
}

func (f *frame) draw(p *ui.Painter, r ui.Rect, theme *kit.Theme) {
	now := p.Now()
	s := &painting{f: f, p: p, r: r, theme: theme, cs: &theme.Colors, now: now, spin: f.phase}
	p.Clip(r, kit.CornerExtraLarge, func() {
		p.Fill(r, s.cs.SurfaceContainerLow, 0)
		switch f.spec.Mode {
		case ModeOrbit:
			s.orbit()
		case ModeLoom:
			s.loom()
		case ModeLocks:
			s.locks()
		case ModeRhythm:
			s.rhythm()
		default:
			s.conveyor()
		}
	})
	// The picture asks for the next frame while its clock is awake, and while something that ends by itself still moves.
	if !f.still && (f.awake || s.moving()) {
		f.wake.Ask(p)
	}
}

// moving reports whether something moves with the time of its own: the motions that end by themselves, such as the notes of the
// rhythm that still fall, the shake of a failure and the confetti of a success. What runs, and what the pointer touches, is the
// clock's (kit.Awake): it holds the picture awake, and its frames are asked for with those of the tail.
func (s *painting) moving() bool {
	f := s.f
	if f.spec.Mode == ModeRhythm && slices.ContainsFunc(f.notes, func(n note) bool { return s.now.Sub(n.born) < noteFall+noteBurst }) {
		return true
	}
	if f.failed && elapsed(s.now, f.ended) < failedTime {
		return true
	}
	return f.done && elapsed(s.now, f.ended) < doneTime
}

// stageColours are the colours of the sign of stage i, as the stations of the
// conveyor have them.
func (s *painting) stageColours(i int) (background, foreground style.Color) {
	cs, f := s.cs, s.f
	on, over, bad := f.on[i], f.over[i], f.bad[i]
	background = mix(mix(mix(cs.SurfaceContainerHighest, cs.Primary, on), cs.TertiaryContainer, over), cs.ErrorContainer, bad)
	foreground = mix(mix(mix(cs.OnSurfaceVariant, cs.OnPrimary, on), cs.OnTertiaryContainer, over), cs.OnErrorContainer, bad)
	return background, foreground
}

// stageIcon is the icon of the sign of stage i: that of the stage, a check once it
// is over and an error where it failed.
func (s *painting) stageIcon(i int) string {
	switch {
	case s.f.bad[i] > 0.5:
		return "error"
	case s.f.over[i] > 0.5:
		return "check"
	}
	return stageIcons[i]
}

// text writes text at (x, y), aligned by align (0 starts there, 0.5 is centred, 1
// ends there), within the picture, cut to its width.
func (s *painting) text(text string, x, y, size float32, weight int, col style.Color, align float32) {
	s.textWithin(text, x, y, size, weight, col, align, s.r.X+8, s.r.X+s.r.W-8)
}

// textWithin is text kept between left and right, such as beside the chip of the
// installations that wait.
func (s *painting) textWithin(text string, x, y, size float32, weight int, col style.Color, align, left, right float32) {
	span := ui.Span{Text: text, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(size*s.f.text), style.FontWeight(style.Weight(weight)))}
	w, h := measure(s.p, span)
	for w > right-left && len([]rune(span.Text)) > 4 {
		span.Text = shorten(text, len([]rune(span.Text))-2)
		w, h = measure(s.p, span)
	}
	x = max(min(x-w*align, right-w), left)
	write(s.p, span, x, y-h/2, col)
}

// queuedChip is what the chip of the installations that wait says, and its size;
// none without any.
func (s *painting) queuedChip() (span ui.Span, size, text ui.Rect, ok bool) {
	n := len(s.f.spec.Pipeline.Queue)
	if n == 0 || s.f.spec.Queued == nil {
		return span, size, text, false
	}
	span = ui.Span{Text: s.f.spec.Queued(n), Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(11*s.f.text), style.FontWeight(600))}
	w, h := measure(s.p, span)
	return span, ui.Rect{W: w + 18*s.f.text, H: max(h, 23*s.f.text)}, ui.Rect{W: w, H: h}, true
}

// beside is where text beside the chip of the installations that wait, which
// ends at x, has to end: before it, or at x without a chip.
func (s *painting) beside(x float32) float32 {
	if _, size, _, ok := s.queuedChip(); ok {
		return x - size.W - 8
	}
	return x
}

// queued writes how many installations wait, in a chip that ends at x.
func (s *painting) queued(x, y float32) {
	span, size, text, ok := s.queuedChip()
	if !ok {
		return
	}
	box := ui.Rect{X: x - size.W, Y: y - size.H/2, W: size.W, H: size.H}
	s.p.Fill(box, s.cs.SurfaceContainerHigh, size.H/2)
	write(s.p, span, box.X+(size.W-text.W)/2, y-text.H/2, s.cs.OnSurfaceVariant)
}

// grownAvatar is avatar with its shape grown by k and its initial as at size: an
// initial that grows and shrinks, as in every frame of a ring of those that wait,
// would be a font of its own at every size (see atlas.node).
func (s *painting) grownAvatar(sdk string, c point, size, k float32, turned float64, alpha float32) {
	// Text of no opacity at all would take the colour of the theme instead.
	if size < 1 || alpha < 0.02 {
		return
	}
	background, foreground := kit.AvatarColorsIn(s.cs, sdk)
	scaled(s.p, c, k, func() { shapeAt(s.p, kit.DecorativeShape(sdk).Cubics, c.x, c.y, size, turned, background.Alpha(alpha)) })
	label(s.p, kit.Initial(sdk), c.x, c.y, size*(kit.InitialScale(sdk)+0.03), 800, foreground.Alpha(alpha))
}

// burst throws shapes from c as an installation succeeds, as confetti does.
func (s *painting) burst(c point, reach float32) {
	f := s.f
	since := elapsed(s.now, f.ended)
	if f.still || !f.done || since >= confettiTime {
		return
	}
	cs, p := s.cs, s.p
	t := float64(since) / float64(time.Second)
	colours := []style.Color{cs.Primary, cs.PrimaryFixedDim, cs.Tertiary, cs.Secondary, cs.TertiaryContainer}
	outlines := [][]shapes.Cubic{shapes.ShapeCookie9.Cubics, shapes.ShapeClover4.Cubics, shapes.ShapeSunny.Cubics}
	random := seeded(f.parcel.Task)
	for i := range 18 {
		angle, speed := random()*math.Pi*2, 0.5+random()*0.7
		d := float64(reach) * speed * (1 - math.Pow(1-min(t/0.9, 1), 3))
		x := c.x + float32(math.Cos(angle)*d)
		y := c.y + float32(math.Sin(angle)*d+float64(reach)*0.35*t*t)
		size := float32(6 + random()*7)
		alpha := float32(clamp01((1.5 - t) * 1.6))
		shapeAt(p, outlines[i%len(outlines)], x, y, size, t*5+angle, colours[i%len(colours)].Alpha(alpha))
	}
}

// seeded is a small generator of numbers from 0 to 1, the same for a task in
// every frame.
func seeded(task int) func() float64 {
	seed := int64(task)*7919 + 7
	return func() float64 {
		seed = (seed*1103515245 + 12345) & (1<<31 - 1)
		return float64(seed) / (1 << 31)
	}
}
