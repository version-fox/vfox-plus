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

// The rows of the tools of the page of a project are the desktop's (pages.ToolList), asked to end at once (pages.EndsAtOnce): on a phone the end of a row is under its
// text while its task works and beside it after, so that the box that holds it moves as the task ends, and a bar that shrank on the spring would be drawn where that box
// was. The bar goes in the frame in which the task ends, what takes its place pops in where it is to stay, and the row is as high as it ends from that frame on. The version
// in the title of a row rolls as it changes while the title stays one text. The mechanics are held by mygo/ui/pages (tools_test.go there); these hold that the page of the
// phone makes the rows so, with the tasks and the projects that the computer says.

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// toolRowProject is the folder of the one project of the computer of these tests.
const toolRowProject = "/home/me/app"

// toolRowPage is the page of that project, in a window of 360 by 780 dp at the size of text that the app starts with, on a phone that is paired with a computer whose
// project asks for one tool.
type toolRowPage struct {
	fake *sdkFake
	root *Root
	tt   *ui.Tester
}

// newToolRowPage opens the page of the project that asks for tool, with the task that works on it where there is one, and lets it come to rest. The springs of the window
// move unless still says that the phone asks for less motion.
func newToolRowPage(t *testing.T, still bool, tool remote.ProjectTool, task *remote.Task) *toolRowPage {
	t.Helper()
	fake := projectFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{{Path: toolRowProject, Name: "app", Source: remote.ProjectAdded, File: true, Tools: []remote.ProjectTool{tool}}}}
	if task != nil {
		fake.Tasks = []remote.Task{*task}
	}
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabProjects)
	tt := newTesterWith(t, root, 360, 780, ui.TesterOptions{ReduceMotion: still, Preferences: ui.Preferences{ReduceMotion: still, TextScale: 1}})
	projectOpen(t, root, tt, toolRowProject)
	tt.Advance(time.Second + kit.AvatarEntrance + kit.PhoneTail + time.Second)
	return &toolRowPage{fake: fake, root: root, tt: tt}
}

// finish has the computer say that its one task ended as status says, and the phone read the tasks again.
func (p *toolRowPage) finish(status string) {
	p.fake.mu.Lock()
	p.fake.Tasks[0].Status = status
	p.fake.mu.Unlock()
	p.root.Service().Refresh()
}

// setVersion has the computer say that the project asks for version of the plugin, which is in effect, and the phone read the projects again.
func (p *toolRowPage) setVersion(version string) {
	p.fake.mu.Lock()
	tool := &p.fake.Projects.Projects[0].Tools[0]
	tool.Required, tool.Current = version, version
	p.fake.mu.Unlock()
	p.root.Service().RefreshProjects()
}

// toolRowSettles lets what the end of a task woke come to rest and holds that the window asks for nothing then, and sets no timer. A task that succeeded is told by a snack
// bar with an action, which stays for eight seconds (kit.actionTimeout) and folds away, so the wait is longer than that.
func toolRowSettles(t *testing.T, p *toolRowPage, what string) {
	t.Helper()
	p.tt.Advance(10 * time.Second)
	p.tt.Frame()
	tmRests(t, p.tt, what)
	if got := p.tt.Timers(); got != 0 {
		t.Errorf("%s: %d timers are set", what, got)
	}
}

// toolRowTask is the task that installs the version that the tool asks for, half way down.
func toolRowTask(tool remote.ProjectTool) *remote.Task {
	progress := 0.5
	task := tsTask(1, remote.OperationInstall, tool.Sdk, tool.Required, remote.TaskRunning)
	task.Progress, task.Stage = &progress, "download"
	return &task
}

// toolRowFrame is how the end of the row of a tool is in one frame: where the row is, and the boxes, as they are drawn, of the button that cancels the task, of the line
// under it, and of what takes the place of the bar.
type toolRowFrame struct {
	row, bar, label, offer     ui.Rect
	hasBar, hasLabel, hasOffer bool
	// access says that the accessibility tree has the bar of the task in this frame: its button, or the line that says how far the task has come.
	access bool
}

// toolRowWithin says that a box is inside another, to a quarter of a dp.
func toolRowWithin(box, outer ui.Rect) bool {
	const slack = 0.25
	return box.W > 0 && box.X >= outer.X-slack && box.Y >= outer.Y-slack && box.X+box.W <= outer.X+outer.W+slack && box.Y+box.H <= outer.Y+outer.H+slack
}

