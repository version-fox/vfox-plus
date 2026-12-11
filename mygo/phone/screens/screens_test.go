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

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// newQuietRoot is New with nothing returned to the system once the window rests: the timer that does it runs in the
// background of whichever test is running two seconds after the last frame, and the collection that it makes and the
// mappings that it reads (programpages) take the machine from the tests that tap and wait. rest_test.go counts the calls
// with a function of its own; the memory that the app returns is checked where it is.
func newQuietRoot() (*Root, error) {
	// What the screens of the windows before said is forgotten.
	screensHeard.begin()
	root, err := New()
	if err != nil {
		return nil, err
	}
	root.free = func() {}
	return root, nil
}

// newRoot returns the window in English, which the tests read. The language is set
// back when the test ends. The configuration directory is a directory of the test,
// so that no test reads or writes the files of a user.
func newRoot(t *testing.T) *Root {
	t.Helper()
	i18n.SetLanguage(i18n.English)
	t.Cleanup(func() { i18n.SetLanguage(i18n.English) })
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := newQuietRoot()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// newTester is the window of root as a test runs it: its widgets say what they are for
// the census of its screens, and the test ends by holding what it made to the rules of
// mygo's signals (checkReactive) and closing it.
func newTester(t testing.TB, root *Root, width, height float32) *ui.Tester {
	t.Helper()
	return newTesterWith(t, root, width, height, ui.TesterOptions{})
}

// newPartTester is newTester of a window of 480 by 900 dp that shows part of the
// screens of root alone, with the dialogs and the snack bars that it opens.
func newPartTester(t testing.TB, root *Root, part func(k kit.Ctx)) *ui.Tester {
	t.Helper()
	root.env.Reg.CollectText = true
	tt := ui.NewTester(func() { root.window(part) }, 480, 900)
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	return tt
}

// newTesterWith is newTester with the settings of the window as it opens.
func newTesterWith(t testing.TB, root *Root, width, height float32, o ui.TesterOptions) *ui.Tester {
	t.Helper()
	root.env.Reg.CollectText = true
	tt := ui.NewTesterWith(root.View, width, height, o)
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	return tt
}

// checkReactive holds what a window made to the rules of mygo's signals: nothing read
// once in a view's body that changes, no signal written in a body, an effect, a memo or
// a binding, no watch or effect that follows nothing, and no store written outside its
// Update.
func checkReactive(t testing.TB, tt *ui.Tester) {
	t.Helper()
	if found := tt.Untracked(); len(found) > 0 {
		t.Errorf("signals read once in a view's body: %q", found)
	}
	if found := tt.OwnedWrites(); len(found) > 0 {
		t.Errorf("signals written where they may not be: %q", found)
	}
	if found := tt.StaticEffects(); len(found) > 0 {
		t.Errorf("watches and effects that follow nothing: %q", found)
	}
	if found := tt.StoreWrites(); len(found) > 0 {
		t.Errorf("stores written outside their Update: %q", found)
	}
	if found := screensHeard.take(); len(found) > 0 {
		t.Errorf("texts said where they do not follow the language: %q", found)
	}
}

// nodes are the widgets of the window of root as the tester paints them (kit.Registry.Snapshot).
func nodes(root *Root, tt *ui.Tester) []*kit.Node {
	return root.env.Reg.Snapshot(tt.Frame)
}

// clickNode clicks the middle of a widget as a person does, who scrolls it to the
// middle of what they see first, clear of the snack bars and the bars at the bottom. A
// widget that does not show then, as one of a page that the router keeps hidden, fails
// the test: the click would reach what shows in its place.
func clickNode(t testing.TB, tt *ui.Tester, n *kit.Node) {
	t.Helper()
	r := n.Rect
	if el := n.El; el.Valid() {
		el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: mygostyle.Center})
		tt.Frame()
		if shown := el.Shown(); shown.W <= 0 || shown.H <= 0 {
			t.Fatalf("the %s %q does not show; the frame shows %q", n.Role, n.Name, tt.Texts())
		}
		r = el.Bounds()
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
}

