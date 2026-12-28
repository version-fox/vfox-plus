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

// The map of an environment as a landscape: the plugins are springs at the back,
// the versions that are used pools on the way, and the projects and the global
// versions islands at the front, joined by the rivers of river.go. A missing
// version is a dry bed, and a version that installs fills its bed as far as it
// has come. The water flows in as the map appears and while the pointer or the
// keyboard is on it; otherwise it rests, as everything on an idle page does. The
// map turns when it is dragged, keeps turning for a moment when it is let go,
// lights what a node is linked to while the pointer or the keyboard is on it, and
// opens what is pressed. The arrows of the keyboard move between the nodes, and
// Enter opens one. A crowded map merges its versions into its plugins (see
// crowd.go).

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

const (
	// The land is half as wide and half as deep as this, narrower in a narrow
	// window.
	landHalfW   = 3.8
	landNarrowW = 2.75
	landHalfD   = 2.75
	// The nodes stay within this share of the land across, and the rows of a band
	// stand apart by bandRows times their Z; wander moves each node a little off
	// its band, so that the land does not look ruled.
	nodeSpread = 0.8
	bandRows   = 0.72
	wander     = 0.12
	// nodeSize is the width of a node in dp, and atlasMargin the room over and
	// under the land.
	nodeSize    = 30
	atlasMargin = 16

	// The map starts facing straight on.
	atlasYaw   = 0
	atlasPitch = 0.62
	// How far the view turns each way from where it starts, and how low and high
	// it is seen from; a narrow window looks down more, as it is taller than wide.
	atlasYawRange  = 0.9
	atlasPitchLow  = 0.36
	atlasPitchHigh = 1.08
	narrowPitch    = 0.14
	// atlasCaption is the size of a name, and atlasRuneWidth the width of a
	// character of it, before the text of the interface scales them.
	atlasCaption    = 11
	atlasRuneWidth  = 6.4
	atlasLabelRunes = 16
	// The names and the pills have the weight of the labels of the type scale of
	// the interface, and the initials of the plugins are set as those of its
	// avatars: every other size and weight is a font of its own, whose metrics
	// and glyphs stay in memory (docs/en/dev/memory.md#motion-and-memory).
	captionWeight = 500
	pillWeight    = 500
	initialWeight = 700
	// pillPadding is the room of a pill of a version beyond its text, and
	// nameGap the room between two names.
	pillPadding = 18
	nameGap     = 2

	// arrival is how long the water takes to flow in once the map appears, which is the entrance of its clock, the longest that a
	// clock has (kit.EntranceBurst): the window draws its last frame for it 1.7 s after the page was shown at the latest, before the
	// application unmaps the pages of its files (docs/en/dev/memory.md#ambient-motion-and-the-memory).
	arrival = 1400 * time.Millisecond
	// flowRate is how many frames a second the map draws while its water flows.
	flowRate = 24
)

var (
	// bandZ is how far back the band of each layer lies.
	bandZ = [...]float64{scene.LayerProjects: -1.72, scene.LayerVersions: -0.05, scene.LayerPlugins: 1.72}
	// nodeRise is how far over the ground the nodes of a kind stand.
	nodeRise = map[scene.NodeKind]float64{
		scene.KindGlobal: 0.36, scene.KindProject: 0.34, scene.KindVersion: 0.18, scene.KindPlugin: 0.42,
	}
)

// AtlasSpec describes a map.
type AtlasSpec struct {
	// ID identifies the picture among its siblings between builds.
	ID string
	// Map is what the picture shows.
	Map scene.Map
	// Bands name the bands from the front: projects, versions and plugins.
	Bands [3]string
	// Global names the node of the versions that new shells use.
	Global string
	// Description names the picture for assistive technology, and Describe a
	// node of it.
	Description string
	Describe    func(scene.Node) string
	// OnOpen opens what a node stands for.
	OnOpen func(scene.Node)
	// Height is the height of the picture in dp; 380 by default, and 320 where
	// it is narrow.
	Height float32
	// Sideways turns the picture sideways only, as a finger drags it, so that a
	// swipe up or down on it scrolls what holds it.
	Sideways bool
	// Tail is how long the water keeps flowing after the last touch, slowing down (kit.Awake): kit.DesktopTail by default, and
	// kit.PhoneTail on the phone.
	Tail time.Duration
}

// painted is told each time a map paints, which the tests count.
var painted = func() {}

// AtlasValue is what Atlas takes: an AtlasSpec, which it reads once, or a function giving one, which it follows.
type AtlasValue interface {
	AtlasSpec | func() AtlasSpec
}

// atlasState is what a map remembers as it is shown.
type atlasState struct {
	turn turn
	// selected is the node that the keyboard is on, as the map last painted it.
	selected string
	// byKeys is whether an arrow moved it since the pointer last pressed the map,
	// which shows it even where the pointer gave the map the focus.
	byKeys bool
	// lifted is where a pointer that pressed the map let it go, which the click that
	// follows opens, and liftedAt when; nil otherwise.
	lifted   *ui.Point
	liftedAt time.Time
	// pointer is where the pointer is over the map, while over says that it is, and pressed whether it presses it.
	pointer       ui.Point
	over, pressed bool
	// wake is the clock of the map (kit.Awake): its water flows while the map is awake, which is as it appears, while the pointer
	// is over it, as the keyboard touches it, as it changes and while an installation fills a bed, and for a tail after that.
	wake *kit.Awake
	// keyed and changed say that the keyboard touched the map and that the map changed since it was last painted, which its
	// painting tells the clock (the water of a crowded map on the processor does not flow for them: see tick).
	keyed, changed bool
	// life is the small detail of the map (atlas_life.go), which it keeps between its frames.
	life *lifeState
	// pressedAt is where a press just came, in the window, until the map paints it: it sends a ring out (see begin).
	pressedAt *ui.Point
}

// shownMap is the map as a picture shows it: the spec, with the versions of a crowded map merged into its plugins, where
// its nodes stand on a crowded map, whether the window is narrow, and the scale of its text.
type shownMap struct {
	spec   AtlasSpec
	crowd  *arrangement
	narrow bool
	text   float32
}

// look is how a node shows: how far it grew as the one that is pointed at, and
// how far it faded as one that is not linked to it.
type look struct{ grow, fade float32 }

// atlas is what one painting of the map draws.
type atlas struct {
	spec       AtlasSpec
	nodes      map[string]scene.Node
	looks      map[string]look
	yaw, pitch float32
	// narrow is whether the window is narrow.
	narrow bool
	// lit is the node that is pointed at, or that the keyboard is on, and
	// lineage the nodes that it is linked to.
	lit     string
	lineage map[string]bool
	// ring is the node that has the ring of the keyboard focus.
	ring string
	// watched is whether the pointer is over the map, or presses it.
	watched bool
	still   bool
	// text scales the text of the picture.
	text float32
	// reveal is how far the water has flowed in as the map appeared, from 0 to 1,
	// flow the clock of the water in seconds (the phase of the clock of the map, which slows to a stop as the map settles), and
	// flowing whether it moves.
	reveal  float32
	flow    float64
	flowing bool
	// energy is how awake the map is, from 0 to 1 (the energy of its clock, which eases to 0 across the tail), which the small
	// detail of the map moves by (atlas_life.go); 0 at rest and with less motion.
	energy float32
	// moving is the springs of the map, which what leans, glows or pops moves on, and drawn the rivers as they were drawn last in
	// this painting, whose water the lanterns and glints are on.
	moving *springs
	drawn  []stream
	// calm is whether the water moves only as the map appears and where an
	// installation fills its bed: the map of every plugin on the processor, which has no light of the pointer, no lean, no ring and no
	// cloud either (atlas_life.go).
	calm bool
	// turning is whether the map is being turned (turn.turning), and light whether
	// it is drawn with fewer turned shapes for that: on the processor, where every
	// shape that is turned costs many times as much as one that stands (see
	// river.go), the frames of a map that turns have to come as fast as the pointer
	// moves. The contour lines of the land, the current of the rivers, the dashes and
	// cracks of the dry beds and the reeds are left out, the rivers that rest are
	// strings of discs in place of bars, and the pools are polygons in rows, until it
	// comes to rest.
	turning, light bool
	memory         *atlasState
	// crowd is where the nodes of a crowded map stand; nil for a map that is not.
	crowd *arrangement
}

