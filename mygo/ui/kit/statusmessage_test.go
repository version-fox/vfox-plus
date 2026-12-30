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

// The message of an empty or failed state (StatusMessage) brings its parts in one after the other, as the state of the web interface does
// (`stateBlock` of mygo/web/src/ui.ts, state-motion.test.ts): the badge, the title, the body, what follows it and the actions, each a turn
// after the part before it, and a part that is not there takes no turn. Each of the actions has a turn of its own, where the web interface
// gives one to the group of them. The frames are stepped on the virtual clock of the tester, 16 ms each, and the parts are read where the
// census of the window has them and the poses put them (Element.Bounds).
//
// A part is held to the frame of the turn that it is numbered: a column of lines that rise on the turns 0 to 7 (RiseIn) says in which frame
// each turn sets off (turnFrames), and the parts of a message must set off in the frame of their own turn, or be in their places from the
// first frame where the turn is past the eighth.

import (
	"fmt"
	"image"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

const (
	stateTitle = "Nothing found"
	stateBody  = "No version matches what was typed."
	stateExtra = "Try a shorter name."
)

// stateShape is the parts that the message of a test has besides its badge and its title: a body, what follows it, and a number of actions,
// whose labels are longer where wide says so, and which style themselves with actionStyle where it is not empty. A message with pressed
// has each action tell it which was pressed.
type stateShape struct {
	body, extra bool
	actions     int
	wide        bool
	actionStyle []s.Attr
	pressed     *[]string
}

// action is the label of the action with the index i, from 0: the buttons of the message are found by it.
func (m stateShape) action(i int) string {
	label := fmt.Sprint("Way ", i+1)
	if m.wide {
		label += " of installing it by hand"
	}
	return label
}

// parts are the names of the parts of the message, in the order of their turns, by which the tests find them.
func (m stateShape) parts() []string {
	names := []string{"badge", "title"}
	if m.body {
		names = append(names, "body")
	}
	if m.extra {
		names = append(names, "extra")
	}
	for i := range m.actions {
		names = append(names, fmt.Sprint("action ", i+1))
	}
	return names
}

// spec is the message of the shape, made in the window of k.
func (m stateShape) spec(k Ctx) StatusSpec {
	spec := StatusSpec{Icon: "empty", Title: stateTitle}
	if m.body {
		spec.Body = stateBody
	}
	if m.extra {
		spec.Extra = func() { Label(k, stateExtra, Type(BodyMedium), k.Colors().OnSurfaceVariant) }
	}
	for i := range m.actions {
		spec.Actions = append(spec.Actions, func() {
			button := Button(k, ButtonSpec{ID: fmt.Sprint("way", i+1), Label: m.action(i), OnClick: func() {
				if m.pressed != nil {
					*m.pressed = append(*m.pressed, m.action(i))
				}
			}})
			if len(m.actionStyle) > 0 {
				button.Style(m.actionStyle...)
			}
		})
	}
	return spec
}

// stateWindow is a window of the message of a state.
type stateWindow struct {
	env    *Env
	tester *ui.Tester
}

// newStateWindowOf makes a window of width by height dp that makes what build makes, in a theme that moves or in one that does not.
func newStateWindowOf(t testing.TB, reduced bool, width, height float32, build func(k Ctx)) *stateWindow {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, reduced, 1))
	return &stateWindow{env: env, tester: newTester(t, env, build, width, height, motionOptions(reduced))}
}

// newStateWindow makes the window of a message of the shape m, which the message follows. The message is made with the page: it is in the
// window from its first frame.
func newStateWindow(t testing.TB, reduced bool, m stateShape) *stateWindow {
	t.Helper()
	return newStateWindowOf(t, reduced, 400, 500, func(k Ctx) {
		StatusMessage(k, func() StatusSpec { return m.spec(k) })
	})
}

// place is where the parts of the message are, by their names, in dp from the top of the window, as their poses show them.
type place map[string]float32

// where reads where the window shows the parts of the message in a frame that it draws, and the lines of the model of the turns.
func (w *stateWindow) where() place {
	p := place{}
	for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
		name := ""
		switch {
		case n.Role == RoleIcon:
			name = "badge"
		case n.Role == RoleText && n.Text == stateTitle:
			name = "title"
		case n.Role == RoleText && n.Text == stateBody:
			name = "body"
		case n.Role == RoleText && n.Text == stateExtra:
			name = "extra"
		case n.Role == RoleText && strings.HasPrefix(n.Text, "Line "):
			name = n.Text
		case n.Role == RoleButton && strings.HasPrefix(n.Name, "Way "):
			name = "action " + strings.Fields(n.Name)[1]
		}
		if name != "" {
			p[name] = n.El.Bounds().Y
		}
	}
	return p
}

// entrance steps the window a frame at a time until it asks for no more, at most limit frames, and returns where the parts were in each
// of them, from the first frame that the window draws on.
func (w *stateWindow) entrance(limit int) []place {
	frames := []place{w.where()}
	for len(frames) < limit && (w.tester.FrameRequested() || w.tester.Animating()) {
		frames = append(frames, w.where())
	}
	return frames
}

