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
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sdkDetailFake is the computer of the page of go: two versions, one in use, and a
// profile with variables, version files, an alias, a note and a document; and java,
// with no version installed and no profile.
func sdkDetailFake(t *testing.T) *sdkFake {
	t.Helper()
	fake := newSDKFake(t)
	fake.Inventory = remote.Inventory{
		Vfox: remote.VfoxStatus{Availability: remote.AvailabilityReady, Version: "0.9.0"},
		Installed: remote.Section[[]remote.InstalledSdk]{Value: []remote.InstalledSdk{
			{Name: "go", Versions: []string{"1.21.0", "1.22.0"}, Current: "1.22.0", HasCurrent: true},
			{Name: "java"},
		}},
		Config: remote.Section[[]remote.ConfigEntry]{Value: []remote.ConfigEntry{
			{Key: "legacyVersionFile.enable", Value: "false"},
			{Key: "legacyVersionFile.strategy", Value: "specified"},
		}},
		Complete: true,
		// A computer of this version, which names what it does.
		Features: []string{
			remote.FeatureInstallCopy, remote.FeatureRestoreClearedTasks, remote.FeatureIgnoreFindings, remote.FeatureMoveStorage,
		},
	}
	fake.Infos["go"] = remote.PluginInfo{Name: "go", Version: "1.0.0", Homepage: "https://go.dev"}
	fake.Infos["java"] = remote.PluginInfo{Name: "java", Homepage: "file:///etc/passwd"}
	fake.Profiles["go"] = remote.Profile{
		Plugin: "go",
		Installed: map[string]remote.VersionParts{
			"1.22.0": {
				Version: "1.22.0",
				Source:  &remote.Choice{Value: "official", Name: remote.Text{EN: "Official", ZH: "官方"}},
				Flavors: []string{"amd64"},
			},
		},
		Variables: []remote.Variable{
			{
				Key:     "GOPROXY_MIRROR",
				Label:   remote.Text{EN: "Module mirror", ZH: "模块镜像"},
				Help:    remote.Text{EN: "Where the modules come from."},
				Kind:    remote.VariableURL,
				Example: "https://goproxy.io",
			},
			{
				Key:      "GO_CHANNEL",
				Label:    remote.Text{EN: "Channel"},
				Help:     remote.Text{EN: "Which releases are listed."},
				Kind:     remote.VariableChoice,
				Presets:  []remote.Preset{{Value: "stable", Name: remote.Text{EN: "Stable"}}, {Value: "beta", Name: remote.Text{EN: "Beta"}}},
				Value:    "beta",
				Advanced: true,
			},
		},
		LegacyFiles:    []string{".go-version"},
		LegacyStrategy: true,
		Tips:           []remote.Text{{EN: "Versions come from go.dev."}},
		Docs:           []remote.Link{{Title: remote.Text{EN: "Guide"}, URL: remote.Text{EN: "https://go.dev/doc"}}},
	}
	fake.Aliases["go"] = []remote.VersionAlias{{Sdk: "go", Alias: "latest", Target: "go@1.22.0"}}
	return fake
}

// sdkTaskRequests returns the tasks that the window started, in the order it started them.
func sdkTaskRequests(t *testing.T, fake *sdkFake) []remote.TaskRequest {
	t.Helper()
	var out []remote.TaskRequest
	for _, call := range fake.Requests("POST", "/api/tasks") {
		var request remote.TaskRequest
		if err := json.Unmarshal([]byte(call.Body), &request); err != nil {
			t.Fatalf("the task %q is not a task request: %v", call.Body, err)
		}
		out = append(out, request)
	}
	return out
}

