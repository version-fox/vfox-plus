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

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tested is a window without a desktop around it: a tester that draws build, with
// the springs of the desktop reduced so that tests need not wait for them.
type tested struct {
	t      *testing.T
	env    *Env
	tester *ui.Tester
}

func newTested(t *testing.T, width, height float32, build func(k Ctx)) *tested {
	t.Helper()
	env := testEnv(t, false)
	tester := newTester(t, env, build, width, height, motionOptions(true))
	tester.Frame()
	return &tested{t: t, env: env, tester: tester}
}

// scaledTested is newTested at the text scale that the system asks for, which the theme follows, and once the springs
// rest.
func scaledTested(t *testing.T, width, height, scale float32, build func(k Ctx)) *tested {
	t.Helper()
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, false, scale))
	options := motionOptions(true)
	options.Preferences.TextScale = scale
	tester := newTester(t, env, build, width, height, options)
	tester.Frame()
	tester.Advance(time.Second)
	return &tested{t: t, env: env, tester: tester}
}

func (h *tested) click(name string) {
	h.t.Helper()
	if err := h.tester.Click(name); err != nil {
		h.t.Fatalf("click %q: %v (on screen %q)", name, err, h.tester.Texts())
	}
	h.tester.Advance(time.Second)
}

func (h *tested) mustText(text string) {
	h.t.Helper()
	if !h.tester.HasText(text) {
		h.t.Fatalf("no text %q; there is %q", text, h.tester.Texts())
	}
}

// nodes are the nodes of the window as it shows them now.
func (h *tested) nodes() []*Node { return h.env.Reg.Snapshot(h.tester.Frame) }

func (h *tested) node(role Role, name string) (*Node, bool) {
	for _, n := range h.nodes() {
		if n.Role == role && n.Name == name {
			return n, true
		}
	}
	return nil, false
}

// value is the text of the field that assistive technology reads by its name.
func (h *tested) value(name string) string {
	h.t.Helper()
	info, ok := h.tester.AccessNamed(name)
	if !ok {
		h.t.Fatalf("no field %q", name)
	}
	return info.Value
}

func TestTransitionsScaleOnAGPUAndOnlyFadeWhereTheCPUDrawsTheWindow(t *testing.T) {
	env := testEnv(t, false)
	if got := ui.Untrack(func() float32 { return env.scaled(0.92) }); got != 0.92 {
		t.Errorf("a GPU scales from 0.92, got %v", got)
	}
	env.Software.Set(true)
	if got := ui.Untrack(func() float32 { return env.scaled(0.92) }); got != 1 {
		t.Errorf("the CPU keeps the size (1), got %v", got)
	}
	// A window that the processor draws says so, as the window of a test is drawn.
	tester := newTester(t, testEnv(t, false), func(Ctx) {}, 200, 100, ui.TesterOptions{})
	tester.Frame()
	tester.Frame()
	_ = tester
}

func TestScreenReadersAreToldWhatIsChosen(t *testing.T) {
	h := newTested(t, 600, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
			ListGroup(k, []ListItemSpec{
				{ID: "node", Title: "Node", Selected: true, OnClick: func() {}},
				{ID: "go", Title: "Go", OnClick: func() {}},
				{ID: "java", Title: "Java", Selected: true, OnClick: func() {}, Trailing: func() {
					Button(k, ButtonSpec{ID: "link", Label: "Link", OnClick: func() {}})
				}},
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				FilterChip(k, ChipSpec{ID: "apt", Label: "apt", Selected: true, OnClick: func() {}})
				FilterChip(k, ChipSpec{ID: "nvm", Label: "nvm", OnClick: func() {}})
			})
			ButtonGroup(k, ButtonGroupSpec{Segments: []Segment{{Value: "map", Label: "Map"}, {Value: "list", Label: "List"}},
				Selected: "map", OnSelect: func(string) {}})
		})
	})
	access := func(name string) ui.AccessInfo {
		info, ok := h.tester.AccessNamed(name)
		if !ok {
			t.Fatalf("no %q for screen readers: %+v", name, h.tester.AccessAll())
		}
		return info
	}
	// A screen reader says that an item that is a button is pressed, and that an
	// item of a list that holds buttons is selected.
	for name, chosen := range map[string]bool{"Node": true, "Go": false, "Java": true, "apt": true, "nvm": false, "Map": true, "List": false} {
		if got := access(name); (got.Checked || got.Selected) != chosen {
			t.Errorf("%s: %+v, want chosen %v", name, got, chosen)
		}
	}
}

func TestPasswordFieldsMaskWhatTheRegistryExposes(t *testing.T) {
	secret := ui.NewSignal("")
	h := newTested(t, 480, 240, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			TextField(k, TextFieldSpec{ID: "password", Label: "Password or verification code", Text: secret, Password: true})
		})
	})
	if err := h.tester.Focus("Password or verification code"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("not-for-logs")
	h.tester.Advance(time.Second)
	if secret.Peek() != "not-for-logs" {
		t.Fatalf("the password field takes what is typed: %q", secret.Peek())
	}
	for _, node := range h.nodes() {
		if strings.Contains(node.Text, "not-for-logs") || strings.Contains(node.Name, "not-for-logs") {
			t.Errorf("the registry exposes the typed password: %+v", node)
		}
	}
	if h.tester.HasText("not-for-logs") {
		t.Error("the password is drawn as ordinary text")
	}
}

func TestButtonsRunTheirActionOnAClickAndNotWhenDisabled(t *testing.T) {
	var runs []string
	h := newTested(t, 600, 200, func(k Ctx) {
		ui.Row().Style(s.Gap(8), s.Padding(16)).Children(func() {
			Button(k, ButtonSpec{Label: "Run", OnClick: func() { runs = append(runs, "run") }})
			Button(k, ButtonSpec{Label: "Tonal", Kind: TonalButton, Icon: "add", OnClick: func() { runs = append(runs, "tonal") }})
			Button(k, ButtonSpec{Label: "Off", Disabled: true, OnClick: func() { runs = append(runs, "off") }})
			Button(k, ButtonSpec{Label: "Remove", Danger: true, Kind: OutlinedButton, Content: Fixed(ARGB(0xFF336699)), OnClick: func() { runs = append(runs, "remove") }})
		})
	})
	h.click("Run")
	h.click("Tonal")
	h.click("Remove")
	if err := h.tester.Click("Off"); err != nil {
		t.Logf("a disabled button cannot be clicked: %v", err)
	}
	h.tester.Advance(time.Second)
	if strings.Join(runs, ",") != "run,tonal,remove" {
		t.Errorf("got %v", runs)
	}
	node, ok := h.node(RoleButton, "Off")
	if !ok || node.Enabled {
		t.Errorf("a disabled button tells the registry: %+v", node)
	}
}

// A button follows its spec where it is: a label, an icon and a state that change take their place in the button that
// shows, which keeps the focus.
func TestAButtonFollowsItsSpec(t *testing.T) {
	label, busy := ui.NewSignal("Install"), ui.NewSignal(false)
	clicks := 0
	h := newTested(t, 600, 200, func(k Ctx) {
		ui.Row().Style(s.Padding(16)).Children(func() {
			Button(k, func() ButtonSpec {
				spec := ButtonSpec{ID: "install", Kind: TonalButton, Label: label.Get(), Disabled: busy.Get(), OnClick: func() { clicks++ }}
				if busy.Get() {
					spec.Icon = "install"
				}
				return spec
			})
		})
	})
	h.click("Install")
	if err := h.tester.Focus("Install"); err != nil {
		t.Fatal(err)
	}
	stats := h.tester.Stats()
	label.Set("Installing")
	busy.Set(true)
	h.tester.Advance(time.Second)
	h.mustText("Installing")
	if h.tester.HasExactText("Install") {
		t.Errorf("the old label shows: %q", h.tester.Texts())
	}
	if node, ok := h.node(RoleButton, "Installing"); !ok || node.Enabled {
		t.Errorf("the button follows its state: %+v", node)
	}
	if made := h.tester.Stats().Made - stats.Made; made > 3 {
		t.Errorf("a change of the spec made %d nodes, where only the icon is new", made)
	}
	if err := h.tester.Click("Installing"); err == nil {
		h.tester.Advance(time.Second)
	}
	if clicks != 1 {
		t.Errorf("a disabled button ran: %d", clicks)
	}
}

func TestIconButtonsAreNamedByTheirTooltip(t *testing.T) {
	clicked := 0
	h := newTested(t, 400, 200, func(k Ctx) {
		ui.Row().Style(s.Gap(8), s.Padding(16)).Children(func() {
			IconButton(k, IconButtonSpec{ID: "a", Icon: "refresh", Tooltip: "Refresh", OnClick: func() { clicked++ }})
			IconButton(k, IconButtonSpec{ID: "b", Icon: "more", Tooltip: "More", Kind: FilledIconButton, Selected: true, Rotation: 90, Size: 56})
			IconButton(k, IconButtonSpec{ID: "c", Icon: "copy", Tooltip: "Copy", Kind: TonalIconButton, Disabled: true, Color: Fixed(ARGB(0xFF336699))})
		})
	})
	h.click("Refresh")
	if clicked != 1 {
		t.Errorf("got %d", clicked)
	}
	for _, name := range []string{"Refresh", "More", "Copy"} {
		node, ok := h.node(RoleButton, name)
		if !ok || node.Tooltip != name {
			t.Errorf("%s: %+v", name, node)
		}
	}
	if node, _ := h.node(RoleButton, "More"); !node.Selected {
		t.Error("a toggle that is on says so")
	}
}

func TestFilterChipsFlipAndTellTheirState(t *testing.T) {
	lts, javafx := ui.NewSignal(false), ui.NewSignal(true)
	h := newTested(t, 600, 120, func(k Ctx) {
		ui.Row().Style(s.Gap(8), s.Padding(16)).Children(func() {
			FilterChip(k, func() ChipSpec {
				return ChipSpec{ID: "lts", Label: "LTS", Selected: lts.Get(), OnClick: func() { lts.Set(!lts.Peek()) }}
			})
			FilterChip(k, func() ChipSpec {
				return ChipSpec{ID: "fx", Label: "JavaFX", Selected: javafx.Get(), OnClick: func() { javafx.Set(!javafx.Peek()) }}
			})
			FilterChip(k, ChipSpec{ID: "off", Label: "Locked", Disabled: true})
		})
	})
	if node, _ := h.node(RoleButton, "LTS"); node.Selected || !node.Enabled {
		t.Errorf("a chip that is off: %+v", node)
	}
	if node, _ := h.node(RoleButton, "JavaFX"); !node.Selected {
		t.Errorf("a chip that is on says so: %+v", node)
	}
	if node, _ := h.node(RoleButton, "Locked"); node.Enabled {
		t.Errorf("a disabled chip is inert: %+v", node)
	}
	offWidth := mustNode(t, h, "LTS").Rect.W
	h.click("LTS")
	if !lts.Peek() {
		t.Error("a click turns the filter on")
	}
	if node, _ := h.node(RoleButton, "LTS"); !node.Selected {
		t.Errorf("and the chip follows: %+v", node)
	}
	h.click("JavaFX")
	if javafx.Peek() {
		t.Error("a click on a chip that is on turns it off")
	}
	// The chip widens by the check mark and the space after it while it is on.
	on := mustNode(t, h, "LTS")
	if on.Rect.H != chipHeight {
		t.Errorf("a chip is 32 dp high: %v", on.Rect)
	}
	if grown := on.Rect.W - offWidth; grown < chipIcon || grown > chipIcon+8+1 {
		t.Errorf("LTS grew from %v to %v, by the check mark and its space", offWidth, on.Rect.W)
	}
}

func mustNode(t *testing.T, h *tested, name string) *Node {
	t.Helper()
	node, ok := h.node(RoleButton, name)
	if !ok {
		t.Fatalf("no button %q", name)
	}
	return node
}

func TestSwitchesFlipAndButtonGroupsSelect(t *testing.T) {
	on := ui.NewSignal(false)
	selected := ui.NewSignal("a")
	h := newTested(t, 600, 200, func(k Ctx) {
		ui.Row().Style(s.Gap(16), s.Padding(16)).Children(func() {
			Switch(k, func() SwitchSpec {
				return SwitchSpec{ID: "s", Label: "Sync", On: on.Get(), OnChange: on.Set}
			})
			Switch(k, SwitchSpec{ID: "d", Label: "Locked", On: true, Disabled: true})
			ButtonGroup(k, func() ButtonGroupSpec {
				return ButtonGroupSpec{
					ID: "g", Selected: selected.Get(), OnSelect: selected.Set,
					Segments: []Segment{{Value: "a", Label: "First", Icon: "add"}, {Value: "b", Label: "Second", Tooltip: "The second"}},
				}
			})
		})
	})
	h.click("Sync")
	if !on.Peek() {
		t.Error("a click flips the switch")
	}
	if node, _ := h.node(RoleSwitch, "Sync"); !node.Selected {
		t.Errorf("the switch shows its setting: %+v", node)
	}
	h.click("Sync")
	if on.Peek() {
		t.Error("and again")
	}
	h.click("Second")
	if selected.Peek() != "b" {
		t.Errorf("got %q", selected.Peek())
	}
	if node, _ := h.node(RoleButton, "Second"); !node.Selected {
		t.Error("the selected segment says so")
	}
	if node, _ := h.node(RoleSwitch, "Locked"); node.Enabled || !node.Selected {
		t.Errorf("a disabled switch that is on: %+v", node)
	}
	// The application changes the setting, and the switch follows it.
	on.Set(true)
	h.tester.Advance(time.Second)
	if node, _ := h.node(RoleSwitch, "Sync"); !node.Selected {
		t.Errorf("the switch follows its setting: %+v", node)
	}
	if !h.tester.Checked("Sync") {
		t.Error("and tells assistive technology")
	}
}