// Atlas is the map of an environment, which turns when it is dragged, and whose nodes the pointer and the keyboard open.
// It follows spec, given as a function.
func Atlas[A AtlasValue](k kit.Ctx, spec A) ui.Element {
	get := valueOf[AtlasSpec](spec)
	c := ui.Current()
	first := ui.Untrack(get)
	el := canvas(k).Style(style.Width(style.Fill)).Focusable().FocusRing(false)
	if first.ID != "" {
		el.Key(first.ID)
	}
	var (
		memory = atlasState{turn: turn{pitch: atlasPitch}, wake: k.NewAwake(kit.AwakeSpec{Tail: first.Tail, Entrance: arrival, Rate: flowRate}), life: newLife()}
		moving springs
		// last is the map as it painted last, whose view the pointer points at.
		last *atlas
	)
	// The map is paused while its window is hidden or is not the one in use.
	(&touch{el: el, wake: memory.wake, now: c.Now}).follow(c)
	window, size := c.Size(), el.Size()
	shown := ui.NewMemoFunc(func() shownMap {
		s := get()
		narrow := window.Get().Width < narrowPicture
		// The picture is as wide as the layout made it, or, before it did, as the
		// window without the room around it.
		wide := size.Get().Width
		if wide <= 0 {
			wide = window.Get().Width - 32
		}
		text := textScale(k)
		crowd := s.crowd(narrow, wide, text)
		return shownMap{spec: s, crowd: crowd, narrow: narrow, text: text}
	}, nil)
	el.Style(style.Height(func() float32 {
		m := shown.Get()
		switch {
		case m.spec.Height != 0:
			return m.spec.Height
		case m.crowd != nil:
			return m.crowd.height
		case m.narrow:
			return 320
		}
		return 380
	}))
	// The node that the keyboard is on: the one that the arrows chose, or the first one.
	selected := ui.NewSignal("")
	current := ui.NewMemo(func() string {
		nodes := shown.Get().spec.Map.Nodes
		id := selected.Get()
		if len(nodes) == 0 || slices.ContainsFunc(nodes, func(n scene.Node) bool { return n.ID == id }) {
			return id
		}
		return nodes[0].ID
	})
	nodeOf := func(id string) (scene.Node, bool) {
		for _, n := range ui.Untrack(shown.Get).spec.Map.Nodes {
			if n.ID == id {
				return n, true
			}
		}
		return scene.Node{}, false
	}
	open := func(id string) {
		if node, ok := nodeOf(id); ok {
			if opens := ui.Untrack(get).OnOpen; opens != nil {
				opens(node)
			}
		}
	}
	// The cursor grabs the map, and points at a node that the pointer is on, while it does not press.
	grabbing, onNode := ui.NewSignal(false), ui.NewSignal(false)
	el.Style(style.Cursor(func() style.CursorShape {
		switch {
		case grabbing.Get():
			return style.CursorGrabbing
		case onNode.Get():
			return style.CursorPointer
		}
		return style.CursorGrab
	}))
	under := func(at ui.Point) string {
		if last == nil {
			return ""
		}
		box := el.LayoutBounds()
		return last.nodeAt(at.X, at.Y, ui.Rect{W: box.W, H: box.H})
	}
	pointed := func() {
		onNode.Set(memory.over && !memory.pressed && under(memory.pointer) != "")
		el.Repaint()
	}
	limits := turnLimits{yaw: atlasYawRange, low: atlasPitchLow, high: atlasPitchHigh}
	memory.turn.attach(el, limits, first.Sideways, c.Now, func() {
		grabbing.Set(memory.turn.grabbed())
		el.Repaint()
	})
	el.OnPointer(func(ev ui.PointerEvent) {
		memory.pointer = ui.Point{X: ev.X, Y: ev.Y}
		switch ev.Kind {
		case ui.PointerPress:
			memory.pressed, memory.byKeys, memory.lifted = true, false, nil
			// A press sends a ring out over the water, which takes a few frames to spread: it wakes the map for a moment, as a touch
			// does, but not a crowded map on the processor, whose frames cost more than a tail is worth (see tick).
			if last == nil || last.crowd == nil || !last.calm {
				memory.pressedAt = &ui.Point{X: ev.X, Y: ev.Y}
				memory.wake.Poke(kit.TouchPointer, c.Now())
			}
		case ui.PointerRelease:
			memory.pressed = false
			if ev.Button == 0 {
				// The click that follows opens the node where the pointer let go: the pointer of a finger leaves as it
				// lifts, and the map has none over it then.
				memory.lifted, memory.liftedAt = &ui.Point{X: ev.X, Y: ev.Y}, c.Now()
			}
		case ui.PointerCancel:
			memory.pressed, memory.lifted = false, nil
		}
		pointed()
	})
	el.OnPointerMove(func(x, y float32) {
		memory.pointer, memory.over = ui.Point{X: x, Y: y}, true
		pointed()
	})
	el.OnHover(func(in bool) {
		memory.over = in
		pointed()
	})
	// The arrows move the node of the keyboard (move).
	for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown} {
		el.OnShortcut(0, key, func() {
			if last == nil {
				return
			}
			memory.selected = ui.Untrack(current.Get)
			last.move(key == ui.KeyLeft, key == ui.KeyRight, key == ui.KeyUp, key == ui.KeyDown, &memory)
			memory.byKeys, memory.keyed = true, true
			selected.Set(memory.selected)
			el.Repaint()
		})
	}
	// The keyboard that comes to the map touches it, as the arrows that move on it do.
	el.OnFocus(func(in bool) {
		if in {
			memory.keyed = true
			el.Repaint()
		}
	})
	// A change of the map is a change of state, which touches it.
	if isFunc[AtlasSpec](spec) {
		ui.Effect(func() {
			get()
			memory.changed = true
			el.Repaint()
		})
	}
	// A click opens the node where the pointer let go, and Enter, Space and assistive technology, which point at
	// nothing, the node of the keyboard. A press that turned the map opens nothing.
	el.OnClick(func() {
		lifted, liftedAt := memory.lifted, memory.liftedAt
		memory.lifted = nil
		if !memory.turn.takesClick(c.Now()) {
			return
		}
		if lifted != nil && c.Now().Sub(liftedAt) < clickAfterRelease {
			open(under(*lifted))
			return
		}
		open(ui.Untrack(current.Get))
	})
	el.Label(func() string {
		s := shown.Get().spec
		label := s.Description
		if node, ok := nodeOf(current.Get()); ok && s.Describe != nil && el.Focused() {
			label += ", " + s.Describe(node)
		}
		return label
	})
	// A change of the map, of the node of the keyboard, of the desktop's wish for less motion or of the focus paints the
	// map again.
	ui.Effect(func() {
		shown.Get()
		current.Get()
		c.Preferences()
		el.Focused()
		el.FocusVisible()
		el.Repaint()
	})
	present(k, el, func() string { return shown.Get().spec.Description }, true, func(p *ui.Painter, r ui.Rect) {
		painted()
		m := ui.Untrack(shown.Get)
		theme := ui.Untrack(k.Theme)
		still := theme.Still(p.ReduceMotion())
		moving.begin(p.Now(), still)
		a := &atlas{
			spec: m.spec, nodes: make(map[string]scene.Node, len(m.spec.Map.Nodes)), narrow: m.narrow, crowd: m.crowd,
			still: still, text: m.text, memory: &memory, moving: &moving,
		}
		for _, n := range m.spec.Map.Nodes {
			a.nodes[n.ID] = n
		}
		a.yaw, a.pitch = memory.turn.angles(&moving, theme.Motion.DefaultSpatial)
		a.turning = memory.turn.turning(a.yaw, a.pitch)
		memory.selected = ui.Untrack(current.Get)
		if memory.over {
			a.lit = a.nodeAt(memory.pointer.X, memory.pointer.Y, ui.Rect{W: r.W, H: r.H})
		}
		keys := ui.Untrack(el.FocusVisible) || ui.Untrack(el.Focused) && memory.byKeys
		if keys {
			a.ring = memory.selected
			if a.lit == "" || memory.byKeys {
				a.lit = memory.selected
			}
		}
		a.watched = memory.over || memory.pressed
		a.lineage = a.lineageOf(a.lit)
		a.looks = make(map[string]look, len(m.spec.Map.Nodes))
		for _, n := range m.spec.Map.Nodes {
			a.looks[n.ID] = look{
				grow: moving.to("grow "+n.ID, kit.Flag(n.ID == a.lit), theme.Motion.FastSpatial),
				fade: moving.to("fade "+n.ID, kit.Flag(a.lit != "" && !a.lineage[n.ID]), theme.Motion.DefaultEffects),
			}
		}
		last = a
		a.draw(p, r, &theme.Colors)
		if moving.moving {
			p.RepaintNext()
		}
	})
	return el
}