// stateMoves is what the parts did in the frames of an entrance, by their names: the frame in which each first moved, -1 for a part that
// did not, and how far each was from its place in the first frame. A part that the first frame did not show is not in it.
type stateMoves struct {
	first map[string]int
	from  map[string]float32
}

func starts(frames []place) stateMoves {
	last := frames[len(frames)-1]
	m := stateMoves{first: map[string]int{}, from: map[string]float32{}}
	for name, rest := range last {
		start, there := frames[0][name]
		if !there {
			continue
		}
		m.first[name], m.from[name] = -1, start-rest
		for f, frame := range frames {
			if frame[name]-rest < start-rest-0.25 {
				m.first[name] = f
				break
			}
		}
	}
	return m
}

// turnFrames are the frames in which the lines that rise on the turns 0 to StaggerMax-1 first move, in a column that has them in its
// places from the start: the frame of each turn, which the parts of a message are held to for the turn that each is numbered.
func turnFrames(t *testing.T) []int {
	t.Helper()
	w := newStateWindowOf(t, false, 400, 500, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			for i := range StaggerMax {
				RiseIn(k, Label(k, fmt.Sprint("Line ", i), Type(BodyMedium), k.Colors().OnSurface), i)
			}
		})
	})
	got := starts(w.entrance(120))
	frames := make([]int, StaggerMax)
	// before is the frame of the turn before, which is below zero for the first turn: no frame is before it.
	before := -1
	for i := range frames {
		frames[i] = got.first[fmt.Sprint("Line ", i)]
		if frames[i] < 0 || frames[i] <= before {
			t.Fatalf("the lines of the turns do not set off one after another: the turn %d sets off in frame %d, after %v", i, frames[i], frames[:i])
		}
		before = frames[i]
	}
	return frames
}

// checkTurns holds the parts of the message of the shape m, shown as the page is, to the turns that turns numbers them by name: each
// part must be there, and set off in the frame of its turn, StaggerRise dp below its place; and a part on a turn past the eighth, which is
// no turn, must be in its place from the first frame. No other part may be there.
func checkTurns(t *testing.T, m stateShape, turns map[string]int) {
	t.Helper()
	model := turnFrames(t)
	got := starts(newStateWindow(t, false, m).entrance(120))
	names := slices.Sorted(maps.Keys(turns))
	if shown := slices.Sorted(maps.Keys(got.first)); !slices.Equal(shown, names) {
		t.Fatalf("the window shows the parts %q, want %q", shown, names)
	}
	for _, name := range names {
		turn, first, from := turns[name], got.first[name], got.from[name]
		if turn >= StaggerMax {
			if first != -1 || math.Abs(float64(from)) > 0.01 {
				t.Errorf("%s is on the turn %d, past the eighth, and starts %.2f dp from its place and moves in frame %d: it is in its place from the start", name, turn, from, first)
			}
			continue
		}
		if first != model[turn] {
			t.Errorf("%s is numbered the turn %d, which sets off in frame %d, and sets off in frame %d", name, turn, model[turn], first)
		}
		if !primNear(from, StaggerRise, 0.5) {
			t.Errorf("%s starts %.2f dp from its place, want %d", name, from, StaggerRise)
		}
	}
}

// The parts of the message rise in the order of their turns: each into its place, StaggerRise dp below it in the first frame, and each
// sets off after the part before it, with no layer made, no timer held and no frame asked for once the last has settled.
func TestThePartsOfAMessageRiseInTheOrderOfTheirTurns(t *testing.T) {
	m := stateShape{body: true, extra: true, actions: 3}
	w := newStateWindow(t, false, m)
	layers := w.tester.Stats().Layers
	frames := w.entrance(120)
	got := starts(frames)
	names := m.parts()
	t.Logf("the %d frames of the entrance: the parts %q set off in frames %v; the turns 0 to %d set off in frames %v", len(frames), names, func() (first []int) {
		for _, name := range names {
			first = append(first, got.first[name])
		}
		return first
	}(), StaggerMax-1, turnFrames(t))
	for i, name := range names {
		if got.first[name] < 0 {
			t.Fatalf("%s does not move: it starts %.2f dp from its place", name, got.from[name])
		}
		if !primNear(got.from[name], StaggerRise, 0.5) {
			t.Errorf("%s starts %.2f dp from its place, want %d", name, got.from[name], StaggerRise)
		}
		if i > 0 && got.first[name] <= got.first[names[i-1]] {
			t.Errorf("%s sets off in frame %d, with or before %s, in frame %d", name, got.first[name], names[i-1], got.first[names[i-1]])
		}
	}
	// Each is in its place at the end, where it stays, and the window is at rest, with no timer and no layer made.
	if len(frames) >= 120 {
		t.Fatal("the window still asks for frames after 120")
	}
	if last, after := frames[len(frames)-1], w.where(); !reflect.DeepEqual(after, last) {
		t.Errorf("the parts are not where they came to rest: %v and then %v", last, after)
	}
	primRests(t, w.tester, "the parts of the message have come in")
	if got := w.tester.Timers(); got != 0 {
		t.Errorf("the message holds %d timers", got)
	}
	if got := w.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were made for the entrance of the message: a rise is a pose, which makes none", got)
	}
}

