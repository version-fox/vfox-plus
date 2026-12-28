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

// The colours of a window flow into those of the theme that is chosen (docs/en/dev/design-system.md#settings-in-motion): the
// environment shows a copy of the chosen theme in the colours between the two for as long as they move, and the chosen theme itself,
// the same pointer, once they have arrived. The frames are stepped on the virtual clock of the tester, 16 ms each.

import (
	"math"
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// flowSeed is the seed of a theme whose colours are none of the colours of the theme of the test seed.
const flowSeed uint32 = 0xFF3F7D58

// flowFrames is how many frames a flow takes at most in these tests, which stop at it; the slow spring of effects settles in about 23.
const flowFrames = 25

// The places, in dp, where the tests read what the window draws: the surface of the window, a box in the primary colour, and a pane.
var (
	flowSurface = [2]float32{150, 90}
	flowPrimary = [2]float32{10, 10}
	flowPane    = [2]float32{10, 30}
)

// flowWindow is a window whose page is drawn in colours of the theme that bindings follow, as the components of the kit are: the
// surface of the window, a box in the primary colour, and a pane.
type flowWindow struct {
	env    *Env
	tester *ui.Tester
}

// flowPage is the page of the window.
func flowPage(k Ctx) {
	cs := k.Colors()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(cs.Surface)).Children(func() {
		ui.Box().Style(s.Width(60), s.Height(20), k.Background(cs.Primary))
		ui.Box().Style(s.Width(60), s.Height(20), k.Background(cs.Pane))
	})
}

// newFlowWindow makes the window of the page, in the theme first, which the environment is given before the window is made, as the
// application gives it, and paints its first frame.
func newFlowWindow(t *testing.T, first *Theme, o ui.TesterOptions) *flowWindow {
	t.Helper()
	env := testEnv(t, first.Dark)
	env.SetTheme(first)
	return &flowWindow{env: env, tester: newTester(t, env, flowPage, 200, 100, o)}
}

// colourOf is the colour that the window draws at a place, which the last frame painted.
func (w *flowWindow) colourOf(at [2]float32) s.Color {
	img := w.tester.Image()
	return colourAt(img, float32(img.Bounds().Dx())/200, at[0], at[1])
}

// moves reports whether the window asks for another frame.
func (w *flowWindow) moves() bool { return w.tester.FrameRequested() || w.tester.Animating() }

// settle steps the window a frame at a time for as long as it asks for one, at most limit frames, and reads what it shows after each
// of them. It returns how many frames it took.
func (w *flowWindow) settle(limit int, read func()) int {
	frames := 0
	for frames < limit && w.moves() {
		w.tester.Frame()
		frames++
		if read != nil {
			read()
		}
	}
	return frames
}

// lightness is how light a colour is in OKLab, from 0 to 1.
func lightness(c s.Color) float64 { return labOf(c).l }

// labDistance is how far apart two colours are in OKLab.
func labDistance(a, b s.Color) float64 {
	x, y := labOf(a), labOf(b)
	return math.Sqrt((x.l-y.l)*(x.l-y.l) + (x.a-y.a)*(x.a-y.a) + (x.b-y.b)*(x.b-y.b))
}

// flowSink keeps what the tests that count allocations make from being left out.
var flowSink Palette