// crowd merges the versions of a crowded map into its plugins and places its
// nodes in a picture wide dp wide (see crowd.go); it answers nil for a map that is
// not crowded, which stays as it is.
func (s *AtlasSpec) crowd(narrow bool, wide, text float32) *arrangement {
	if !s.Map.Crowded(narrow) {
		return nil
	}
	s.Map = s.Map.Merged()
	return arrange(s.Map, wide, narrow, text)
}

// lineageOf are the node with id, the nodes that it uses and those that use it.
func (a *atlas) lineageOf(id string) map[string]bool {
	if id == "" {
		return nil
	}
	lineage := map[string]bool{id: true}
	for _, down := range []bool{true, false} {
		reached := map[string]bool{id: true}
		// The links join bands that are next to each other, and there are three
		// of them, so two steps reach all.
		for range 2 {
			for _, link := range a.spec.Map.Links {
				from, to := link.From, link.To
				if !down {
					from, to = to, from
				}
				if reached[from] {
					reached[to], lineage[to] = true, true
				}
			}
		}
	}
	return lineage
}

// move moves the node of the keyboard, as the arrow that was pressed says: left and right through the nodes of its
// band from one side to the other, whatever row they stand in, and up (towards the
// springs, at the back) and down (towards the front) to the nearest node of the
// next band that has one.
func (a *atlas) move(left, right, up, down bool, memory *atlasState) {
	current, ok := a.nodes[memory.selected]
	if !ok {
		return
	}
	if a.crowd != nil {
		a.walk(left, right, up, down, current, memory)
		return
	}
	// nearest selects the node of the band that is nearest to the current one.
	nearest := func(layer scene.Layer) bool {
		best, distance := "", math.Inf(1)
		for _, n := range a.spec.Map.Nodes {
			if n.Layer != layer {
				continue
			}
			if away := math.Abs(n.X-current.X) + math.Abs(n.Z-current.Z)*0.1; away < distance {
				best, distance = n.ID, away
			}
		}
		if best != "" {
			memory.selected = best
		}
		return best != ""
	}
	switch {
	case left, right:
		band := slices.DeleteFunc(slices.Clone(a.spec.Map.Nodes), func(n scene.Node) bool { return n.Layer != current.Layer })
		slices.SortStableFunc(band, func(x, y scene.Node) int { return cmp.Or(cmp.Compare(x.X, y.X), cmp.Compare(x.Z, y.Z)) })
		i := slices.IndexFunc(band, func(n scene.Node) bool { return n.ID == current.ID })
		if left && i > 0 {
			memory.selected = band[i-1].ID
		} else if right && i < len(band)-1 {
			memory.selected = band[i+1].ID
		}
	case up:
		for layer := current.Layer + 1; layer <= scene.LayerPlugins; layer++ {
			if nearest(layer) {
				break
			}
		}
	case down:
		for layer := current.Layer - 1; layer >= scene.LayerProjects; layer-- {
			if nearest(layer) {
				break
			}
		}
	}
}

// lifeOf is the small detail of the map (atlas_life.go), nil where the map draws without it: a map that turns on the processor, and
// one that no painting of a picture made (the tests of the drawing).
func (a *atlas) lifeOf() *lifeState {
	if a.memory == nil || a.moving == nil || a.light {
		return nil
	}
	return a.memory.life
}

// glowOf is how far the river of the link i glows: on the spring that the map keeps for it, or at once (0 or 1) where it has none.
func (a *atlas) glowOf(i int, related bool) float32 {
	if l := a.lifeOf(); l != nil && i < len(l.links) {
		return l.links[i].glow.x
	}
	return kit.Flag(related)
}

// boostOf is how many seconds the current of the river of the link i has been hurried by, as it glows.
func (a *atlas) boostOf(i int) float64 {
	if l := a.lifeOf(); l != nil && i < len(l.links) {
		return l.links[i].boost
	}
	return 0
}

// hash is the stable hash of a name, which the map keeps once it has asked for it: a frame of it asks for those of its nodes and of its
// links again and again, and each is an allocation that is made once instead (kit.StableHash allocates).
func (a *atlas) hash(name string) uint32 {
	if a.memory == nil || a.memory.life == nil {
		return kit.StableHash(name)
	}
	return a.memory.life.hash(name)
}

// linkSeed is the number that makes the banks and the current of the river of the link i its own, from 0 to 10.
func (a *atlas) linkSeed(i int, link scene.Link) float64 {
	if a.memory == nil || a.memory.life == nil {
		return float64(kit.StableHash(link.From+" "+link.To)%1000) / 100
	}
	return a.memory.life.linkSeed(i, link)
}

// halfWidth is half the width of the land of the map.
func (a *atlas) halfWidth() float64 {
	if a.narrow {
		return landNarrowW
	}
	return landHalfW
}

// foot is where a node stands on the ground.
func (a *atlas) foot(n scene.Node) ground {
	if a.crowd != nil {
		return a.crowd.feet[n.ID]
	}
	off := float64(int(a.hash(n.ID)%21)-10) / 10 * wander
	return ground{n.X * a.halfWidth() * nodeSpread, bandZ[n.Layer] + n.Z*bandRows + off}
}