// A switch whose application does not take the flip shows what the application says.
func TestASwitchShowsWhatItsSpecSays(t *testing.T) {
	asked := 0
	h := newTested(t, 300, 100, func(k Ctx) {
		Switch(k, SwitchSpec{ID: "s", Label: "Sync", On: false, OnChange: func(bool) { asked++ }})
	})
	h.click("Sync")
	if asked != 1 {
		t.Errorf("the flip is asked %d times", asked)
	}
	if h.tester.Checked("Sync") {
		t.Error("a flip that the application does not take shows")
	}
}

func TestMenusOpenBelowTheirAnchorAndCloseOnTheChoiceOrEscape(t *testing.T) {
	var chosen []string
	h := newTested(t, 500, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			IconButton(k, IconButtonSpec{ID: "more", Icon: "more", Tooltip: "More actions", Menu: []MenuItem{
				{Label: "Open", Icon: "openInNew", OnClick: func() { chosen = append(chosen, "open") }},
				{Label: "Remove", Danger: true, OnClick: func() { chosen = append(chosen, "remove") }},
				{Label: "Locked", Disabled: true},
				{Label: "Current", Selected: true},
			}})
		})
	})
	h.click("More actions")
	h.mustText("Open")
	anchor := mustNode(t, h, "More actions")
	for _, name := range []string{"Open", "Remove", "Locked", "Current"} {
		node, ok := h.node(RoleMenuItem, name)
		if !ok || !node.Modal {
			t.Errorf("%s is a modal menu item: %+v", name, node)
		}
		if ok && node.Rect.Y < anchor.Rect.Y+anchor.Rect.H {
			t.Errorf("%s is below the anchor: %v, %v", name, node.Rect, anchor.Rect)
		}
	}
	if node, _ := h.node(RoleMenuItem, "Locked"); node.Enabled {
		t.Error("a disabled entry is inert")
	}
	h.click("Open")
	if len(chosen) != 1 || chosen[0] != "open" {
		t.Errorf("got %v", chosen)
	}
	if h.tester.HasText("Remove") {
		t.Error("the menu closes on the choice")
	}
	// Escape closes it, too.
	h.click("More actions")
	h.mustText("Remove")
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Advance(time.Second)
	if h.tester.HasText("Remove") {
		t.Error("Escape closes the menu")
	}
	h.click("More actions")
	h.click("Remove")
	if chosen[len(chosen)-1] != "remove" {
		t.Errorf("got %v", chosen)
	}
}

// A menu that is open shows the items that come while it is open, each at its place, and an entry does what the item that it
// says does: an item that comes once what it needs has loaded, as the homepage of a plugin before Remove plugin, took the place
// of the entry of the item that was there, which the menu showed no more.
func TestAnOpenMenuShowsTheItemsThatComeWhileItIsOpen(t *testing.T) {
	loaded := ui.NewSignal(false)
	var chosen []string
	h := newTested(t, 500, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			IconButton(k, func() IconButtonSpec {
				var menu []MenuItem
				if loaded.Get() {
					menu = append(menu, MenuItem{Label: "Open homepage", OnClick: func() { chosen = append(chosen, "homepage") }})
				}
				menu = append(menu, MenuItem{Label: "Remove plugin", Danger: true, OnClick: func() { chosen = append(chosen, "remove") }})
				return IconButtonSpec{ID: "more", Icon: "more", Tooltip: "More actions", Menu: menu}
			})
		})
	})
	h.click("More actions")
	h.mustText("Remove plugin")
	loaded.Set(true)
	h.tester.Frame()
	if !h.tester.HasText("Open homepage") || !h.tester.HasText("Remove plugin") {
		t.Fatalf("the open menu says %q", h.tester.Texts())
	}
	h.click("Remove plugin")
	if len(chosen) != 1 || chosen[0] != "remove" {
		t.Errorf("the entry did %v, want what Remove plugin does", chosen)
	}
}

// A menu that is open says its entries again as its items change, as they do in another
// language, and an entry does what the item at its place does then.
func TestAnOpenMenuSaysItsEntriesAgainAsTheyChange(t *testing.T) {
	language := ui.NewSignal("en")
	var chosen []string
	h := newTested(t, 500, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			IconButton(k, func() IconButtonSpec {
				said := language.Get()
				label := map[string]string{"en": "Remove", "zh": "移除"}[said]
				return IconButtonSpec{ID: "more", Icon: "more", Tooltip: "More actions", Menu: []MenuItem{
					{Label: label, OnClick: func() { chosen = append(chosen, "remove in "+said) }},
				}}
			})
		})
	})
	h.click("More actions")
	h.mustText("Remove")
	language.Set("zh")
	h.tester.Frame()
	if h.tester.HasText("Remove") || !h.tester.HasText("移除") {
		t.Errorf("the open menu says %q", h.tester.Texts())
	}
	h.click("移除")
	if len(chosen) != 1 || chosen[0] != "remove in zh" {
		t.Errorf("the entry did %v, want what the item says now", chosen)
	}
}

func TestSplitButtonRunsItsActionAndOpensItsMenu(t *testing.T) {
	var runs []string
	h := newTested(t, 500, 300, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			SplitButton(k, SplitButtonSpec{
				ID: "use", Label: "Use", Icon: "check", MenuTooltip: "Options", OnClick: func() { runs = append(runs, "use") },
				Items: []MenuItem{{Label: "Globally", OnClick: func() { runs = append(runs, "global") }}},
			}).Style(s.AlignSelf(s.Start))
			SplitButton(k, SplitButtonSpec{ID: "off", Label: "Idle", MenuTooltip: "Idle options", Disabled: true}).Style(s.AlignSelf(s.Start))
		})
	})
	h.click("Use")
	h.click("Options")
	if node, _ := h.node(RoleButton, "Options"); !node.Selected {
		t.Error("the menu button says that its menu is open")
	}
	h.click("Globally")
	if strings.Join(runs, ",") != "use,global" {
		t.Errorf("got %v", runs)
	}
	if node, _ := h.node(RoleButton, "Idle"); node.Enabled {
		t.Error("a disabled split button is inert")
	}
}

func TestDropdownsShowTheChoiceAndSelectAnother(t *testing.T) {
	value := ui.NewSignal("b")
	h := newTested(t, 500, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			Dropdown(k, func() DropdownSpec {
				return DropdownSpec{
					ID: "d", Value: value.Get(), Choices: []Choice{{"a", "System"}, {"b", "English"}, {"c", "Chinese"}},
					OnSelect: value.Set,
				}
			}).Style(s.AlignSelf(s.Start))
			Dropdown(k, DropdownSpec{ID: "off", Value: "a", Choices: []Choice{{"a", "Locked"}}, Disabled: true}).Style(s.AlignSelf(s.Start))
		})
	})
	h.mustText("English")
	h.click("English")
	h.mustText("Chinese")
	h.click("Chinese")
	if value.Peek() != "c" {
		t.Errorf("got %q", value.Peek())
	}
	h.mustText("Chinese")
	// Choosing the entry that is chosen already changes nothing.
	h.click("Chinese")
	h.click("Chinese")
	if value.Peek() != "c" {
		t.Errorf("got %q", value.Peek())
	}
}

func TestDialogsAreModalAndGoWhenClosed(t *testing.T) {
	closed := false
	h := newTested(t, 700, 500, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16)).Children(func() {
			Button(k, ButtonSpec{ID: "open", Label: "Open", OnClick: func() {
				k.Env.ShowDialog("d", func(k Ctx, closeDialog func()) DialogSpec {
					return DialogSpec{
						Icon: "info", Title: "Hello", MaxWidth: 400,
						Content: func() { Label(k, "A dialog.", Type(BodyMedium), k.Colors().OnSurfaceVariant) },
						Actions: []func(){func() {
							Button(k, ButtonSpec{ID: "close", Label: "Close", OnClick: func() { closed = true; closeDialog() }})
						}},
					}
				})
			}})
		})
	})
	h.click("Open")
	h.mustText("Hello")
	if !ui.Untrack(h.env.HasDialog) {
		t.Error("the dialog is open")
	}
	// Opening it again leaves the one that is open.
	h.env.ShowDialog("d", nil)
	if n := len(h.env.dialogs.Peek()); n != 1 {
		t.Errorf("one dialog: %d", n)
	}
	if node, ok := h.node(RoleDialog, "Hello"); !ok || !node.Modal {
		t.Errorf("the registry knows the dialog: %+v", node)
	}
	if node, _ := h.node(RoleButton, "Close"); node == nil || node.Scope != "dialog" || !node.Modal {
		t.Errorf("its buttons are in its scope: %+v", node)
	}
	if node, _ := h.node(RoleButton, "Open"); node == nil || node.Modal {
		t.Errorf("what is behind it is not: %+v", node)
	}
	h.click("Close")
	h.tester.Advance(time.Second)
	if !closed || h.tester.HasText("Hello") || ui.Untrack(h.env.HasDialog) {
		t.Errorf("the dialog goes: closed %v, texts %q", closed, h.tester.Texts())
	}
	// Escape closes a dialog, too.
	h.click("Open")
	h.mustText("Hello")
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Advance(time.Second)
	if h.tester.HasText("Hello") {
		t.Error("Escape closes the dialog")
	}
}

// openDialogView is a page with a button that opens a dialog titled Hello.
func openDialogView(spec func(k Ctx, closeDialog func()) DialogSpec) func(k Ctx) {
	return func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16)).Children(func() {
			Button(k, ButtonSpec{ID: "open", Label: "Open", OnClick: func() { k.Env.ShowDialog("d", spec) }})
		})
	}
}

// TestAPressOfBackOnAPhoneClosesADialogOnce is the key of Android that goes back, which reaches the window as Escape and then Back:
// the dialog closes, as it does for Escape, and a second press with no dialog opens nothing. That the app stays in front on the
// press that closes a dialog is the toolkit's (egoist/mygo#2088, fixed in 0.11.0), which only an emulator sees
// (vfxtool measure-apk --check-back-key).
func TestAPressOfBackOnAPhoneClosesADialogOnce(t *testing.T) {
	h := newTested(t, 700, 500, openDialogView(func(k Ctx, _ func()) DialogSpec {
		return DialogSpec{
			Title: "Hello", MaxWidth: 400,
			Content: func() { Label(k, "A dialog.", Type(BodyMedium), k.Colors().OnSurfaceVariant) },
		}
	}))
	h.click("Open")
	h.mustText("Hello")
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Key(0, ui.KeyBack)
	h.tester.Advance(time.Second)
	if h.tester.HasText("Hello") || ui.Untrack(h.env.HasDialog) {
		t.Fatalf("a press of back does not close the dialog; the frame shows %q", h.tester.Texts())
	}
	// With no dialog open, the keys are nobody's: nothing opens.
	h.tester.Key(0, ui.KeyEscape)
	h.tester.Key(0, ui.KeyBack)
	h.tester.Advance(time.Second)
	if ui.Untrack(h.env.HasDialog) {
		t.Error("a press of back opened a dialog")
	}
}

// The back button of a mouse, which the desktop sends alone, closes a dialog.
func TestTheBackButtonOfAMouseClosesADialog(t *testing.T) {
	h := newTested(t, 700, 500, openDialogView(func(Ctx, func()) DialogSpec { return DialogSpec{Title: "Hello"} }))
	h.click("Open")
	h.mustText("Hello")
	h.tester.Key(0, ui.KeyBack)
	h.tester.Advance(time.Second)
	if h.tester.HasText("Hello") || ui.Untrack(h.env.HasDialog) {
		t.Errorf("the back button leaves the dialog: %q", h.tester.Texts())
	}
}

// OnClose runs once, when the dialog begins to close, however it does.
func TestADialogSaysOnceThatItCloses(t *testing.T) {
	closes := 0
	var closeDialog func()
	h := newTested(t, 700, 500, openDialogView(func(k Ctx, closeIt func()) DialogSpec {
		closeDialog = closeIt
		return DialogSpec{
			Title: "Hello", OnClose: func() { closes++ },
			Actions: []func(){func() { Button(k, ButtonSpec{ID: "close", Label: "Close", OnClick: closeIt}) }},
		}
	}))
	for i, way := range []func(){
		func() { h.click("Close") },
		func() { h.tester.Key(0, ui.KeyEscape) },
		func() { h.tester.Key(0, ui.KeyEscape); h.tester.Key(0, ui.KeyBack) },
		func() { closeDialog() },
	} {
		h.click("Open")
		h.mustText("Hello")
		way()
		closeDialog()
		h.tester.Advance(time.Second)
		if closes != i+1 || ui.Untrack(h.env.HasDialog) {
			t.Fatalf("after way %d: %d closes", i, closes)
		}
	}
}