// fillNode types text into a text field, in place of what it holds, as a person does, and
// presses Enter where submit says so.
func fillNode(t testing.TB, tt *ui.Tester, n *kit.Node, text string, submit bool) {
	t.Helper()
	clickNode(t, tt, n)
	tt.Command("selectAll")
	if text == "" {
		tt.Key(0, ui.KeyBackspace)
	} else {
		tt.Type(text)
	}
	if submit {
		tt.Key(0, ui.KeyEnter)
	}
}

// pressable reports whether a widget reacts to a press, as a person sees it: a button, a
// tab, an entry of a menu, a switch, or an item of a list that reacts.
func pressable(n *kit.Node) bool {
	switch n.Role {
	case kit.RoleButton, kit.RoleTab, kit.RoleMenuItem, kit.RoleSwitch:
		return true
	case kit.RoleListItem:
		return n.Enabled
	}
	return false
}

// textField is a text field of the window as a frame showed it, as a test types in it
// and reads it.
type textField struct {
	t    testing.TB
	tt   *ui.Tester
	node *kit.Node
}

// Fill puts text in the field in place of what it holds, and presses Enter where submit
// says so.
func (f textField) Fill(text string, submit bool) {
	f.t.Helper()
	fillNode(f.t, f.tt, f.node, text, submit)
}

// Value is the text that the field held as the frame showed it, under a dialog too,
// which hides it from assistive technology.
func (f textField) Value() string { return f.node.Text }

// settle draws the frame once the transitions of the router are over: a page that
// is pushed slides in from the side, and its elements are where they belong only
// at the end of the slide.
func settle(tt *ui.Tester) {
	tt.Advance(2 * time.Second)
	tt.Frame()
}

// hasText reports whether the frame shows a text that is exactly s. Texts that
// merely contain s, such as the explanation of the pairing page, do not count.
func hasText(tt *ui.Tester, s string) bool {
	for _, text := range tt.Texts() {
		if text == s {
			return true
		}
	}
	return false
}

// systemBack is the back of Android as mygo hands it to the window: Escape, which a
// dialog that is open takes and closes with, and only where nothing took it, the Back
// key, which goes back a page. Before v1.0.0-beta.10 mygo took every Escape that nothing in a
// window took, for a flyout to close on (egoist/mygo#3187), so the Back key never came.
func systemBack(root *Root, tt *ui.Tester) {
	taken := root.env.HasDialog()
	tt.Key(0, ui.KeyEscape)
	if !taken {
		tt.Key(0, ui.KeyBack)
	}
}

// phoneFrames draws the frames that a phone draws in d, one every 16 ms, as what moves
// goes on (a dialog that closes, a page that slides), where settle draws one at its end.
func phoneFrames(tt *ui.Tester, d time.Duration) {
	for range d / (16 * time.Millisecond) {
		tt.Frame()
	}
}

// fingerTap taps the first box that shows text with a finger, as a person taps it.
func fingerTap(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	box, ok := tt.Find(text)
	if !ok {
		t.Fatalf("nothing shows %q to tap; the frame shows %q", text, tt.Texts())
	}
	at := box.Center()
	tt.FingerDown(at)
	tt.Advance(50 * time.Millisecond)
	tt.FingerUp(at)
	tt.Frame()
}

// backKey is the key that the router takes as the way back, which is the system's
// back gesture on a phone: Alt+Left on Linux and Windows, Cmd+[ on macOS.
func backKey() (ui.Modifiers, ui.Key) {
	if runtime.GOOS == "darwin" {
		return ui.Cmd, ui.KeyBracketLeft
	}
	return ui.Alt, ui.KeyLeft
}

// newTLSServer starts a TLS server for a fake computer, and stops it when the test
// ends. Its log of failed handshakes is discarded: the tests that refuse a certificate
// make the handshake fail on purpose, and the log would fill the output of every test.
func newTLSServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

// bodyTexts returns the texts of a frame other than the title of a page and its way
// back: what the page shows under its bar. A page that is loading shows "Loading…",
// which is part of its body.
func bodyTexts(tt *ui.Tester, title string) []string {
	var body []string
	for _, text := range tt.Texts() {
		if text != title && text != "Back" {
			body = append(body, text)
		}
	}
	return body
}