// view is the camera that fits the map into r, turned as the person turned it:
// as large as it fits as it starts, and smaller where it is turned so that more
// of it would not show.
func (a *atlas) view(r ui.Rect) camera {
	half := a.halfWidth()
	start := atlasPitch
	if a.narrow {
		start += narrowPitch
	}
	// fit is the scale that fits the map seen from yaw and pitch, and its middle.
	fit := func(yaw, pitch float64) (scale, u, v float64) {
		c := newCamera(yaw, pitch, 1)
		minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		take := func(x, y, z float64) {
			u, v, _ := c.raw(x, y, z)
			minU, maxU = math.Min(minU, u), math.Max(maxU, u)
			minV, maxV = math.Min(minV, v), math.Max(maxV, v)
		}
		depth := a.halfDepth()
		// The sides of the land of a crowded map, which is deep, are straight and
		// would be cut where they passed the picture, unlike its corners.
		side := 0.96
		if a.crowd != nil {
			side = 1
		}
		for _, x := range []float64{-half, half} {
			for _, z := range []float64{-depth, depth} {
				take(x*side, 0, z*0.96)
			}
			// The springs stand over the back of the land.
			if a.crowd != nil {
				take(x*nodeSpread, 0.55, a.crowd.back+0.2)
			} else {
				take(x*nodeSpread, 0.85, bandZ[scene.LayerPlugins]+bandRows)
			}
		}
		width, height := float64(r.W-16), float64(r.H-2*atlasMargin)
		return math.Max(1, math.Min(width/(maxU-minU), height/(maxV-minV))), (minU + maxU) / 2, (minV + maxV) / 2
	}
	yaw := float64(atlasYaw + a.yaw)
	pitch := float64(a.pitch)
	if a.narrow {
		pitch += narrowPitch
	}
	rest, _, _ := fit(atlasYaw, start)
	scale, u, v := fit(yaw, pitch)
	scale = math.Min(rest, scale)
	cam := newCamera(yaw, pitch, float32(scale))
	cam.cx = r.X + r.W/2 - float32(u*scale)
	cam.cy = r.Y + r.H/2 - float32(v*scale)
	return cam
}

// place is where a node shows, in the window.
func (a *atlas) place(cam camera, n scene.Node) point {
	at := a.foot(n)
	return cam.at(at.x, a.rise(n), at.z)
}

// labelRunes is how many characters of the name of each node fit between it and
// the next node of its band that stands beside it: under a shape, or in the pill
// of a version.
func (a *atlas) labelRunes(cam camera) map[string]int {
	places := make([]point, len(a.spec.Map.Nodes))
	widths := make([]float32, len(a.spec.Map.Nodes))
	width := atlasRuneWidth * a.text
	// padding is what the pill of a version is wider than its name; a plugin of a
	// crowded map has one under its name.
	padding := func(n scene.Node) float32 {
		if n.Kind == scene.KindVersion || a.crowd != nil && n.Kind == scene.KindPlugin {
			return pillPadding
		}
		return 0
	}
	for i, n := range a.spec.Map.Nodes {
		places[i] = a.place(cam, n)
		long := utf8.RuneCountInString(a.name(n))
		if a.crowd != nil && n.Kind == scene.KindPlugin {
			long = max(long, utf8.RuneCountInString(toolVersion(n, atlasLabelRunes)))
		}
		widths[i] = float32(long)*width + padding(n)
	}
	runes := make(map[string]int, len(places))
	for i, n := range a.spec.Map.Nodes {
		room := atlasLabelRunes*width + padding(n)
		for j, other := range a.spec.Map.Nodes {
			// Names on lines apart do not meet. Two names beside one another
			// share the room between them, and a short one leaves more of it.
			if i != j && other.Layer == n.Layer && math.Abs(float64(places[i].y-places[j].y)) < nodeSize*0.6 {
				apart := float32(math.Abs(float64(places[i].x - places[j].x)))
				room = min(room, max(apart, 2*apart-widths[j])-nameGap)
			}
		}
		runes[n.ID] = min(max(int((room-padding(n))/width), 5), atlasLabelRunes)
	}
	return runes
}

// nodeAt is the node whose shape or name (x, y) of the element is on, if one
// is: the nearest to the point for its size, and the one farther forward among
// those that are as near.
func (a *atlas) nodeAt(x, y float32, r ui.Rect) string {
	cam := a.view(r)
	runes := a.labelRunes(cam)
	found, nearest := "", float32(1)
	// within is how far (x, y) is from the middle of an ellipse, 1 at its edge.
	within := func(at point, halfW, halfH float32) float32 {
		dx, dy := (x-at.x)/halfW, (y-at.y)/halfH
		return dx*dx + dy*dy
	}
	for _, n := range a.spec.Map.Nodes {
		at := a.place(cam, n)
		width := float32(utf8.RuneCountInString(shorten(a.name(n), runes[n.ID]))) * atlasRuneWidth * a.text / 2
		distance := within(at, nodeSize*0.75, nodeSize*0.75)
		switch {
		case a.crowd != nil && n.Kind == scene.KindPlugin:
			// The name and the pill under the shape are as much the node.
			pill := float32(utf8.RuneCountInString(toolVersion(n, runes[n.ID]))) * atlasRuneWidth * a.text / 2
			name, version := a.nameAt(at), a.pillAt(at)
			distance = within(at, crowdSize*0.7, crowdSize*0.7)
			distance = min(distance, within(point{at.x, (name.y + version.y) / 2}, max(width, pill+9, 18), 18*a.text))
		case n.Kind == scene.KindVersion:
			distance = within(at, max(width+10, nodeSize*0.7), nodeSize*0.55)
		default:
			distance = min(distance, within(point{at.x, at.y + nodeSize*0.62 + 8*a.text}, max(width, 18), 10*a.text))
		}
		if distance < nearest {
			found, nearest = n.ID, distance
		}
	}
	return found
}

// tick moves the water on by the clock of the map (kit.Awake), which is awake as the map appears (its entrance, arrival long: the
// energy is whole for all of it but the last quarter of a second, which lets it go quickly, and no tail follows it, as it is the page's
// and not a touch of a person: what touches the map while it goes on joins it), while the pointer is over it, as the keyboard touches
// it or it changes, and while an installation fills its bed, and for a tail after the last of that, with the water slowing as the
// tail goes. It asks for the next frame as long as the clock is awake, and for none at rest.
// On a crowded map on the processor (a calm one) only the arrival and the installation wake the water, and it rests at once when
// they are over, which is as the burst of the arrival ends, without its quick release: a frame of the whole flow of it can take longer
// than the time between two frames, which no tail is worth.
// Where the pointer is over a crowded map only the rivers of what is lit have a current.
func (a *atlas) tick(p *ui.Painter, installing bool) {
	m := a.memory
	a.reveal, a.flowing, a.energy = 1, false, 0
	if m == nil {
		return
	}
	now := p.Now()
	touched := a.watched && (a.crowd == nil || a.lit != "" && !a.calm)
	m.wake.Hold(kit.TouchPointer, touched, now)
	m.wake.Hold(kit.TouchState, installing, now)
	if a.crowd == nil || !a.calm {
		if m.keyed {
			m.wake.Poke(kit.TouchKey, now)
		}
		if m.changed {
			m.wake.Poke(kit.TouchState, now)
		}
	}
	m.keyed, m.changed = false, false
	pulse := m.wake.Advance(now, a.still)
	if a.calm && pulse.Awake && !pulse.Touched {
		// The arrival and the installation are over, and the water rests: its frames cost more than a tail is worth.
		m.wake.Rest(now)
		pulse = m.wake.Advance(now, a.still)
	}
	if !a.still {
		a.reveal = float32(min(max(pulse.Age/arrival.Seconds(), 0), 1))
	}
	a.flowing = pulse.Awake
	if pulse.Awake {
		m.wake.Ask(p)
		a.energy = pulse.Energy
	}
	a.flow = pulse.Phase
}

// drift is how far the strokes of the current and the dashes of the beds that
// fill have moved. Those of a calm map stay where they are, so that a frame of an
// installation draws little more than its front.
func (a *atlas) drift() float64 {
	if a.calm {
		return 0
	}
	return a.flow
}

