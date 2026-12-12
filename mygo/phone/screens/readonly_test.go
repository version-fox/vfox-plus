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
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// Where vfox is too old to change anything, the pages say so, offer the upgrade, and offer nothing that changes it.
func TestAVfoxThatIsOnlyReadIsOfferedNoChange(t *testing.T) {
	// shown are the names of the controls that are drawn and can be pressed.
	shown := func(root *Root, tt *ui.Tester) []string {
		var names []string
		for _, n := range nodes(root, tt) {
			if n.Visible() && pressable(n) && n.Enabled && n.Role != kit.RoleTextField {
				names = append(names, n.Name)
			}
		}
		return names
	}
	const title = "vfox 1.0.13 is only read here"
	for name, c := range map[string]struct {
		open    func(*Root)
		wait    string
		offered []string
	}{
		"the page of a plugin": {
			open:    func(root *Root) { root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"}) },
			wait:    "1.21.0",
			offered: []string{"Update", "Use globally"},
		},
		"the registry": {
			open: func(root *Root) {
				root.App().SelectTab(app.TabToolchain)
				root.App().Push(app.Page{Kind: app.PagePlugins})
			},
			wait:    "example.com/rust",
			offered: []string{"Add", "Add from source"},
		},
		"the page of a project": {
			open:    func(root *Root) { root.App().Push(app.Page{Kind: app.PageProject, Name: "/home/me/app"}) },
			wait:    "nodejs 22",
			offered: []string{"Add tool", "Install 1.28.1", "Install", "Actions: nodejs"},
		},
		"the list of the plugins": {
			open:    func(root *Root) { root.App().SelectTab(app.TabToolchain) },
			wait:    "java",
			offered: []string{"Update all"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			fake.Inventory.Vfox = remote.VfoxStatus{Availability: remote.AvailabilityOutdated, Version: "1.0.13"}
			fake.Inventory.Registry = pluginRegistry().Registry
			fake.Projects = projectFake(t).Projects
			root := sdkRoot(t, fake)
			tt := sdkWindow(t, root)
			c.open(root)
			sdkSettle(tt)
			sdkWaitText(t, tt, c.wait)
			sdkSettle(tt)
			for _, control := range c.offered {
				if slices.Contains(shown(root, tt), control) {
					t.Errorf("%q is offered; the frame shows %q", control, tt.Texts())
				}
			}
			// The pages above the tabs say why in a banner, and the tabs on their strip.
			if top, ok := root.App().Top(); ok {
				sdkWaitText(t, tt, title)
				if !slices.Contains(shown(root, tt), "How to upgrade") {
					t.Errorf("the page %v does not say how to upgrade; the frame shows %q", top, tt.Texts())
				}
			} else {
				sdkWaitText(t, tt, "vfox 1.0.13 is older than 1.1.1: read only")
				if !slices.Contains(shown(root, tt), "How to upgrade") {
					t.Errorf("the strip does not say how to upgrade; the frame shows %q", tt.Texts())
				}
			}
			sdkShot(t, tt, "read-only")
		})
	}

	// The versions are listed still: the main action of the page of a plugin browses them, where it adds none.
	t.Run("the main action of the page of a plugin", func(t *testing.T) {
		fake := sdkDetailFake(t)
		fake.Inventory.Vfox = remote.VfoxStatus{Availability: remote.AvailabilityOutdated, Version: "1.0.13"}
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
		sdkSettle(tt)
		sdkWaitText(t, tt, "1.21.0")
		for _, name := range []string{"Add version", "More ways to add"} {
			if n := buttons(root, tt, name); n != 0 {
				t.Errorf("%d buttons %q where vfox is only read; the frame shows %q", n, name, tt.Texts())
			}
		}
		if err := tt.Click("Browse versions"); err != nil {
			t.Fatalf("Click(Browse versions): %v; the frame shows %q", err, tt.Texts())
		}
		sdkSettle(tt)
		if top, ok := root.App().Top(); !ok || top != (app.Page{Kind: app.PageDownload, Name: "go"}) {
			t.Errorf("the page %v (%v), want the versions of go to download", top, ok)
		}
	})
}

// The options of a plugin show what is set and change nothing of the configuration of vfox, and there are no aliases, which a
// vfox that is too old cannot say. The variables are those of vfox+, which stay editable.
func TestTheOptionsOfAnOldVfoxChangeNoConfiguration(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Inventory.Vfox = remote.VfoxStatus{Availability: remote.AvailabilityOutdated, Version: "1.0.13"}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Plugin variables")
	for _, shown := range []string{"Module mirror", "Read legacy version files", "Version used from legacy files"} {
		if !sdkHasText(tt, shown) {
			t.Errorf("the options have no %q; the frame shows %q", shown, tt.Texts())
		}
	}
	for _, gone := range []string{"Aliases", "Name alias…"} {
		if sdkHasText(tt, gone) {
			t.Errorf("the options show %q; the frame shows %q", gone, tt.Texts())
		}
	}
	for _, n := range nodes(root, tt) {
		if n.Visible() && n.Role == kit.RoleSwitch && n.Name == "Read legacy version files" && n.Enabled {
			t.Errorf("the switch of the legacy files can be turned; the frame shows %q", tt.Texts())
		}
		if n.Visible() && n.Choice && (n.Name == "Latest installed" || n.Name == "Latest available") {
			t.Errorf("the choice of the legacy version can be made; the frame shows %q", tt.Texts())
		}
	}
	if len(fake.Requests("GET", "/api/sdks/go/aliases")) != 0 {
		t.Errorf("the aliases of an old vfox are asked for")
	}
	sdkShot(t, tt, "read-only-options")
}

// The page of the SDKs of the system lists what is found and links and adds nothing.
func TestTheSystemPageOfAnOldVfoxLinksNothing(t *testing.T) {
	fd := systemDesktopWith(t, outsideSystem())
	fd.inventory = strings.Replace(pairTestInventory, `"availability":"ready","version":"0.6.0"`, `"availability":"outdated","version":"1.0.13"`, 1)
	root, tt := outsidePage(t, fd)
	pairWaitFor(t, tt, "vfox 1.0.13 is only read here")
	for _, text := range []string{"/usr/local/go · go.dev", "Found cmake (/usr/bin/cmake)", "Looking failed"} {
		if countText(root, tt, text) == 0 {
			t.Errorf("the page has no %q: %q", text, shownTexts(root, tt))
		}
	}
	for _, name := range []string{
		"Link", "Link all", "Add and link", "Add and link all", "Add plugin", "Install with vfox", "Select all", "Retry", "Link folder…",
	} {
		if n := buttons(root, tt, name); n != 0 {
			t.Errorf("%d buttons %q; the frame shows %q", n, name, shownTexts(root, tt))
		}
	}
	for _, row := range []string{rowGo, rowNode22, rowPyenv} {
		if got := rowButtons(root, tt, row); got != nil {
			t.Errorf("the row %q offers %q", row, got)
		}
	}
}

// A task of a computer whose vfox is too old cannot run again, which is said where the button would be.
func TestATaskOfAnOldVfoxIsNotRunAgain(t *testing.T) {
	f := tsNewFake(t)
	f.vfox = &remote.VfoxStatus{Availability: remote.AvailabilityOutdated, Version: "1.0.13"}
	f.tsSetTasks(tsTask(4, "install", "go", "1.24", remote.TaskFailed))
	_, tt := tasksWindow(t, f)
	tsWaitText(t, tt, "Install go@1.24")
	if err := tt.Click("Install go@1.24"); err != nil {
		t.Fatalf("Click(the row): %v", err)
	}
	tsWaitText(t, tt, "vfox here is older than 1.1.1. Upgrade it to make changes.")
	if tsHas(tt, "Retry") {
		t.Errorf("the task can be run again; the frame shows %q", tt.Texts())
	}
}

// What can be done about a finding changes vfox, which one that is too old is not offered, also in the details of a finding
// that was told of before vfox was too old.
func TestTheDetailsOfAFindingOfAnOldVfoxOfferNoFix(t *testing.T) {
	fd := newPairDesktop(t)
	fd.inventory = strings.Replace(pairTestInventory, `"availability":"ready","version":"0.6.0"`, `"availability":"outdated","version":"1.0.13"`, 1)
	fd.doctor = reportOf(t, drifted("zig", "warn"))
	root, tt := noticesPaired(t, fd)
	fd.desk.ask("doctor")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "zig@1.0.0 changed")
	pairWaitFor(t, tt, "Close")
	settle(tt)
	if n := buttons(root, tt, "Reinstall"); n != 0 {
		t.Errorf("the details offer to reinstall with a vfox that is only read; the frame shows %q", tt.Texts())
	}
}