// The colours of the palette that a flow goes through are all of its colours, each once.
func TestThePaletteMixesEveryColourItHas(t *testing.T) {
	// The list of the fields has each colour of the palette once, so that a colour that is added to the palette and not to the list is
	// found here, and not as a colour that does not flow.
	var listed Palette
	fields := listed.fields()
	for i, colour := range fields {
		*colour = s.RGB(uint8(i+1), uint8(i+1), 7)
	}
	value := reflect.ValueOf(listed)
	if value.NumField() != len(fields) {
		t.Fatalf("the palette has %d colours, and the list of its fields %d", value.NumField(), len(fields))
	}
	seen := map[s.Color]string{}
	for i := range value.NumField() {
		name := value.Type().Field(i).Name
		colour, ok := value.Field(i).Interface().(s.Color)
		if !ok {
			t.Fatalf("the field %s of the palette is not a colour", name)
		}
		if !colour.IsSet() {
			t.Errorf("the colour %s of the palette is not in the list of its fields", name)
		}
		if other, twice := seen[colour]; twice {
			t.Errorf("the colours %s and %s of the palette are the same one in the list of its fields", name, other)
		}
		seen[colour] = name
	}

	// The ends of a mix are the palettes themselves, to the byte, and a palette mixed with itself stays.
	light, dark := PaletteFor(testSeed, false), PaletteFor(testSeed, true)
	if light.Mix(dark, 0) != light || light.Mix(dark, -3) != light || light.Mix(dark, 1) != dark || light.Mix(dark, 4) != dark || light.Mix(light, 0.5) != light {
		t.Error("the ends of the mix of two palettes are not the palettes themselves, to the byte")
	}
	// Between them, each colour that is not the same in both is neither of them, and one that is stays.
	middle := light.Mix(dark, 0.5)
	from, to, between := reflect.ValueOf(light), reflect.ValueOf(dark), reflect.ValueOf(middle)
	for i := range between.NumField() {
		name := between.Type().Field(i).Name
		a, b, m := from.Field(i).Interface().(s.Color), to.Field(i).Interface().(s.Color), between.Field(i).Interface().(s.Color)
		switch {
		case a == b && m != a:
			t.Errorf("the colour %s is %v in both palettes, and %v in the mix", name, a, m)
		case a != b && (m == a || m == b):
			t.Errorf("the colour %s is %v in the light palette and %v in the dark, and %v in the middle of them", name, a, b, m)
		}
	}
}

// near reports whether a channel of a colour is within one of the byte that was meant: the colours go through OKLab and back.
func near(got, want uint8) bool { return int(got) >= int(want)-1 && int(got) <= int(want)+1 }

// Colours mix in OKLab, where the middle of two is the one that a person sees as the middle, and keep their alpha.
func TestColoursMixInOKLabAndKeepTheirAlpha(t *testing.T) {
	// Black and white mix to the grey of half the lightness, 99 of 255 in sRGB, and not to the 128 that the mean of the bytes is,
	// which looks lighter than the middle.
	grey := mixColour(s.RGB(0, 0, 0), s.RGB(255, 255, 255), 0.5)
	if !near(grey.R, 99) || !near(grey.G, 99) || !near(grey.B, 99) {
		t.Errorf("the middle of black and white is %v, want a grey of 99", grey)
	}
	// Alpha mixes as it is, and the colour that it is of stays.
	half := mixColour(s.RGBA(10, 20, 30, 0.2), s.RGBA(10, 20, 30, 0.8), 0.5)
	if !near(half.A, 128) || !near(half.R, 10) || !near(half.G, 20) || !near(half.B, 30) {
		t.Errorf("the middle of a colour at 0.2 and at 0.8 of its alpha is %v, want the colour at 0.5", half)
	}
	// A colour that is not there has no colour to take along: the mix of it and another is the other one, in the alpha between.
	fade := mixColour(s.Transparent, s.RGB(200, 50, 50), 0.5)
	if !near(fade.A, 128) || !near(fade.R, 200) || !near(fade.G, 50) || !near(fade.B, 50) {
		t.Errorf("the middle of nothing and a red is %v, want the red at half of its alpha", fade)
	}
	// The same colour is the same in every step, to the byte, and the ends are the colours.
	red := s.RGB(200, 50, 50)
	for _, step := range []float32{-1, 0, 0.01, 0.5, 0.99, 1, 2} {
		if got := mixColour(red, red, step); got != red {
			t.Errorf("a colour mixed with itself at %v is %v, want %v", step, got, red)
		}
	}
	if got := mixColour(s.RGB(1, 2, 3), red, 0); got != s.RGB(1, 2, 3) {
		t.Errorf("the start of a mix is %v", got)
	}
	if got := mixColour(s.RGB(1, 2, 3), red, 1); got != red {
		t.Errorf("the end of a mix is %v", got)
	}
	// A middle that is outside of the gamut of sRGB, as that of two bright colours of other hues can be, is cut to its edge: no channel
	// wraps round, and what is drawn stays opaque.
	for _, step := range []float32{0.1, 0.3, 0.5, 0.7, 0.9} {
		got := mixColour(s.RGB(0, 255, 0), s.RGB(255, 0, 255), step)
		if got.A != 255 || !got.IsSet() {
			t.Errorf("a mix of two opaque colours is %v at %v", got, step)
		}
	}
}