// read says how the end of the row of the tool of the plugin sdk is in the frame that nodes were collected in, where offer picks what takes the place of the bar out of the
// nodes. The page has more than the row: the dock has a button that cancels the task too, so that the parts of the row are those that are drawn within its box.
func (p *toolRowPage) read(nodes []*kit.Node, sdk string, offer func(*kit.Node) bool) toolRowFrame {
	var f toolRowFrame
	for _, n := range nodes {
		if n.Role == kit.RoleListItem && strings.HasPrefix(n.Name, sdk+" ") {
			f.row = n.Rect
		}
	}
	for _, n := range nodes {
		box := n.El.Bounds()
		if !toolRowWithin(box, f.row) {
			continue
		}
		switch {
		case n.Role == kit.RoleIcon && n.Name == "cancel":
			f.bar, f.hasBar = box, true
		case n.Role == kit.RoleText && strings.HasPrefix(n.Text, "Downloading"):
			f.label, f.hasLabel = box, true
		case offer(n):
			f.offer, f.hasOffer = box, true
		}
	}
	// A bar that is going is drawn, to the eye, and is not in the accessibility tree, which a screen reader would read as a control that is gone.
	for _, a := range p.tt.AccessAll() {
		if (a.Name == "Cancel" || strings.HasPrefix(a.Name, "Downloading")) && toolRowWithin(a.Bounds, f.row) {
			f.access = true
		}
	}
	return f
}

// toolRowEnd is a way that the task of a tool ends: the tool that the project asks for, how the task ends, and what takes the place of its bar in the row.
type toolRowEnd struct {
	name   string
	tool   remote.ProjectTool
	status string
	offer  func(*kit.Node) bool
}

var toolRowEnds = []toolRowEnd{
	{"the mark of a tool in effect", remote.ProjectTool{Sdk: "nodejs", Required: "22", Current: "22.21.0", Plugin: true}, remote.TaskSucceeded,
		func(n *kit.Node) bool { return n.Role == kit.RoleIcon && n.Name == "succeeded" }},
	{"the button that installs a tool", remote.ProjectTool{Sdk: "golang", Required: "1.28.1", Plugin: true}, remote.TaskFailed,
		func(n *kit.Node) bool { return n.Role == kit.RoleButton && n.Name == "Install" }},
}

// The bar of the task of a tool goes in the frame in which the task ends, and what takes its place pops in where it is to stay: from the size of a point to a little more
// than its size, and back. The row is as high as it ends from that frame on, and not higher than it was with the bar, and what goes does not stay in the accessibility
// tree. Neither is drawn with a layer, and the window comes to rest.
func TestTheBarOfAToolsTaskGoesAtOnceAndWhatTakesItsPlaceInTheRowPopsIn(t *testing.T) {
	for _, end := range toolRowEnds {
		t.Run(end.name, func(t *testing.T) {
			p := newToolRowPage(t, false, end.tool, toolRowTask(end.tool))
			start := p.read(tmNodes(p.root, p.tt), end.tool.Sdk, end.offer)
			if !start.hasBar || start.bar.W != 24 || !start.hasLabel || start.hasOffer || !start.access || start.row.H == 0 {
				t.Fatalf("the row of the tool whose task runs does not show the whole bar and its line, nor the bar in the accessibility tree, and nothing of what takes its place: %+v", start)
			}
			layers := p.tt.Stats().Layers
			p.finish(end.status)
			nodes := tmUntil(t, p.root, p.tt, "the end of the task in the row", func(nodes []*kit.Node) bool {
				f := p.read(nodes, end.tool.Sdk, end.offer)
				return f.row.H > 0 && !f.hasBar
			})
			var frames []toolRowFrame
			for range 40 {
				frames = append(frames, p.read(nodes, end.tool.Sdk, end.offer))
				nodes = tmNodes(p.root, p.tt)
			}
			last := frames[len(frames)-1]
			if last.row.H > start.row.H {
				t.Fatalf("the row ends %v high, and it was %v high with the bar", last.row.H, start.row.H)
			}
			peak := float32(0)
			for i, f := range frames {
				if f.row.H != last.row.H {
					t.Errorf("frame %d: the row is %v high, and it ends %v high: it does not change at once", i, f.row.H, last.row.H)
				}
				if f.hasBar || f.hasLabel || f.access {
					t.Errorf("frame %d: the bar is still drawn, at %v, and its line at %v (in the accessibility tree: %v)", i, f.bar, f.label, f.access)
				}
				peak = max(peak, f.offer.W)
			}
			if !frames[0].hasOffer || frames[0].offer.W >= last.offer.W || peak < last.offer.W*1.02 {
				t.Errorf("what takes the place of the bar does not pop in with an overshoot: %v wide in the first frame, widest at %v, at rest %v", frames[0].offer.W, peak, last.offer.W)
			}
			toolRowSettles(t, p, "the task has ended")
			if got := p.tt.Stats().Layers - layers; got != 0 {
				t.Errorf("the end of the task made %d layers, and none may be made", got)
			}
		})
	}
}