// The key back of a phone after a dialog: while a dialog is modal the shortcuts of the page behind it wait, and once it
// went, the page takes the key again. Before the retained view, the first frame without the dialog registered nothing
// either, and a second frame had to follow it (egoist/mygo#2524); without it, the key back after a dialog on a page left
// the app.
func TestThePageTakesTheKeyBackAgainOnceADialogGoes(t *testing.T) {
	backs := 0
	var closeDialog func()
	h := newTested(t, 700, 500, func(k Ctx) {
		ui.Shortcut(0, ui.KeyBack, func() { backs++ })
		ui.Text("Page")
	})
	h.env.ShowDialog("d", func(_ Ctx, closeIt func()) DialogSpec {
		closeDialog = closeIt
		return DialogSpec{Title: "Hello"}
	})
	h.tester.Advance(time.Second)
	h.mustText("Hello")
	closeDialog()
	h.tester.Advance(time.Second)
	h.tester.Key(0, ui.KeyBack)
	h.tester.Advance(time.Second)
	if backs != 1 || ui.Untrack(h.env.HasDialog) {
		t.Errorf("the page took the key back %d times after the dialog went", backs)
	}
}

func TestSnackbarsShowForAWhileAndReplaceEachOther(t *testing.T) {
	acted := 0
	h := newTested(t, 700, 400, func(Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	})
	h.env.ShowSnackbar(Snack{Text: "Saved"})
	h.tester.Frame()
	h.mustText("Saved")
	// A new one replaces it.
	h.env.ShowSnackbar(Snack{Text: "Failed", Action: "View", OnAction: func() { acted++ }, Persist: true, Closable: true, CloseLabel: "Dismiss"})
	h.tester.Frame()
	h.tester.Advance(time.Second)
	h.mustText("Failed")
	if h.tester.HasText("Saved") {
		t.Error("one snack bar at a time")
	}
	// A persistent snack bar stays.
	h.tester.Advance(30 * time.Second)
	h.mustText("Failed")
	h.click("View")
	if acted != 1 {
		t.Errorf("got %d", acted)
	}
	h.tester.Advance(time.Second)
	if h.tester.HasText("Failed") {
		t.Error("the action closes the snack bar")
	}
	// A plain one goes by itself, unless the pointer rests on it (the pointer is
	// still where the action was), and the close button closes the other kind.
	h.tester.MoveTo(ui.Point{X: 5, Y: 5})
	h.env.ShowSnackbar(Snack{Text: "Copied"})
	h.tester.Frame()
	h.mustText("Copied")
	h.tester.Advance(10 * time.Second)
	if h.tester.HasText("Copied") {
		t.Error("a snack bar goes after a few seconds")
	}
	h.env.ShowSnackbar(Snack{Text: "Stay", Persist: true, Closable: true, CloseLabel: "Dismiss"})
	h.tester.Frame()
	h.tester.Advance(time.Second)
	if _, ok := h.node(RoleButton, "Dismiss"); !ok {
		t.Fatalf("no close button: %q", h.tester.Texts())
	}
	h.click("Dismiss")
	h.tester.Advance(time.Second)
	if h.tester.HasText("Stay") {
		t.Error("the close button closes the snack bar")
	}
	// A snack bar asked for before the window was made shows as it is made.
	env := testEnv(t, false)
	env.ShowSnackbar(Snack{Text: "Early"})
	early := newTester(t, env, func(Ctx) {}, 400, 300, ui.TesterOptions{})
	early.Frame()
	early.Frame()
	if !early.HasText("Early") {
		t.Errorf("a snack bar asked for before the window shows: %q", early.Texts())
	}
}

// Screen readers are told that work goes on, and how far it has come where that is known.
func TestScreenReadersAreToldOfProgress(t *testing.T) {
	done, unknown := ui.NewSignal(0.25), ui.NewSignal(false)
	h := newTested(t, 400, 200, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
			LoadingIndicator(k, LoadingSpec{ID: "loading", Label: "Looking"})
			WavyProgress(k, func() WavySpec {
				return WavySpec{ID: "wavy", Label: "Installing", Value: done.Get(), Indeterminate: unknown.Get()}
			})
		})
	})
	read := func(name string) ui.AccessInfo {
		t.Helper()
		h.tester.Advance(time.Second)
		info, ok := h.tester.AccessByRole(ui.RoleProgress, name)
		if !ok {
			t.Fatalf("%q is not read as progress: %+v", name, h.tester.AccessAll())
		}
		return info
	}
	// A value below the range is how mygo says that how far it has come is not known.
	unmeasured := func(info ui.AccessInfo) {
		t.Helper()
		if info.Min != 0 || info.Max != 1 || info.Now >= info.Min {
			t.Errorf("work of unknown length is read as %v of %v to %v", info.Now, info.Min, info.Max)
		}
	}
	unmeasured(read("Looking"))
	for _, value := range []float64{0.25, 0.5} {
		done.Set(value)
		if info := read("Installing"); info.Min != 0 || info.Max != 1 || info.Now != value {
			t.Errorf("%v of the work is read as %v of %v to %v", value, info.Now, info.Min, info.Max)
		}
	}
	unknown.Set(true)
	unmeasured(read("Installing"))
	unknown.Set(false)
	if info := read("Installing"); info.Min != 0 || info.Max != 1 || info.Now != 0.5 {
		t.Errorf("work that is measured again is read as %v of %v to %v", info.Now, info.Min, info.Max)
	}
}

// A field that goes with the focus, with its page, is left all the same: what it does then runs once, with the text that
// the person typed. A field whose window goes is left as the window goes (Env.Leave), and a field that was left is not
// left again.
func TestAFieldThatGoesWithTheFocusIsLeft(t *testing.T) {
	var blurred []string
	shown := ui.NewSignal(true)
	h := newTested(t, 600, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Gap(16)).Children(func() {
			ui.Show(shown, func() {
				TextField(k, TextFieldSpec{ID: "mirror", Label: "Mirror", OnBlur: func(text string) { blurred = append(blurred, text) }})
			})
			TextField(k, TextFieldSpec{ID: "other", Label: "Other"})
		})
	})
	h.click("Mirror")
	h.tester.Type("https://gh-proxy.org/")
	h.tester.Advance(time.Second)
	if len(blurred) != 0 {
		t.Fatalf("a field that has the focus was left: %q", blurred)
	}
	shown.Set(false)
	h.tester.Frame()
	h.tester.Advance(time.Second)
	if want := []string{"https://gh-proxy.org/"}; !slices.Equal(blurred, want) {
		t.Fatalf("a field that went with the focus was left with %q, want %q", blurred, want)
	}

	// The window goes with the field.
	blurred = nil
	shown.Set(true)
	h.tester.Frame()
	h.click("Mirror")
	h.tester.Type("/x")
	h.tester.Advance(time.Second)
	h.env.Leave()
	h.env.Leave()
	if want := []string{"/x"}; !slices.Equal(blurred, want) {
		t.Fatalf("a field whose window went was left with %q, want %q", blurred, want)
	}

	// A field that the person left, and that goes then, was left once.
	shown.Set(false)
	h.tester.Frame()
	blurred = nil
	shown.Set(true)
	h.tester.Frame()
	h.click("Mirror")
	h.click("Other")
	shown.Set(false)
	h.tester.Frame()
	h.env.Leave()
	if len(blurred) != 1 {
		t.Errorf("a field that was left once was left %d times: %q", len(blurred), blurred)
	}
}

func TestTextFieldsKeepWhatTheUserTypesUntilTheValueChanges(t *testing.T) {
	var changed, submitted, blurred []string
	value := ui.NewSignal("first")
	owned := ui.NewSignal("owned")
	h := newTested(t, 600, 700, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Gap(16)).Children(func() {
			TextField(k, func() TextFieldSpec {
				return TextFieldSpec{
					ID: "name", Label: "Name", Value: value.Get(), Helper: "Helper text",
					OnChange: func(text string) { changed = append(changed, text) },
					OnSubmit: func(text string) { submitted = append(submitted, text) },
					OnBlur:   func(text string) { blurred = append(blurred, text) },
				}
			})
			TextField(k, TextFieldSpec{ID: "owned", Label: "Owned", Text: owned, Error: "Not valid", LeadingIcon: "search"})
			TextField(k, TextFieldSpec{ID: "hint", Hint: "A hint", Dense: true, Trailing: func() { Icon(k, "close", 24, k.Colors().OnSurface, 0) }})
			TextField(k, TextFieldSpec{ID: "lines", Label: "Notes", Lines: 2, MaxLines: 4, Monospace: true, AutoFocus: false})
			TextField(k, TextFieldSpec{ID: "off", Label: "Off", Value: "x", Disabled: true})
		})
	})
	h.mustText("Helper text")
	h.mustText("Not valid")
	node, ok := h.node(RoleTextField, "Name")
	if !ok || h.value("Name") != "first" || node.Text != "first" {
		t.Fatalf("the field shows its value: %+v", node)
	}
	h.click("Name")
	h.tester.Type("abc")
	h.tester.Advance(time.Second)
	if got := h.value("Name"); got != "firstabc" {
		t.Errorf("got %q", got)
	}
	if len(changed) == 0 || changed[len(changed)-1] != "firstabc" {
		t.Errorf("got %v", changed)
	}
	h.tester.Key(0, ui.KeyEnter)
	h.tester.Advance(time.Second)
	if len(submitted) != 1 || submitted[0] != "firstabc" {
		t.Errorf("got %v", submitted)
	}
	// The text stays while the value stays, and follows it when it changes.
	h.tester.Frame()
	if got := h.value("Name"); got != "firstabc" {
		t.Errorf("got %q", got)
	}
	value.Set("second")
	h.tester.Frame()
	if got := h.value("Name"); got != "second" {
		t.Errorf("got %q", got)
	}
	// Leaving the field says so.
	h.click("Owned")
	h.tester.Advance(time.Second)
	if len(blurred) == 0 || blurred[len(blurred)-1] != "second" {
		t.Errorf("got %v", blurred)
	}
	// A field keeps its text in the signal it is given.
	h.tester.Type("!")
	if owned.Peek() != "owned!" {
		t.Errorf("got %q", owned.Peek())
	}
	if node, _ = h.node(RoleTextField, "Off"); node.Enabled {
		t.Error("a disabled field is inert")
	}
}

func TestSearchBarsClearTheirText(t *testing.T) {
	query := ui.NewSignal("node")
	var changes []string
	h := newTested(t, 500, 200, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			SearchBar(k, SearchBarSpec{
				ID: "search", Hint: "Search", Text: query, ClearTooltip: "Clear",
				OnChange: func(text string) { changes = append(changes, text) },
			})
			SearchBar(k, SearchBarSpec{ID: "other", Hint: "Other", Value: "x"})
		})
	})
	h.click("Clear")
	if query.Peek() != "" || len(changes) != 1 || changes[0] != "" {
		t.Errorf("got %q and %v", query.Peek(), changes)
	}
	if _, ok := h.node(RoleButton, "Clear"); ok {
		t.Error("the clear button goes with the text")
	}
	if err := h.tester.Focus("Search"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("go")
	h.tester.Advance(time.Second)
	if query.Peek() != "go" || changes[len(changes)-1] != "go" {
		t.Errorf("got %q and %v", query.Peek(), changes)
	}
	if got := h.value("Other"); got != "x" {
		t.Errorf("got %q", got)
	}
}

// Clearing the text of a search bar that is being typed in leaves the field the focus, and
// a phone its keyboard: the clear button acts on the text of the field, as Material's does.
func TestClearingASearchBarLeavesItTheFocus(t *testing.T) {
	query := ui.NewSignal("")
	h := newTested(t, 500, 200, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			SearchBar(k, SearchBarSpec{ID: "search", Hint: "Search", Text: query, ClearTooltip: "Clear"})
		})
	})
	if err := h.tester.Focus("Search"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("node")
	h.tester.Frame()
	h.click("Clear")
	if query.Peek() != "" {
		t.Errorf("the field holds %q after the clear button", query.Peek())
	}
	if active, _ := h.tester.TextInputActive(); !active || !h.tester.Focused("Search") {
		t.Error("the clear button took the focus from the field")
	}
	h.tester.Type("go")
	if query.Peek() != "go" {
		t.Errorf("what is typed next went elsewhere: the field holds %q", query.Peek())
	}
}