func (a *atlas) draw(p *ui.Painter, r ui.Rect, cs *kit.Palette) {
	cam := a.view(r)
	installing := slices.ContainsFunc(a.spec.Map.Nodes, func(n scene.Node) bool { return n.State == scene.StateInstalling })
	// On the processor of a computer, as on Linux, a frame of the whole flow of a
	// crowded map can take longer than the time between two frames
	// (docs/en/dev/memory.md#motion-and-memory).
	a.calm = a.crowd != nil && !maskless(p)
	a.light = a.turning && !p.Accelerated()
	cam.light = a.light
	a.tick(p, installing)
	land := mix(cs.SurfaceContainerLow, cs.PrimaryContainer, 0.24)
	runes := a.labelRunes(cam)
	order := a.farthestFirst(cam)
	// The small detail of the map (atlas_life.go), which a map that turns on the processor leaves out, as it does what is turned.
	life := a.lifeOf()
	if life != nil {
		life.begin(a, cam, p)
	}
	if a.memory != nil {
		a.memory.pressedAt = nil
	}
	p.Clip(r, kit.CornerExtraLarge, func() {
		p.Fill(r, cs.SurfaceContainerLow, 0)
		a.land(p, cam, cs, r, land)
		if life != nil {
			life.texture(p, cam, cs, land)
			life.clouds(p, a, cam, cs)
		}
		a.rivers(p, cam, cs, land)
		for _, n := range order {
			a.shore(p, cam, cs, land, n)
		}
		if life != nil {
			life.pointerLight(p, cam, cs)
			for _, n := range order {
				life.contact(p, a, cam, n)
				life.bubbles(p, a, cam, cs, n)
			}
			life.water(p, a, cam, cs)
			life.events(p, cam, cs, p.Now())
			life.fireflies(p, a, cam, cs)
		}
		// The farthest first, so that a node in front covers one behind it.
		for _, n := range order {
			if n.ID != a.lit {
				a.node(p, cs, n, a.place(cam, n), runes[n.ID])
			}
		}
		// What is pointed at is over everything, with its whole name.
		if n, ok := a.nodes[a.lit]; ok {
			a.node(p, cs, n, a.place(cam, n), math.MaxInt)
		}
	})
}

// farthestFirst are the nodes, those farther from the viewer first.
func (a *atlas) farthestFirst(cam camera) []scene.Node {
	nodes := slices.Clone(a.spec.Map.Nodes)
	depth := func(n scene.Node) float64 {
		at := a.foot(n)
		return cam.depth(at.x, 0, at.z)
	}
	slices.SortStableFunc(nodes, func(x, y scene.Node) int { return cmp.Compare(depth(y), depth(x)) })
	return nodes
}

// land draws the land, with the contour lines of a map, which rise towards the
// back, and the names of the bands beside it where there is room.
func (a *atlas) land(p *ui.Painter, cam camera, cs *kit.Palette, r ui.Rect, colour style.Color) {
	half := a.halfWidth()
	// The land and its contours, which rise towards the back, where the springs
	// are. As the map starts, they are upright rounded rectangles, which cost
	// little to draw; turned, the same shapes on the ground, filled in rows and
	// outlined in bars.
	turned := math.Abs(cam.sinY) > 0.005
	life := a.lifeOf()
	for i, ring := range []struct{ z, w, d float64 }{{0, 1, 1}, {0.14, 0.9, 0.86}, {0.42, 0.72, 0.62}, {0.66, 0.5, 0.4}} {
		edge := mix(colour, cs.OutlineVariant, 0.45)
		if i == 0 {
			edge = mix(colour, cs.OutlineVariant, 0.8)
		}
		// The contours glimmer in turn, from the edge of the land to the top of its hill, while the map is awake.
		if life != nil {
			edge = mix(edge, cs.Primary, life.glimmer(i))
		}
		w, d := half*ring.w, a.halfDepth()*ring.d
		// The corners, round as the view starts: rx across and rz deep.
		rx := 0.92 * math.Min(w, d*cam.sinP)
		rz := rx / cam.sinP
		if turned {
			pts := cam.shore(ring.z, w, d, rx, rz)
			if i == 0 {
				fillConvex(p, pts, colour)
			}
			if a.light {
				// The lines are turned bars, which the map has again once it rests.
				continue
			}
			for k, from := range pts {
				segment(p, from, pts[(k+1)%len(pts)], 1, edge)
			}
			continue
		}
		corner, far := cam.at(-w, 0, ring.z+d), cam.at(w, 0, ring.z-d)
		rect := ui.Rect{X: corner.x, Y: corner.y, W: far.x - corner.x, H: far.y - corner.y}
		radius := float32(rx) * cam.scale
		if i == 0 {
			p.Fill(rect, colour, radius)
			p.Border(rect, edge, 1, radius)
			continue
		}
		// The contours of the hill are dashed, as those of a chart are.
		p.StrokeDashed(rect, edge, radius, 1)
	}
	for layer, text := range a.spec.Bands {
		z := bandZ[layer]
		if a.crowd != nil {
			middle, there := a.crowd.bands[scene.Layer(layer)]
			if !there {
				continue
			}
			z = middle
		}
		at := cam.at(-half, 0, z)
		span := ui.Span{Text: text, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(atlasCaption*a.text), style.FontWeight(700))}
		if w, h := measure(p, span); at.x-w-10 >= r.X+8 {
			write(p, span, at.x-w-8, at.y-h/2, cs.OnSurfaceVariant)
		}
	}
}

// stream is a river of the map as it is drawn.
type stream struct {
	water water
	hues  hues
	link  scene.Link
	// front is how far the water has come, and related whether it joins nodes of
	// the lineage of the lit one.
	front   float32
	related bool
	// quiet is a river of a crowded map that rests: a pale line with no current,
	// until what it joins is pointed at.
	quiet bool
	seed  float64
	// index is the place of its link among those of the map, and glow how far it glows as one of the lineage of what is lit.
	index int
	glow  float32
}

// rivers draws the rivers of the links, from the node that a link names last, its
// source, to the one it names first. Those of the lineage of the lit node are
// over the others.
func (a *atlas) rivers(p *ui.Painter, cam camera, cs *kit.Palette, land style.Color) {
	streams := a.streams(cam, cs, land)
	slices.SortStableFunc(streams, func(x, y stream) int { return cmp.Compare(kit.Flag(x.related), kit.Flag(y.related)) })
	a.drawn = streams
	// The others, then the lineage: in each, the rims and the beds, the water
	// over them, which merges where rivers meet, and the current.
	split := slices.IndexFunc(streams, func(s stream) bool { return s.related })
	if split < 0 {
		split = len(streams)
	}
	for _, group := range [][]stream{streams[:split], streams[split:]} {
		for i := range group {
			a.bed(p, cs, land, &group[i])
		}
		for i := range group {
			a.fill(p, cs, land, &group[i])
		}
		for i := range group {
			a.ripples(p, cs, &group[i])
		}
	}
}