// Each of the actions takes a turn of its own, one after the other: the four ways out of the page of a machine without vfox, which have no
// body, are on the turns 2, 3, 4 and 5, after the badge and the title, and the three actions of a message with a body on the turns 3, 4 and
// 5, after the body. No action travels with the one before it, nor with a pose of the row that holds them: each is StaggerRise dp below its
// place as it sets off, and none is further from it than a rise takes it, which is what a row that rose as one would have made it, on top
// of the turns that the actions have by themselves.
func TestEachActionOfAMessageTakesATurnOfItsOwn(t *testing.T) {
	t.Run("four actions and no body", func(t *testing.T) {
		m := stateShape{actions: 4}
		checkTurns(t, m, map[string]int{"badge": 0, "title": 1, "action 1": 2, "action 2": 3, "action 3": 4, "action 4": 5})
		frames := newStateWindow(t, false, m).entrance(120)
		got := starts(frames)
		for i := 2; i <= 4; i++ {
			if now, before := got.first[fmt.Sprint("action ", i)], got.first[fmt.Sprint("action ", i-1)]; now <= before {
				t.Errorf("action %d sets off in frame %d, with or before action %d, in frame %d", i, now, i-1, before)
			}
		}
		const overshoot = 0.15 * StaggerRise
		for f, frame := range frames {
			for _, name := range m.parts()[2:] {
				if off := frame[name] - frames[len(frames)-1][name]; off < -overshoot || off > StaggerRise+0.5 {
					t.Errorf("%s, frame %d: %.2f dp from its place, outside its way", name, f, off)
				}
			}
		}
	})
	t.Run("three actions and a body", func(t *testing.T) {
		checkTurns(t, stateShape{body: true, actions: 3}, map[string]int{"badge": 0, "title": 1, "body": 2, "action 1": 3, "action 2": 4, "action 3": 5})
	})
	t.Run("two actions, a body and what follows it", func(t *testing.T) {
		checkTurns(t, stateShape{body: true, extra: true, actions: 2}, map[string]int{"badge": 0, "title": 1, "body": 2, "extra": 3, "action 1": 4, "action 2": 5})
	})
}

// A single action takes the turn that the group of the actions took when it was one part: the one after the parts that come before it, and
// the message looks, with one, as it did.
func TestASingleActionTakesTheTurnThatTheGroupOfActionsTook(t *testing.T) {
	checkTurns(t, stateShape{body: true, extra: true, actions: 1}, map[string]int{"badge": 0, "title": 1, "body": 2, "extra": 3, "action 1": 4})
	checkTurns(t, stateShape{actions: 1}, map[string]int{"badge": 0, "title": 1, "action 1": 2})
}

// A part that is not there takes no turn: the turns are counted over the parts that there are, so that a message without a body, without
// what follows it or without actions leaves no gap among the rest.
func TestAPartThatIsNotThereTakesNoTurn(t *testing.T) {
	checkTurns(t, stateShape{extra: true, actions: 2}, map[string]int{"badge": 0, "title": 1, "extra": 2, "action 1": 3, "action 2": 4})
	checkTurns(t, stateShape{body: true, actions: 2}, map[string]int{"badge": 0, "title": 1, "body": 2, "action 1": 3, "action 2": 4})
	checkTurns(t, stateShape{body: true, extra: true}, map[string]int{"badge": 0, "title": 1, "body": 2, "extra": 3})
	checkTurns(t, stateShape{body: true}, map[string]int{"badge": 0, "title": 1, "body": 2})
	checkTurns(t, stateShape{}, map[string]int{"badge": 0, "title": 1})
}

// The turns after the eighth are no turns: the first StaggerMax parts of a message take part, and the ones after them are in their places
// from the start, as every part after the eighth of a group is. A message with eight parts has them all rise.
func TestThePartsAfterTheEighthTurnAreInTheirPlacesFromTheStart(t *testing.T) {
	checkTurns(t, stateShape{body: true, extra: true, actions: 4},
		map[string]int{"badge": 0, "title": 1, "body": 2, "extra": 3, "action 1": 4, "action 2": 5, "action 3": 6, "action 4": 7})
	checkTurns(t, stateShape{body: true, extra: true, actions: 6},
		map[string]int{"badge": 0, "title": 1, "body": 2, "extra": 3, "action 1": 4, "action 2": 5, "action 3": 6, "action 4": 7, "action 5": 8, "action 6": 9})
	checkTurns(t, stateShape{actions: 9},
		map[string]int{"badge": 0, "title": 1, "action 1": 2, "action 2": 3, "action 3": 4, "action 4": 5, "action 5": 6, "action 6": 7, "action 7": 8, "action 8": 9, "action 9": 10})
}