func TestSDKPageShowsTheInstalledVersionsWithTheirOrigin(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	sdkWaitText(t, tt, "Official · amd64")
	sdkWaitText(t, tt, "@latest")
	for _, text := range []string{"Add version", "Options", "In use", "1.21.0", "1.22.0", "Global", "Use globally"} {
		if !sdkHasText(tt, text) {
			t.Errorf("the page has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	sdkShot(t, tt, "page-installed")
}

func TestSDKPageSetsAVersionAsGlobal(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Use globally")
	if err := tt.Click("Use globally"); err != nil {
		t.Fatalf("Click(Use globally): %v", err)
	}
	sdkWait(t, tt, "the task to use the version is not started", func() bool {
		return len(sdkTaskRequests(t, fake)) == 1
	})
	want := remote.TaskRequest{Operation: remote.RequestUse, Sdk: "go", Version: "1.21.0", Scope: "global"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
	// The dock says that the task waits.
	sdkWaitText(t, tt, "Use globally go@1.21.0")
}

// A version is installed again only once the person agrees: vfox removes the copy that is there first, so a download that fails
// leaves no version at all.
func TestSDKPageReinstallsAVersionFromItsMenuOnlyWhenConfirmed(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Use globally")
	openMenu := func() {
		sdkClickBeside(t, tt, "Use globally")
		sdkSettle(tt)
		sdkWaitText(t, tt, "Reinstall")
		if err := tt.Click("Reinstall"); err != nil {
			t.Fatalf("Click(Reinstall) in the menu: %v", err)
		}
		sdkSettle(tt)
		sdkWaitText(t, tt, "Cancel")
	}
	openMenu()
	for _, text := range []string{"Reinstall go@1.21.0?", "vfox removes the copy that is there first: if the download fails, no version is left."} {
		if !sdkHasText(tt, text) {
			t.Errorf("the confirmation does not say %q; the frame shows %q", text, tt.Texts())
		}
	}
	sdkShot(t, tt, "page-reinstall-confirm")
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("Click(Cancel): %v", err)
	}
	sdkSettle(tt)
	if got := sdkTaskRequests(t, fake); len(got) != 0 {
		t.Fatalf("a task was started without the confirmation: %+v", got)
	}

	openMenu()
	sdkClickBeside(t, tt, "Cancel")
	sdkWait(t, tt, "the confirmed reinstall is not started", func() bool {
		return len(sdkTaskRequests(t, fake)) == 1
	})
	want := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "go", Version: "1.21.0", Reinstall: true}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

func TestSDKPageOffersNoReinstallForALinkedVersion(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Inventory.Installed.Value[0].Marks = map[string]remote.VersionMarks{"1.21.0": {LinkedTo: "/usr/local/go"}}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Use globally")
	sdkClickBeside(t, tt, "Use globally")
	sdkSettle(tt)
	sdkWaitText(t, tt, "Uninstall")
	if hasText(tt, "Reinstall") {
		t.Errorf("a linked version is offered a reinstall: %q", tt.Texts())
	}
}

func TestSDKPageUninstallsAVersionOnlyWhenConfirmed(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Use globally")
	sdkClickBeside(t, tt, "Use globally")
	sdkSettle(tt)
	sdkWaitText(t, tt, "Uninstall")
	if err := tt.Click("Uninstall"); err != nil {
		t.Fatalf("Click(Uninstall) in the menu: %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Cancel")
	// The question names the plugin and the version, and what is lost.
	for _, text := range []string{"go@1.21.0", "The files of this version will be deleted."} {
		if !sdkHasText(tt, text) {
			t.Errorf("the confirmation does not say %q; the frame shows %q", text, tt.Texts())
		}
	}
	sdkShot(t, tt, "page-uninstall-confirm")
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("Click(Cancel): %v", err)
	}
	sdkSettle(tt)
	if got := sdkTaskRequests(t, fake); len(got) != 0 {
		t.Fatalf("a task was started without the confirmation: %+v", got)
	}

	sdkClickBeside(t, tt, "Use globally")
	sdkSettle(tt)
	sdkWaitText(t, tt, "Uninstall")
	if err := tt.Click("Uninstall"); err != nil {
		t.Fatalf("Click(Uninstall) in the menu: %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Cancel")
	sdkClickBeside(t, tt, "Cancel")
	sdkWait(t, tt, "the confirmed uninstall is not started", func() bool {
		return len(sdkTaskRequests(t, fake)) == 1
	})
	want := remote.TaskRequest{Operation: remote.RequestUninstall, Sdk: "go", Version: "1.21.0"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

func TestSDKPageNamesAnAliasForTheVersionItWasOpenedFor(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Use globally")
	sdkClickBeside(t, tt, "Use globally")
	sdkSettle(tt)
	sdkWaitText(t, tt, "Name alias…")
	if err := tt.Click("Name alias…"); err != nil {
		t.Fatalf("Click(Name alias…) in the menu: %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Version name")
	if err := tt.Click("Alias"); err != nil {
		t.Fatalf("the alias field is not there: %v; the frame shows %q", err, tt.Texts())
	}
	tt.Type("j17")
	sdkSettle(tt)
	sdkShot(t, tt, "page-alias-dialog")
	sdkClickBeside(t, tt, "Cancel")
	sdkWait(t, tt, "the alias is not named", func() bool {
		return len(sdkTaskRequests(t, fake)) == 1
	})
	want := remote.TaskRequest{Operation: remote.RequestAliasSet, Sdk: "go", Alias: "j17", Version: "1.21.0"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
}

func TestSDKPageNamesAnAliasForTheVersionInUseFromTheOptions(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Name alias…")
	if err := tt.Click("Name alias…"); err != nil {
		t.Fatalf("Click(Name alias…): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Version name")
	if err := tt.Click("Alias"); err != nil {
		t.Fatalf("the alias field is not there: %v", err)
	}
	tt.Type("v2")
	sdkSettle(tt)
	sdkClickBeside(t, tt, "Cancel")
	sdkWait(t, tt, "the alias is not named", func() bool {
		return len(sdkTaskRequests(t, fake)) == 1
	})
	want := remote.TaskRequest{Operation: remote.RequestAliasSet, Sdk: "go", Alias: "v2", Version: "1.22.0"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v: a new alias names the version in use", got, want)
	}
}

func TestSDKPageShowsLongVersionListsAPageAtATime(t *testing.T) {
	fake := sdkDetailFake(t)
	var versions []string
	for i := range 60 {
		versions = append(versions, fmt.Sprintf("2.%d.0", i))
	}
	fake.Inventory.Installed.Value[0] = remote.InstalledSdk{Name: "go", Versions: versions, Current: "2.59.0", HasCurrent: true}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "2.0.0")
	if sdkHasText(tt, "2.50.0") || !sdkHasText(tt, "2.49.0") {
		t.Fatalf("the first page is not the first %d versions; the frame shows %q", sdkPageSize, tt.Texts())
	}
	sdkClickScrolled(t, tt, "Show 10 more")
	sdkWaitText(t, tt, "2.50.0")
}

func TestSDKPageRemovesThePluginAfterItAsks(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	if err := tt.Click("Actions"); err != nil {
		t.Fatalf("the page has no menu: %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Remove")
	if err := tt.Click("Remove"); err != nil {
		t.Fatalf("Click(Remove) in the menu: %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Cancel")
	sdkClickBeside(t, tt, "Cancel")
	sdkWait(t, tt, "the removal is not started", func() bool {
		return len(sdkTaskRequests(t, fake)) == 1
	})
	want := remote.TaskRequest{Operation: remote.RequestRemove, Sdk: "go"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
	sdkSettle(tt)
	if top, ok := root.App().Top(); ok {
		t.Errorf("the page %v is still shown after the plugin is removed", top)
	}
}

func TestSDKPageOpensItsHomepageAsALinkOnly(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Homepage")
	if err := tt.Click("Homepage"); err != nil {
		t.Fatalf("Click(Homepage): %v", err)
	}
	sdkSettle(tt)
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://go.dev" {
		t.Errorf("opened %v, want the homepage of go", got)
	}

	root.App().Pop()
	sdkSettle(tt)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "java"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "No versions installed yet.")
	if err := tt.Click("Homepage"); err != nil {
		t.Fatalf("Click(Homepage) of java: %v", err)
	}
	sdkWaitText(t, tt, "This address is not a web address, so it is not opened.")
	if got := tt.OpenedURLs(); len(got) != 1 {
		t.Errorf("a homepage that is not http or https was opened: %v", got)
	}
}

func TestSDKPageWithNoVersionsOffersTheVersionsToDownload(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "java"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "No versions installed yet.")
	sdkWaitText(t, tt, "Download a version")
	sdkShot(t, tt, "page-no-versions")
	if sdkHasText(tt, "Options") {
		t.Error("a plugin with no profile has an options tab")
	}
	if err := tt.Click("Download a version"); err != nil {
		t.Fatalf("Click(Download a version): %v", err)
	}
	sdkSettle(tt)
	if top, ok := root.App().Top(); !ok || top != (app.Page{Kind: app.PageDownload, Name: "java"}) {
		t.Errorf("the page %v (%v), want the versions of java to download", top, ok)
	}
}

func TestSDKPageWaitsForTheInventory(t *testing.T) {
	fake := sdkDetailFake(t)
	open := fake.Hold()
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Loading…")
	sdkShot(t, tt, "page-loading")
	open()
	sdkWaitText(t, tt, "Versions (2)")
}

func TestSDKPageOptionsShowTheVariablesTheFilesAndTheAliases(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Plugin variables")
	for _, text := range []string{"Module mirror", "Default", "Channel", "Beta · beta", "Advanced", "GOPROXY_MIRROR", "Read legacy version files", ".go-version", "Version used from legacy files", "As written", "Latest installed", "Latest available", "Aliases", "latest", "go@1.22.0", "Remove", "Name alias…", "Notes", "Versions come from go.dev.", "Documentation", "Guide"} {
		if !sdkHasText(tt, text) {
			t.Errorf("the options have no %q; the frame shows %q", text, tt.Texts())
		}
	}
	sdkShot(t, tt, "page-options")
}

func TestSDKPageChangesAVariableWithItsAddress(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Module mirror")
	if err := tt.Click("Module mirror"); err != nil {
		t.Fatalf("Click(Module mirror): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Where the modules come from.")
	if err := tt.Click("Address"); err != nil {
		t.Fatalf("the address field is not there: %v; the frame shows %q", err, tt.Texts())
	}
	tt.Type("https://goproxy.cn")
	sdkSettle(tt)
	sdkShot(t, tt, "page-variable-dialog")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("Click(Save): %v", err)
	}
	sdkWait(t, tt, "the variable is not saved", func() bool {
		return len(fake.Requests("PUT", "/api/sdks/go/variables")) == 1
	})
	var sent struct{ Key, Value string }
	if err := json.Unmarshal([]byte(fake.Requests("PUT", "/api/sdks/go/variables")[0].Body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Key != "GOPROXY_MIRROR" || sent.Value != "https://goproxy.cn" {
		t.Errorf("the variable is sent as %+v, want GOPROXY_MIRROR set to the address", sent)
	}
	sdkWaitText(t, tt, "Saved")
}

func TestSDKPageSavesAPresetAndSaysWhyAVariableWasNotSaved(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Fail["PUT /api/sdks/go/variables"] = sdkFailure{Status: http.StatusBadRequest, Message: "not a channel"}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Channel")
	if err := tt.Click("Channel"); err != nil {
		t.Fatalf("Click(Channel): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Which releases are listed.")
	if err := tt.Click("Stable"); err != nil {
		t.Fatalf("Click(Stable): %v", err)
	}
	sdkSettle(tt)
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("Click(Save): %v", err)
	}
	sdkWaitText(t, tt, "not a channel")
	if sdkHasText(tt, "Saved") {
		t.Error("a variable that was refused says it is saved")
	}
	if !sdkHasText(tt, "Which releases are listed.") {
		t.Error("the dialog closed although the save failed")
	}
	sdkShot(t, tt, "page-variable-failed")
}

func TestSDKPageTurnsTheLegacyFilesOn(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Read legacy version files")
	sdkClickSwitch(t, tt, "Read legacy version files")
	sdkWait(t, tt, "the switch does not write the setting", func() bool {
		return len(fake.Requests("PUT", "/api/config")) == 1
	})
	var sent struct{ Key, Value string }
	if err := json.Unmarshal([]byte(fake.Requests("PUT", "/api/config")[0].Body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Key != "legacyVersionFile.enable" || sent.Value != "true" {
		t.Errorf("the configuration is sent as %+v, want the version files read", sent)
	}
}

// The strategy of the version files is shown as vfox has it and set to one of the values that vfox takes
// (specified, latest_installed, latest_available).
func TestSDKPageSwitchesTheLegacyFilesAndTheirStrategy(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Inventory.Config.Value[1].Value = "latest_installed"
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Latest installed")
	if info, ok := tt.AccessByRole(ui.RoleToggleButton, "Latest installed"); !ok || !info.Checked {
		t.Errorf("the strategy in use is not chosen: %+v (%v); the frame shows %q", info, ok, tt.Texts())
	}
	if err := tt.Click("Latest available"); err != nil {
		t.Fatalf("Click(Latest available): %v", err)
	}
	sdkWait(t, tt, "the strategy is not written", func() bool {
		return len(fake.Requests("PUT", "/api/config")) == 1
	})
	var sent struct{ Key, Value string }
	if err := json.Unmarshal([]byte(fake.Requests("PUT", "/api/config")[0].Body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Key != "legacyVersionFile.strategy" || sent.Value != "latest_available" {
		t.Errorf("the configuration is sent as %+v, want the strategy latest_available", sent)
	}
}

func TestSDKPageRemovesAnAlias(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Remove")
	if err := tt.Click("Remove"); err != nil {
		t.Fatalf("Click(Remove): %v", err)
	}
	sdkWait(t, tt, "the alias is not removed", func() bool {
		return len(sdkTaskRequests(t, fake)) == 1
	})
	want := remote.TaskRequest{Operation: remote.RequestAliasUnset, Sdk: "go", Alias: "latest"}
	if got := sdkTaskRequests(t, fake)[0]; got != want {
		t.Errorf("the task is %+v, want %+v", got, want)
	}
	sdkWaitText(t, tt, "Removed alias latest")
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v", err)
	}
	sdkWait(t, tt, "the alias is not named again", func() bool { return len(sdkTaskRequests(t, fake)) == 2 })
	want = remote.TaskRequest{Operation: remote.RequestAliasSet, Sdk: "go", Alias: "latest", Version: "1.22.0"}
	if got := sdkTaskRequests(t, fake)[1]; got != want {
		t.Errorf("the undo is %+v, want %+v", got, want)
	}
}

func TestSDKPageOpensADocumentInTheBrowser(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Guide")
	sdkClickScrolled(t, tt, "Guide")
	sdkSettle(tt)
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != "https://go.dev/doc" {
		t.Errorf("opened %v, want the guide", got)
	}
}

func TestSDKPageHasNoOptionsTabWithoutAProfile(t *testing.T) {
	fake := sdkDetailFake(t)
	delete(fake.Profiles, "go")
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	if sdkHasText(tt, "Options") {
		t.Error("a plugin with no profile shows the options tab")
	}
}

func TestSDKPageAsksAgainWhenTheOptionsFail(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Fail["GET /api/sdks/go/profile"] = sdkFailure{Status: 503, Message: "profile is busy"}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Request failed.")
	if !sdkHasText(tt, "profile is busy") {
		t.Errorf("the failure does not say why; the frame shows %q", tt.Texts())
	}
	sdkShot(t, tt, "page-options-failed")
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("the failure has no retry button: %v", err)
	}
}

func TestSDKPageAsksBeforeItSetsAValueTheApplicationDidNotShip(t *testing.T) {
	fake := sdkDetailFake(t)
	profile := fake.Profiles["go"]
	profile.Variables = []remote.Variable{{
		Key: "VFOX_GO_QUIET", Label: remote.Text{EN: "Quiet builds"}, Help: remote.Text{EN: "Say little."},
		Kind: remote.VariableToggle, On: "1", Unvetted: []string{"1"},
	}}
	fake.Profiles["go"] = profile
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	// The options come with the profile of the plugin, which may answer after the versions.
	sdkWaitText(t, tt, "Options")
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Quiet builds")
	if err := tt.Click("Quiet builds"); err != nil {
		t.Fatalf("Click(Quiet builds): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "Use this value?")
	sdkShot(t, tt, "page-variable-confirm")
	if requests := fake.Requests("PUT", "/api/sdks/go/variables"); len(requests) != 0 {
		t.Fatalf("set before the answer: %v", requests)
	}
	if err := tt.Click("Use value"); err != nil {
		t.Fatalf("Click(Use value): %v", err)
	}
	sdkWait(t, tt, "the variable is not set", func() bool {
		return len(fake.Requests("PUT", "/api/sdks/go/variables")) == 1
	})
	var sent struct{ Key, Value string }
	if err := json.Unmarshal([]byte(fake.Requests("PUT", "/api/sdks/go/variables")[0].Body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Key != "VFOX_GO_QUIET" || sent.Value != "1" {
		t.Errorf("sent %+v", sent)
	}
	sdkWaitText(t, tt, "Saved")
}

// rowButtons are the names of the buttons in the row of a list named row, or whose
// title is row, which it scrolls into view, as a person does: a row out of view draws
// nothing, and the window knows what is in it only as it draws it.
func rowButtons(root *Root, tt *ui.Tester, row string) []string {
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleListItem && (n.Name == row || n.Holds == row) && n.El.Valid() {
			n.El.ScrollIntoView(ui.ScrollIntoViewOptions{})
			tt.Frame()
			break
		}
	}
	var names []string
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleButton && n.Scope == row {
			names = append(names, n.Name)
		}
	}
	return names
}

// The pages of a plugin show the tasks that run or wait for its versions, as the
// projects do: a spinner stands for the actions of an installed version, and the row
// of a version that installs says how far it has come, with the way to cancel it. A
// task of another environment is not of these versions.
func TestTheVersionsShowTheTasksThatRunOnThem(t *testing.T) {
	fake := sdkDetailFake(t)
	percent := 0.42
	task := func(id int, operation, version, status, environment string, progress *float64) remote.Task {
		return remote.Task{
			ID: id, Operation: operation, Sdk: "go", Version: version, Status: status, Environment: environment,
			Progress: progress, CreatedAt: "2026-12-01T10:00:00Z", Log: []string{},
		}
	}
	fake.Tasks = []remote.Task{
		task(1, remote.OperationInstall, "1.23.0", remote.TaskRunning, "", &percent),
		task(2, remote.OperationUninstall, "1.21.0", remote.TaskQueued, "", nil),
		task(3, remote.OperationInstallUse, "1.20.0", remote.TaskQueued, "", nil),
		task(4, remote.OperationInstall, "1.19.0", remote.TaskRunning, "wsl:Ubuntu", nil),
		task(5, remote.OperationUninstall, "1.22.0", remote.TaskSucceeded, "", nil),
	}
	fake.Versions["go"] = []remote.AvailableVersion{
		{Version: "1.23.0"}, {Version: "1.22.0"}, {Version: "1.21.0"}, {Version: "1.20.0"}, {Version: "1.19.0"},
	}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	sdkWait(t, tt, "the actions of 1.21.0 stay while it waits to be uninstalled", func() bool {
		return len(rowButtons(root, tt, "1.21.0")) == 0
	})
	if _, ok := tt.Find("Uninstall go@1.21.0, Queued"); !ok {
		t.Errorf("the row of 1.21.0 has no spinner that says what waits; the frame shows %q", tt.Texts())
	}
	if got := rowButtons(root, tt, "1.22.0"); !slices.Contains(got, "Actions") {
		t.Errorf("1.22.0, whose task ended, offers %q", got)
	}
	sdkShot(t, tt, "page-tasks")

	root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Downloading 42%")
	for row, want := range map[string][]string{
		"1.23.0": {"Cancel"}, "1.20.0": {"Cancel"}, "1.19.0": {"Install", "Actions"}, "1.22.0": nil,
	} {
		if got := rowButtons(root, tt, row); !slices.Equal(got, want) {
			t.Errorf("the row of %s offers %q, want %q", row, got, want)
		}
	}
	if !sdkHasText(tt, "Queued") {
		t.Errorf("the row of 1.20.0 does not say that it waits: %q", tt.Texts())
	}
	sdkShot(t, tt, "download-tasks")
	press(t, root, tt, "1.23.0", "Cancel")
	sdkWait(t, tt, "the task is not cancelled", func() bool { return len(fake.Requests("POST", "/api/tasks/1/cancel")) == 1 })
	root.Service().Refresh()
	sdkWait(t, tt, "the row does not offer the installation again", func() bool {
		return slices.Contains(rowButtons(root, tt, "1.23.0"), "Install")
	})
}

// The rows of the versions that a task runs on, and the rows that say how far an installation
// has come, are within the budgets of the census in the windows of narrow and wide phones, with
// large text and in Chinese.
func TestTheRowsWithTasksAreWithinTheBudgetsOfTheCensus(t *testing.T) {
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			fake := sdkDetailFake(t)
			percent := 0.42
			fake.Tasks = []remote.Task{
				{ID: 1, Operation: remote.OperationInstall, Sdk: "go", Version: "1.23.0", Status: remote.TaskRunning, Progress: &percent, CreatedAt: "2026-12-01T10:00:00Z", Log: []string{}},
				{ID: 2, Operation: remote.OperationUninstall, Sdk: "go", Version: "1.21.0", Status: remote.TaskQueued, CreatedAt: "2026-12-01T10:00:01Z", Log: []string{}},
				{ID: 3, Operation: remote.OperationInstallUse, Sdk: "go", Version: "1.20.0", Status: remote.TaskQueued, CreatedAt: "2026-12-01T10:00:02Z", Log: []string{}},
			}
			fake.Versions["go"] = []remote.AvailableVersion{{Version: "1.23.0"}, {Version: "1.22.0"}, {Version: "1.21.0"}, {Version: "1.20.0"}, {Version: "1.19.0"}}
			root := sdkRoot(t, fake)
			i18n.SetLanguage(window.language)
			root.env.Reg.CollectText = true
			tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
				Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: true}, Dark: window.dark,
			})
			root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
			sdkWait(t, tt, "the uninstall does not stand for the actions of 1.21.0", func() bool {
				return countText(root, tt, "1.21.0") > 0 && len(rowButtons(root, tt, "1.21.0")) == 0
			})
			censusScrolled(t, root, tt, window, "sdk-tasks")
			root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
			sdkWait(t, tt, "the row of 1.23.0 does not say how far it has come", func() bool {
				return countText(root, tt, i18n.Text("taskDownloading", "percent", 42)) > 0
			})
			censusScrolled(t, root, tt, window, "download-tasks")
		})
	}
}

// The confirmation to uninstall the version in use says so, and what vfox does then.
func TestTheConfirmationToUninstallTheVersionInUseSaysSo(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "Versions (2)")
	root.sdkConfirmUninstall("go", "1.22.0")
	sdkSettle(tt)
	for _, text := range []string{
		"go@1.22.0",
		"This version is in use. After it is deleted, vfox switches to another installed version, if there is one.",
	} {
		if !sdkHasText(tt, text) {
			t.Errorf("the confirmation does not say %q; the frame shows %q", text, tt.Texts())
		}
	}
	if sdkHasText(tt, "The files of this version will be deleted.") {
		t.Errorf("the confirmation of the version in use says what the others say: %q", tt.Texts())
	}
	sdkShot(t, tt, "page-uninstall-current-confirm")
}

// The confirmation to remove a plugin names it, and counts the versions that go with it.
func TestTheConfirmationToRemoveAPluginCountsItsVersions(t *testing.T) {
	for name, tc := range map[string]struct {
		versions []string
		want     string
	}{
		"none": {nil, "The plugin will be deleted."},
		"one":  {[]string{"1.21.0"}, "The plugin and its installed version will be deleted."},
		"many": {[]string{"1.21.0", "1.22.0", "1.23.0"}, "The plugin and its 3 installed versions will be deleted."},
	} {
		t.Run(name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			fake.Inventory.Installed.Value[0].Versions = tc.versions
			fake.Inventory.Installed.Value[0].HasCurrent = false
			root := sdkRoot(t, fake)
			tt := sdkWindow(t, root)
			root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
			sdkSettle(tt)
			sdkWait(t, tt, "the inventory is not read", func() bool {
				_, loaded := root.Service().Inventory().Value()
				return loaded
			})
			root.sdkConfirmRemove("go")
			sdkSettle(tt)
			for _, text := range []string{"go", tc.want} {
				if !sdkHasText(tt, text) {
					t.Errorf("the confirmation does not say %q; the frame shows %q", text, tt.Texts())
				}
			}
			sdkShot(t, tt, "page-remove-confirm-"+name)
		})
	}
}

// Until the computer has said which versions are installed, the confirmation says that the
// versions go too, and not how many.
func TestTheConfirmationToRemoveAPluginWaitsForTheVersions(t *testing.T) {
	fake := sdkDetailFake(t)
	open := fake.Hold()
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
	root.sdkConfirmRemove("go")
	sdkSettle(tt)
	if !sdkHasText(tt, "The plugin and its installed versions will be deleted.") {
		t.Errorf("the confirmation does not say that the versions go; the frame shows %q", tt.Texts())
	}
	open()
	sdkWaitText(t, tt, "The plugin and its 2 installed versions will be deleted.")
}

// The confirmations that name a plugin and a version are within the budgets of the census
// with names that are longer than the dialog is wide, in the windows of the phones.
func TestTheConfirmationsToDeleteAreWithinTheBudgetsOfTheCensus(t *testing.T) {
	const version = "21.0.7+6.0.LTS-openharmony-x64-with-a-long-name"
	const plugin = "a-plugin-with-a-rather-long-name"
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			fake := sdkDetailFake(t)
			fake.Inventory.Installed.Value = append(fake.Inventory.Installed.Value,
				remote.InstalledSdk{Name: plugin, Versions: []string{version, "17.0.1"}, Current: version, HasCurrent: true})
			root := sdkRoot(t, fake)
			i18n.SetLanguage(window.language)
			root.env.Reg.CollectText = true
			tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
				Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: true}, Dark: window.dark,
			})
			sdkWait(t, tt, "the inventory is not read", func() bool {
				_, loaded := root.Service().Inventory().Value()
				return loaded
			})
			root.sdkConfirmUninstall(plugin, version)
			settle(tt)
			censusScrolled(t, root, tt, window, "uninstall-current")
			press(t, root, tt, "", i18n.Text("actionCancel"))
			root.sdkConfirmRemove(plugin)
			settle(tt)
			censusScrolled(t, root, tt, window, "remove")
		})
	}
}