// Where the phone asks for less motion the end of the row is as it is to be in the frame in which the task ends: the bar is gone and what takes its place is whole, at its
// place, with no frame asked for after it.
func TestTheEndOfARowOfAToolIsInPlaceAtOnceWhereThePhoneAsksForLessMotion(t *testing.T) {
	for _, end := range toolRowEnds {
		t.Run(end.name, func(t *testing.T) {
			p := newToolRowPage(t, true, end.tool, toolRowTask(end.tool))
			layers := p.tt.Stats().Layers
			p.finish(end.status)
			nodes := tmUntil(t, p.root, p.tt, "the end of the task in the row", func(nodes []*kit.Node) bool {
				f := p.read(nodes, end.tool.Sdk, end.offer)
				return f.row.H > 0 && !f.hasBar
			})
			first := p.read(nodes, end.tool.Sdk, end.offer)
			p.tt.Advance(time.Second)
			rest := p.read(tmNodes(p.root, p.tt), end.tool.Sdk, end.offer)
			if first.hasBar || first.hasLabel || first.access || !first.hasOffer || first.offer != rest.offer || first.row != rest.row {
				t.Errorf("the first frame is not the one at rest: it has the bar %v, its line %v and the offer at %v, and the frame at rest has the offer at %v, the row at %v and the first frame has it at %v",
					first.hasBar, first.hasLabel, first.offer, rest.offer, rest.row, first.row)
			}
			toolRowSettles(t, p, "the task has ended")
			if got := p.tt.Stats().Layers - layers; got != 0 {
				t.Errorf("the end of the task made %d layers, and none may be made", got)
			}
		})
	}
}

// toolRowOld and toolRowNow are the versions that a tool changes between.
const (
	toolRowOld = "22.11.0"
	toolRowNow = "22.12.1"
)

// toolRowVersion is the tool of the plugin nodejs that the project asks for at version, which is in effect.
func toolRowVersion(version string) remote.ProjectTool {
	return remote.ProjectTool{Sdk: "nodejs", Required: version, Current: version, Plugin: true}
}

// toolRowPlaces are the places of a version that rolls at the scale of 1, one after another from the start of at, each as wide as its character and every digit as wide as the
// widest, as kit.RollText has them.
func toolRowPlaces(version string, at ui.Rect) []ui.Rect {
	style := kit.Type(kit.BodyLarge)
	var digit float32
	for d := '0'; d <= '9'; d++ {
		width, _ := kit.Measure(string(d), style, 1, 0)
		digit = max(digit, width)
	}
	var places []ui.Rect
	x := at.X
	for _, r := range version {
		width := digit
		if r < '0' || r > '9' {
			width, _ = kit.Measure(string(r), style, 1, 0)
		}
		places = append(places, ui.Rect{X: x, Y: at.Y, W: width, H: at.H})
		x += width
	}
	return places
}

// toolRowInside is the region of whole pixels that a place has to itself: the place without the pixel at each side, where the place beside it may have drawn the edge of a
// character that it clips.
func toolRowInside(place ui.Rect) ui.Rect {
	from, to := math.Ceil(float64(place.X))+1, math.Floor(float64(place.X+place.W))-1
	return ui.Rect{X: float32(from), Y: float32(math.Floor(float64(place.Y))), W: float32(to - from), H: float32(math.Floor(float64(place.H)))}
}

