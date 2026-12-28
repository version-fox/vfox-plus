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
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sdkActionsPage shows the page of go of the computer, whose versions are listed.
func sdkActionsPage(t *testing.T, fake *sdkFake) (*Root, *ui.Tester) {
	t.Helper()
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "1.21.0")
	sdkWaitPageOfGoRead(t, root, tt)
	sdkSettle(tt)
	return root, tt
}

// sdkWaitPageOfGoRead waits until the computer has answered all that the page of go reads. The versions come apart from its profile,
// aliases and information, and a later answer makes the rows anew: a button that a test had found would be gone as it is clicked, and
// a count of allocations would take in the making of the list.
func sdkWaitPageOfGoRead(t *testing.T, root *Root, tt *ui.Tester) {
	t.Helper()
	service := root.Service()
	sdkWait(t, tt, "the computer is still asked for what the page of go reads", func() bool {
		return !service.Profile("go").Loading() && !service.Aliases("go").Loading() && !service.Info("go").Loading()
	})
}

// versionMenu opens the menu of the installed version of the page.
func versionMenu(t *testing.T, root *Root, tt *ui.Tester, version string) {
	t.Helper()
	press(t, root, tt, version, "Actions")
	sdkSettle(tt)
	sdkWaitText(t, tt, "Copy installation path")
}

// The menu of a version offers what the desktop's does: the version in use can be given up, a linked one is neither installed
// again nor copied, and a vfox that is only read leaves what only reads.
func TestTheMenuOfAVersionOffersWhatCanBeDoneWithIt(t *testing.T) {
	all := []string{
		"Use in a project…", "Stop using", "Copy installation path", "Copy include folder", "Copy lib folder",
		"Reinstall", "Name alias…", "Install a copy…", "Uninstall", "Details",
	}
	for name, c := range map[string]struct {
		change  func(*sdkFake)
		version string
		offered []string
	}{
		"the version in use": {
			version: "1.22.0",
			offered: []string{"Use in a project…", "Stop using", "Copy installation path", "Reinstall", "Name alias…", "Install a copy…", "Uninstall"},
		},
		"another version": {
			version: "1.21.0",
			offered: []string{"Use in a project…", "Copy installation path", "Reinstall", "Name alias…", "Install a copy…", "Uninstall"},
		},
		"a linked version": {
			change: func(f *sdkFake) {
				f.Inventory.Installed.Value[0].Marks = map[string]remote.VersionMarks{"1.21.0": {LinkedTo: "/usr/local/go"}}
			},
			version: "1.21.0",
			offered: []string{"Use in a project…", "Copy installation path", "Name alias…", "Uninstall"},
		},
		"a plugin that says where its headers are": {
			change: func(f *sdkFake) {
				profile := f.Profiles["go"]
				profile.Capabilities = &remote.Capabilities{Paths: true}
				f.Profiles["go"] = profile
			},
			version: "1.21.0",
			offered: []string{
				"Use in a project…", "Copy installation path", "Copy include folder", "Copy lib folder", "Reinstall", "Name alias…",
				"Install a copy…", "Uninstall",
			},
		},
		"a version that the health check finds something of": {
			change: func(f *sdkFake) {
				f.Doctor = remote.DoctorReport{Findings: []remote.DoctorFinding{
					{ID: vfox.FindingDrift, Severity: "warn", Sdk: "go", Version: "1.21.0", Message: "go changed"},
				}}
			},
			version: "1.21.0",
			offered: []string{
				"Details", "Use in a project…", "Copy installation path", "Reinstall", "Name alias…", "Install a copy…", "Uninstall",
			},
		},
		"a vfox that is only read": {
			change: func(f *sdkFake) {
				f.Inventory.Vfox = remote.VfoxStatus{Availability: remote.AvailabilityOutdated, Version: "1.1.0"}
			},
			version: "1.21.0",
			offered: []string{"Copy installation path"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			if c.change != nil {
				c.change(fake)
			}
			root, tt := sdkActionsPage(t, fake)
			if outdated := fake.Inventory.Vfox.Availability == remote.AvailabilityOutdated; outdated == hasText(tt, "Use globally") {
				t.Errorf("the rows offer to use a version = %v where vfox is read only = %v", hasText(tt, "Use globally"), outdated)
			}
			versionMenu(t, root, tt, c.version)
			for _, text := range all {
				if want := slices.Contains(c.offered, text); hasText(tt, text) != want {
					t.Errorf("the menu offers %q = %v, want %v; the frame shows %q", text, !want, want, tt.Texts())
				}
			}
			sdkShot(t, tt, "page-version-menu")
		})
	}
}