// streams are the rivers of the links, as the camera sees them.
func (a *atlas) streams(cam camera, cs *kit.Palette, land style.Color) []stream {
	// How many rivers run into each node and out of it, and which one each is.
	into, out := map[string][]int{}, map[string][]int{}
	links := a.spec.Map.Links
	for i, link := range links {
		into[link.From] = append(into[link.From], i)
		out[link.To] = append(out[link.To], i)
	}
	// spread keeps the rivers of a node apart where they meet it.
	spread := func(list []int, i int, step float64) float64 {
		return (float64(slices.Index(list, i)) - float64(len(list)-1)/2) * step / max(1, float64(len(list))/3)
	}
	var streams []stream
	for i, link := range links {
		mouth, fine := a.nodes[link.From]
		source, found := a.nodes[link.To]
		if !fine || !found {
			continue
		}
		version := mouth
		if source.Kind == scene.KindVersion {
			version = source
		}
		from, to := a.foot(source), a.foot(mouth)
		from.x += spread(out[link.To], i, 0.14)
		from.z -= 0.08
		to.x += spread(into[link.From], i, 0.18)
		to.z += 0.1
		seed := a.linkSeed(i, link)
		meander := 0.24 * math.Sin(seed*2.3)
		if a.crowd != nil {
			meander /= 2
		}
		course := channel{
			course: [4]ground{from, {from.x + meander, from.z + (to.z-from.z)*0.5}, {to.x - meander, from.z + (to.z-from.z)*0.55}, to},
			seed:   seed,
		}
		users := float64(min(len(out[link.To]), 4))
		switch {
		case a.crowd != nil:
			// Many rivers are narrow, so that the ground shows between them.
			course.from, course.to, course.widest = 0.035+0.008*users, 0.035, crowdWidest
		case mouth.Kind == scene.KindVersion:
			course.from, course.to, course.widest = 0.17, 0.125, riverWidest
		default:
			course.from, course.to, course.widest = 0.065+0.018*users, 0.06, riverWidest
		}
		related := a.lit != "" && a.lineage[link.From] && a.lineage[link.To]
		quiet := a.crowd != nil && !related && link.State == scene.StateReady
		if quiet {
			course.widest = crowdResting
		}
		s := stream{water: course.see(cam), hues: riverHues(cs, land, version.Sdk), link: link, seed: seed, related: related, quiet: quiet, index: i}
		// The rivers flow in from the springs as the map appears.
		start := float32(0)
		if a.crowd == nil && mouth.Kind != scene.KindVersion {
			start = 0.35
		}
		s.front = min(max((a.reveal-start)/0.6, 0), 1)
		if link.State == scene.StateInstalling {
			// The water of an installation comes into its version from the
			// plugin, and goes on to those who use it once it is there.
			// On a crowded map the rivers of an installation come from its plugin.
			installed := mouth
			if a.crowd != nil {
				installed = source
			}
			progress := float32(0)
			if (a.crowd != nil || installed.Kind == scene.KindVersion) && installed.Progress != nil {
				progress = float32(*installed.Progress)
			}
			s.front = min(s.front, progress)
		}
		// The rim of a river of the lineage of what is lit glows, wider, as the lineage comes and goes (atlas_life.go).
		s.glow = a.glowOf(i, related)
		if a.lit != "" {
			fade := max(a.looks[link.From].fade, a.looks[link.To].fade)
			if !s.related {
				s.hues = s.hues.toward(land, 0.72*fade)
			}
		}
		if s.glow > 0 {
			s.hues.rim = mix(s.hues.rim, mix(land, cs.Primary, 0.75), s.glow)
		}
		if s.quiet {
			s.hues = s.hues.toward(land, 0.35)
		}
		streams = append(streams, s)
	}
	return streams
}

// faded is a colour of a river that is not of the lineage of the lit node, faded
// toward the ground as its nodes are.
func (a *atlas) faded(land style.Color, s *stream, col style.Color) style.Color {
	if a.lit == "" || s.related {
		return col
	}
	return mix(col, land, 0.72*max(a.looks[s.link.From].fade, a.looks[s.link.To].fade))
}

// bed draws what lies under the water of a river: its rim, or the dry bed of a
// version that is missing, or the bed that an installation fills.
func (a *atlas) bed(p *ui.Painter, cs *kit.Palette, land style.Color, s *stream) {
	switch s.link.State {
	case scene.StateMissing:
		dry := a.faded(land, s, mix(land, cs.Error, 0.1))
		s.water.ribbon(p, 1, 0, func(float32) style.Color { return dry })
		edge := a.faded(land, s, mix(land, cs.Error, 0.75))
		if !a.light {
			s.water.banks(p, 0, 1, 0, 5, 4, 1.3, edge)
			s.water.cracks(p, a.faded(land, s, mix(land, cs.Error, 0.45)))
		}
	case scene.StateInstalling:
		coming := a.faded(land, s, mix(land, cs.Tertiary, 0.14))
		s.water.ribbon(p, 1, 0, func(float32) style.Color { return coming })
		if !a.light {
			s.water.banks(p, s.front, 1, float32(a.drift()*14), 3, 5, 1.1, a.faded(land, s, mix(land, cs.Tertiary, 0.75)))
		}
		s.water.ribbon(p, s.front, rimWidth, func(float32) style.Color { return a.faded(land, s, mix(land, cs.Tertiary, 0.55)) })
	default:
		// A river that rests has no rim, which halves what it takes to draw.
		if !s.quiet {
			rim := s.hues.rim
			s.water.ribbon(p, s.front, rimWidth*(1+1.4*s.glow), func(t float32) style.Color { return mix(land, rim, 0.55+0.45*t) })
		}
	}
}

// fill draws the water of a river, which deepens on its way.
func (a *atlas) fill(p *ui.Painter, cs *kit.Palette, land style.Color, s *stream) {
	var colour style.Color
	switch s.link.State {
	case scene.StateMissing:
		return
	case scene.StateInstalling:
		colour = a.faded(land, s, mix(land, cs.Tertiary, 0.34))
	default:
		colour = s.hues.water
	}
	paint := func(t float32) style.Color { return mix(land, colour, 0.65+0.35*t) }
	if s.quiet {
		if a.light {
			s.water.dots(p, s.front, paint)
			return
		}
		s.water.strand(p, s.front, paint)
		return
	}
	s.water.ribbon(p, s.front, 0, paint)
}

// ripples draws the current of a river, and the front of the water of an
// installation.
func (a *atlas) ripples(p *ui.Painter, cs *kit.Palette, s *stream) {
	if s.link.State == scene.StateMissing || s.front <= 0 || s.quiet || a.light {
		return
	}
	light, deep := s.hues.light, s.hues.deep
	if s.link.State == scene.StateInstalling {
		land := mix(cs.SurfaceContainerLow, cs.PrimaryContainer, 0.24)
		light, deep = mix(land, cs.Surface, 0.7), a.faded(land, s, cs.Tertiary)
	}
	s.water.current(p, a.drift()+a.boostOf(s.index), s.front, s.seed, light, deep)
	if s.link.State == scene.StateInstalling && s.front < 1 {
		s.water.wavefront(p, s.front, a.flow, a.faded(mix(cs.SurfaceContainerLow, cs.PrimaryContainer, 0.24), s, cs.Tertiary))
	}
}