// Where the theme or the desktop asks for less motion every part is in its place in the first frame, and the window asks for no frame.
func TestThePartsOfAMessageAreInTheirPlacesAtOnceWhereNothingMoves(t *testing.T) {
	for _, theme := range []bool{true, false} {
		// A theme that moves nothing, or a desktop that asks for less motion with a theme that moves.
		env := testEnv(t, false)
		env.SetTheme(NewTheme(testSeed, false, theme, 1))
		o := motionOptions(false)
		if !theme {
			o = motionOptions(true)
		}
		m := stateShape{body: true, extra: true, actions: 3}
		w := &stateWindow{env: env, tester: newTester(t, env, func(k Ctx) { StatusMessage(k, m.spec(k)) }, 400, 500, o)}
		frames := w.entrance(20)
		got := starts(frames)
		for _, name := range m.parts() {
			if first, from := got.first[name], got.from[name]; first >= 0 || from != 0 {
				t.Errorf("theme that moves nothing %v: %s starts %.2f dp from its place and moves in frame %d", theme, name, from, first)
			}
		}
		if len(frames) > 3 {
			t.Errorf("theme that moves nothing %v: the window asked for %d frames", theme, len(frames))
		}
		primRests(t, w.tester, "nothing moves")
	}
}

// A message that is shown while its page is shown rises too, each of its parts on its turn, and a body that comes after the message did
// comes by itself, on the first turn, and does not wait for the parts that are in their places.
func TestAMessageThatIsShownLaterRisesAndABodyThatComesLaterRisesAlone(t *testing.T) {
	shown, body := ui.NewSignal(false), ui.NewSignal("")
	m := stateShape{extra: true, actions: 2}
	w := newStateWindowOf(t, false, 400, 500, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			Label(k, "The page", Type(BodyMedium), k.Colors().OnSurface)
			ui.Show(shown.Get, func() {
				StatusMessage(k, func() StatusSpec {
					spec := m.spec(k)
					spec.Body = body.Get()
					return spec
				}).Style(s.Grow(1))
			})
		})
	})
	// The page is shown and at rest for a while, as the pages of the application are as a change of state brings the message.
	w.tester.Frame()
	w.tester.Advance(3 * time.Second)
	primRests(t, w.tester, "the page is shown")
	shown.Set(true)
	got := starts(w.entrance(120))
	names := m.parts()
	for i, name := range names {
		if got.first[name] < 0 || got.from[name] < StaggerRise-0.5 {
			t.Errorf("%s of the message that is shown later starts %.2f dp from its place and sets off in frame %d", name, got.from[name], got.first[name])
		}
		if i > 0 && got.first[name] <= got.first[names[i-1]] {
			t.Errorf("%s of the message that is shown later sets off in frame %d, with or before %s, in frame %d", name, got.first[name], names[i-1], got.first[names[i-1]])
		}
	}
	primRests(t, w.tester, "the message has come in")

	// A body that comes later rises by itself: it sets off in the frame of the first turn, as the badge of the message did, and the parts
	// that are in their places stay in them.
	body.Set(stateBody)
	later := starts(w.entrance(120))
	if _, there := later.first["body"]; !there || later.first["body"] < 0 || later.from["body"] < StaggerRise-0.5 {
		t.Fatalf("the body that comes later does not rise: it starts %.2f dp from its place, in frame %d", later.from["body"], later.first["body"])
	}
	if later.first["body"] != got.first["badge"] {
		t.Errorf("the body that comes later sets off in frame %d, want frame %d, that of the first turn", later.first["body"], got.first["badge"])
	}
	for _, name := range names {
		if later.first[name] != -1 || later.from[name] != 0 {
			t.Errorf("%s moves as the body comes: it starts %.2f dp from its place and sets off in frame %d", name, later.from[name], later.first[name])
		}
	}
	primRests(t, w.tester, "the body has come in")
}