// The tags of a version say what the health check finds of it, and its menu shows the details of the finding.
func TestAVersionThatTheHealthCheckFindsSomethingOfSaysSo(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Doctor = remote.DoctorReport{Findings: []remote.DoctorFinding{
		{ID: vfox.FindingDrift, Severity: "warn", Sdk: "go", Version: "1.21.0", Message: "go changed since it was installed"},
		{ID: vfox.FindingPayloadEmpty, Severity: "error", Sdk: "go", Version: "1.22.0", Message: "go 1.22.0 is empty", Ignored: true},
	}}
	root, tt := sdkActionsPage(t, fake)
	sdkWaitText(t, tt, "Changed")
	if hasText(tt, "Error") {
		t.Errorf("a finding that is ignored has a tag; the frame shows %q", tt.Texts())
	}
	versionMenu(t, root, tt, "1.21.0")
	if err := tt.Click("Details"); err != nil {
		t.Fatalf("Click(Details): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "go changed since it was installed")
}

// Giving up the global version is done at once, and offered back: Undo uses the version again.
func TestTheGlobalVersionIsGivenUpAndOfferedBack(t *testing.T) {
	fake := sdkDetailFake(t)
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.22.0")
	if err := tt.Click("Stop using"); err != nil {
		t.Fatalf("Click(Stop using): %v", err)
	}
	sdkWait(t, tt, "the task is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{Operation: remote.RequestUnuse, Sdk: "go", Scope: remote.ScopeGlobal}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
	sdkWaitText(t, tt, "go has no global version now")
	sdkSettle(tt)
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v", err)
	}
	sdkWait(t, tt, "the undo is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 2 })
	want = remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: "1.22.0", Scope: remote.ScopeGlobal}
	if got := sdkTaskRequests(t, fake)[1]; got != want {
		t.Errorf("the undo is %+v, want %+v", got, want)
	}
}

// A version is used in a project that is chosen among those of the environment, and the only one is chosen already.
func TestAVersionIsUsedInAProject(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{{Path: "/work/app", Name: "app"}, {Path: "/work/web", Name: "web"}}}
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.21.0")
	if err := tt.Click("Use in a project…"); err != nil {
		t.Fatalf("Click(Use in a project…): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "/work/web")
	sdkShot(t, tt, "page-use-in-project")
	if err := tt.Click("Use in project"); err == nil {
		sdkSettle(tt)
		if got := sdkTaskRequests(t, fake); len(got) != 0 {
			t.Fatalf("a project was used before one was chosen: %+v", got)
		}
	}
	if err := tt.Click("web, /work/web"); err != nil {
		t.Fatalf("Click(web): %v", err)
	}
	sdkSettle(tt)
	if err := tt.Click("Use in project"); err != nil {
		t.Fatalf("Click(Use in project): %v", err)
	}
	sdkWait(t, tt, "the task is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: "1.21.0", Scope: remote.ScopeProject, Path: "/work/web"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

// Without a project, the dialog says where one is added, and uses none.
func TestUsingAVersionInAProjectWithoutOneSaysWhereToAddIt(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Projects = &remote.Projects{}
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.21.0")
	if err := tt.Click("Use in a project…"); err != nil {
		t.Fatalf("Click(Use in a project…): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "There are no projects yet. Add the folder of a project under Projects, then use the version in it.")
}

// The folders of a version are copied: that of its installation, and those of its headers and libraries where the plugin
// says them; a version that is gone is said.
func TestTheFoldersOfAVersionAreCopied(t *testing.T) {
	fake := sdkDetailFake(t)
	profile := fake.Profiles["go"]
	profile.Capabilities = &remote.Capabilities{Paths: true}
	fake.Profiles["go"] = profile
	fake.Paths["go@1.21.0"] = "/home/u/.vfox/cache/golang/v-1.21.0"
	fake.Directories["go@1.21.0"] = remote.Directories{Include: "/home/u/include"}
	root, tt := sdkActionsPage(t, fake)
	pick := func(version, item string) {
		t.Helper()
		versionMenu(t, root, tt, version)
		if err := tt.Click(item); err != nil {
			t.Fatalf("Click(%s): %v", item, err)
		}
		sdkSettle(tt)
	}
	copied := func(want string) {
		t.Helper()
		sdkWait(t, tt, "the clipboard does not hold "+want, func() bool { return tt.Clipboard() == want })
		sdkWaitText(t, tt, "Copied.")
	}
	pick("1.21.0", "Copy installation path")
	copied("/home/u/.vfox/cache/golang/v-1.21.0")
	pick("1.21.0", "Copy include folder")
	copied("/home/u/include")
	// The plugin says no lib folder.
	pick("1.21.0", "Copy lib folder")
	sdkWaitText(t, tt, "The plugin reports no such folder for this version.")
	if tt.Clipboard() != "/home/u/include" {
		t.Errorf("the clipboard holds %q", tt.Clipboard())
	}
	fake.Fail["GET /api/sdks/go/path"] = sdkFailure{Status: 404, Code: "noSuchVersion", Message: "No version 1.22.0 of go is installed.",
		Params: map[string]string{"name": "go", "version": "1.22.0"}}
	reads := len(fake.Requests("GET", "/api/inventory"))
	pick("1.22.0", "Copy installation path")
	sdkWaitText(t, tt, "go@1.22.0 is not installed any more.")
	sdkWait(t, tt, "the list is not read again", func() bool { return len(fake.Requests("GET", "/api/inventory")) > reads })
}

// A copy of a version is installed under a name that nothing has, which the dialog proposes and checks as it is typed.
func TestACopyOfAVersionIsInstalled(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Inventory.Installed.Value[0].Versions = []string{"1.21.0", "1.21.0-copy", "1.22.0"}
	root, tt := sdkActionsPage(t, fake)
	open := func() {
		t.Helper()
		versionMenu(t, root, tt, "1.21.0")
		if err := tt.Click("Install a copy…"); err != nil {
			t.Fatalf("Click(Install a copy…): %v", err)
		}
		sdkSettle(tt)
		sdkWaitText(t, tt, "Install a copy of go 1.21.0")
	}
	open()
	if !hasField(root, tt, "1.21.0-copy-2") {
		t.Errorf("the dialog proposes no name that is free; the frame shows %q", tt.Texts())
	}
	sdkShot(t, tt, "page-install-copy")
	name := func(text string) {
		t.Helper()
		field := slices.IndexFunc(nodes(root, tt), func(n *kit.Node) bool { return n.Role == kit.RoleTextField && n.Name == "Name of the copy" })
		if field < 0 {
			t.Fatalf("no field of the name; the frame shows %q", tt.Texts())
		}
		fillNode(t, tt, nodes(root, tt)[field], text, false)
		sdkSettle(tt)
	}
	for typed, said := range map[string]string{
		"21":     "21 is only a version number: add letters, such as 21-copy.",
		"a b":    "a b cannot be the name of a version.",
		"latest": "latest cannot be the name of a version.",
		"1.22.0": "1.22.0 is only a version number: add letters, such as 1.22.0-copy.",
	} {
		name(typed)
		if !hasText(tt, said) {
			t.Errorf("%q: the dialog does not say %q; the frame shows %q", typed, said, tt.Texts())
		}
		if err := tt.Click("Install copy"); err != nil {
			t.Fatalf("Click(Install copy): %v", err)
		}
		sdkSettle(tt)
	}
	if got := sdkTaskRequests(t, fake); len(got) != 0 {
		t.Fatalf("a copy of a name that cannot be was asked for: %+v", got)
	}
	name("tools")
	if err := tt.Click("Use it globally once installed"); err != nil {
		t.Fatalf("Click(the switch): %v", err)
	}
	sdkSettle(tt)
	if err := tt.Click("Install copy"); err != nil {
		t.Fatalf("Click(Install copy): %v", err)
	}
	sdkWait(t, tt, "the task is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "go", Version: "1.21.0", As: "tools", Use: true}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

// A computer with an older vfox+ ignores the name of a copy and would install the version under its own, so the phone offers no
// copy there: neither in the menu of a version nor where a version is installed by name.
func TestACopyIsOfferedOnlyWhereTheComputerMakesCopies(t *testing.T) {
	for name, c := range map[string]struct {
		features []string
		offered  bool
	}{
		"a computer that makes copies": {features: []string{remote.FeatureInstallCopy}, offered: true},
		"an older computer":            {},
	} {
		t.Run(name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			fake.Inventory.Features = c.features
			root := sdkRoot(t, fake)
			tt := sdkWindow(t, root)
			root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
			sdkSettle(tt)
			sdkWaitText(t, tt, "1.21.0")
			press(t, root, tt, "1.21.0", "Actions")
			sdkSettle(tt)
			if !hasText(tt, "Uninstall") {
				t.Fatalf("the menu of the version did not open; the frame shows %q", tt.Texts())
			}
			if got := hasText(tt, "Install a copy…"); got != c.offered {
				t.Errorf("a copy in the menu of the version: %v, want %v; the frame shows %q", got, c.offered, tt.Texts())
			}
			tt.Key(0, ui.KeyEscape)
			sdkSettle(tt)
			press(t, root, tt, "", "More ways to add")
			sdkSettle(tt)
			press(t, root, tt, "", "Install by name…")
			sdkSettle(tt)
			sdkWaitText(t, tt, "Install go by name")
			if got := hasText(tt, "Install as a copy…"); got != c.offered {
				t.Errorf("a copy where a version is installed by name: %v, want %v; the frame shows %q", got, c.offered, tt.Texts())
			}
		})
	}
}

// A copy of a copy is another copy of the version that it copies: vfox installs no version by the name of a copy.
func TestACopyOfACopyIsACopyOfTheVersionItCopies(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Inventory.Installed.Value[0].Versions = []string{"1.21.0", "tools", "1.22.0"}
	fake.Inventory.Installed.Value[0].Marks = map[string]remote.VersionMarks{"tools": {CopyOf: "1.21.0"}}
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "tools")
	if err := tt.Click("Install a copy…"); err != nil {
		t.Fatalf("Click(Install a copy…): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Install a copy of go 1.21.0")
	if err := tt.Click("Install copy"); err != nil {
		t.Fatalf("Click(Install copy): %v", err)
	}
	sdkWait(t, tt, "the task is not started", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
	want := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "go", Version: "1.21.0", As: "1.21.0-copy"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

// The dialog that uses a version in a project says under each project what it uses of the plugin.
func TestUsingAVersionInAProjectSaysWhatEachUses(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{
		{Path: "/work/app", Name: "app", File: true, Tools: []remote.ProjectTool{{Sdk: "go", Required: "1.22.0", Current: "1.22.0", Plugin: true}}},
		{Path: "/work/web", Name: "web", File: true},
	}}
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.21.0")
	if err := tt.Click("Use in a project…"); err != nil {
		t.Fatalf("Click(Use in a project…): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "/work/app\nUses 1.22.0")
	if !sdkHasText(tt, "/work/web") {
		t.Errorf("a project that asks for no version of the plugin says more than its folder; the frame shows %q", tt.Texts())
	}
}