// A press anywhere in a field gives its text the focus, which the line of the text only covers a part of: the label above the
// line and the room around it take no focus of their own. A press there leaves the focus, and the text typed so far, in a field
// that has it, and a button at the end of the field takes the press as it does. So does a search bar, around its text. A field
// whose label takes more lines than one, as a long text at a large size does, has more of that room above its line.
func TestAPressAnywhereInAFieldFocusesItsText(t *testing.T) {
	text, query := ui.NewSignal(""), ui.NewSignal("")
	browsed := 0
	h := newTested(t, 600, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Gap(16)).Children(func() {
			TextField(k, TextFieldSpec{ID: "folder", Label: "Project folder", Text: text, Trailing: func() {
				IconButton(k, IconButtonSpec{ID: "browse", Icon: "folder", Tooltip: "Browse", OnClick: func() { browsed++ }})
			}})
			TextField(k, TextFieldSpec{ID: "other", Label: "Other"})
			SearchBar(k, SearchBarSpec{ID: "search", Hint: "Search", Text: query})
		})
	})
	field, _ := h.node(RoleTextField, "Project folder")
	line, _ := h.node(RoleInput, "Project folder")
	// Where the label floats once the field has the focus, above the line, and the room at the start of the line.
	above := ui.Point{X: line.Rect.X + line.Rect.W/2, Y: (field.Rect.Y + line.Rect.Y) / 2}
	before := ui.Point{X: (field.Rect.X + line.Rect.X) / 2, Y: line.Rect.Y + line.Rect.H/2}
	if above.Y >= line.Rect.Y-2 || before.X >= line.Rect.X-2 {
		t.Fatalf("no room in the field around its line: %v in %v", line.Rect, field.Rect)
	}
	press := func(at ui.Point, typed, want string) {
		t.Helper()
		h.tester.ClickAt(at)
		h.tester.Advance(time.Second)
		if active, _ := h.tester.TextInputActive(); !active || !h.tester.Focused("Project folder") {
			t.Fatalf("a press at %v of the field %v left its text without the focus", at, field.Rect)
		}
		h.tester.Type(typed)
		if text.Peek() != want {
			t.Fatalf("after a press at %v, the field holds %q, want %q", at, text.Peek(), want)
		}
	}
	press(above, "/srv", "/srv")
	press(above, "/app", "/srv/app")
	h.click("Other")
	press(before, "/x", "/srv/app/x")
	press(before, "/y", "/srv/app/x/y")
	h.click("Browse")
	if browsed != 1 {
		t.Errorf("the button at the end of the field was pressed %d times", browsed)
	}
	bar, _ := h.node(RoleTextField, "Search")
	h.tester.ClickAt(ui.Point{X: bar.Rect.X + 20, Y: bar.Rect.Y + bar.Rect.H/2})
	h.tester.Advance(time.Second)
	h.tester.Type("node")
	if query.Peek() != "node" || text.Peek() != "/srv/app/x/y" {
		t.Errorf("a press on the icon of a search bar typed into %q and %q", query.Peek(), text.Peek())
	}
}

func TestListItemsAndGroupsAreSegmented(t *testing.T) {
	cases := []struct {
		index, count int
		want         Position
	}{{0, 1, PosSingle}, {0, 3, PosFirst}, {1, 3, PosMiddle}, {2, 3, PosLast}}
	for _, c := range cases {
		if got := PositionOf(c.index, c.count); got != c.want {
			t.Errorf("%d of %d: got %v", c.index, c.count, got)
		}
	}
	clicked := ""
	wrapped := ListItemSpec{ID: "w", Title: "Wrapped", Wrap: true, Trailing: func() {}, Padding: []float32{8, 16}}
	h := newTested(t, 500, 600, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
			ListGroup(k, []ListItemSpec{
				{ID: "1", Title: "One", Subtitle: "first\nsecond", SubtitleLines: 2, OnClick: func() { clicked = "one" }},
				{ID: "2", Title: "Two", Selected: true, Leading: func(foreground func() Color) { Icon(k, "add", 24, foreground, 0) }},
				{ID: "3", TitleWidget: func(func() Color) { Label(k, "Custom", Type(BodyLarge), k.Colors().OnSurface) }, Name: "Three",
					SubtitleWidget: func(func() Color) { Label(k, "Widget", Type(BodyMedium), k.Colors().OnSurface) }},
			})
			ListItem(k, wrapped)
			Card(k, CardSpec{ID: "card", Color: k.Colors().SurfaceContainer, Radius: CornerLarge, Name: "Card", OnClick: func() { clicked = "card" },
				Children: func() { Label(k, "Inside the card", Type(BodyMedium), k.Colors().OnSurface) }})
		})
	})
	h.click("One")
	if clicked != "one" {
		t.Errorf("got %q", clicked)
	}
	h.click("Card")
	if clicked != "card" {
		t.Errorf("got %q", clicked)
	}
	positions := map[string]Position{"One": PosFirst, "Two": PosMiddle, "Three": PosLast, "Wrapped": PosSingle}
	for name, position := range positions {
		if node, ok := h.node(RoleListItem, name); !ok || node.Position != position {
			t.Errorf("list item %q: %+v, want position %v", name, node, position)
		}
	}
	if node, _ := h.node(RoleListItem, "Two"); !node.Selected {
		t.Error("the selected item says so")
	}
	h.mustText("Inside the card")
}

// A group that follows its items keeps the rows of the items that stay, and what is in them: the focus too.
func TestAListGroupKeepsTheRowsOfTheItemsThatStay(t *testing.T) {
	items := ui.NewSignalFunc([]string{"node", "go"}, slices.Equal)
	h := newTested(t, 500, 500, func(k Ctx) {
		ListGroup(k, func() []ListItemSpec {
			var specs []ListItemSpec
			for _, item := range items.Get() {
				specs = append(specs, ListItemSpec{ID: item, Title: item, Trailing: func() {
					Button(k, ButtonSpec{ID: "use", Label: "Use " + item})
				}})
			}
			return specs
		})
	})
	if err := h.tester.Focus("Use go"); err != nil {
		t.Fatal(err)
	}
	items.Set([]string{"java", "node", "go"})
	h.tester.Advance(time.Second)
	if !h.tester.Focused("Use go") {
		t.Error("the focus left a row whose item stayed")
	}
	positions := map[string]Position{"java": PosFirst, "node": PosMiddle, "go": PosLast}
	for name, position := range positions {
		if node, ok := h.node(RoleListItem, name); !ok || node.Position != position {
			t.Errorf("%s: %+v, want %v", name, node, position)
		}
	}
	items.Set([]string{"go"})
	h.tester.Advance(time.Second)
	if node, ok := h.node(RoleListItem, "go"); !ok || node.Position != PosSingle || h.tester.HasText("node") {
		t.Errorf("the rows of the items that went go: %+v, %q", node, h.tester.Texts())
	}
}

// An item that comes to react to the pointer, as the row of a tool whose plugin is added, reacts, and one that stops
// reacting does nothing.
func TestAnItemOfAGroupReactsAsItsSpecSays(t *testing.T) {
	reacts := ui.NewSignal(false)
	clicks := 0
	h := newTested(t, 400, 300, func(k Ctx) {
		ListGroup(k, func() []ListItemSpec {
			item := ListItemSpec{ID: "nodejs", Title: "nodejs", Leading: func(col func() Color) { Icon(k, "sdks", 24, col, 0) }}
			if reacts.Get() {
				item.OnClick = func() { clicks++ }
			}
			return []ListItemSpec{item}
		})
	})
	_ = h.tester.Click("nodejs")
	reacts.Set(true)
	h.tester.Frame()
	h.click("nodejs")
	if clicks != 1 {
		t.Errorf("the item that came to react was clicked %d times, want once", clicks)
	}
	reacts.Set(false)
	h.tester.Frame()
	_ = h.tester.Click("nodejs")
	if clicks != 1 {
		t.Errorf("the item that stopped reacting acted: %d clicks", clicks)
	}
	if node, ok := h.node(RoleListItem, "nodejs"); !ok || !node.Visible() {
		t.Errorf("the item is shown all along: %+v", node)
	}
}

// What an item builds takes the colour of its content, which follows the state of the item: the icon before the text of an
// item that is selected is in the colour of a selected item.
func TestWhatAnItemBuildsFollowsTheColourOfItsContent(t *testing.T) {
	selected := ui.NewSignal(false)
	h := newTested(t, 400, 300, func(k Ctx) {
		ListGroup(k, func() []ListItemSpec {
			return []ListItemSpec{{ID: "nodejs", Title: "nodejs", Selected: selected.Get(), OnClick: func() {},
				Leading: func(col func() Color) { Icon(k, "sdks", 24, col, 0) }}}
		})
	})
	colour := func() s.Color {
		node, ok := h.node(RoleIcon, "sdks")
		if !ok {
			t.Fatal("no icon")
		}
		return node.Color
	}
	theme := h.env.Theme()
	rest := colour()
	selected.Set(true)
	h.tester.Advance(time.Second)
	if got := colour(); got == rest || got != theme.Colors.OnSecondaryContainer {
		t.Errorf("the icon of a selected item is %v, was %v, want %v", got, rest, theme.Colors.OnSecondaryContainer)
	}
}

// The name that assistive technology reads may say more than the title of the item, as
// the row of a task says its status; the widgets in the item are still in it by its title.
func TestAListItemIsCalledByItsNameAndHoldsItsWidgetsByItsTitle(t *testing.T) {
	h := newTested(t, 500, 300, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			ListItem(k, ListItemSpec{
				ID: "task", Title: "Install x", Name: "Install x, Done", OnClick: func() {},
				Trailing: func() { Button(k, ButtonSpec{ID: "retry", Label: "Retry"}) },
			})
		})
	})
	if _, ok := h.node(RoleListItem, "Install x, Done"); !ok {
		t.Error("the item is not called by the name that assistive technology reads")
	}
	if retry, ok := h.node(RoleButton, "Retry"); !ok || retry.Scope != "Install x" {
		t.Errorf("the button is not in the item by its title: %+v", retry)
	}
}

func TestStatusMessagesPanesAndHeadersShowTheirText(t *testing.T) {
	h := newTested(t, 700, 700, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			PageHeader(k, "Title", "Subtitle", func() { Icon(k, "back", 24, k.Colors().OnSurface, 0) },
				func() { Button(k, ButtonSpec{ID: "action", Label: "Action"}) })
			GroupHeader(k, "Group", func() { Label(k, "Trailing", Type(LabelSmall), k.Colors().Primary) })
			ContentWidth(k, 300, func() { Label(k, "Narrow content", Type(BodyMedium), k.Colors().OnSurface) })
			Pane(k, func() {
				StatusMessage(k, StatusSpec{
					Icon: "empty", IsError: true, Title: "Nothing", Body: "Nothing here.",
					Actions: []func(){func() { Button(k, ButtonSpec{ID: "retry", Label: "Retry"}) }},
				})
			}).Style(s.Grow(1))
		})
	})
	for _, text := range []string{"Title", "Subtitle", "Group", "Trailing", "Narrow content", "Nothing", "Nothing here.", "Retry", "Action"} {
		h.mustText(text)
	}
	h2 := newTested(t, 300, 300, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			LoadingMessage(k, "Loading versions", "Loading").Style(s.Grow(1))
		})
	})
	h2.mustText("Loading versions")
	h3 := newTested(t, 300, 200, func(k Ctx) {
		Panel(k, k.Colors().SurfaceContainerHighest, CornerExtraSmall, CornerLargeInc, func() {
			Label(k, "Output", Type(BodySmall), k.Colors().OnSurface)
		})
	})
	h3.mustText("Output")
}

func TestNavigationRailAndBarSelectDestinations(t *testing.T) {
	selected := ui.NewSignal(0)
	expanded := ui.NewSignal(false)
	fabs := 0
	destinations := []NavDestination{{Icon: "home", Label: "Home"}, {Icon: "sdks", Label: "SDKs"}, {Icon: "tasks", Label: "Tasks", Badge: 1200}}
	rail := newTested(t, 700, 500, func(k Ctx) {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			NavRail(k, func() NavRailSpec {
				return NavRailSpec{
					ID: "rail", Destinations: destinations, Selected: selected.Get(), OnSelect: selected.Set,
					Expanded: expanded.Get(), OnExpandedChange: expanded.Set,
					ExpandTooltip: "Show labels", CollapseTooltip: "Hide labels", FABIcon: "add", FABLabel: "Add", OnFAB: func() { fabs++ },
				}
			})
		})
	})
	rail.click("SDKs")
	if selected.Peek() != 1 {
		t.Errorf("got %d", selected.Peek())
	}
	rail.click("Show labels")
	if !expanded.Peek() {
		t.Error("the menu button expands the rail")
	}
	rail.click("Hide labels")
	if expanded.Peek() {
		t.Error("and collapses it")
	}
	rail.click("Add")
	if fabs != 1 {
		t.Errorf("got %d", fabs)
	}
	for _, name := range []string{"Home", "SDKs", "Tasks"} {
		if _, ok := rail.node(RoleButton, name); !ok {
			t.Errorf("no destination %q", name)
		}
	}
	if node, _ := rail.node(RoleButton, "SDKs"); !node.Selected {
		t.Error("the selected destination says so")
	}
	rail.mustText("999+")
	bare := newTested(t, 700, 500, func(k Ctx) {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			NavRail(k, NavRailSpec{ID: "rail", Destinations: destinations, OnSelect: func(int) {}, OnExpandedChange: func(bool) {}})
		})
	})
	if _, ok := bare.node(RoleButton, "Add"); ok {
		t.Error("a rail without an action has no action button")
	}
	bar := newTested(t, 400, 300, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Box().Style(s.Grow(1))
			NavBar(k, func() NavBarSpec {
				return NavBarSpec{ID: "bar", Destinations: destinations, Selected: selected.Get(), OnSelect: selected.Set}
			})
		})
	})
	bar.click("Home")
	if selected.Peek() != 0 {
		t.Errorf("got %d", selected.Peek())
	}
	bar.mustText("999+")
}