// A mix of two palettes makes nothing, and the theme that a frame of the flow shows is one copy of the chosen theme.
func TestTheMixOfTwoPalettesAllocatesNothingAndABlendedThemeIsOneCopy(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	if got := testing.AllocsPerRun(100, func() { flowSink = light.Colors.Mix(dark.Colors, 0.4) }); got != 0 {
		t.Errorf("the mix of two palettes allocates %v times", got)
	}
	var shown *Theme
	if got := testing.AllocsPerRun(100, func() { shown = blended(light, dark, 0.4) }); got != 1 {
		t.Errorf("the theme that a frame shows is %v allocations, want one copy", got)
	}
	if shown.Dark != dark.Dark || shown.Motion != dark.Motion || shown.TextScale != dark.TextScale || shown.Colors == dark.Colors || shown.Colors == light.Colors {
		t.Error("the blended theme is the chosen theme but for its colours, which are between the two")
	}
}

// The colours of the window flow from the theme that it shows to the one that is chosen: at once it is the chosen theme but for its
// colours, which go through those between the two, in each frame others, and arrive at the chosen theme itself, the same pointer,
// in a bounded time, after which the window asks for no frame and holds no timer; what the page draws with them follows in each frame
// and makes no layer.
func TestTheColoursOfAWindowFlowToTheThemeThatIsChosenAndArriveAtItsPointer(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	light.StandApart()
	dark.StandApart()
	w := newFlowWindow(t, light, motionOptions(false))
	w.tester.Frame()
	primRests(t, w.tester, "the window has painted its first frame")
	if got := w.colourOf(flowSurface); got != light.Colors.Surface {
		t.Fatalf("the window draws its surface in %v before the flow, want %v", got, light.Colors.Surface)
	}
	layers := w.tester.Stats().Layers

	w.env.SetTheme(dark)
	shown := w.env.Theme()
	if shown == dark {
		t.Fatal("the window shows the chosen theme as it is chosen, which its colours should flow to")
	}
	if !shown.Dark || shown.Motion != dark.Motion || shown.TextScale != dark.TextScale || shown.Transitions != dark.Transitions {
		t.Error("what is not a colour of the shown theme is not the chosen theme's at once")
	}
	if shown.Colors != light.Colors || shown.Layers != light.Layers {
		t.Error("the colours of the shown theme are not those that the window showed, at the start of the flow")
	}
	if w.env.Chosen() != dark {
		t.Error("the chosen theme is not the theme that was chosen")
	}
	if !w.moves() {
		t.Fatal("the window asks for no frame for the flow")
	}

	var surfaces, primaries, panes, drawn []s.Color
	frames := w.settle(flowFrames+10, func() {
		now := w.env.Theme()
		surfaces, primaries, panes = append(surfaces, now.Colors.Surface), append(primaries, now.Colors.Primary), append(panes, now.Layers.Pane)
		drawn = append(drawn, w.colourOf(flowSurface))
	})
	t.Logf("the colours flowed in %d frames of 16 ms", frames)
	if frames > flowFrames || frames < 10 {
		t.Fatalf("the flow took %d frames, want between 10 and %d", frames, flowFrames)
	}
	for _, c := range []struct {
		name     string
		colour   []s.Color
		from, to s.Color
	}{
		{"surface", surfaces, light.Colors.Surface, dark.Colors.Surface},
		{"primary", primaries, light.Colors.Primary, dark.Colors.Primary},
		{"pane", panes, light.Layers.Pane, dark.Layers.Pane},
	} {
		// Frames 5 and 6 are in between the two, and are not the same.
		for _, frame := range []int{4, 5} {
			if got := c.colour[frame]; got == c.from || got == c.to {
				t.Errorf("the %s in frame %d is %v, which is one of the ends of the flow, %v and %v", c.name, frame+1, got, c.from, c.to)
			}
		}
		if c.colour[4] == c.colour[5] {
			t.Errorf("the %s is the same, %v, in frames 5 and 6", c.name, c.colour[4])
		}
		// It goes from the one to the other without turning back, and is between the two all the way.
		direction := 1.0
		if lightness(c.to) < lightness(c.from) {
			direction = -1
		}
		low, high := min(lightness(c.from), lightness(c.to)), max(lightness(c.from), lightness(c.to))
		for i, got := range c.colour {
			if l := lightness(got); l < low-0.005 || l > high+0.005 {
				t.Errorf("the %s in frame %d is %v, which is not between %v and %v", c.name, i+1, got, c.from, c.to)
			}
			if i > 0 && direction*(lightness(got)-lightness(c.colour[i-1])) < -0.005 {
				t.Errorf("the %s turns back in frame %d, from %v to %v", c.name, i+1, c.colour[i-1], got)
			}
		}
	}
	// What the page draws with them follows in each frame: the colour that is on the screen is that of the frame, and changes while
	// the colours move.
	changes := 0
	for i, got := range drawn {
		if got != surfaces[i] {
			t.Errorf("the window draws its surface in %v in frame %d, where the theme that it shows has %v", got, i+1, surfaces[i])
		}
		if i > 0 && got != drawn[i-1] {
			changes++
		}
	}
	if changes < 10 {
		t.Errorf("the surface of the window changes in %d frames of the flow, want one in most of them", changes)
	}

	// The end is the chosen theme itself, and the window is at rest, without a timer.
	if w.env.Theme() != dark {
		t.Error("the window does not show the chosen theme itself, the same pointer, once the flow has arrived")
	}
	for _, c := range []struct {
		name string
		at   [2]float32
		want s.Color
	}{{"surface", flowSurface, dark.Colors.Surface}, {"primary box", flowPrimary, dark.Colors.Primary}, {"pane", flowPane, dark.Layers.Pane}} {
		if got := w.colourOf(c.at); got != c.want {
			t.Errorf("the window draws its %s in %v after the flow, want %v", c.name, got, c.want)
		}
	}
	if got := w.tester.Timers(); got != 0 {
		t.Errorf("the window holds %d timers after the flow", got)
	}
	primRests(t, w.tester, "the colours have flowed")
	if got := w.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were made for the flow of the colours", got)
	}
}