// The text of a message, and what its tree says, are the same whether its parts rise or not, in the same order; a change of its title does
// not make the parts rise again.
func TestTheTextOfAMessageIsTheSameWhetherItsPartsRiseOrNot(t *testing.T) {
	m := stateShape{body: true, extra: true, actions: 3}
	read := func(reduced bool) ([]string, []string, []ui.AccessInfo) {
		w := newStateWindow(t, reduced, m)
		w.tester.Advance(3 * time.Second)
		var tree []string
		for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
			tree = append(tree, string(n.Role)+"|"+n.Name+"|"+n.Text)
		}
		return tree, w.tester.Texts(), w.tester.AccessAll()
	}
	movingTree, movingTexts, movingAccess := read(false)
	stillTree, stillTexts, stillAccess := read(true)
	if !slices.Equal(movingTree, stillTree) {
		t.Errorf("the tree of the message that rises is %q, and %q where nothing moves", movingTree, stillTree)
	}
	if !slices.Equal(movingTexts, stillTexts) {
		t.Errorf("the texts of the message that rises are %q, and %q where nothing moves", movingTexts, stillTexts)
	}
	if !reflect.DeepEqual(movingAccess, stillAccess) {
		t.Errorf("what assistive technology reads of the message that rises is %+v, and %+v where nothing moves", movingAccess, stillAccess)
	}
	for _, text := range append([]string{stateTitle, stateBody, stateExtra}, m.action(0), m.action(1), m.action(2)) {
		if !slices.Contains(movingTexts, text) {
			t.Errorf("the message does not say %q: %q", text, movingTexts)
		}
	}

	// A change of the title is the text that follows it, and no entrance: the parts stay in their places.
	title := ui.NewSignal(stateTitle)
	w := newStateWindowOf(t, false, 400, 500, func(k Ctx) {
		StatusMessage(k, func() StatusSpec {
			spec := m.spec(k)
			spec.Title = title.Get()
			return spec
		})
	})
	w.entrance(120)
	title.Set("Nothing at all")
	frames := w.entrance(20)
	if !told(w.tester, "Nothing at all") || told(w.tester, stateTitle) {
		t.Errorf("the message does not say its new title: %q", w.tester.Texts())
	}
	for name, from := range starts(frames).from {
		if from != 0 {
			t.Errorf("%s is %.2f dp from its place after the title changed", name, from)
		}
	}
	primRests(t, w.tester, "the title has changed")
}

// referenceMessage is StatusMessage as it was made before its parts came in on turns: each part laid out where it is, the actions bare in
// the row that they are made into. The message that has its parts come in, with each action held in a box of its own, is held to what this
// one shows (TestTheActionsOfAMessageAreLaidOutAsTheyAreBareInTheirRow).
func referenceMessage[M StatusValue](k Ctx, spec M) ui.Element {
	m := follow[StatusSpec](spec)
	first := peek(m)
	cs := k.Colors()
	shape := first.Shape
	if shape == nil {
		shape = shapes.ShapeCookie9
	}
	colors := func() (background, foreground Color) {
		if m().IsError {
			return cs.ErrorContainer, cs.OnErrorContainer
		}
		return cs.SecondaryContainer, cs.OnSecondaryContainer
	}
	return ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(32)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(504), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
			badge := ui.Box().Style(s.Width(112), s.Height(112), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Margin(0, 0, 16, 0))
			badge.Draw(func(p *ui.Painter, r ui.Rect) {
				b, _ := peek2(colors)
				fillShape(p, shape.Cubics, r, 0, k.Now(b))
			})
			if changes[StatusSpec](spec) {
				ui.Effect(func() {
					colors()
					badge.Repaint()
				})
			}
			badge.Children(func() {
				Icon(k, func() string { return m().Icon }, 48, func() Color {
					_, f := colors()
					return f
				}, 1)
			})
			Label(k, func() string { return m().Title }, Emph(TitleLarge), cs.OnSurface, Centered(), Breakable())
			ui.Show(func() bool { return m().Body != "" }, func() {
				Label(k, func() string { return m().Body }, Type(BodyMedium), cs.OnSurfaceVariant, Centered(), Breakable())
			})
			if first.Extra != nil {
				ui.Column().Style(s.AlignSelf(s.Stretch), s.MinWidth(0), s.Gap(8), s.Margin(8, 0, 0, 0)).Children(first.Extra)
			}
			if len(first.Actions) > 0 {
				ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center), s.Margin(16, 0, 0, 0)).Children(func() {
					for _, action := range first.Actions {
						action()
					}
				})
			}
		})
	})
}

// pictureDiff says where two pictures first differ, and "" where they are the same.
func pictureDiff(a, b *image.RGBA) string {
	if a.Rect != b.Rect {
		return fmt.Sprintf("the sizes are %v and %v", a.Rect, b.Rect)
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return fmt.Sprintf("the first difference is at the pixel (%d, %d)", i%a.Stride/4, i/a.Stride)
		}
	}
	return ""
}

// compareWithBare holds the message of the shape m, in a window of width dp, at rest, to the one that has its actions bare in their row
// (referenceMessage): it shows the same nodes of the census, the same of what assistive technology reads, in the same order, and the same
// pixels.
func compareWithBare(t *testing.T, m stateShape, width float32) {
	t.Helper()
	held := newStateWindowOf(t, false, width, 900, func(k Ctx) { StatusMessage(k, func() StatusSpec { return m.spec(k) }) })
	bare := newStateWindowOf(t, false, width, 900, func(k Ctx) { referenceMessage(k, func() StatusSpec { return m.spec(k) }) })
	var nodes [2][]string
	for i, w := range []*stateWindow{held, bare} {
		w.tester.Advance(3 * time.Second)
		for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
			nodes[i] = append(nodes[i], fmt.Sprint(n.Role, "|", n.Name, "|", n.Text, "|", n.Rect))
		}
	}
	if !slices.Equal(nodes[0], nodes[1]) {
		t.Errorf("the nodes of the message with its actions in boxes are\n%q\nand where they are bare\n%q", nodes[0], nodes[1])
	}
	if a, b := readOf(held.tester), readOf(bare.tester); !reflect.DeepEqual(a, b) {
		t.Errorf("what assistive technology reads of the message with its actions in boxes is\n%+v\nand where they are bare\n%+v", a, b)
	}
	picture := held.tester.Image()
	if diff := pictureDiff(picture, bare.tester.Image()); diff != "" {
		t.Errorf("the picture of the message with its actions in boxes is not that of the one with them bare: %s", diff)
	}
	t.Logf("%d nodes, %d read by assistive technology, a picture of %v pixels", len(nodes[0]), len(held.tester.AccessAll()), picture.Rect.Size())
}