func TestProgressIndicatorsShapesAndAvatarsAreDrawn(t *testing.T) {
	draw := func(build func(k Ctx)) *image.RGBA {
		tester := newTester(t, testEnv(t, false), func(k Ctx) {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), k.Background(k.Colors().Surface), s.Padding(8)).Children(func() { build(k) })
		}, 200, 100, motionOptions(true))
		tester.Frame()
		return tester.Image()
	}
	blank := draw(func(Ctx) {})
	differs := func(name string, build func(k Ctx)) {
		if img := draw(build); string(img.Pix) == string(blank.Pix) {
			t.Errorf("%s draws nothing", name)
		}
	}
	differs("a determinate wave", func(k Ctx) { WavyProgress(k, WavySpec{ID: "a", Value: 0.5, Label: "Half"}) })
	differs("an empty wave", func(k Ctx) { WavyProgress(k, WavySpec{ID: "b", Value: 0}) })
	differs("a full wave", func(k Ctx) { WavyProgress(k, WavySpec{ID: "c", Value: 1}) })
	differs("an indeterminate wave", func(k Ctx) { WavyProgress(k, WavySpec{ID: "d", Indeterminate: true}) })
	differs("a loading indicator", func(k Ctx) { LoadingIndicator(k, LoadingSpec{ID: "l", Size: 64, Contained: true, Label: "Loading"}) })
	differs("a plain loading indicator", func(k Ctx) { LoadingIndicator(k, LoadingSpec{Color: Fixed(ARGB(0xFF3F6FD8))}) })
	differs("a swatch", func(k Ctx) {
		ColorSwatch(k, SwatchSpec{ID: "sw", Seed: 0xFF3F6FD8, Label: "Blue", Selected: true, OnClick: func() {}})
	})
	differs("an avatar", func(k Ctx) { Avatar(k, AvatarSpec{Name: "nodejs", Size: 48}) })
	differs("an avatar with an icon", func(k Ctx) { Avatar(k, AvatarSpec{Icon: "sdks"}) })
	differs("a shape", func(k Ctx) { Shape(k, DecorativeShape("maven"), 64, k.Colors().Primary, nil) })
	differs("an icon", func(k Ctx) { Icon(k, "home", 24, k.Colors().Primary, 0.5) })
	differs("an elevated box", func(k Ctx) { ui.Box().Style(s.Width(40), s.Height(40), k.Elevation(3)) })
	differs("a tag", func(k Ctx) { Tag(k, TagSpec{Label: "LTS", Icon: "current", Emphasized: true}) })
	differs("a floating action button", func(k Ctx) { FAB(k, FABSpec{Icon: "add", Label: "Add", Expansion: 0.6}) })
	differs("a collapsed section", func(k Ctx) {
		Collapsible(k, "x", true, func() { Label(k, "Open", Type(BodyMedium), k.Colors().OnSurface) })
	})
	if img := draw(func(k Ctx) {
		Collapsible(k, "y", false, func() { Label(k, "Shut", Type(BodyMedium), k.Colors().OnSurface) })
	}); string(img.Pix) != string(blank.Pix) {
		t.Error("a closed section shows nothing")
	}
	if HasIcon("no-such-icon") || !HasIcon("home") {
		t.Error("the icons of the interface are known, and a made-up one is not")
	}
}

func TestAvatarsAreStable(t *testing.T) {
	// FNV-1a over the UTF-16 code units; the hash is stable, which is what
	// makes an avatar the same everywhere.
	for text, want := range map[string]uint32{
		"": 0x811C9DC5, "a": 0xE40C292C, "nodejs": 0x1F748B62, "maven": 0xA6E29488, "你好": 0xD7BC7166,
		// Characters outside the Basic Multilingual Plane are two code units.
		"😀": 0xCB31C4B8,
	} {
		if got := StableHash(text); got != want {
			t.Errorf("%q: got %#x, want %#x", text, got, want)
		}
	}
	if StableHash("maven") == StableHash("mvn2") {
		t.Error("different names have different hashes")
	}
	// The hash is of the code units that utf16.Encode makes of the runes of the text, whatever the text is (a byte that is no
	// rune is U+FFFD), and it takes no allocation to make it.
	for _, text := range []string{"", "maven", "你好", "😀 emoji 🧑‍💻", "a\xffb", "\xed\xa0\x80", "\U0010FFFF"} {
		want := uint32(0x811C9DC5)
		for _, unit := range utf16.Encode([]rune(text)) {
			want = (want ^ uint32(unit)) * 0x01000193
		}
		if got := StableHash(text); got != want {
			t.Errorf("%q: got %#x, want %#x of its UTF-16 code units", text, got, want)
		}
	}
	if allocs := testing.AllocsPerRun(100, func() { _ = StableHash("a name of an avatar 😀") }); allocs != 0 {
		t.Errorf("the hash of a name allocates %.0f times", allocs)
	}
	shape := DecorativeShape("maven")
	if again := DecorativeShape("maven"); again != shape {
		t.Error("a name always gets the same shape")
	}
	if Initial("nodejs") != "Js" || Initial("ruby") != "R" || Initial("") != "?" || Initial("élan") != "É" {
		t.Error("the initial is the first letter in upper case, two letters for an official plugin")
	}
	if InitialScale("golang") >= InitialScale("ruby") {
		t.Error("two letters are no smaller than one")
	}
}

func TestSwitchViewKeepsTheViewOfTheKeyAndGivesWayToTheNext(t *testing.T) {
	key := ui.NewSignal("a")
	h := newTested(t, 400, 300, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SwitchView(k, FadeThrough, nil, key.Get, func(v string) { Label(k, "View "+v, Type(BodyLarge), k.Colors().OnSurface) }).Style(s.Grow(1))
		})
	})
	h.mustText("View a")
	key.Set("b")
	h.tester.Frame()
	h.tester.Advance(2 * time.Second)
	h.mustText("View b")
	if h.tester.HasText("View a") {
		t.Error("the old view has gone")
	}
	shared := newTested(t, 400, 300, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SwitchView(k, SharedAxisX, func() float32 { return 1 }, key.Get, func(v string) { Label(k, "Detail "+v, Type(BodyLarge), k.Colors().OnSurface) }).Style(s.Grow(1))
		})
	})
	shared.mustText("Detail b")
}

// The desktop has no transitions, so a view that another one replaces is gone at once, also where the
// platform asks for motion: the layers that a transition draws in cost memory (see Theme.Transitions). The
// new view moves into its place.
func TestTheDesktopSwitchesItsViewsAtOnce(t *testing.T) {
	key := ui.NewSignal("a")
	env := testEnv(t, false)
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SwitchView(k, FadeThrough, nil, key.Get, func(v string) { Label(k, "View "+v, Type(BodyLarge), k.Colors().OnSurface) }).Style(s.Grow(1))
		})
	}, 400, 300, motionOptions(false))
	tester.Frame()
	if !tester.HasText("View a") {
		t.Fatalf("no view a; there is %q", tester.Texts())
	}
	key.Set("b")
	tester.Frame()
	if tester.HasText("View a") || !tester.HasText("View b") {
		t.Errorf("the view of b takes the place of a at once; there is %q", tester.Texts())
	}
}

// A view that comes in moves into its place, but where the desktop asks for less motion and the theme follows it; where
// the theme moves regardless (the setting Full), it moves then too.
func TestAViewThatComesInMovesIntoItsPlace(t *testing.T) {
	for _, kind := range []Transition{FadeThrough, SharedAxisX} {
		for _, c := range []struct{ reduced, regardless bool }{{false, false}, {true, false}, {true, true}} {
			reduced, moves := c.reduced, !c.reduced || c.regardless
			key := ui.NewSignal("a")
			env := testEnv(t, false)
			if c.regardless {
				theme := NewTheme(testSeed, false, false, 1)
				theme.MoveFully()
				env.SetTheme(theme)
			}
			tester := newTester(t, env, func(k Ctx) {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					SwitchView(k, kind, func() float32 { return 1 }, key.Get, func(string) {
						ui.Box().Style(s.Width(s.Fill), s.Height(40), k.Background(k.Colors().Primary))
					}).Style(s.Grow(1))
				})
			}, 400, 300, motionOptions(reduced))
			tester.Frame()
			tester.Advance(2 * time.Second)
			// The top left corner is covered by a view at rest.
			corner := func() bool { return sameColor(env.theme.Peek().Colors.Primary, pixelAt(tester.Image(), 2, 2)) }
			if !corner() {
				t.Fatalf("kind %v, reduced %v: the view does not rest in its place", kind, reduced)
			}
			key.Set("b")
			tester.Frame()
			tester.Advance(30 * time.Millisecond)
			if moving := !corner(); moving != moves {
				t.Errorf("kind %v, reduced %v, regardless %v: the new view is on its way 30 ms after it came: %v", kind, reduced,
					c.regardless, moving)
			}
			tester.Advance(2 * time.Second)
			if !corner() {
				t.Errorf("kind %v, reduced %v: the new view does not come to its place", kind, reduced)
			}
		}
	}
}

// A theme that moves regardless moves also while the desktop asks for less motion: its springs say
// that their values move nothing, which is what mygo goes on animating, and a pose that a spring of it moves grows on it
// all the same.
// onGPU has the windows of the test drawn as a GPU draws them, until it ends: the processor draws those of the tests, where
// what scales only fades (Env.Software).
func onGPU(t *testing.T) {
	t.Helper()
	saved := accelerated
	accelerated = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { accelerated = saved })
}

// shownScale is how much of the size that the layout gave it the panel of role shows, after a frame, and whether it is drawn: a
// dialog or a menu that grows is a window on its box, and not the panel scaled (pop.window). It is at most 1.
func (h *tested) shownScale(role Role) (float32, bool) {
	for _, n := range h.nodes() {
		if n.Role == role && n.Visible() {
			p := latestPop(role)
			if p == nil {
				return 0, false
			}
			return p.shows(), true
		}
	}
	return 0, false
}

// A dialog and a menu grow as they come and shrink as they go, as Material 3 Expressive has it, while they fade in and
// out. Where the theme moves regardless of the desktop (the setting Full) they do so while the desktop asks for less
// motion too, as with a desktop that asks nothing: mygo takes the pose of a transition of a style to its end at once then,
// and they took their scale at once, and only faded. Where the theme follows the desktop (System) and the desktop asks
// for less motion, they are at their size at once as they come, and fade in, and a dialog is at the smaller scale at once
// as it goes, and fades out, while a menu goes at once, as in 0.11; and where the theme moves nothing (Reduced), they come
// and go at once.
func TestADialogAndAMenuGrowAndShrinkWhereTheThemeMovesRegardlessOfTheDesktop(t *testing.T) {
	onGPU(t)
	for _, c := range []struct {
		name                    string
		desktopAsks, regardless bool
		reduced, moves          bool
	}{
		{"Full, the desktop asking for less motion", true, true, false, true},
		{"Full, the desktop asking nothing", false, true, false, true},
		{"System, the desktop asking nothing", false, false, false, true},
		{"System, the desktop asking for less motion", true, false, false, false},
		{"Reduced", false, false, true, false},
	} {
		for _, shown := range []struct {
			name string
			role Role
			// from is the scale that it grows from, and fades says that it fades out as it goes where nothing moves.
			from  float32
			fades bool
			open  func(h *tested)
		}{
			{"dialog", RoleDialog, DialogFrom, true, func(h *tested) {
				h.env.ShowDialog("question", func(k Ctx, closeDialog func()) DialogSpec {
					return DialogSpec{Title: "Remove the version?", Actions: []func(){func() {
						Button(k, ButtonSpec{ID: "cancel", Label: "Cancel", Kind: TextButton, OnClick: closeDialog})
					}}}
				})
				h.tester.Frame()
			}},
			{"menu", RoleMenu, MenuFrom, false, func(h *tested) {
				if err := h.tester.Click("More"); err != nil {
					h.t.Fatal(err)
				}
			}},
		} {
			t.Run(c.name+", "+shown.name, func(t *testing.T) {
				env := testEnv(t, false)
				theme := NewTheme(testSeed, false, c.reduced, 1)
				if c.regardless {
					theme.MoveFully()
				}
				env.SetTheme(theme)
				tester := newTester(t, env, func(k Ctx) {
					ui.Column().Style(s.Padding(16)).Children(func() {
						IconButton(k, IconButtonSpec{ID: "more", Icon: "more", Tooltip: "More", Menu: []MenuItem{{Label: "One"}, {Label: "Two"}}})
					})
				}, 600, 500, motionOptions(c.desktopAsks))
				h := &tested{t: t, env: env, tester: tester}
				tester.Frame()
				tester.Frame()
				if env.Software.Peek() {
					t.Fatal("the window is drawn by the processor, where nothing scales")
				}
				// Two frames after the one that made it.
				shown.open(h)
				tester.Frame()
				scale, ok := h.shownScale(shown.role)
				switch {
				case !ok:
					t.Fatalf("the %s is not drawn as it comes", shown.name)
				case c.moves && (scale < shown.from+0.01 || scale > 0.97):
					t.Errorf("the %s shows at %.3f of its size as it comes: it grows from %.1f on its spring", shown.name, scale, shown.from)
				case !c.moves && math.Abs(float64(scale-1)) > 0.001:
					t.Errorf("the %s shows at %.3f of its size as it comes: it is at its size at once", shown.name, scale)
				}
				tester.Advance(time.Second)
				if scale, ok := h.shownScale(shown.role); !ok || math.Abs(float64(scale-1)) > 0.001 {
					t.Fatalf("the %s that came is at %.3f of its size (drawn %v)", shown.name, scale, ok)
				}
				// Two frames after the one that closed it.
				tester.Key(0, ui.KeyEscape)
				tester.Frame()
				scale, ok = h.shownScale(shown.role)
				switch {
				case c.reduced || !c.moves && !shown.fades:
					if ok {
						t.Errorf("the %s is drawn as it goes, where nothing moves", shown.name)
					}
				case !ok:
					t.Errorf("the %s is not drawn as it goes: it fades out", shown.name)
				case c.moves && (scale < shown.from+0.01 || scale > 0.97):
					t.Errorf("the %s shows at %.3f of its size as it goes: it shrinks to %.1f on its spring", shown.name, scale, shown.from)
				case !c.moves && math.Abs(float64(scale-shown.from)) > 0.001:
					t.Errorf("the %s shows at %.3f of its size as it goes: it is at %.1f at once", shown.name, scale, shown.from)
				}
				tester.Advance(time.Second)
				if _, ok := h.shownScale(shown.role); ok {
					t.Errorf("the %s that went is drawn", shown.name)
				}
			})
		}
	}
}