// A theme that is chosen while the colours flow makes them go on from where they are, with no jump, to the new theme; the flow that
// it starts takes as long as the first, and ends at the pointer of the theme that was chosen last.
func TestAThemeThatIsChosenWhileTheColoursFlowTakesThemOnFromWhereTheyAre(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	other := NewTheme(flowSeed, false, false, 1)
	for _, c := range []struct {
		name string
		next *Theme
	}{
		{"back to the one that it left", light},
		{"on to a third", other},
	} {
		w := newFlowWindow(t, light, motionOptions(false))
		w.tester.Frame()
		w.env.SetTheme(dark)
		w.settle(8, nil)
		cut := w.env.Theme()
		if cut == dark || cut == light || cut.Colors.Surface == light.Colors.Surface || cut.Colors.Surface == dark.Colors.Surface {
			t.Fatalf("%s: the colours are not on their way after 8 frames: %v", c.name, cut.Colors.Surface)
		}
		w.env.SetTheme(c.next)
		// The colours that the window shows are those that it showed, and not a jump to the end of the first flow or to the start of
		// the second.
		if now := w.env.Theme(); now.Colors != cut.Colors || now.Layers != cut.Layers || now == c.next {
			t.Errorf("%s: the colours jumped as the theme was chosen: %v after %v", c.name, now.Colors.Surface, cut.Colors.Surface)
		}
		var surfaces []s.Color
		frames := w.settle(flowFrames+10, func() { surfaces = append(surfaces, w.env.Theme().Colors.Surface) })
		if frames > flowFrames || frames < 10 {
			t.Errorf("%s: the flow that was started took %d frames, want between 10 and %d", c.name, frames, flowFrames)
		}
		// Its first frame is nearer to the new theme than the colour that it left, and is not the new theme yet.
		if now, to := surfaces[0], c.next.Colors.Surface; now == cut.Colors.Surface || now == to || labDistance(now, to) >= labDistance(cut.Colors.Surface, to) {
			t.Errorf("%s: the first frame shows %v, from %v on its way to %v", c.name, now, cut.Colors.Surface, to)
		}
		if w.env.Theme() != c.next || w.env.Chosen() != c.next {
			t.Errorf("%s: the flow did not end at the theme that was chosen last", c.name)
		}
		primRests(t, w.tester, c.name)
	}
}