// A box that holds an action is laid out as the action was bare in its row: at rest, the message shows what the one that holds its actions
// bare shows, in the nodes of the census, in what assistive technology reads of them, in the order that it reads them, and in every
// pixel, where the row has room for the actions side by side, where it wraps them, and where an action is wider than the row.
func TestTheActionsOfAMessageAreLaidOutAsTheyAreBareInTheirRow(t *testing.T) {
	for _, width := range []float32{700, 400, 260, 160} {
		for _, m := range []stateShape{{actions: 1}, {body: true, actions: 3}, {actions: 4, wide: true}, {body: true, extra: true, actions: 4}} {
			t.Run(fmt.Sprintf("%d actions in %v dp, wide %v", m.actions, width, m.wide), func(t *testing.T) { compareWithBare(t, m, width) })
		}
	}
}

// What an action asks for itself, it is given inside its box as it was in its row: a margin, a size, to shrink or not, to be aligned
// apart. What it asks of the room that is left on its line, to grow or a width that fills the row, its box does not pass on: the box
// takes the room that the action needs (StatusSpec.Actions).
func TestTheStylesThatAnActionPutsOnItselfAreThoseOfItInsideItsBox(t *testing.T) {
	for _, c := range []struct {
		name  string
		attrs []s.Attr
	}{
		{"a margin", []s.Attr{s.Margin(4, 6, 4, 6)}},
		{"a margin across", []s.Attr{s.Margin(0, 12)}},
		{"a width", []s.Attr{s.Width(200)}},
		{"a height", []s.Attr{s.Height(56)}},
		{"a least width", []s.Attr{s.MinWidth(180)}},
		{"a greatest width", []s.Attr{s.MaxWidth(90)}},
		{"no shrinking", []s.Attr{s.NoShrink(true)}},
		{"no share of the shortage", []s.Attr{s.Shrink(0)}},
		{"to be aligned at the start", []s.Attr{s.AlignSelf(s.Start)}},
		{"to be aligned at the end", []s.Attr{s.AlignSelf(s.End)}},
		{"to be aligned at the middle", []s.Attr{s.AlignSelf(s.Center)}},
		{"to be stretched", []s.Attr{s.AlignSelf(s.Stretch)}},
		{"a height and to be aligned at the end", []s.Attr{s.Height(56), s.AlignSelf(s.End)}},
	} {
		for _, width := range []float32{700, 400, 160} {
			for _, actions := range []int{1, 3} {
				t.Run(fmt.Sprintf("%s, %d actions in %v dp", c.name, actions, width), func(t *testing.T) {
					compareWithBare(t, stateShape{actions: actions, wide: true, actionStyle: c.attrs}, width)
				})
			}
		}
	}
}

// The keyboard goes through the actions of a message in the order of their turns, which is the order that they are made in, as it did
// with the actions bare: the focus is on each in turn, by its name, and on no box.
func TestTheOrderOfFocusOfTheActionsOfAMessageIsTheOrderOfTheirTurns(t *testing.T) {
	for _, m := range []stateShape{{actions: 1}, {body: true, actions: 3}, {actions: 4}} {
		focus := func(w *stateWindow) (order []string) {
			w.tester.Advance(3 * time.Second)
			for range m.actions {
				w.tester.Key(0, ui.KeyTab)
				w.tester.Frame()
				for _, a := range w.tester.AccessAll() {
					if a.Focused {
						order = append(order, a.Name)
					}
				}
			}
			return order
		}
		held := focus(newStateWindowOf(t, false, 400, 900, func(k Ctx) { StatusMessage(k, func() StatusSpec { return m.spec(k) }) }))
		bare := focus(newStateWindowOf(t, false, 400, 900, func(k Ctx) { referenceMessage(k, func() StatusSpec { return m.spec(k) }) }))
		var want []string
		for i := range m.actions {
			want = append(want, m.action(i))
		}
		if !slices.Equal(held, want) || !slices.Equal(held, bare) {
			t.Errorf("%d actions: the focus goes through %q, where it goes through %q with the actions bare, want %q", m.actions, held, bare, want)
		}
	}
}