// toolRowCrop is a copy of the part of a picture in box, which later frames do not draw over.
func toolRowCrop(picture *image.RGBA, box ui.Rect) *image.RGBA {
	r := image.Rect(int(math.Floor(float64(box.X))), int(math.Floor(float64(box.Y))), int(math.Ceil(float64(box.X+box.W))), int(math.Ceil(float64(box.Y+box.H))))
	out := image.NewRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		to, from := out.PixOffset(r.Min.X, y), picture.PixOffset(r.Min.X, y)
		copy(out.Pix[to:to+4*r.Dx()], picture.Pix[from:from+4*r.Dx()])
	}
	return out
}

// toolRowDifferences counts the pixels of the region that two pictures do not have the same.
func toolRowDifferences(a, b *image.RGBA, region ui.Rect) int {
	n := 0
	for y := int(math.Floor(float64(region.Y))); y < int(math.Ceil(float64(region.Y+region.H))); y++ {
		for x := int(math.Floor(float64(region.X))); x < int(math.Ceil(float64(region.X+region.W))); x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				n++
			}
		}
	}
	return n
}

// The version in the title of a row rolls as it changes: a version that goes from 22.11.0 to 22.12.1 rolls the character that became a 2 and the one that became a 1, and the
// characters before them and between them (22.1 and the second point) are not moved by one pixel in any frame. The first picture is the old title, the last is the new one,
// and the window makes no layer and comes to rest. Where the phone asks for less motion the first picture is the new one, and nothing follows.
func TestTheVersionOfAToolRollsOnlyTheCharactersThatChangeOnThePageOfAProject(t *testing.T) {
	for _, still := range []bool{false, true} {
		name := "rolls"
		if still {
			name = "less motion"
		}
		t.Run(name, func(t *testing.T) {
			p := newToolRowPage(t, still, toolRowVersion(toolRowOld), nil)
			box, ok := p.tt.Find(toolRowOld)
			if !ok {
				t.Fatalf("the row shows no version %q: %q", toolRowOld, p.tt.Texts())
			}
			places := toolRowPlaces(toolRowOld, box)
			var width float32
			for _, place := range places {
				width += place.W
			}
			if math.Abs(float64(width-box.W)) > 1 {
				t.Fatalf("the places of %q are %v wide together, and the version is %v wide: the test does not know where the places are", toolRowOld, width, box.W)
			}
			stays := []ui.Rect{{X: places[0].X, Y: box.Y, W: places[3].X + places[3].W - places[0].X, H: box.H}, places[5]}
			for i := range stays {
				stays[i] = toolRowInside(stays[i])
			}
			changes := []ui.Rect{toolRowInside(places[4]), toolRowInside(places[6])}
			whole := ui.Rect{X: box.X - 2, Y: box.Y - 2, W: box.W + 4, H: box.H + 4}
			before := toolRowCrop(p.tt.Image(), whole)
			layers := p.tt.Stats().Layers

			p.setVersion(toolRowNow)
			tmUntil(t, p.root, p.tt, "the new version in the title", func(nodes []*kit.Node) bool {
				return toolRowHasText(nodes, "nodejs "+toolRowNow)
			})
			var pictures []*image.RGBA
			for range 40 {
				pictures = append(pictures, toolRowCrop(p.tt.Image(), whole))
				tmNodes(p.root, p.tt)
			}
			p.tt.Advance(tmAfter)
			p.tt.Frame()
			after := toolRowCrop(p.tt.Image(), whole)
			moved, last := make([]bool, len(changes)), 0
			previous := before
			for frame, picture := range pictures {
				for _, region := range stays {
					if got := toolRowDifferences(picture, before, region); got != 0 {
						t.Fatalf("frame %d: the characters that stay, %v, differ from what they were in %d pixels", frame, region, got)
					}
				}
				for i, region := range changes {
					moved[i] = moved[i] || toolRowDifferences(picture, before, region) != 0 && toolRowDifferences(picture, after, region) != 0
				}
				if toolRowDifferences(picture, previous, whole) != 0 {
					last = frame
				}
				previous = picture
			}
			if still {
				for i, rolled := range moved {
					if rolled {
						t.Errorf("with less motion the place %d that changes was between the old character and the new one", i)
					}
				}
				if last != 0 || toolRowDifferences(pictures[0], after, whole) != 0 {
					t.Errorf("with less motion the version is not the new one in the first frame: it was still changing in frame %d, and the first picture differs from the last in %d pixels", last,
						toolRowDifferences(pictures[0], after, whole))
				}
			} else {
				for i, rolled := range moved {
					if !rolled {
						t.Errorf("the place %d that changes was never between the old character and the new one", i)
					}
				}
				if last < 4 {
					t.Errorf("the version stopped changing in frame %d: it does not roll over several frames", last)
				}
				if got := toolRowDifferences(pictures[0], after, whole); got == 0 {
					t.Errorf("the first picture is the new version already: it should show the old one, rolling")
				}
			}
			if got := toolRowDifferences(pictures[len(pictures)-1], after, whole); got != 0 {
				t.Errorf("the last picture differs from the new version in %d pixels", got)
			}
			if got := toolRowDifferences(before, after, whole); got == 0 {
				t.Error("the picture of the new version is the one of the old: the test does not see the change")
			}
			if got := p.tt.Stats().Layers - layers; got != 0 {
				t.Errorf("the version made %d layers, and none may be made", got)
			}
			tmRests(t, p.tt, "the version has rolled")
		})
	}
}