// The questions before a version is uninstalled and before the plugin is removed name the projects that use what goes.
func TestTheQuestionsBeforeDeletingNameTheProjectsThatUseWhatGoes(t *testing.T) {
	tool := func(version string) []remote.ProjectTool {
		return []remote.ProjectTool{{Sdk: "go", Required: version, Current: version, Plugin: true}}
	}
	fake := sdkDetailFake(t)
	fake.Projects = &remote.Projects{Projects: []remote.Project{
		{Path: "/work/app", Name: "app", File: true, Tools: tool("1.21.0")},
		{Path: "/work/web", Name: "web", File: true, Tools: tool("1.22.0")},
		// A project that misses the version does not use it.
		{Path: "/work/old", Name: "old", File: true, Tools: []remote.ProjectTool{{Sdk: "go", Required: "1.21.0", Plugin: true}}},
	}}
	root, tt := sdkActionsPage(t, fake)
	versionMenu(t, root, tt, "1.21.0")
	if err := tt.Click("Uninstall"); err != nil {
		t.Fatalf("Click(Uninstall): %v", err)
	}
	sdkSettle(tt)
	sdkWaitText(t, tt, "The files of this version will be deleted.\nProjects that use it: app")
	sdkShot(t, tt, "page-uninstall-used")
	tt.Key(0, ui.KeyEscape)
	sdkSettle(tt)
	if err := tt.Click("Actions"); err != nil {
		t.Fatalf("the page has no menu: %v", err)
	}
	sdkSettle(tt)
	if err := tt.Click("Remove"); err != nil {
		t.Fatalf("Click(Remove) in the menu: %v", err)
	}
	sdkSettle(tt)
	sdkWait(t, tt, "the removal does not name the projects", func() bool { return tt.HasText("Projects that use it: app, web") })
}