func TestAThemeThatMovesRegardlessMovesWhateverTheDesktopAsks(t *testing.T) {
	for _, regardless := range []bool{false, true} {
		env := testEnv(t, false)
		theme := NewTheme(testSeed, false, false, 1)
		if regardless {
			theme.MoveFully()
		}
		env.SetTheme(theme)
		target := ui.NewSignal[float32](0)
		var value *ui.Animated
		tester := newTester(t, env, func(k Ctx) {
			value = k.Animate(target.Get, DefaultSpatial)
			scale := k.Animate(func() float32 { return 0.5 + target.Get()/2 }, DefaultSpatial)
			ui.Box().Style(s.Width(200), s.Height(200), k.Background(k.Colors().Primary), ui.LivePose(ui.AnimatedPose{Scale: scale}))
		}, 200, 200, motionOptions(true))
		tester.Frame()
		corner := func() bool { return sameColor(theme.Colors.Primary, pixelAt(tester.Image(), 4, 4)) }
		if corner() {
			t.Fatalf("regardless %v: a box that is posed at half its size leaves its corner bare", regardless)
		}
		target.Set(1)
		tester.Frame()
		tester.Advance(30 * time.Millisecond)
		if moving := value.Peek() < 0.9; moving != regardless {
			t.Errorf("regardless %v: the value is %v 30 ms after its target changed", regardless, value.Peek())
		}
		if moving := !corner(); moving != regardless {
			t.Errorf("regardless %v: the box covers its corner 30 ms after its pose changed: %v", regardless, !moving)
		}
		tester.Advance(2 * time.Second)
		if value.Peek() != 1 || !corner() {
			t.Errorf("regardless %v: the value is %v and the corner covered %v at rest", regardless, value.Peek(), corner())
		}
	}
}

// pixelAt is the colour of a pixel of a picture.
func pixelAt(img *image.RGBA, x, y int) s.Color {
	p := img.RGBAAt(x, y)
	return s.RGBA(p.R, p.G, p.B, float32(p.A)/255)
}

// sameColor reports whether two colours have the same channels.
func sameColor(a, b s.Color) bool { return a.R == b.R && a.G == b.G && a.B == b.B && a.A == b.A }

func TestNothingMovesWhenTheThemeOrTheDesktopSaysSo(t *testing.T) {
	system, reduced, full := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, false, true, 1), NewTheme(testSeed, false, false, 1)
	full.MoveFully()
	for name, c := range map[string]struct {
		theme       *Theme
		desktopAsks bool
		still       bool
	}{
		"system":                  {system, false, false},
		"system, less motion":     {system, true, true},
		"reduced":                 {reduced, false, true},
		"reduced, less motion":    {reduced, true, true},
		"full":                    {full, false, false},
		"full, less motion asked": {full, true, false},
	} {
		// What the window moves, which the theme tells mygo, and not what the desktop asks.
		less := c.desktopAsks
		switch c.theme.Setting {
		case ui.MotionFull:
			less = false
		case ui.MotionReduced:
			less = true
		}
		if got := c.theme.Still(less); got != c.still {
			t.Errorf("%s: still %v, want %v", name, got, c.still)
		}
	}
	if system.Setting != ui.MotionSystem || reduced.Setting != ui.MotionReduced || full.Setting != ui.MotionFull {
		t.Errorf("the themes ask the window to move as %v, %v and %v", system.Setting, reduced.Setting, full.Setting)
	}
	// A theme that moves nothing takes a value to its target at once, wherever the desktop does not ask for less motion.
	env := testEnv(t, false)
	env.SetTheme(reduced)
	target := ui.NewSignal[float32](0)
	var value *ui.Animated
	tester := newTester(t, env, func(k Ctx) { value = k.Animate(target.Get, DefaultSpatial) }, 100, 100, ui.TesterOptions{})
	tester.Frame()
	target.Set(1)
	tester.Frame()
	if value.Peek() != 1 || tester.Animating() {
		t.Errorf("a value of a theme that moves nothing is %v, moving %v", value.Peek(), tester.Animating())
	}
}

// A size of its own in each frame of a moving label would be a font of its own in each frame, which the text engine
// keeps (docs/en/dev/memory.md): the label of a field goes between its two sizes drawn in one of them and scaled.
func TestTheLabelOfAFieldMovesInItsTwoSizes(t *testing.T) {
	env := testEnv(t, false)
	tester := newTester(t, env, func(k Ctx) {
		TextField(k, TextFieldSpec{ID: "name", Label: "Version name"})
	}, 400, 200, motionOptions(false))
	tester.Frame()
	sizes := map[float32]int{}
	collect := func() {
		for _, n := range env.Reg.Snapshot(tester.Frame) {
			if n.Role == RoleText && n.Text == "Version name" {
				sizes[n.Size]++
			}
		}
	}
	collect()
	if err := tester.Click("Version name"); err != nil {
		t.Fatal(err)
	}
	for range 60 {
		tester.Advance(10 * time.Millisecond)
		collect()
	}
	if len(sizes) != 2 || sizes[16] == 0 || sizes[12] == 0 {
		t.Errorf("the label is drawn in the sizes (and frames) %v, want 16 and 12 only", sizes)
	}
}

func TestSpringsReachTheirTargetAndOnlyBounceWhenUnderdamped(t *testing.T) {
	bouncy := Spring{Damping: 0.5, Stiffness: 400}
	critical := Spring{Damping: 1, Stiffness: 400}
	heavy := Spring{Damping: 2, Stiffness: 400}
	for name, spring := range map[string]Spring{"bouncy": bouncy, "critical": critical, "heavy": heavy} {
		if got := spring.Position(0); math.Abs(got) > 1e-9 {
			t.Errorf("%s starts at 0, got %v", name, got)
		}
		if got := spring.Position(10); math.Abs(got-1) > 1e-6 {
			t.Errorf("%s settles at 1, got %v", name, got)
		}
	}
	overshoot := func(sp Spring) float64 {
		peak := 0.0
		for i := range 400 {
			peak = math.Max(peak, sp.Position(float64(i)/200))
		}
		return peak
	}
	if overshoot(bouncy) <= 1.1 {
		t.Error("an underdamped spring overshoots")
	}
	if overshoot(critical) > 1+1e-9 || overshoot(heavy) > 1+1e-9 {
		t.Error("the others do not")
	}
}

func TestSettleTimeGrowsWithSoftnessAndIsRemembered(t *testing.T) {
	stiff := Spring{Damping: 1, Stiffness: 3800}.SettleTime()
	soft := Spring{Damping: 1, Stiffness: 200}.SettleTime()
	if stiff <= 0 || soft <= stiff {
		t.Errorf("got %v and %v", stiff, soft)
	}
	if again := (Spring{Damping: 1, Stiffness: 200}).SettleTime(); again != soft {
		t.Errorf("got %v and %v", again, soft)
	}
	if never := (Spring{Damping: 0.001, Stiffness: 1}).SettleTime(); never != 5*time.Second {
		t.Errorf("a spring that does not settle is cut off, got %v", never)
	}
	if Expressive.FastSpatial.Damping >= 1 || Expressive.DefaultEffects.Damping != 1 {
		t.Error("spatial springs bounce, effects springs do not")
	}
}

func TestSpringsAreGivenToMygoAsADampingCoefficient(t *testing.T) {
	// The design system says the damping ratio; mygo takes the coefficient, which
	// is twice the ratio times the square root of the stiffness for a unit mass.
	spring := Spring{Damping: 0.6, Stiffness: 800}.Anim()
	options := spring.Spring
	if options.Mass != 1 || options.Stiffness != 800 || math.Abs(options.Damping-2*0.6*math.Sqrt(800)) > 1e-9 {
		t.Errorf("got %+v", options)
	}
	if Flag(true) != 1 || Flag(false) != 0 || Lerp(2, 4, 0.25) != 2.5 || clamp01(2) != 1 || clamp01(-1) != 0 {
		t.Error("helpers")
	}
}

func TestTheThemeFollowsTheSchemeAndTheTextScale(t *testing.T) {
	light := NewTheme(testSeed, false, false, 0)
	dark := NewTheme(testSeed, true, true, 1.5)
	if light.TextScale != 1 || dark.TextScale != 1.5 || !dark.ReducedMotion || light.Dark || !dark.Dark {
		t.Errorf("got %+v and %+v", light, dark)
	}
	if light.Transitions || dark.Transitions {
		t.Error("the desktop has no transitions, whatever motion the platform asks for")
	}
	if light.Colors.Primary == dark.Colors.Primary || light.Colors.Surface == dark.Colors.Surface {
		t.Error("the schemes differ")
	}
	mygo := dark.UI()
	if !mygo.Dark || mygo.Background != dark.Colors.Surface || mygo.Accent != dark.Colors.Primary || mygo.FontSize != 14*1.5 {
		t.Errorf("mygo's own widgets follow the scheme: %+v", mygo)
	}
	if mygo.Focus != dark.Colors.Secondary || mygo.FocusRingWidth != 3 || mygo.FocusRingOffset != 2 {
		t.Errorf("the ring of the focus is 3 dp wide, 2 dp out, in the secondary colour: %+v", mygo)
	}
	if style := Type(BodyLarge).WithSize(32).WithWeight(700); style.Size != 32 || style.Line != 48 || style.Weight != 700 {
		t.Errorf("got %+v", style)
	}
	if Emph(TitleMedium).Weight != 700 || Type(TitleMedium).Weight != 500 {
		t.Error("emphasized text is heavier")
	}
	if got := ARGB(0x80102030); !sameColor(got, s.Color{R: 0x10, G: 0x20, B: 0x30, A: 0x80}) || !got.IsSet() {
		t.Errorf("got %+v", got)
	}
	// The roles of the scheme are the colours of the theme where they are drawn.
	if scheme.Primary.In(dark) != dark.Colors.Primary || scheme.Pane.In(dark) != dark.Layers.Pane ||
		!sameColor(scheme.OnSurface.Alpha(0.38).In(light), light.Colors.OnSurface.Alpha(0.38)) || (Color{}).IsSet() {
		t.Error("a role is the colour that the theme has for it")
	}
	if c := Fixed(ARGB(0xFF336699)); c.In(dark) != c.In(light) {
		t.Error("a colour of its own is the same in every theme")
	}
}

// A window given a light theme and a dark one follows the appearance of the system, and the theme of its environment is the
// one it is in, once its colours have flowed to it (themeflow_test.go); a window given one theme keeps it, whatever the system's
// appearance.
func TestAWindowOfTwoThemesFollowsTheAppearanceOfTheSystem(t *testing.T) {
	env := testEnv(t, false)
	light, dark := NewTheme(testSeed, false, false, 1), NewTheme(testSeed, true, false, 1)
	env.SetThemes(light, dark)
	tester := newTester(t, env, func(k Ctx) {
		Label(k, "Text", Type(BodyMedium), k.Colors().OnSurface)
	}, 200, 100, ui.TesterOptions{Dark: true})
	tester.Frame()
	if env.theme.Peek() != dark {
		t.Fatal("a window that opens in the dark is not in the dark theme")
	}
	// The colours flow to the theme that the appearance of the system chooses, which the window shows itself once they have arrived.
	w := &flowWindow{env: env, tester: tester}
	tester.SetDark(false)
	if env.theme.Peek().Dark {
		t.Fatal("the window did not follow the system to the light at once")
	}
	w.settle(flowFrames, nil)
	if env.theme.Peek() != light {
		t.Fatal("the window did not follow the system to the light")
	}
	// Themes of another size of text replace the two, in the appearance that the window is in.
	larger, largerDark := NewTheme(testSeed, false, false, 2), NewTheme(testSeed, true, false, 2)
	env.SetThemes(larger, largerDark)
	tester.Frame()
	if env.theme.Peek() != larger {
		t.Fatal("new themes did not replace the light one")
	}
	tester.SetDark(true)
	w.settle(flowFrames, nil)
	if env.theme.Peek() != largerDark {
		t.Fatal("the window did not follow the system to the dark")
	}
	// One theme is kept whatever the system does.
	one := NewTheme(testSeed, false, false, 1)
	env.SetTheme(one)
	w.settle(flowFrames, nil)
	tester.SetDark(false)
	tester.SetDark(true)
	w.settle(flowFrames, nil)
	if env.theme.Peek() != one {
		t.Error("a window given one theme left it as the system changed")
	}
}