// A theme that the window cannot show moving it takes at once, the same pointer, and asks for no frame for it.
func TestAThemeIsTheChosenOneAtOnceWhereTheWindowCannotShowItMove(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	reduced := NewTheme(flowSeed, true, true, 1)
	larger := NewTheme(testSeed, false, false, 1.5)

	// Before it has painted a frame, the window has nothing to flow from: the theme that the application chooses as the window is made,
	// as the desktop does in a watch of its settings, is the window's from its first frame.
	{
		env := testEnv(t, false)
		env.SetTheme(light)
		choice := ui.NewSignal(dark)
		newTester(t, env, func(k Ctx) {
			ui.Watch(choice.Get, func(theme, _ *Theme) { env.SetTheme(theme) })
			flowPage(k)
		}, 200, 100, motionOptions(false))
		if env.Theme() != dark {
			t.Error("a theme that is chosen as the window is made is not shown at once")
		}
	}
	// The first theme that the application chooses replaces the one that the environment was made with, even after a frame.
	{
		env := testEnv(t, false)
		w := &flowWindow{env: env, tester: newTester(t, env, flowPage, 200, 100, motionOptions(false))}
		w.tester.Frame()
		env.SetTheme(dark)
		if env.Theme() != dark {
			t.Error("the first theme that is chosen is not shown at once")
		}
		if frames := w.settle(flowFrames, nil); frames > 2 {
			t.Errorf("the window asked for %d frames for the first theme", frames)
		}
		primRests(t, w.tester, "the first theme")
	}
	// Where no window is made, there is none to flow.
	{
		env := testEnv(t, false)
		env.SetTheme(light)
		env.SetTheme(dark)
		if env.Theme() != dark {
			t.Error("a theme that is chosen where no window is made is not shown at once")
		}
	}
	for _, c := range []struct {
		name    string
		options ui.TesterOptions
		next    *Theme
	}{
		{"a theme that moves nothing", motionOptions(false), reduced},
		{"a desktop that asks for less motion", motionOptions(true), dark},
		{"colours that are the shown ones", motionOptions(false), larger},
	} {
		w := newFlowWindow(t, light, c.options)
		w.tester.Frame()
		w.env.SetTheme(c.next)
		if w.env.Theme() != c.next {
			t.Errorf("%s: the theme is not shown at once", c.name)
		}
		if frames := w.settle(flowFrames, nil); frames > 2 {
			t.Errorf("%s: the window asked for %d frames", c.name, frames)
		}
		if got := w.colourOf(flowSurface); got != c.next.Colors.Surface {
			t.Errorf("%s: the window draws its surface in %v, want %v", c.name, got, c.next.Colors.Surface)
		}
		primRests(t, w.tester, c.name)
	}

	// A theme that moves nothing, chosen while the colours flow, ends the flow where it is.
	w := newFlowWindow(t, light, motionOptions(false))
	w.tester.Frame()
	w.env.SetTheme(dark)
	w.settle(8, nil)
	w.env.SetTheme(reduced)
	if w.env.Theme() != reduced {
		t.Error("a theme that moves nothing, chosen while the colours flow, is not shown at once")
	}
	if frames := w.settle(flowFrames, nil); frames > 2 {
		t.Errorf("the window asked for %d frames after the flow was ended", frames)
	}
	primRests(t, w.tester, "the flow was ended")
	if got := w.colourOf(flowSurface); got != reduced.Colors.Surface {
		t.Errorf("the window draws its surface in %v after the flow was ended, want %v", got, reduced.Colors.Surface)
	}
}

