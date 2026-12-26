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
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

const paletteHint = "Search commands, SDKs and projects"

// paletteWindow is the window of a phone paired with a computer that has go and java, on the toolchain, with the palette open
// from the button of its header.
func paletteWindow(t *testing.T) (*Root, *ui.Tester, *sdkFake) {
	t.Helper()
	fake := projectFake(t)
	fake.Inventory = sdkInventoryFixture()
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabToolchain)
	tt := sdkWindow(t, root)
	sdkWaitText(t, tt, "2 versions")
	if err := tt.Click("Search"); err != nil {
		t.Fatalf("the header has no button that opens the palette: %v; the frame shows %q", err, tt.Texts())
	}
	sdkSettle(tt)
	return root, tt, fake
}

// The button of the header opens the palette, whose field takes what is typed, and whose entries are the pages, the
// installed SDKs and the projects of the computer.
func TestThePaletteOpensFromTheHeaderAndFindsWhatTheComputerHas(t *testing.T) {
	_, tt, _ := paletteWindow(t)
	tt.Type("go")
	sdkWait(t, tt, "the palette lists the SDK go", func() bool { return sdkHasText(tt, "Open go") })
	if !sdkHasText(tt, "Installed SDKs") {
		t.Errorf("the entries have no group; the frame shows %q", tt.Texts())
	}
	tt.Type("x")
	sdkWait(t, tt, "the palette says that nothing matches", func() bool { return sdkHasText(tt, "Nothing matches “gox”") })
}

// The words of a query ask for an action: the version to use is a task of the computer, global as the desktop's is.
func TestThePaletteUsesAVersionByItsWords(t *testing.T) {
	_, tt, fake := paletteWindow(t)
	tt.Type("use go 1.21")
	sdkWait(t, tt, "the palette offers to use the version", func() bool { return sdkHasText(tt, "Use go 1.21.0") })
	if err := tt.Click("Use go 1.21.0"); err != nil {
		t.Fatalf("Click: %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the computer gets the task", func() bool {
		for _, request := range sdkTaskRequests(t, fake) {
			if request.Operation == remote.RequestUse && request.Sdk == "go" && request.Version == "1.21.0" && request.Scope == remote.ScopeGlobal {
				return true
			}
		}
		return false
	})
}

// "install java 21" opens the versions of java to download, searched for 21, where a version is added.
func TestThePaletteInstallsByOpeningTheVersionsToDownload(t *testing.T) {
	root, tt, _ := paletteWindow(t)
	tt.Type("install java 21")
	sdkWait(t, tt, "the palette offers the install", func() bool { return sdkHasText(tt, "Install java 21") })
	tt.Key(0, ui.KeyEnter)
	sdkSettle(tt)
	top, ok := root.App().Top()
	if !ok || top.Kind != app.PageDownload || top.Name != "java" || top.Search != "21" {
		t.Errorf("the page is %+v (%v), want the versions of java to download, searched for 21", top, ok)
	}
}

// A project is found by its name, and the palette goes to its page; Escape closes the palette, and Ctrl+K opens it on a
// keyboard.
func TestThePaletteOpensAProjectAndTakesTheKeys(t *testing.T) {
	root, tt, _ := paletteWindow(t)
	tt.Key(0, ui.KeyEscape)
	sdkSettle(tt)
	if sdkHasText(tt, paletteHint) {
		t.Fatalf("Escape left the palette open; the frame shows %q", tt.Texts())
	}
	tt.Key(paletteMods, paletteKeyCode)
	sdkSettle(tt)
	tt.Type("open app")
	sdkWait(t, tt, "the palette lists a project", func() bool { return len(tt.Texts()) > 0 && sdkHasText(tt, "Open app") })
	tt.Key(0, ui.KeyEnter)
	sdkSettle(tt)
	if top, ok := root.App().Top(); !ok || top.Kind != app.PageProject {
		t.Errorf("the page is %+v (%v), want a project", top, ok)
	}
}

// The first screen of a phone that is not paired has no computer to search: Ctrl+K opens nothing there.
func TestThePaletteDoesNotOpenBeforePairing(t *testing.T) {
	root := newRoot(t)
	tt := newTester(t, root, 480, 900)
	tt.Key(paletteMods, paletteKeyCode)
	settle(tt)
	if hasText(tt, paletteHint) {
		t.Errorf("the pairing screen opened the palette; the frame shows %q", tt.Texts())
	}
}

// "install java 21" also offers to install it by name, which opens the dialog that asks for the name, with the version typed.
func TestThePaletteInstallsByName(t *testing.T) {
	_, tt, _ := paletteWindow(t)
	tt.Type("install java 21")
	sdkWait(t, tt, "the palette offers to install by name", func() bool { return sdkHasText(tt, "Install java@21 by name") })
	if err := tt.Click("Install java@21 by name"); err != nil {
		t.Fatalf("Click: %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the dialog asks for the name", func() bool { return sdkHasText(tt, "Install java by name") })
}

// The commands of the desktop that a phone has are listed too: adding a project is one, and a name that asks for it finds it.
func TestThePaletteListsAddingAProject(t *testing.T) {
	_, tt, _ := paletteWindow(t)
	tt.Type("add project")
	sdkWait(t, tt, "the palette lists the command", func() bool { return sdkHasText(tt, "Add project") })
	if err := tt.Click("Add project"); err != nil {
		t.Fatalf("Click: %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the dialog adds a project", func() bool { return sdkHasText(tt, "Add project") && !sdkHasText(tt, paletteHint) })
}