// The scope of a Ctx goes where the application passes it, into what the builders of a component make, and not into a
// dialog, which is of the window.
func TestTheScopeOfACtxGoesWithItAndNotIntoADialog(t *testing.T) {
	env := testEnv(t, false)
	var row, dialog any = "unset", "unset"
	tester := newTester(t, env, func(k Ctx) {
		k.Scope = "page"
		ListItem(k, ListItemSpec{ID: "row", Title: "Row", Trailing: func() {
			row = k.Scope
		}, OnClick: func() {
			k.Env.ShowDialog("dialog", func(c Ctx, _ func()) DialogSpec {
				dialog = c.Scope
				return DialogSpec{Title: "Dialog"}
			})
		}})
	}, 300, 200, ui.TesterOptions{})
	if err := tester.Click("Row"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if row != "page" || dialog != nil {
		t.Errorf("a row was made in the scope %v and a dialog in %v, want page and none", row, dialog)
	}
}

// The registry knows what the widgets of a window are in, as the window draws them: the widgets of a row by its title, those
// of a dialog or a menu as modal.
func TestTheRegistryScopesAndCollectsText(t *testing.T) {
	open := ui.NewSignal(false)
	h := newTested(t, 500, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
			Button(k, ButtonSpec{ID: "outside", Label: "Outside"})
			ListItem(k, ListItemSpec{ID: "row", Title: "Row", Trailing: func() {
				// What a row makes later is in it, too.
				ui.Show(open, func() { Button(k, ButtonSpec{ID: "inside", Label: "Inside"}) })
			}})
			IconButton(k, IconButtonSpec{ID: "more", Icon: "more", Tooltip: "More", Menu: []MenuItem{{Label: "Entry"}}})
		})
	})
	open.Set(true)
	h.click("More")
	scope := map[string]string{}
	modal := map[string]bool{}
	for _, n := range h.nodes() {
		scope[n.Name], modal[n.Name] = n.Scope, n.Modal
	}
	if scope["Outside"] != "" || scope["Inside"] != "Row" || modal["Outside"] || modal["Inside"] || !modal["Entry"] {
		t.Errorf("scopes %q, modal %v", scope, modal)
	}
	outer := &Node{Rect: ui.Rect{X: 0, Y: 0, W: 100, H: 100}}
	inner := &Node{Rect: ui.Rect{X: 10, Y: 10, W: 20, H: 20}}
	if !inner.Inside(outer) || outer.Inside(inner) || (&Node{}).Visible() || !inner.Visible() {
		t.Error("nodes lie inside each other once they are drawn")
	}
	// A registry that does not collect registers nothing.
	env := NewEnv(NewTheme(testSeed, false, false, 1))
	tester := newTester(t, env, func(k Ctx) { Button(k, ButtonSpec{Label: "Plain"}) }, 200, 100, ui.TesterOptions{})
	if nodes := env.Reg.Snapshot(tester.Frame); len(nodes) != 0 {
		t.Errorf("a registry that does not collect has %d nodes", len(nodes))
	}
}

func TestLabelsCollectTheirTextAndFollowTheTextScale(t *testing.T) {
	env := testEnv(t, false)
	env.SetTheme(NewTheme(testSeed, false, false, 1.25))
	text := ui.NewSignal("Plain")
	tester := newTester(t, env, func(k Ctx) {
		ui.Column().Style(s.Padding(8)).Children(func() {
			Label(k, text, Type(BodyMedium), k.Colors().OnSurface)
			Label(k, "Centred", Type(BodyMedium), k.Colors().OnSurface, Centered(), Lines(2))
			Label(k, "Mono", Type(BodySmall), k.Colors().OnSurface, Monospace(), Selectable())
			Line(k, "Single", Type(BodyMedium), k.Colors().OnSurface)
		})
	}, 300, 200, ui.TesterOptions{})
	tester.Frame()
	for _, label := range []string{"Plain", "Centred", "Mono", "Single"} {
		if !tester.HasText(label) {
			t.Errorf("no text %q", label)
		}
	}
	collected := 0
	for _, n := range env.Reg.Snapshot(tester.Frame) {
		if n.Role == RoleText {
			collected++
			if !n.Visible() {
				t.Errorf("the text %q has no place", n.Text)
			}
			if n.Text == "Single" && n.Natural <= 0 {
				t.Errorf("a line knows how wide it wants to be: %+v", n)
			}
		}
	}
	if collected != 4 {
		t.Errorf("got %d", collected)
	}
	// A label follows its text, and the text scale of its theme.
	height := func() float32 {
		for _, n := range env.Reg.Snapshot(tester.Frame) {
			if n.Role == RoleText && n.Text == "Changed" {
				return n.Rect.H
			}
		}
		return 0
	}
	text.Set("Changed")
	tester.Frame()
	before := height()
	env.SetTheme(NewTheme(testSeed, false, false, 2))
	tester.Frame()
	if after := height(); before == 0 || after < before*1.5 {
		t.Errorf("the line of a label of 2 times the text is %v dp high, where it was %v at 1.25", after, before)
	}
}

// An item of a list that is not pressed itself is no element of its own for assistive technology: its texts and its controls
// are in the row of the list that holds it, as they were with mygo 0.11. A screen reader reads them in the row, and the tools
// that drive the application find a button of a row by the title of the row, which a group named by the title stood between.
func TestAnItemThatIsNotPressedHoldsItsTextsAsTheyAre(t *testing.T) {
	tester := newTester(t, testEnv(t, false), func(k Ctx) {
		ListGroup(k, []ListItemSpec{{
			ID: "version", Title: "24.11.0", Subtitle: "npm 11.6.1",
			Trailing: func() { Button(k, ButtonSpec{ID: "install", Kind: TonalButton, Label: "Install", OnClick: func() {}}) },
		}})
	}, 400, 200, ui.TesterOptions{})
	tester.Frame()
	title := false
	for _, info := range tester.AccessAll() {
		if info.Name != "24.11.0" {
			continue
		}
		if info.Role == ui.RoleGroup {
			t.Errorf("the item is a group of its own for assistive technology: %+v", info)
		}
		title = title || info.Role == ui.RoleText
	}
	if !title {
		t.Errorf("the title of the item is not read: %+v", tester.AccessAll())
	}
}

// A tip whose text is a function says it again where it changes, as the tip of a text in the language of the window does
// when the language changes: assistive technology reads the element by it, and the tip that the pointer brings shows it.
func TestATipFollowsItsText(t *testing.T) {
	language := ui.NewSignal("en")
	text := func() string {
		if language.Get() == "zh" {
			return "官方插件"
		}
		return "Official plugin"
	}
	h := newTested(t, 400, 300, func(k Ctx) {
		ui.Column().Style(s.Padding(48)).Children(func() {
			Tip(k, Icon(k, "verified", 18, k.Colors().Primary, 1), text)
		})
	})
	if _, ok := h.tester.AccessNamed("Official plugin"); !ok {
		t.Fatalf("the element is not named by its tip: %+v", h.tester.AccessAll())
	}
	language.Set("zh")
	h.tester.Frame()
	if _, ok := h.tester.AccessNamed("官方插件"); !ok {
		t.Fatalf("the name does not follow the text of the tip: %+v", h.tester.AccessAll())
	}
	if err := h.tester.Hover("官方插件"); err != nil {
		t.Fatal(err)
	}
	h.tester.Advance(2 * time.Second)
	if !h.tester.HasText("官方插件") || h.tester.HasText("Official plugin") {
		t.Errorf("the tip says %q", h.tester.Texts())
	}
}

// A control that turns unavailable while it has the focus, as a button whose own action is running and a switch whose
// setting is being saved do, keeps it: mygo takes the focus from what is disabled and does not give it back. What is done
// to it meanwhile does nothing, assistive technology is told that it is unavailable, and it works again after.
func TestAControlThatTurnsUnavailableKeepsTheFocus(t *testing.T) {
	busy := ui.NewSignal(false)
	var pressed, flipped, submitted int
	h := newTested(t, 500, 500, func(k Ctx) {
		Button(k, func() ButtonSpec {
			return ButtonSpec{ID: "refresh", Label: "Refresh", Disabled: busy.Get(), OnClick: func() { pressed++; busy.Set(true) }}
		})
		Switch(k, func() SwitchSpec {
			spec := SwitchSpec{ID: "proxy", Label: "Proxy", Disabled: busy.Get(), OnChange: func(bool) { flipped++; busy.Set(true) }}
			if busy.Get() {
				spec.OnChange = nil
			}
			return spec
		})
		TextField(k, func() TextFieldSpec {
			return TextFieldSpec{ID: "url", Label: "Address", Disabled: busy.Get(), OnSubmit: func(string) { submitted++; busy.Set(true) }}
		})
	})
	for _, control := range []struct {
		name  string
		key   ui.Key
		count *int
	}{{"Refresh", ui.KeyEnter, &pressed}, {"Proxy", ui.KeySpace, &flipped}, {"Address", ui.KeyEnter, &submitted}} {
		if err := h.tester.Focus(control.name); err != nil {
			t.Fatal(err)
		}
		h.tester.Key(0, control.key)
		h.tester.Advance(time.Second)
		if !h.tester.Focused(control.name) {
			t.Errorf("%s lost the focus as it turned unavailable", control.name)
		}
		h.tester.Key(0, control.key)
		h.tester.Advance(time.Second)
		if *control.count != 1 {
			t.Errorf("%s did what it does %d times while it was unavailable", control.name, *control.count)
		}
		busy.Set(false)
		h.tester.Advance(time.Second)
		h.tester.Key(0, control.key)
		h.tester.Advance(time.Second)
		if *control.count != 2 || !h.tester.Focused(control.name) {
			t.Errorf("%s did what it does %d times once available again", control.name, *control.count)
		}
		busy.Set(false)
		h.tester.Advance(time.Second)
	}
}

// The focus of an open menu stays on its entry as another comes before it, as the homepage of a plugin once it has loaded:
// the key Enter does what the entry says. It went to the first entry, which then did what the person had not chosen. As
// the entry that has it goes, it goes to another.
func TestAnOpenMenuKeepsTheFocusOnItsEntryAsAnotherComes(t *testing.T) {
	loaded, removable := ui.NewSignal(false), ui.NewSignal(true)
	var chosen []string
	h := newTested(t, 500, 400, func(k Ctx) {
		ui.Column().Style(s.Padding(16)).Children(func() {
			IconButton(k, func() IconButtonSpec {
				var menu []MenuItem
				if loaded.Get() {
					menu = append(menu, MenuItem{Label: "Open homepage", OnClick: func() { chosen = append(chosen, "homepage") }})
				}
				menu = append(menu, MenuItem{Label: "Update", OnClick: func() { chosen = append(chosen, "update") }})
				if removable.Get() {
					menu = append(menu, MenuItem{Label: "Remove plugin", Danger: true, OnClick: func() { chosen = append(chosen, "remove") }})
				}
				return IconButtonSpec{ID: "more", Icon: "more", Tooltip: "More actions", Menu: menu}
			})
		})
	})
	h.click("More actions")
	h.tester.Advance(time.Second)
	h.tester.Key(0, ui.KeyDown)
	h.tester.Advance(time.Second)
	if !h.tester.Focused("Remove plugin") {
		t.Fatal("the key down does not go to the second entry")
	}
	loaded.Set(true)
	h.tester.Advance(time.Second)
	if !h.tester.Focused("Remove plugin") {
		t.Error("the focus left its entry as another came before it")
	}
	removable.Set(false)
	h.tester.Advance(time.Second)
	if !h.tester.Focused("Open homepage") && !h.tester.Focused("Update") {
		t.Error("the focus went nowhere as its entry went")
	}
	removable.Set(true)
	h.tester.Advance(time.Second)
	for range 3 {
		if !h.tester.Focused("Remove plugin") {
			h.tester.Key(0, ui.KeyDown)
			h.tester.Advance(time.Second)
		}
	}
	h.tester.Key(0, ui.KeyEnter)
	h.tester.Advance(time.Second)
	if len(chosen) != 1 || chosen[0] != "remove" {
		t.Errorf("the key did %v, want what Remove plugin does", chosen)
	}
}

// A view of a shared axis comes from the side that is its own, which is read as each view is made: the details come from
// the end and the list back from the start. Read once, the side of the first view was that of every one.
func TestAViewOfASharedAxisComesFromItsOwnSide(t *testing.T) {
	key := ui.NewSignal("list")
	env := testEnv(t, false)
	tester := newTester(t, env, func(k Ctx) {
		side := func() float32 {
			if key.Get() == "list" {
				return -1
			}
			return 1
		}
		SwitchView(k, SharedAxisX, side, key.Get, func(v string) {
			Label(k, v, Type(BodyLarge), k.Colors().OnSurface)
		}).Style(s.Grow(1))
	}, 400, 300, motionOptions(false))
	tester.Frame()
	tester.Advance(2 * time.Second)
	at := func(text string) float32 {
		t.Helper()
		box, ok := tester.Find(text)
		if !ok {
			t.Fatalf("no %q", text)
		}
		return box.X
	}
	rest := at("list")
	key.Set("details")
	tester.Frame()
	if got := at("details"); got <= rest {
		t.Errorf("the details come from %v, and rest at %v: not from the end", got, rest)
	}
	tester.Advance(2 * time.Second)
	key.Set("list")
	tester.Frame()
	if got := at("list"); got >= rest {
		t.Errorf("the list comes back from %v, and rests at %v: not from the start", got, rest)
	}
}