// The colours flow as the system changes its appearance too, for a window that has a light theme and a dark one, to the pointer of
// the one that it is in; themes of another size of text, of the same colours, replace them at once.
func TestTheColoursFlowAsTheSystemChangesItsAppearance(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	env := testEnv(t, false)
	env.SetThemes(light, dark)
	tester := newTester(t, env, flowPage, 200, 100, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{TextScale: 1}})
	w := &flowWindow{env: env, tester: tester}
	// A window that opens in the dark is in the dark theme at once, and does not flow to it from the light one.
	if env.Theme() != dark {
		t.Fatal("a window that opens in the dark does not show the dark theme at once")
	}
	tester.Frame()
	primRests(t, tester, "the window opened in the dark")

	var surfaces []s.Color
	tester.SetDark(false)
	// The step ends with a frame: the colours are on their way, in the theme of the light.
	if shown := env.Theme(); shown == light || shown.Dark || shown.Colors == dark.Colors || shown.Colors == light.Colors {
		t.Errorf("the window shows %v, as the system turns light: want the light theme but for its colours, which flow", shown.Colors.Surface)
	}
	frames := w.settle(flowFrames+10, func() { surfaces = append(surfaces, env.Theme().Colors.Surface) })
	t.Logf("the colours flowed to the light in %d more frames", frames)
	if frames < 8 || frames > flowFrames {
		t.Errorf("the flow to the light took %d more frames, want between 8 and %d", frames, flowFrames)
	}
	if surfaces[3] == dark.Colors.Surface || surfaces[3] == light.Colors.Surface || surfaces[3] == surfaces[4] {
		t.Errorf("the surface in frames 5 and 6 of the flow is %v and %v, between %v and %v", surfaces[3], surfaces[4], dark.Colors.Surface, light.Colors.Surface)
	}
	if env.Theme() != light {
		t.Error("the window does not show the light theme itself once the flow has arrived")
	}
	primRests(t, tester, "the colours have flowed to the light")

	tester.SetDark(true)
	frames = w.settle(flowFrames+10, nil)
	if frames < 8 || frames > flowFrames || env.Theme() != dark {
		t.Errorf("the flow back to the dark took %d more frames, and ended at the dark theme itself: %v", frames, env.Theme() == dark)
	}
	primRests(t, tester, "the colours have flowed to the dark")

	// Themes of another size of text, in the same colours, take the place of the two at once, in the appearance that it is in.
	larger, largerDark := NewTheme(testSeed, false, false, 2), NewTheme(testSeed, true, false, 2)
	env.SetThemes(larger, largerDark)
	tester.Frame()
	if env.Theme() != largerDark || env.Chosen() != largerDark {
		t.Error("themes of another size of text did not replace the two at once")
	}
	if frames = w.settle(flowFrames, nil); frames > 2 {
		t.Errorf("the window asked for %d frames for a size of text", frames)
	}
	primRests(t, tester, "the size of text changed")
	// A flow that the system cuts short by changing its appearance again goes back from where it is.
	tester.SetDark(false)
	w.settle(8, nil)
	tester.SetDark(true)
	if frames = w.settle(flowFrames+10, nil); frames > flowFrames || env.Theme() != largerDark {
		t.Errorf("the flow that was cut short took %d frames and ended at the dark theme: %v", frames, env.Theme() == largerDark)
	}
	primRests(t, tester, "the appearance changed twice")
}

// A window asks for frames only while its colours flow: none before, a frame at a time while they do, and none after, with no timer.
func TestAWindowAsksForFramesOnlyWhileTheColoursFlow(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	w := newFlowWindow(t, light, motionOptions(false))
	w.tester.Frame()
	primRests(t, w.tester, "before the theme is chosen")
	if got := w.tester.Timers(); got != 0 {
		t.Errorf("%d timers before the flow", got)
	}
	w.env.SetTheme(dark)
	before := w.tester.Stats().Frames
	frames := w.settle(flowFrames+10, nil)
	// A frame of the flow paints, which each one counts; none is drawn that the window did not ask for.
	if got := w.tester.Stats().Frames - before; got > frames || got < 10 {
		t.Errorf("the window drew %d frames of the %d that it asked for", got, frames)
	}
	if got := w.tester.Timers(); got != 0 {
		t.Errorf("%d timers after the flow", got)
	}
	primRests(t, w.tester, "after the flow")
}