// toolRowHasText says whether a text of nodes is text.
func toolRowHasText(nodes []*kit.Node, text string) bool {
	for _, n := range nodes {
		if n.Role == kit.RoleText && n.Text == text {
			return true
		}
	}
	return false
}

// The title of a row is one text, `nodejs 22.12.1`, whether its version rolls or not: to whatever reads the window by its texts, to assistive technology, which reads it once
// and does not read the version again apart from it, and to a finger, which opens the page of the plugin with a press on it. The version that follows the tool says the new one
// in the frame in which it changes, as the title does, whatever the places have rolled to.
func TestTheTitleOfAToolIsOneTextOnThePageOfAProjectWhileItsVersionRolls(t *testing.T) {
	p := newToolRowPage(t, false, toolRowVersion(toolRowOld), nil)
	if _, ok := p.tt.AccessByRole(ui.RoleText, "nodejs "+toolRowOld); !ok {
		t.Fatalf("the accessibility tree has no text that says the title: %v", p.tt.AccessAll())
	}
	p.setVersion(toolRowNow)
	nodes := tmUntil(t, p.root, p.tt, "the new version in the title", func(nodes []*kit.Node) bool {
		return toolRowHasText(nodes, "nodejs "+toolRowNow)
	})
	for frame := range 12 {
		titles := 0
		for _, n := range nodes {
			if n.Role == kit.RoleText && strings.HasPrefix(n.Text, "nodejs") {
				titles++
				if n.Text != "nodejs "+toolRowNow {
					t.Errorf("frame %d: the title says %q, and the tool is at %q", frame, n.Text, toolRowNow)
				}
			}
			if n.Role == kit.RoleText && n.Text == toolRowOld {
				t.Errorf("frame %d: the version says %q, and the tool is at %q", frame, n.Text, toolRowNow)
			}
		}
		if titles != 1 {
			t.Errorf("frame %d: %d texts say the title, want one", frame, titles)
		}
		if !toolRowHasText(nodes, toolRowNow) {
			t.Errorf("frame %d: no text says the version %q that the tool is at", frame, toolRowNow)
		}
		reads := 0
		for _, a := range p.tt.AccessAll() {
			switch a.Name {
			case "nodejs " + toolRowNow:
				reads++
			case toolRowOld, toolRowNow:
				t.Errorf("frame %d: the accessibility tree reads the version %q apart from the title", frame, a.Name)
			}
		}
		if reads != 1 {
			t.Errorf("frame %d: the accessibility tree reads the title %d times, want once", frame, reads)
		}
		nodes = tmNodes(p.root, p.tt)
	}
	if err := p.tt.Click("nodejs " + toolRowNow); err != nil {
		t.Fatalf("Click(the title): %v", err)
	}
	if page, ok := p.root.App().Top(); !ok || page.Kind != app.PageSDK || page.Name != "nodejs" {
		t.Errorf("a press on the title opened %+v (%v), want the page of the plugin nodejs", page, ok)
	}
}