func TestAnUnpairedPhoneShowsOnlyThePairingPage(t *testing.T) {
	tt := ui.NewTester(newRoot(t).View, 480, 900)
	for _, text := range []string{"This phone", "Connect"} {
		if !hasText(tt, text) {
			t.Errorf("the pairing page has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	for _, tab := range []string{"Overview", "Projects", "Toolchain", "Settings"} {
		if hasText(tt, tab) {
			t.Errorf("an unpaired phone shows the tab %q", tab)
		}
	}
}

func TestAPairedPhoneShowsTheFourTabs(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	for _, tab := range []string{"Overview", "Projects", "Toolchain", "Settings"} {
		if !hasText(tt, tab) {
			t.Errorf("the bar of the tabs has no %q; the frame shows %q", tab, tt.Texts())
		}
	}
	for _, gone := range []string{"Home", "SDKs", "Plugins", "Tasks"} {
		if hasText(tt, gone) {
			t.Errorf("the bar of the tabs still has %q", gone)
		}
	}
	// The overview shows its own groups, which the answers of the computer fill in.
	for _, group := range []string{"Needs attention", "In use"} {
		if !hasText(tt, group) {
			t.Errorf("the overview has no %q group; the frame shows %q", group, tt.Texts())
		}
	}
}

func TestTheBarOfTabsSelectsTheTab(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	for name, tab := range map[string]app.Tab{
		"Projects": app.TabProjects, "Toolchain": app.TabToolchain, "Settings": app.TabSettings, "Overview": app.TabOverview,
	} {
		if err := tt.Click(name); err != nil {
			t.Fatalf("Click(%s): %v", name, err)
		}
		tt.Frame()
		if root.App().Tab() != tab {
			t.Errorf("tab %v after a click on %s, want %v", root.App().Tab(), name, tab)
		}
	}
}

func TestAPageAboveTheTabsHasItsWayBack(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	if !root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"}) {
		t.Fatal("Push refused the page of the SDK go")
	}
	settle(tt)
	if !hasText(tt, "go") {
		t.Fatalf("the page of the SDK go is not shown; the frame shows %q", tt.Texts())
	}
	if hasText(tt, "Settings") {
		t.Error("the bar of the tabs is shown above a page")
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatalf("Click(Back): %v", err)
	}
	settle(tt)
	if pages := root.App().Pages(); len(pages) != 0 {
		t.Errorf("pages after Back: %v, want none", pages)
	}
	if !hasText(tt, "Settings") {
		t.Errorf("the tabs are not shown after Back; the frame shows %q", tt.Texts())
	}
}

func TestTheSystemsBackGoesBackOnePage(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	sdk := app.Page{Kind: app.PageSDK, Name: "go"}
	root.App().Push(sdk)
	root.App().Push(app.Page{Kind: app.PageTask, Name: "7"})
	settle(tt)

	mods, key := backKey()
	tt.Key(mods, key)
	settle(tt)
	if pages := root.App().Pages(); len(pages) != 1 || pages[0] != sdk {
		t.Fatalf("pages after the system's back: %v, want the SDK page only", pages)
	}
	if !hasText(tt, "go") {
		t.Errorf("the SDK page is not shown after the back; the frame shows %q", tt.Texts())
	}

	tt.Key(mods, key)
	settle(tt)
	if pages := root.App().Pages(); len(pages) != 0 {
		t.Errorf("pages after the second back: %v, want none", pages)
	}
	if !hasText(tt, "Settings") {
		t.Errorf("the tabs are not shown after the second back; the frame shows %q", tt.Texts())
	}
}

func TestTheSystemsBackGoesFromAnotherTabToTheOverviewTab(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	root.App().SelectTab(app.TabProjects)
	tt.Frame() // the frame takes the back key for the tabs

	tt.Key(0, ui.KeyBack)
	settle(tt)
	if root.App().Tab() != app.TabOverview {
		t.Errorf("tab %v after the system's back on the projects tab, want the overview tab", root.App().Tab())
	}
}

func TestTheSystemsBackLeavesTheOverviewTabAlone(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	tt.Frame()
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if root.App().Tab() != app.TabOverview || root.App().Screen() != app.ScreenTabs {
		t.Errorf("the overview tab changed on the back key: tab %v, screen %v", root.App().Tab(), root.App().Screen())
	}
}

// The phone pairs in the window that showed the pairing page, as an app opened for the
// first time does, and the system's back, as Android sends it (systemBack), still goes
// back a page at a time from the pages opened above the tabs after that: the page of an
// SDK, its versions to download, and a task. The router is made as the tabs take the
// place of the pairing page, by the second run of the DynamicOn of the root. Before
// v1.0.0-beta.10 mygo made the keys of a router that such a run showed at a group that
// the run took away (egoist/mygo#3186), whose number the next element made took, here in
// the page of the SDK: with that page out of sight under the next one, the keys waited,
// nothing took the back, and on an emulator the back left the app from the versions of Java.
func TestTheSystemsBackGoesBackAPageAfterThePhonePairs(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	tt.Frame()
	root.App().SetSession(app.Paired)
	settle(tt)
	root.App().SelectTab(app.TabToolchain)
	settle(tt)
	pages := []app.Page{{Kind: app.PageSDK, Name: "go"}, {Kind: app.PageDownload, Name: "go"}, {Kind: app.PageTask, Name: "7"}}
	for _, page := range pages {
		root.App().Push(page)
		settle(tt)
	}
	for i := len(pages) - 1; i >= 0; i-- {
		systemBack(root, tt)
		settle(tt)
		if got := root.App().Pages(); !slices.Equal(got, pages[:i]) {
			t.Fatalf("pages after the system's back from %v: %v, want %v", pages[i], got, pages[:i])
		}
	}
}

func TestUnpairingReturnsToThePairingPage(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	root.App().Push(app.Page{Kind: app.PagePair})
	root.App().SetSession(app.Unpaired)
	tt.Frame()
	if !hasText(tt, "This phone") || hasText(tt, "Settings") {
		t.Errorf("an unpaired phone shows %q; want the pairing page only", tt.Texts())
	}

	root.App().SetSession(app.Paired)
	tt.Frame()
	if !hasText(tt, "Overview") || !hasText(tt, "Settings") {
		t.Errorf("the tabs after pairing again show %q", tt.Texts())
	}
}

func TestEveryKindOfPageHasItsBody(t *testing.T) {
	pages := []app.Page{
		{Kind: app.PageSDK, Name: "go"},
		{Kind: app.PageDownload, Name: "go"},
		{Kind: app.PagePlugins},
		{Kind: app.PageProject, Name: "/work/app"},
		{Kind: app.PageTasks},
		{Kind: app.PageTask, Name: "7"},
		{Kind: app.PageLog, Name: "7"},
		{Kind: app.PagePair},
	}
	for _, page := range pages {
		root := newRoot(t)
		root.App().SetSession(app.Paired)
		tt := newTester(t, root, 480, 900)
		if !root.App().Push(page) {
			t.Fatalf("Push refused %+v", page)
		}
		settle(tt)
		title := pageTitle(page)
		if !hasText(tt, title) {
			t.Errorf("the page %+v has no title %q; the frame shows %q", page, title, tt.Texts())
		}
		if len(bodyTexts(tt, title)) == 0 {
			t.Errorf("the page %+v has no text under its bar; the frame shows %q", page, tt.Texts())
		}
	}
}

// A page above the tabs draws its bar, with its way back and its actions, which
// the system draws none of: the way back goes back to the tabs.
func TestAPageAboveTheTabsDrawsItsWayBackAndItsActions(t *testing.T) {
	for page, actions := range map[app.Page][]string{
		{Kind: app.PageTasks}:   {"Clear finished"},
		{Kind: app.PagePlugins}: {"Refresh", "Add from source"},
		{Kind: app.PagePair}:    nil,
	} {
		root := newRoot(t)
		root.App().SetSession(app.Paired)
		tt := newTester(t, root, 480, 900)
		root.App().Push(page)
		settle(tt)
		back, ok := tt.Find("Back")
		if !ok || back.Y > 80 {
			t.Errorf("the page %v has no way back at its top (%v, %v); the frame shows %q", page, back, ok, tt.Texts())
		}
		for _, action := range actions {
			box, ok := tt.Find(action)
			if !ok || box.Y > 160 {
				t.Errorf("the action %q of %v is not in the bar of the page (%v, %v); the frame shows %q", action, page, box, ok, tt.Texts())
			}
		}
		if err := tt.Click("Back"); err != nil {
			t.Fatalf("Click(Back) on %v: %v", page, err)
		}
		settle(tt)
		if pages := root.App().Pages(); len(pages) != 0 {
			t.Errorf("the way back of %v leaves the pages %v above the tabs", page, pages)
		}
	}
}

func TestSessionsThatNeedPairingShowThePairingPage(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	for _, session := range []app.Session{app.NeedsPairing, app.CertificateChanged} {
		root.App().SetSession(session)
		tt.Frame()
		if !hasText(tt, "This phone") || hasText(tt, "Settings") {
			t.Errorf("%v shows %q; want the pairing page", session, tt.Texts())
		}
	}
	root.App().SetSession(app.Unreachable)
	tt.Frame()
	if !hasText(tt, "Settings") {
		t.Errorf("an unreachable computer shows %q; want the tabs, whose pages say so", tt.Texts())
	}
}

func TestNoticesOfTheServiceAreShownAsSnackBars(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	root.Service().Do(func(ctx context.Context) error { return nil })
	root.Service().Do(func(ctx context.Context) error { return remote.ErrNotFound })
	want := i18n.TextIn(i18n.English, "phoneErrNotFound")
	deadline := time.Now().Add(5 * time.Second)
	for !hasText(tt, want) {
		if time.Now().After(deadline) {
			t.Fatalf("the notice %q is not shown; the frame shows %q", want, tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
}

func TestASucceededCallShowsItsMessageOnce(t *testing.T) {
	root := newRoot(t)
	root.App().SetSession(app.Paired)
	tt := newTester(t, root, 480, 900)
	// "connect" is a text that only the pairing page shows, so the frame can only
	// show it once the message is queued and drawn.
	root.Do(func(ctx context.Context) error { return nil }, "phoneConnect")
	want := i18n.TextIn(i18n.English, "phoneConnect")
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if hasText(tt, want) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the message of the call is not shown; the frame shows %q", tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if left := root.takeDone(); len(left) != 0 {
		t.Errorf("the message was kept after it was shown: %v", left)
	}
}

// The window takes the appearance of the system as it opens, and as it changes, with the
// size of text and the motion that the system asks for: Android 12 and later tell the
// appearance at each launch, and as the person changes it.
func TestTheWindowFollowsTheAppearanceOfTheSystem(t *testing.T) {
	root := newRoot(t)
	tt := newTesterWith(t, root, 480, 900, ui.TesterOptions{
		Dark: true, Preferences: ui.Preferences{TextScale: 1.3, ReduceMotion: true},
	})
	settle(tt)
	// The middle of the window shows its background, which the theme paints.
	background := func() int {
		img := tt.Image()
		pixel := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()-4)
		return (int(pixel.R) + int(pixel.G) + int(pixel.B)) / 3
	}
	if theme := root.env.Theme(); !theme.Dark || !theme.ReducedMotion || theme.TextScale != 1.3 {
		t.Fatalf("a window that opens dark, with larger text and less motion, has the theme %+v", *theme)
	}
	if light := background(); light > 96 {
		t.Errorf("the dark window paints a background of %d", light)
	}
	tt.SetDark(false)
	settle(tt)
	if theme := root.env.Theme(); theme.Dark || theme.TextScale != 1.3 {
		t.Errorf("the window did not follow the system to the light: %+v", *theme)
	}
	if light := background(); light < 160 {
		t.Errorf("the light window paints a background of %d", light)
	}
}

// The service changes on goroutines of its own, and asks the window for a frame, which
// shows the change, through the window's Post: a window at rest wakes up.
func TestTheServiceAsksTheWindowForAFrame(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	settle(tt)
	for range 100 {
		if !tt.FrameRequested() {
			break
		}
		tt.Frame()
	}
	if tt.FrameRequested() {
		t.Fatal("the window does not come to rest")
	}
	change := errors.New("a change")
	root.Service().Do(func(ctx context.Context) error { return change })
	deadline := time.Now().Add(5 * time.Second)
	for !tt.FrameRequested() {
		if time.Now().After(deadline) {
			t.Fatal("the service did not ask the window for a frame after a change")
		}
		time.Sleep(time.Millisecond)
	}
	// The frame shows the change: the notice of the call that failed.
	tt.Frame()
	pairWaitFor(t, tt, noticeText(app.KindOf(change)))
}