// The widgets of mygo itself take the chosen theme once as the flow starts and once as it ends, and are not given a theme in each frame
// between, which makes mygo resolve its styles again.
func TestTheWidgetsOfMygoTakeTheChosenThemeOnceAsTheFlowStartsAndOnceAsItEnds(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	w := newFlowWindow(t, light, motionOptions(false))
	w.tester.Frame()
	last := w.env.ctx.Theme()
	if last.Dark {
		t.Fatal("the widgets of mygo are in the dark before the dark theme is chosen")
	}
	w.env.SetTheme(dark)
	given := 0
	frames := w.settle(flowFrames+10, func() {
		if now := w.env.ctx.Theme(); now != last {
			given++
			if given == 1 && (!now.Dark || now.Background != dark.Layers.Window) {
				t.Errorf("the widgets of mygo took %v, which is not the chosen theme, at the start of the flow", now.Background)
			}
			last = now
		}
	})
	if given != 2 {
		t.Errorf("the widgets of mygo were given a theme %d times in the %d frames of the flow, want twice", given, frames)
	}
	if last.Background != dark.Layers.Window || last.Text != dark.Colors.OnSurface {
		t.Error("the widgets of mygo do not end in the colours of the chosen theme")
	}
}

// What a frame of the flow costs, in allocations: the copy of the chosen theme, and nothing that the mix makes.
func TestAFrameOfTheFlowAllocatesOneThemeAndMakesNoLayer(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	w := newFlowWindow(t, light, motionOptions(false))
	w.tester.Frame()
	w.env.SetTheme(dark)
	w.settle(3, nil)
	layers := w.tester.Stats().Layers
	// The step shows the theme at a point of the flow: the one copy of the theme, and the write of the signal that the bindings follow.
	got := testing.AllocsPerRun(50, func() { w.env.step(0.5) })
	t.Logf("a step of the flow allocates %v times", got)
	if got > 1 {
		t.Errorf("a step of the flow allocates %v times, want the one copy of the theme", got)
	}
	w.settle(flowFrames+10, nil)
	if w.env.Theme() != dark {
		t.Error("the flow did not arrive")
	}
	if got := w.tester.Stats().Layers - layers; got != 0 {
		t.Errorf("%d layers were made in the frames of the flow", got)
	}
}

// A window that is closed while its colours flow leaves its environment in the theme that was chosen, not in the colours half way to it: a
// window that is made on it has those of the chosen theme from its first frame, and asks for no frame to have them.
func TestAWindowThatIsClosedAsItsColoursFlowLeavesItsEnvironmentInTheChosenTheme(t *testing.T) {
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	env := testEnv(t, false)
	env.SetTheme(light)
	tester := ui.NewTesterWith(view(env, flowPage), 200, 100, motionOptions(false))
	tester.Frame()
	env.SetTheme(dark)
	primSteps(tester, 5, func() {})
	if env.Theme() == env.Chosen() {
		t.Fatal("the flow was over before the window was closed")
	}
	checkReactive(t, tester)
	tester.Close()
	if env.Theme() != dark || env.Chosen() != dark {
		t.Errorf("after the window closed the environment shows %p and chose %p, want the dark theme %p for both", env.Theme(), env.Chosen(), dark)
	}

	again := &flowWindow{env: env, tester: newTester(t, env, flowPage, 200, 100, motionOptions(false))}
	again.tester.Frame()
	if got, want := again.colourOf(flowSurface), dark.Colors.Surface; labDistance(got, want) > 0.01 {
		t.Errorf("the surface of the window that was made after is %v, want the %v of the dark theme", got, want)
	}
	if env.Theme() != env.Chosen() {
		t.Error("the window that was made after shows another theme than the one that was chosen")
	}
	primRests(t, again.tester, "the window that was made after the other one closed")
}