// shore draws the ground around a node: the pool of a spring or of a version, the
// island of a project and the planted island of the global versions.
func (a *atlas) shore(p *ui.Painter, cam camera, cs *kit.Palette, land style.Color, n scene.Node) {
	s := a.appear(n)
	if s <= 0 {
		return
	}
	shown := a.looks[n.ID]
	tint := func(c style.Color) style.Color { return mix(c, land, 0.65*shown.fade) }
	at := a.foot(n)
	size := float64(s) * a.lifeOf().swell(n)
	switch n.Kind {
	case scene.KindPlugin:
		h := riverHues(cs, land, n.Sdk)
		water := mix(h.water, h.rim, 0.25)
		switch n.State {
		case scene.StateMissing:
			water = mix(land, cs.Error, 0.18)
		case scene.StateInstalling:
			water = mix(land, cs.Tertiary, 0.3)
		}
		if a.crowd != nil {
			cam.pool(p, at.x, at.z-0.02, 0.34*size, 0.22*size, tint(water))
			return
		}
		cam.pool(p, at.x, at.z-0.03, 0.5*size, 0.32*size, tint(water))
		a.reeds(p, cam, tint(mix(land, cs.Tertiary, 0.75)), ground{at.x - 0.46, at.z}, n.ID)
	case scene.KindVersion:
		water := mix(riverHues(cs, land, n.Sdk).water, land, 0.05)
		switch n.State {
		case scene.StateMissing:
			water = mix(land, cs.Error, 0.2)
		case scene.StateInstalling:
			water = mix(land, cs.Tertiary, 0.3)
		}
		cam.pool(p, at.x, at.z, 0.55*size, 0.36*size, tint(water))
	case scene.KindProject:
		if a.crowd != nil {
			size *= 0.82
		}
		cam.pool(p, at.x, at.z-0.02, 0.62*size, 0.42*size, tint(mix(land, cs.PrimaryContainer, 0.85)))
		cam.pool(p, at.x, at.z-0.02, 0.5*size, 0.32*size, tint(mix(land, cs.OutlineVariant, 0.6)))
	case scene.KindGlobal:
		if a.crowd != nil {
			cam.pool(p, at.x, at.z-0.02, 0.56*size, 0.38*size, tint(mix(land, cs.Primary, 0.4)))
			cam.pool(p, at.x, at.z-0.01, 0.46*size, 0.3*size, tint(cs.SurfaceContainerHighest))
			return
		}
		// A planter in the middle of the water, with what grows in it.
		cam.pool(p, at.x, at.z-0.04, 0.98*size, 0.62*size, tint(mix(land, cs.Primary, 0.28)))
		cam.pool(p, at.x, at.z-0.02, 0.84*size, 0.52*size, tint(mix(land, cs.Primary, 0.55)))
		cam.pool(p, at.x, at.z, 0.76*size, 0.46*size, tint(cs.SurfaceContainerHighest))
		for _, tree := range []struct {
			x, y, z float64
			size    float32
			cubics  []shapes.Cubic
			colour  style.Color
		}{
			{-0.6, 0.16, 0.12, 0.62, shapes.ShapeSunny.Cubics, cs.TertiaryContainer},
			{0.62, 0.14, 0.1, 0.52, shapes.ShapeClover4.Cubics, cs.Tertiary},
		} {
			c := cam.at(at.x+tree.x, tree.y, at.z+tree.z)
			scaled(p, c, s, func() { shapeAt(p, tree.cubics, c.x, c.y, nodeSize*tree.size, 0, tint(tree.colour)) })
		}
		a.reeds(p, cam, tint(mix(land, cs.Tertiary, 0.75)), ground{at.x + 0.7, at.z - 0.18}, n.ID)
	}
}

// reeds draws the reeds at a place, which sway as the water flows.
func (a *atlas) reeds(p *ui.Painter, cam camera, colour style.Color, at ground, seed string) {
	if a.light {
		return
	}
	h := float64(a.hash(seed) % 17)
	base := cam.at(at.x, 0, at.z)
	for i := range 5 {
		x := float64(i-2) * 0.055
		sway := math.Sin(a.flow*1.4+float64(i)+h) * 0.025 * float64(a.energy)
		top := cam.at(at.x+x*1.7+sway, 0.2+0.05*math.Mod(h+float64(i)*3, 4), at.z)
		bar(p, point{base.x + float32(x)*cam.scale, base.y}, top, 1.2, colour)
	}
}

// appear is how large a node shows as the map appears, 1 once it has: the springs
// first, then the versions and last those who use them, each with a little
// overshoot.
func (a *atlas) appear(n scene.Node) float32 {
	delay := [...]float32{scene.LayerProjects: 0.45, scene.LayerVersions: 0.22, scene.LayerPlugins: 0}[n.Layer]
	t := min(max((a.reveal-delay)/0.4, 0), 1)
	if t >= 1 {
		return 1
	}
	// Past the end and back, as the expressive springs of Material 3 go.
	u := t - 1
	return max(0, 1+u*u*(2.4*u+1.4))
}

// name is the name of a node as the map writes it.
func (a *atlas) name(n scene.Node) string {
	if n.Kind == scene.KindGlobal {
		return a.spec.Global
	}
	return n.Label
}

// node draws a node: its shape, with its name under it, or for a version its
// pill. Its shape grows as it appears and as it is pointed at, and its words move
// with it but keep their size: text drawn under a scale is a font of its own at
// every size on the way, whose glyphs stay in memory
// (docs/en/dev/memory.md#motion-and-memory). A name and an initial fade in once
// the shape is half grown, and a pill, whose text is in it, fades in whole and
// grows only as it is pointed at. The nodes of a crowded map only fade in, as a
// shape that grows is a new mask in the glyph atlas in every frame, and with many
// of them the atlas of a phone grows to hold them.
func (a *atlas) node(p *ui.Painter, cs *kit.Palette, n scene.Node, at point, runes int) {
	shown := a.looks[n.ID]
	grown := a.appear(n)
	if grown <= 0 {
		return
	}
	alpha := (1 - 0.6*shown.fade) * min(grown, 1)
	fade := func(by float32) func(style.Color) style.Color {
		// Text of no opacity at all would take the colour of the theme instead.
		if by < 0.02 {
			return nil
		}
		return func(c style.Color) style.Color { return c.Alpha(by) }
	}
	grow := growth{
		tint:  func(c style.Color) style.Color { return c.Alpha(alpha) },
		words: fade(alpha * min(max(grown*2-1, 0), 1)),
		pill:  fade(alpha),
		k:     (1 + 0.18*shown.grow) * grown,
		wide:  1 + 0.18*shown.grow,
	}
	if a.crowd != nil {
		grow.k = grow.wide
		at = onGrid(p, at)
	}
	// An island leans to the pointer, floats and breathes while the map is awake (atlas_life.go).
	grow.o = pose{k: grow.k}
	if l := a.lifeOf(); l != nil {
		grow.o = l.poseOf(a, n, at, grow.k, n.Kind == scene.KindGlobal || n.Kind == scene.KindPlugin)
	}
	a.shape(p, cs, n, at, runes, grow)
}

// growth is how a node shows as it appears and as it is pointed at.
type growth struct {
	// tint colours what is filled; words and pill colour a name or an initial and
	// the text of a pill, and are nil while it does not show.
	tint, words, pill func(style.Color) style.Color
	// k is how large its shape has grown, 1 at rest, and wide how large its pill
	// is.
	k, wide float32
	// o is how its island is posed: grown by k, and as it leans, floats, breathes and pops.
	o pose
}

// from is where a point of a node at rest, centred at c, lies once the node has
// grown.
func (g growth) from(c, p point) point { return point{c.x + (p.x-c.x)*g.k, c.y + (p.y-c.y)*g.k} }

// shape draws a node at its place.
func (a *atlas) shape(p *ui.Painter, cs *kit.Palette, n scene.Node, at point, runes int, g growth) {
	size := float32(nodeSize)
	switch n.Kind {
	case scene.KindGlobal:
		scaled(p, at, g.k, func() { p.Shadow(square(at, size*0.9), size*0.45, 0, 2, 6, 0, g.tint(black.Alpha(0.16))) })
		a.island(p, shapes.ShapeCookie9.Cubics, at, size*1.3, g.tint(cs.Primary), g)
		body := g.o.moved(at)
		scaled(p, body, g.k, func() { icon(p, "globalScope", body.x, body.y, size*0.66, g.tint(cs.OnPrimary)) })
	case scene.KindProject:
		body := g.o.moved(at)
		beat := a.lifeOf().beat(at)
		scaled(p, at, g.k, func() {
			p.Shadow(square(at, size), size*0.3, 0, 2, 6, 0, g.tint(black.Alpha(0.16)))
			// The light comes from the top left: the square is lighter at its edge there, and has a sheen over its top.
			p.Fill(square(body, size), g.tint(mix(cs.PrimaryContainer, white, 0.4)), size*0.3)
			p.Fill(square(point{body.x + 0.8, body.y + 0.9}, size), g.tint(cs.PrimaryContainer), size*0.3)
			p.Fill(ui.Rect{X: body.x - size*0.4, Y: body.y - size*0.44, W: size * 0.8, H: size * 0.34}, g.tint(white.Alpha(0.12)), size*0.17)
			icon(p, "projects", body.x, body.y, size*0.62, g.tint(cs.OnPrimaryContainer))
			if n.State == scene.StateMissing {
				badge := point{body.x + size*0.45, body.y - size*0.45}
				p.Fill(square(badge, 15*beat), g.tint(cs.Error), 7.5*beat)
				icon(p, "warning", badge.x, badge.y, 11*beat, g.tint(cs.OnError))
			}
		})
	case scene.KindVersion:
		a.version(p, cs, n, at, runes, g)
		return
	case scene.KindPlugin:
		if a.crowd != nil {
			a.tool(p, cs, n, at, runes, g)
			return
		}
		background, foreground := kit.AvatarColorsIn(cs, n.Sdk)
		if n.State == scene.StateMissing {
			background, foreground = cs.ErrorContainer, cs.OnErrorContainer
		}
		scaled(p, at, g.k, func() { p.Shadow(square(at, size*0.8), size*0.4, 0, 2, 6, 0, g.tint(black.Alpha(0.14))) })
		a.island(p, kit.DecorativeShape(n.Sdk).Cubics, at, size, g.tint(background), g)
		if g.words != nil {
			initial(p, n.Sdk, g.o.moved(at), size, g.words(foreground))
		}
	}
	if a.ring == n.ID {
		scaled(p, at, g.k, func() { p.Border(square(at, size*1.45), cs.Secondary, 3, size*0.5) })
	}
	if g.words != nil {
		under := g.from(at, point{at.x, at.y + size*0.62 + 8*a.text})
		caption(p, cs, shorten(a.name(n), runes), under.x, under.y, atlasCaption*a.text, g.words)
	}
}