// An action is found and pressed where its box carries it: during its entrance, as the pose of the box shows it, and at rest, and no
// other action answers.
func TestAnActionOfAMessageIsPressedWhereItsBoxCarriesIt(t *testing.T) {
	var pressed []string
	m := stateShape{body: true, actions: 3, pressed: &pressed}
	w := newStateWindow(t, false, m)
	w.tester.Frame()
	w.tester.Frame()
	if !w.tester.Animating() && !w.tester.FrameRequested() {
		t.Fatal("the entrance is over before the press")
	}
	if err := w.tester.Click(m.action(2)); err != nil {
		t.Fatalf("no action to press as the parts rise: %v", err)
	}
	w.tester.Advance(3 * time.Second)
	if err := w.tester.Click(m.action(0)); err != nil {
		t.Fatalf("no action to press at rest: %v", err)
	}
	if want := []string{m.action(2), m.action(0)}; !slices.Equal(pressed, want) {
		t.Errorf("the actions that answered are %q, want %q", pressed, want)
	}
}

// The badge keeps the colours of the message, which follow it as it turns into an error and back, and the icon on it follows the spec.
func TestTheBadgeOfAMessageFollowsTheColoursAndTheIconOfItsSpec(t *testing.T) {
	failed := ui.NewSignal(false)
	w := newStateWindowOf(t, false, 400, 500, func(k Ctx) {
		StatusMessage(k, func() StatusSpec {
			spec := stateShape{body: true}.spec(k)
			spec.IsError = failed.Get()
			return spec
		})
	})
	env := w.env
	w.entrance(120)
	cs := env.Theme().Colors
	look := func() (colour [2]s.Color) {
		var badge *Node
		for _, n := range env.Reg.Snapshot(w.tester.Frame) {
			if n.Role == RoleIcon {
				badge = n
			}
		}
		if badge == nil {
			t.Fatal("the message shows no icon")
		}
		// A point on the shape, off the icon on it.
		picture := w.tester.Image()
		scale := float32(picture.Bounds().Dx()) / 400
		x, y := badge.Rect.X+badge.Rect.W/2-30, badge.Rect.Y+badge.Rect.H/2
		return [2]s.Color{colourAt(picture, scale, x, y), badge.Color}
	}
	if got := look(); got[0] != cs.SecondaryContainer || got[1] != cs.OnSecondaryContainer {
		t.Errorf("the badge is %v with an icon of %v, want %v and %v", got[0], got[1], cs.SecondaryContainer, cs.OnSecondaryContainer)
	}
	failed.Set(true)
	w.entrance(20)
	if got := look(); got[0] != cs.ErrorContainer || got[1] != cs.OnErrorContainer {
		t.Errorf("the badge of a message that failed is %v with an icon of %v, want %v and %v", got[0], got[1], cs.ErrorContainer, cs.OnErrorContainer)
	}
	failed.Set(false)
	w.entrance(20)
	if got := look(); got[0] != cs.SecondaryContainer {
		t.Errorf("the badge of a message that no longer fails is %v, want %v", got[0], cs.SecondaryContainer)
	}
	primRests(t, w.tester, "the message changed its colours")
}

// The badge keeps the path of its shape for its box, and draws it where the box is: where the window is resized and the message with it,
// the shape is drawn in its new place and no longer in the old.
func TestTheBadgeOfAMessageIsDrawnWhereItsBoxMovesToWhenTheWindowIsResized(t *testing.T) {
	w := newStateWindow(t, false, stateShape{body: true})
	w.entrance(120)
	cs := w.env.Theme().Colors
	// A point 30 dp left of the middle of the icon on the badge: on the shape, and off the icon.
	badge := func() (x, y float32) {
		for _, n := range w.env.Reg.Snapshot(w.tester.Frame) {
			if n.Role == RoleIcon {
				return n.Rect.X + n.Rect.W/2 - 30, n.Rect.Y + n.Rect.H/2
			}
		}
		t.Fatal("the message shows no icon")
		return 0, 0
	}
	colour := func(x, y float32) s.Color {
		picture := w.tester.Image()
		return colourAt(picture, float32(picture.Bounds().Dx())/400, x, y)
	}
	x, y := badge()
	if got := colour(x, y); got != cs.SecondaryContainer {
		t.Fatalf("the badge is %v where it is made, want %v", got, cs.SecondaryContainer)
	}
	w.tester.Resize(400, 800)
	w.entrance(120)
	movedX, movedY := badge()
	if movedY-y < 100 {
		t.Fatalf("the badge is at %.1f dp from the top of the window, from %.1f: it did not move with the room", movedY, y)
	}
	if got := colour(movedX, movedY); got != cs.SecondaryContainer {
		t.Errorf("the badge is %v where the box of the badge moved to, want %v", got, cs.SecondaryContainer)
	}
	if got := colour(x, y); got == cs.SecondaryContainer {
		t.Errorf("the badge is still drawn where its box was, with the colour %v", got)
	}
}