// The button that clears a search goes with the text: the keyboard that was on it goes to the field, and not nowhere.
func TestTheKeyboardGoesBackToTheSearchThatItCleared(t *testing.T) {
	h := newTested(t, 400, 200, func(k Ctx) {
		SearchBar(k, SearchBarSpec{ID: "search", Hint: "Search plugins", ClearTooltip: "Clear the search"})
	})
	if err := h.tester.Focus("Search plugins"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("go")
	h.tester.Advance(time.Second)
	h.tester.Key(0, ui.KeyTab)
	h.tester.Advance(time.Second)
	if !h.tester.Focused("Clear the search") {
		t.Fatal("the key Tab does not go to the button that clears")
	}
	h.tester.Key(0, ui.KeyEnter)
	h.tester.Advance(time.Second)
	if !h.tester.Focused("Search plugins") {
		t.Error("the keyboard is not on the search after it cleared it")
	}
}

// An item keeps the focus on a control at its end as it comes to wrap, to have something below it or something before it,
// as a window that is resized and a command that comes make it: its controls were made again, and the focus was gone.
func TestAnItemKeepsTheFocusOnItsControlAsItsLayoutChanges(t *testing.T) {
	wrap, below, leading := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal(false)
	h := newTested(t, 500, 400, func(k Ctx) {
		ListGroup(k, func() []ListItemSpec {
			item := ListItemSpec{ID: "row", Title: "Shell", Wrap: wrap.Get(), Trailing: func() {
				Button(k, ButtonSpec{ID: "activate", Label: "Activate"})
			}}
			if below.Get() {
				item.Below = func() { Label(k, "eval a command", Type(BodyMedium), k.Colors().OnSurface) }
			}
			if leading.Get() {
				item.Leading = func(foreground func() Color) { Icon(k, "detect", 24, k.Colors().OnSurface, 0) }
			}
			return []ListItemSpec{item}
		})
	})
	h.tester.Advance(time.Second)
	if err := h.tester.Focus("Activate"); err != nil {
		t.Fatal(err)
	}
	at := func(text string) (x, y float32) {
		t.Helper()
		box, ok := h.tester.Find(text)
		if !ok {
			t.Fatalf("no %q: %q", text, h.tester.Texts())
		}
		return box.X, box.Y
	}
	_, beside := at("Activate")
	for _, step := range []struct {
		name string
		turn *ui.Signal[bool]
	}{{"wraps", wrap}, {"has something below it", below}, {"has something before it", leading}} {
		step.turn.Set(true)
		h.tester.Advance(time.Second)
		if !h.tester.Focused("Activate") {
			t.Errorf("the item that %s lost the focus of its control", step.name)
		}
	}
	// It is laid out as it says: the control under the text, the command under both, and the text after the icon.
	_, under := at("Activate")
	titleX, titleY := at("Shell")
	_, command := at("eval a command")
	if under <= beside || under <= titleY || command <= under || titleX <= 16 {
		t.Errorf("the control moved from %v to %v, the title is at %v, %v, and the command at %v", beside, under, titleX, titleY, command)
	}
}

// What is chosen or not says so to assistive technology, in a role whose state the desktops and the phones read, and the
// destination on show says that it is the page: a screen reader could not tell which filter, which view, which colour or
// which page was on. The key Enter presses each, as before, though mygo leaves it to the window on a toggle.
func TestWhatIsChosenSaysSoAndTakesEnter(t *testing.T) {
	chip, view, colour, page := ui.NewSignal(false), ui.NewSignal("map"), ui.NewSignal("Blue"), ui.NewSignal(0)
	destinations := []NavDestination{{Icon: "home", Label: "Home"}, {Icon: "tasks", Label: "Tasks"}}
	h := newTested(t, 500, 500, func(k Ctx) {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			FilterChip(k, func() ChipSpec {
				return ChipSpec{ID: "apt", Label: "apt", Selected: chip.Get(), OnClick: func() { chip.Set(!chip.Peek()) }}
			})
			ButtonGroup(k, func() ButtonGroupSpec {
				segments := []Segment{{Value: "map", Label: "Map"}, {Value: "list", Label: "List"}}
				return ButtonGroupSpec{ID: "view", Selected: view.Get(), OnSelect: view.Set, Segments: segments}
			})
			for name, seed := range map[string]uint32{"Blue": 0xFF3F6FD8, "Green": 0xFF2E7D32} {
				ColorSwatch(k, func() SwatchSpec {
					return SwatchSpec{ID: name, Seed: seed, Label: name, Selected: colour.Get() == name, OnClick: func() { colour.Set(name) }}
				})
			}
			ui.Box().Style(s.Grow(1))
			NavBar(k, func() NavBarSpec {
				return NavBarSpec{ID: "bar", Destinations: destinations, Selected: page.Get(), OnSelect: page.Set}
			})
		})
	})
	h.tester.Advance(time.Second)
	said := func(role ui.AccessRole, name string, on bool) {
		t.Helper()
		info, ok := h.tester.AccessByRole(role, name)
		if !ok {
			t.Errorf("%q is not read in the role that says whether it is chosen: %+v", name, h.tester.AccessAll())
			return
		}
		if info.Checked != on {
			t.Errorf("%q is read as chosen: %v, want %v", name, info.Checked, on)
		}
	}
	onShow := func(name string, on bool) {
		t.Helper()
		info, _ := h.tester.AccessByRole(ui.RoleButton, name)
		if info.Selected != on || (info.Current == ui.CurrentPage) != on {
			t.Errorf("%q is read as selected: %v, and as the current page: %q; want %v", name, info.Selected, info.Current, on)
		}
	}
	all := func(chipOn bool, shown, painted string, destination int) {
		t.Helper()
		said(ui.RoleToggleButton, "apt", chipOn)
		for _, name := range []string{"Map", "List"} {
			said(ui.RoleToggleButton, name, name == shown)
		}
		for _, name := range []string{"Blue", "Green"} {
			said(ui.RoleRadio, name, name == painted)
		}
		for i, d := range destinations {
			onShow(d.Label, i == destination)
		}
	}
	all(false, "Map", "Blue", 0)
	for _, name := range []string{"apt", "List", "Green", "Tasks"} {
		if err := h.tester.Focus(name); err != nil {
			t.Fatalf("focus %q: %v", name, err)
		}
		h.tester.Key(0, ui.KeyEnter)
		h.tester.Advance(time.Second)
	}
	all(true, "List", "Green", 1)
}

// The dock of the tasks is pressed to open their list, and holds buttons of its own: assistive technology reads those, and
// what the dock says, where a dock that was a button showed it nothing but its name.
func TestTheDockShowsAssistiveTechnologyWhatItHolds(t *testing.T) {
	opened, cancelled := 0, 0
	h := newTested(t, 400, 300, func(k Ctx) {
		TaskDock(k, DockSpec{
			ID: "dock", Title: "Installing go 1.25", Detail: "Downloading", Progress: 0.4, OnClick: func() { opened++ },
			Actions: []func(){func() {
				IconButton(k, IconButtonSpec{ID: "cancel", Icon: "close", Tooltip: "Cancel the task", OnClick: func() { cancelled++ }})
			}},
		})
	})
	h.tester.Advance(time.Second)
	if _, ok := h.tester.AccessByRole(ui.RoleButton, "Cancel the task"); !ok {
		t.Errorf("the button of the dock is not read: %+v", h.tester.AccessAll())
	}
	if _, ok := h.tester.AccessByRole(ui.RoleText, "Downloading"); !ok {
		t.Errorf("how the task stands is not read: %+v", h.tester.AccessAll())
	}
	dock, ok := h.tester.AccessByRole(ui.RoleGroup, "Installing go 1.25, Downloading")
	if !ok || !dock.Focusable {
		t.Fatalf("the dock is not read as a group that takes the keyboard: %+v", h.tester.AccessAll())
	}
	// The keyboard opens the list from the dock, as before, and presses its button, which does not open the list.
	for _, name := range []string{"Installing go 1.25, Downloading", "Cancel the task"} {
		if err := h.tester.Focus(name); err != nil {
			t.Fatalf("focus %q: %v", name, err)
		}
		h.tester.Key(0, ui.KeyEnter)
		h.tester.Advance(time.Second)
	}
	if opened != 1 || cancelled != 1 {
		t.Errorf("the list was opened %d times, and the task cancelled %d times", opened, cancelled)
	}
}

// The destinations of the navigation are one stop of Tab, at the one on show, and the arrows move among them.
func TestTheArrowsMoveAmongTheDestinationsOfTheNavigation(t *testing.T) {
	selected := ui.NewSignal(1)
	tester := newTester(t, testEnv(t, false), func(k Ctx) {
		ui.Row().Children(func() {
			NavRail(k, func() NavRailSpec {
				return NavRailSpec{
					Destinations: []NavDestination{{Icon: "overview", Label: "Overview"}, {Icon: "projects", Label: "Projects"}, {Icon: "settings", Label: "Settings"}},
					Selected:     selected.Get(), OnSelect: selected.Set,
				}
			})
			Button(k, ButtonSpec{Label: "Outside"})
		})
	}, 800, 600, motionOptions(true))
	tester.Frame()
	tester.Key(0, ui.KeyTab) // the menu button
	tester.Key(0, ui.KeyTab)
	if !tester.Focused("Projects") {
		t.Fatal("Tab does not stop at the destination on show")
	}
	tester.Key(0, ui.KeyDown)
	if !tester.Focused("Settings") {
		t.Error("the arrow does not move on")
	}
	tester.Key(0, ui.KeyDown)
	if !tester.Focused("Overview") {
		t.Error("the arrows do not go round")
	}
	tester.Key(0, ui.KeyUp)
	tester.Key(0, ui.KeyTab)
	if !tester.Focused("Outside") {
		t.Error("Tab does not leave the destinations")
	}
}

// A path that does not fit on a line keeps its start and the name of what it leads to, with "…" for its middle.
func TestAPathThatDoesNotFitGivesUpItsMiddle(t *testing.T) {
	h := newTested(t, 400, 300, func(Ctx) {})
	k := Ctx{Env: h.env}
	path := "/home/u/code/clients/a-very-long-name-of-a-client/my-app"
	full, _ := k.MeasureMono(path, Type(BodySmall), 1, 0)
	if got := k.MiddleCut(path, Type(BodySmall), full+1); got != path {
		t.Errorf("a path that fits is cut to %q", got)
	}
	if got := k.MiddleCut(path, Type(BodySmall), 0); got != path {
		t.Errorf("a path without room yet is cut to %q", got)
	}
	got := k.MiddleCut(path, Type(BodySmall), full/2)
	if !strings.HasPrefix(got, "/home/") || !strings.HasSuffix(got, "…/my-app") {
		t.Errorf("cut to %q", got)
	}
	if width, _ := k.MeasureMono(got, Type(BodySmall), 1, 0); width > full/2 {
		t.Errorf("%q is %v dp wide, over %v", got, width, full/2)
	}
	if got := k.MiddleCut(`C:\Users\u\code\clients\a-very-long-name\my-app`, Type(BodySmall), full/2); !strings.HasSuffix(got, `…\my-app`) {
		t.Errorf("a path of Windows is cut to %q", got)
	}
	// A name that no separator comes before is left to the line, which ends it with "…".
	if got := k.MiddleCut("a-name-without-any-separator", Type(BodySmall), 10); got != "a-name-without-any-separator" {
		t.Errorf("cut to %q", got)
	}
}

// Buttons, chips and switches are drawn smaller than 48 dp and take the pointer over 48 dp, centred on them (Material's
// touch target), without taking that room in the layout.
func TestSmallControlsTakeThePointerOver48Dp(t *testing.T) {
	var pressed []string
	press := func(name string) { pressed = append(pressed, name) }
	h := newTested(t, 400, 600, func(k Ctx) {
		ui.Column().Style(s.Padding(40), s.Gap(40), s.Align(s.Start)).Children(func() {
			Button(k, ButtonSpec{ID: "b", Label: "Press", OnClick: func() { press("button") }})
			FilterChip(k, ChipSpec{ID: "c", Label: "Filter", OnClick: func() { press("chip") }})
			Switch(k, SwitchSpec{ID: "s", Label: "Flip", OnChange: func(bool) { press("switch") }})
			ButtonGroup(k, ButtonGroupSpec{ID: "g", Segments: []Segment{{Value: "x", Label: "Segment"}}, OnSelect: func(string) { press("segment") }})
			SplitButton(k, SplitButtonSpec{ID: "sb", Label: "Split", MenuTooltip: "More", OnClick: func() { press("split") }})
		})
	})
	h.tester.Advance(time.Second)
	for _, c := range []struct {
		role   Role
		name   string
		height float32
	}{
		{RoleButton, "Press", 40}, {RoleButton, "Filter", 32}, {RoleSwitch, "Flip", 32}, {RoleButton, "Segment", 40},
		{RoleButton, "Split", 40},
	} {
		n, ok := h.node(c.role, c.name)
		if !ok {
			t.Fatalf("no %s: %q", c.name, h.tester.Texts())
		}
		if n.Rect.H != c.height {
			t.Errorf("%s is drawn %v dp high, want %v", c.name, n.Rect.H, c.height)
		}
		middle := n.Rect.X + n.Rect.W/2
		for _, y := range []float32{n.Rect.Y + n.Rect.H/2 - 23, n.Rect.Y + n.Rect.H/2 + 23} {
			pressed = nil
			h.tester.ClickAt(ui.Point{X: middle, Y: y})
			h.tester.Frame()
			if len(pressed) != 1 {
				t.Errorf("a press %v dp from the middle of %s did %q", y-n.Rect.Y-n.Rect.H/2, c.name, pressed)
			}
		}
		pressed = nil
		h.tester.ClickAt(ui.Point{X: middle, Y: n.Rect.Y + n.Rect.H/2 + 27})
		h.tester.Frame()
		if len(pressed) != 0 {
			t.Errorf("a press past 48 dp of %s did %q", c.name, pressed)
		}
	}
}