// island draws the body of a node that is a shape of the library: posed as it leans, floats and breathes, with a rim of light at its top
// left where the map has the detail of atlas_life.go (and a crowded map has no rim anywhere, which is a path more for each plugin of it,
// and the pictures of a phone and of a computer are to look alike), as it was drawn before where it does not.
func (a *atlas) island(p *ui.Painter, cubics []shapes.Cubic, at point, size float32, col style.Color, g growth) {
	l := a.lifeOf()
	switch {
	case l == nil:
		scaled(p, at, g.k, func() { shapeAt(p, cubics, at.x, at.y, size, 0, col) })
	case a.crowd != nil:
		l.posed(p, cubics, at, size, col, g.o)
	default:
		l.rimmed(p, cubics, at, size, col, g.o)
	}
}

// initial draws the initial, or the two letters, of a plugin on its shape, size
// across, at the size that the avatars of the interface give it.
func initial(p *ui.Painter, sdk string, at point, size float32, col style.Color) {
	label(p, kit.Initial(sdk), at.x, at.y, kit.ScaleSize(size*kit.InitialScale(sdk)), initialWeight, col)
}

// square is the square of side dp centred at a point.
func square(at point, side float32) ui.Rect {
	return ui.Rect{X: at.x - side/2, Y: at.y - side/2, W: side, H: side}
}

// version is a pill with the name of a version.
func (a *atlas) version(p *ui.Painter, cs *kit.Palette, n scene.Node, at point, runes int, g growth) {
	box := a.pill(p, cs, n.State, shorten(n.Label, runes), at, atlasCaption*a.text, g)
	if a.ring == n.ID {
		p.Border(ui.Rect{X: box.X - 4, Y: box.Y - 4, W: box.W + 8, H: box.H + 8}, cs.Secondary, 3, box.H/2+4)
	}
}

// pill is a pill with text, in the colours of state, as wide as g says; it
// returns where it is.
func (a *atlas) pill(p *ui.Painter, cs *kit.Palette, state scene.NodeState, text string, at point, size float32, g growth) ui.Rect {
	tint := g.tint
	background, foreground := cs.SecondaryContainer, cs.OnSecondaryContainer
	switch state {
	case scene.StateMissing:
		background, foreground = cs.ErrorContainer, cs.OnErrorContainer
	case scene.StateInstalling:
		background, foreground = cs.TertiaryContainer, cs.OnTertiaryContainer
	}
	span := ui.Span{Text: text, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(size), style.FontWeight(style.Weight(pillWeight)))}
	w, h := measure(p, span)
	box := a.pillBox(w, h, at)
	box = ui.Rect{X: at.x + (box.X-at.x)*g.wide, Y: at.y + (box.Y-at.y)*g.wide, W: box.W * g.wide, H: box.H * g.wide}
	if a.crowd == nil {
		p.Shadow(box, box.H/2, 0, 1, 4, 0, tint(black.Alpha(0.14)))
	}
	p.Fill(box, tint(background), box.H/2)
	switch state {
	case scene.StateMissing:
		// The dashes of a version that is missing tremble while the map is awake, a second outline following the first.
		sx, sy := a.lifeOf().shiver(at)
		if sx != 0 || sy != 0 {
			p.StrokeDashed(ui.Rect{X: box.X - sx*0.8, Y: box.Y - sy*0.8, W: box.W, H: box.H}, tint(cs.Error.Alpha(0.35)), box.H/2, 1.2)
		}
		p.StrokeDashed(ui.Rect{X: box.X + sx, Y: box.Y + sy, W: box.W, H: box.H}, tint(cs.Error), box.H/2, 1.2)
	case scene.StateInstalling:
		// The wavy progress indicator of Material 3 Expressive, turning on a disc
		// at the corner.
		disc := point{box.X + box.W - 1, box.Y + 1}
		p.Fill(square(disc, 18), tint(cs.Tertiary), 9)
		wavyArc(p, disc, 4.8, 0.9, a.flow*5, 4.6, 1.8, tint(cs.OnTertiary))
	}
	if g.pill != nil {
		write(p, span, at.x-w/2, at.y-h/2, g.pill(foreground))
	}
	return box
}

// pillBox is where a pill around a text of w by h, centred at a point, lies; the
// pills of a crowded map, under the names of its plugins, are lower.
func (a *atlas) pillBox(w, h float32, at point) ui.Rect {
	above := float32(4)
	if a.crowd != nil {
		above = 2
	}
	return ui.Rect{X: at.x - (w+pillPadding)/2, Y: at.y - h/2 - above, W: w + pillPadding, H: h + 2*above}
}

// wavyArc draws an arc of a circle of radius r around c, sweeping from start by
// sweep radians, with a wave of the amplitude across it, in bars of width w.
func wavyArc(p *ui.Painter, c point, r, amplitude float32, start, sweep float64, w float32, col style.Color) {
	const steps = 16
	var last point
	for i := range steps + 1 {
		a := start + sweep*float64(i)/steps
		radius := float64(r) + float64(amplitude)*math.Sin(a*7)
		next := point{c.x + float32(radius*math.Cos(a)), c.y + float32(radius*math.Sin(a))}
		if i > 0 {
			segment(p, last, next, w, col)
		}
		last = next
	}
}

// caption is the name under a node, on a ground that keeps it readable over what
// is behind it.
func caption(p *ui.Painter, cs *kit.Palette, text string, x, y, size float32, tint func(style.Color) style.Color) {
	span := ui.Span{Text: text, Style: style.Of(style.Font(kit.UIFamilies), style.FontSize(size), style.FontWeight(style.Weight(captionWeight)))}
	w, h := measure(p, span)
	p.Fill(captionBox(w, h, x, y), tint(cs.Surface.Alpha(0.84)), h/2)
	write(p, span, x-w/2, y-h/2, tint(cs.OnSurface))
}

// captionBox is the ground of a name of w by h centred at (x, y).
func captionBox(w, h, x, y float32) ui.Rect {
	return ui.Rect{X: x - w/2 - 4, Y: y - h/2, W: w + 8, H: h}
}

// shorten cuts text to runes characters, with an ellipsis.
func shorten(text string, runes int) string {
	if utf8.RuneCountInString(text) <= runes {
		return text
	}
	cut := []rune(text)[:max(runes-1, 1)]
	return strings.TrimRight(string(cut), "-+._ ") + "…"
}