// A frame of the window at rest allocates nothing, and a frame in which the parts of a message rise allocates what the toolkit allocates
// to fill a path (one), which the badge draws again in each frame from the one that it keeps (shapeFill, as the mark of a calm page
// does): the rise is a pose and allocates nothing, and the badge that made its path afresh in each frame allocated eleven times. It is so
// for a message of eight parts, whose four actions are boxes that rise, each with a button in it. The allocations are counted over the
// frames together, with every one recorded, and not as an average, which is a whole number of them and would leave one in a few frames
// uncounted. The count is of the whole process, where the harness and the renderer take a buffer anew now and then, more often on a
// busy machine: it is the least of three windows, as what the message allocates of its own it allocates in each of them.
func TestTheEntranceOfAMessageAllocatesNothingPerFrameOfItsOwn(t *testing.T) {
	if raceDetector {
		t.Skip("the race detector allocates more")
	}
	const frames = 5
	var rising, rest testsupport.AllocationSites
	for try := range 3 {
		w := newStateWindow(t, false, stateShape{body: true, extra: true, actions: 4})
		// The first frames make the path of the badge, set the texts and grow what the toolkit keeps of a scene; the frames after them
		// are counted, and each is one of the entrance.
		for range 8 {
			w.tester.Frame()
		}
		counted := testsupport.Allocations(func() {
			for range frames {
				w.tester.Frame()
			}
		})
		if !w.tester.FrameRequested() && !w.tester.Animating() {
			t.Fatal("the entrance was over before the frames that were counted")
		}
		w.tester.Advance(3 * time.Second)
		primRests(t, w.tester, "the message has come in")
		still := testsupport.Allocations(func() {
			for range 30 {
				w.tester.Frame()
			}
		})
		// From mygo beta.19 the toolkit notes where a pose put the text of an element, to keep it on whole pixels: once per element,
		// the first time that it is between them, and not in each frame.
		maps.DeleteFunc(counted, func(site string, _ int) bool {
			return strings.Contains(site, "ui.(*engine).watches ") || strings.Contains(site, "ui.(*moveWatch).rests ") ||
				strings.Contains(site, "ui.(*engine).mark ")
		})
		if try == 0 || counted.Total() < rising.Total() {
			rising = counted
		}
		if try == 0 || still.Total() < rest.Total() {
			rest = still
		}
	}
	if rest.Total() != 0 {
		t.Errorf("30 frames of a window at rest allocate %d times: %v", rest.Total(), rest)
	}
	switch got := rising.Total(); {
	case got == 0:
		t.Error("no allocation was recorded in the frames in which the badge draws its path again: the count sees nothing, or the toolkit fills a path without one now, which makes the bound none")
	case got > frames:
		t.Errorf("%d frames in which the parts of a message rise allocate %d times, where the toolkit takes one to fill the path of the badge in each: %v", frames, got, rising)
	}
}

// entranceFrames times the frames of an entrance: the window makes what build makes, in a page that is shown, over and over, as the
// benchmark asks for frames, and what is timed is the frames in which it comes in. The two frames that unmake it and make it are left
// out, and so are the frames at rest, which draw nothing. Neither benchmark holds a frame to a time: run them to read the numbers,
//
//	go -C mygo test ./ui/kit -run '^$' -bench 'TheEntranceOf' -benchtime 300x
func entranceFrames(b *testing.B, build func(k Ctx)) {
	env := testEnv(b, false)
	env.SetTheme(NewTheme(testSeed, false, false, 1))
	shown := ui.NewSignal(false)
	tester := newTester(b, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Show(shown.Get, func() { build(k) })
		})
	}, 400, 500, motionOptions(false))
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if !tester.FrameRequested() && !tester.Animating() {
			b.StopTimer()
			shown.Set(false)
			tester.Frame()
			shown.Set(true)
			tester.Frame()
			b.StartTimer()
		}
		tester.Frame()
	}
}

// BenchmarkAFrameOfTheEntranceOfAMessage is a frame in which the parts of a message come in, one after the other, in the forms that
// it has: with the badge and the title, and then each of the other parts added to it, the actions one and four.
func BenchmarkAFrameOfTheEntranceOfAMessage(b *testing.B) {
	for _, c := range []struct {
		name  string
		shape stateShape
	}{
		{"the badge and the title", stateShape{}},
		{"with a body", stateShape{body: true}},
		{"with what follows it", stateShape{body: true, extra: true}},
		{"with an action", stateShape{body: true, extra: true, actions: 1}},
		{"with four actions", stateShape{body: true, extra: true, actions: 4}},
	} {
		b.Run(c.name, func(b *testing.B) {
			entranceFrames(b, func(k Ctx) {
				StatusMessage(k, func() StatusSpec { return c.shape.spec(k) }).Style(s.Grow(1))
			})
		})
	}
}

// BenchmarkAFrameOfTheEntranceOfFiveLines is a frame in which five lines of text come in on the same turns, with the same rise: what
// the message adds to it is the shape that its badge fills and the icon on it, and the buttons of its actions.
func BenchmarkAFrameOfTheEntranceOfFiveLines(b *testing.B) {
	entranceFrames(b, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			for i := range 5 {
				RiseIn(k, Label(k, fmt.Sprint("Line ", i), Type(BodyMedium), k.Colors().OnSurface), i)
			}
		})
	})
}
