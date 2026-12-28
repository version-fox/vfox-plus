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
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// availGoProfile is the profile of a plugin that has a search, filters, names to try and
// a guide: the profile of Java or Go in the desktop.
func availGoProfile() *remote.Profile {
	return &remote.Profile{
		Plugin: "go",
		Search: &remote.ProfileSearch{
			Label:   remote.Text{EN: "Distribution"},
			Default: "all",
			Current: "all",
			Choices: []remote.Choice{
				{Value: "all", Name: remote.Text{EN: "All distributions"}, Maker: remote.Text{EN: "Everyone"}, Everything: true},
				{Value: "lts", Name: remote.Text{EN: "LTS only"}, Maker: remote.Text{EN: "Vendors"}, Aliases: []string{"long"}},
			},
		},
		Facets: []remote.Facet{
			{ID: "arch", Label: remote.Text{EN: "Architecture"}, Values: []string{"amd64", "arm64", "386"}},
		},
		Shorthands: []remote.Shorthand{{Name: "1.22", Meaning: remote.Text{EN: "The 1.22 line."}}},
		Guide:      remote.Text{EN: "Type a full version."},
	}
}

// availGoVersions are three versions: one installed, one with a note and additions, and
// one that comes from the official source.
func availGoVersions() []remote.AvailableVersion {
	return []remote.AvailableVersion{
		{
			Version: "1.22.0",
			Parts:   &remote.VersionParts{Version: "1.22.0", Source: &remote.Choice{Value: "official", Name: remote.Text{EN: "Official"}}},
			Facets:  map[string][]string{"arch": {"amd64"}},
		},
		{
			Version:   "1.23.0",
			Note:      "stable",
			HasNote:   true,
			Additions: []remote.VersionAddition{{Name: "npm", Version: "10.2"}},
			Installed: true,
			Facets:    map[string][]string{"arch": {"arm64"}},
		},
		{
			Version: "1.24.0-rc",
			Facets:  map[string][]string{"arch": {"amd64", "arm64"}},
		},
	}
}

// availGoInventory is an inventory in which the plugin go has 1.23.0 installed.
func availGoInventory() remote.Inventory {
	return remote.Inventory{
		Features: []string{remote.FeatureInstallCopy},
		Installed: remote.Section[[]remote.InstalledSdk]{
			Value: []remote.InstalledSdk{{Name: "go", Versions: []string{"1.23.0"}, Current: "1.23.0", HasCurrent: true}},
		},
	}
}

// availOpenAvailable opens the SDK page of the plugin go and then the versions to
// download, as a person does with the button that adds a version.
func availOpenAvailable(t *testing.T, root *Root, tt *ui.Tester) {
	t.Helper()
	availOpenSDK(t, root, tt)
	if err := tt.Click("Add version"); err != nil {
		t.Fatalf("Click(Add version): %v; the frame shows %q", err, tt.Texts())
	}
	settle(tt)
}

// availOpenSDK opens the SDK page of the plugin go.
func availOpenSDK(t *testing.T, root *Root, tt *ui.Tester) {
	t.Helper()
	if !root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"}) {
		t.Fatal("the page of go was refused")
	}
	settle(tt)
}

// availOpenWay opens the SDK page of the plugin go, and chooses a way to add a
// version in the menu of its button.
func availOpenWay(t *testing.T, root *Root, tt *ui.Tester, way string) {
	t.Helper()
	availOpenSDK(t, root, tt)
	availWaitText(t, tt, "Add version")
	if err := tt.Click("More ways to add"); err != nil {
		t.Fatalf("Click(More ways to add): %v; the frame shows %q", err, tt.Texts())
	}
	settle(tt)
	if err := tt.Click(way); err != nil {
		t.Fatalf("Click(%s): %v; the frame shows %q", way, err, tt.Texts())
	}
	settle(tt)
}

// availOpenVersions opens the versions that can be installed of the plugin go, and
// waits for the list.
func availOpenVersions(t *testing.T, root *Root, tt *ui.Tester, count string) {
	t.Helper()
	availOpenAvailable(t, root, tt)
	availWaitText(t, tt, count)
}

// availStays checks that the window still shows the versions to download of go.
func availStays(t *testing.T, tt *ui.Tester, root *Root) {
	t.Helper()
	for range 20 {
		tt.Frame()
	}
	if top, ok := root.App().Top(); !ok || top != (app.Page{Kind: app.PageDownload, Name: "go"}) {
		t.Errorf("the page %v (%v), want the versions to download", top, ok)
	}
}

func TestTheDownloadPageListsTheVersionsAndMarksTheInstalled(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")
	for _, want := range []string{"1.22.0", "1.23.0", "1.24.0-rc", "stable", "npm 10.2", "Installed", "Official"} {
		if !hasText(tt, want) {
			t.Errorf("the page has no %q; the frame shows %q", want, tt.Texts())
		}
	}
	if !hasText(tt, "All distributions") {
		t.Errorf("the page does not show the choice in use; the frame shows %q", tt.Texts())
	}
	availShot(t, tt, "download-page")
}

func TestTheVersionsPageShowsItsLoadingUntilTheComputerAnswers(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	release := f.holdReads(t)
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenAvailable(t, root, tt)
	if !hasText(tt, "Loading…") {
		t.Errorf("the page does not show its loading; the frame shows %q", tt.Texts())
	}
	availShot(t, tt, "available-loading")
	release()
	availWaitText(t, tt, "3 versions")
}

func TestTheSearchFiltersTheVersionsByVersionAndNote(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")

	if err := tt.Click("Search versions…"); err != nil {
		t.Fatalf("Click(search): %v", err)
	}
	tt.Type("stable")
	availWaitText(t, tt, "1 version")
	if hasText(tt, "1.22.0") {
		t.Errorf("a version that does not match is shown: %q", tt.Texts())
	}
	if !hasText(tt, "1.23.0") {
		t.Errorf("the version with the note is not shown: %q", tt.Texts())
	}
}

func TestTheFiltersOfTheVersionsAreTheValuesThatSomeVersionHas(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")

	if hasText(tt, "386") {
		t.Errorf("a filter that no version has is offered: %q", tt.Texts())
	}
	if err := tt.Click("arm64"); err != nil {
		t.Fatalf("Click(arm64): %v", err)
	}
	availWaitText(t, tt, "2 versions")
	if hasText(tt, "1.22.0") || !hasText(tt, "1.23.0") || !hasText(tt, "1.24.0-rc") {
		t.Errorf("the filter arm64 shows %q", tt.Texts())
	}
}

func TestTheSearchSourceIsChosenOnTheComputer(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")

	if err := tt.Click("All distributions"); err != nil {
		t.Fatalf("Click(the choice in use): %v", err)
	}
	availWaitText(t, tt, "Distribution")
	availShot(t, tt, "choice-dialog")
	if err := tt.Click("LTS only"); err != nil {
		t.Fatalf("Click(LTS only): %v", err)
	}
	calls := availWaitCalls(t, tt, f)
	if got := calls[0]; got.Method != "PUT" || got.Path != "/api/sdks/go/search" || got.Body != `{"value":"lts"}` {
		t.Errorf("the choice sent %+v", got)
	}
	// The list is read again for the new choice, and the filter of the old one is cleared.
	availWaitText(t, tt, "LTS only")
	availWaitText(t, tt, "3 versions")
}

// A dialog gives its first control the focus, which in the chooser is the search: a phone would raise its keyboard over
// the list that the person came to pick from. The chooser opens on the choice in use, and the search takes the focus when
// it is tapped, and keeps it while the list changes under it.
func TestTheChooserOpensOnTheChoiceInUseWithoutAKeyboard(t *testing.T) {
	f := availNewComputer(t)
	profile := availGoProfile()
	profile.Search.Current = "lts"
	f.profiles["go"] = profile
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")

	if err := tt.Click("LTS only"); err != nil {
		t.Fatalf("Click(the choice in use): %v", err)
	}
	availWaitText(t, tt, "Distribution")
	settle(tt)
	if active, _ := tt.TextInputActive(); active {
		t.Error("the chooser opens with a field that takes text")
	}
	if !tt.Focused("LTS only") || tt.Focused("All distributions") {
		t.Error("the chooser does not open on the choice in use")
	}

	if err := tt.Click("Search by name or short name"); err != nil {
		t.Fatalf("Click(the search): %v", err)
	}
	tt.Type("all")
	settle(tt)
	if hasText(tt, "Vendors") {
		t.Fatalf("the search does not narrow the list: %q", tt.Texts())
	}
	if err := tt.Click("Clear search"); err != nil {
		t.Fatalf("Click(Clear search): %v", err)
	}
	settle(tt)
	if !hasText(tt, "Vendors") {
		t.Fatalf("the choice in use does not come back to the list: %q", tt.Texts())
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Error("the choice that came back to the list took the focus from the search")
	}
}

// The chooser of the distributions, opened from the versions to download and closed by
// its button, leaves the back to the pages: the system's back, as a phone hands it to the
// window (systemBack) with the frames that the phone draws, goes back to the page of the
// SDK, then to the tabs, and then to the overview. Before v1.0.0-beta.10 it did nothing on
// the versions on an emulator: the window of mygo took the Escape, and the Back key that the
// router goes back with never came (egoist/mygo#3187).
func TestTheSystemsBackLeavesTheVersionsOnceTheChooserCloses(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	root.App().SelectTab(app.TabToolchain)
	settle(tt)
	availOpenVersions(t, root, tt, "3 versions")
	fingerTap(t, tt, "All distributions")
	availWaitText(t, tt, "Distribution")
	phoneFrames(tt, time.Second)
	fingerTap(t, tt, "Close")
	phoneFrames(tt, 3*time.Second)
	if root.env.HasDialog() {
		t.Fatalf("the chooser is open after its button closed it; the frame shows %q", tt.Texts())
	}
	sdk := app.Page{Kind: app.PageSDK, Name: "go"}
	for _, want := range []struct {
		pages []app.Page
		tab   app.Tab
	}{{[]app.Page{sdk}, app.TabToolchain}, {nil, app.TabToolchain}, {nil, app.TabOverview}} {
		systemBack(root, tt)
		phoneFrames(tt, 3*time.Second)
		if pages, tab := root.App().Pages(), root.App().Tab(); !slices.Equal(pages, want.pages) || tab != want.tab {
			t.Fatalf("after the system's back the pages are %v above the tab %v, want %v above %v", pages, tab, want.pages, want.tab)
		}
	}
}

func TestAChangedChoiceClearsTheFiltersOfTheOldOne(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")
	if err := tt.Click("arm64"); err != nil {
		t.Fatalf("Click(arm64): %v", err)
	}
	availWaitText(t, tt, "2 versions")

	if err := tt.Click("All distributions"); err != nil {
		t.Fatalf("Click(the choice in use): %v", err)
	}
	availWaitText(t, tt, "Distribution")
	if err := tt.Click("LTS only"); err != nil {
		t.Fatalf("Click(LTS only): %v", err)
	}
	availWaitText(t, tt, "3 versions")
	if hasText(tt, "2 versions") {
		t.Error("the filter of the old choice is still on")
	}
}

func TestInstallingAVersionStartsATaskAndStays(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")

	if err := tt.Click("Install"); err != nil {
		t.Fatalf("Click(Install): %v", err)
	}
	calls := availWaitCalls(t, tt, f)
	if got := calls[0]; got.Method != "POST" || got.Path != "/api/tasks" || got.Body != `{"operation":"install","sdk":"go","version":"1.22.0"}` {
		t.Errorf("the install sent %+v", got)
	}
	availStays(t, tt, root)
}

// availOpenInstallMenu opens the menu of the install button of the first version that
// can be installed. The menu button is labelled "Actions", as those of the other
// versions are, so it is found from the label of its lead: the menu button follows the
// lead's right padding and a gap, and is 44 dp wide.
func availOpenInstallMenu(t *testing.T, tt *ui.Tester) {
	t.Helper()
	label, ok := tt.Find("Install")
	if !ok {
		t.Fatal("no install button is shown")
	}
	const leadPadding, gap, menuWidth = 12, 2, 44
	tt.ClickAt(ui.Point{X: label.X + label.W + leadPadding + gap + menuWidth/2, Y: label.Y + label.H/2})
	tt.Frame()
}

func TestInstallAndUseSendsUseAndStays(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")

	availOpenInstallMenu(t, tt)
	if err := tt.Click("Install and use"); err != nil {
		t.Fatalf("Click(%s): %v", "Install and use", err)
	}
	calls := availWaitCalls(t, tt, f)
	if got := calls[0].Body; got != `{"operation":"install","sdk":"go","version":"1.22.0","use":true}` {
		t.Errorf("install and use sent %s", got)
	}
	availStays(t, tt, root)
}

func TestInstallByNameChecksTheNameBeforeItIsSent(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenWay(t, root, tt, "Install by name…")
	availWaitText(t, tt, "Install go by name")
	if !hasText(tt, "Type a full version.") {
		t.Errorf("the dialog does not show the guide of the plugin: %q", tt.Texts())
	}
	// What is refused is said in the words of the desktop, and is not sent: a name with a dash in
	// front, and a path, which vfox would join into the folders that it keeps its versions in.
	const refusal = "A version name has no spaces, / or \\, and does not start with a dash."
	typed := ""
	for _, name := range []string{"-x", "../x", "a/b", "a\\b", ".."} {
		for range []rune(typed) {
			tt.Key(0, ui.KeyBackspace)
		}
		tt.Type(name)
		typed = name
		tt.Key(0, ui.KeyEnter)
		availWaitText(t, tt, refusal)
		if name == "-x" {
			availShot(t, tt, "install-by-name-error")
		}
		if calls := f.recorded(); len(calls) != 0 {
			t.Fatalf("%q was refused and sent: %+v", name, calls)
		}
	}

	for range []rune(typed) {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("1.22.0")
	tt.Key(0, ui.KeyEnter)
	calls := availWaitCalls(t, tt, f)
	if got := calls[0].Body; got != `{"operation":"install","sdk":"go","version":"1.22.0"}` {
		t.Errorf("the name sent %s", got)
	}
}

func TestTheNamesToTryFillTheFieldAndSayWhatTheyMean(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenWay(t, root, tt, "Install by name…")
	availWaitText(t, tt, "Names to try")
	if err := tt.Click("1.22"); err != nil {
		t.Fatalf("Click(the names to try, 1.22): %v", err)
	}
	availWaitText(t, tt, "The 1.22 line.")
	availShot(t, tt, "install-by-name-names")
}

func TestLinkingAnExistingSDKSendsItsFolder(t *testing.T) {
	f := availNewComputer(t)
	profile := availGoProfile()
	profile.Capabilities = &remote.Capabilities{Detect: false}
	f.profiles["go"] = profile
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	// A plugin that cannot find what is installed goes to the folder at once.
	availOpenWay(t, root, tt, "Link one on this computer…")
	availWaitText(t, tt, "Link existing SDK")
	availShot(t, tt, "link-dialog")
	if !hasText(tt, "The folder is on the computer, not on this phone.") {
		t.Errorf("the link dialog does not say where the folder is: %q", tt.Texts())
	}
	tt.Type("17-system")
	if err := tt.Click("SDK directory"); err != nil {
		t.Fatalf("Click(SDK directory): %v", err)
	}
	tt.Type("/opt/go")
	tt.Key(0, ui.KeyEnter)
	calls := availWaitCalls(t, tt, f)
	if got := calls[0].Body; got != `{"operation":"link","sdk":"go","version":"17-system","path":"/opt/go"}` {
		t.Errorf("the link sent %s", got)
	}
}

func TestAFailedListShowsItsErrorAndRetriesWithoutAnotherFailure(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	f.versionsStatus = 500
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenAvailable(t, root, tt)
	availWaitText(t, tt, "Request failed.")
	if !hasText(tt, "The computer failed to answer the request.") {
		t.Errorf("the failure does not say why: %q", tt.Texts())
	}
	availShot(t, tt, "versions-failed")

	f.mu.Lock()
	f.versionsStatus = 0
	f.mu.Unlock()
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("Click(Retry): %v", err)
	}
	availWaitText(t, tt, "3 versions")
}

func TestAVersionListWithNoVersionsSaysThatThePluginListsNone(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "The plugin lists no versions.")
	if hasText(tt, "0 versions") || hasText(tt, "No version matches.") {
		t.Errorf("a list of no version is counted, or said not to match: %q", tt.Texts())
	}
	availShot(t, tt, "versions-empty")
}

func TestTheListShowsTwoHundredVersionsAndAddsFourHundredMore(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	var versions []remote.AvailableVersion
	for i := 0; i < 1000; i++ {
		versions = append(versions, remote.AvailableVersion{Version: fmt.Sprintf("2.%d.0", i)})
	}
	f.versions["go"] = versions
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	// A number is written the way of the language.
	availOpenVersions(t, root, tt, "1,000 versions")
	availShot(t, tt, "versions-long-list")
	if !hasText(tt, "2.199.0") || hasText(tt, "2.200.0") {
		t.Errorf("the first page is not the first 200 versions")
	}
	if !hasText(tt, "Show 800 more") {
		t.Fatalf("the list has no button to show more: %q", tt.Texts())
	}
	// The button is at the end of the list, which the window scrolls to.
	tt.Scroll(ui.Point{X: 240, Y: 500}, 0, 40000)
	tt.Frame()
	if err := tt.Click("Show 800 more"); err != nil {
		t.Fatalf("Click(show more): %v", err)
	}
	availWaitText(t, tt, "Show 400 more")
	if !hasText(tt, "2.599.0") {
		t.Errorf("the second page does not show version 599")
	}
}

func TestAPluginWithoutAProfileHasNoChoiceAndNoFilters(t *testing.T) {
	f := availNewComputer(t)
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")
	for _, unwanted := range []string{"All distributions", "amd64", "arm64"} {
		if hasText(tt, unwanted) {
			t.Errorf("a plugin with no profile shows %q", unwanted)
		}
	}
	if !hasText(tt, "1.22.0") {
		t.Errorf("the versions of a plugin with no profile are not shown: %q", tt.Texts())
	}
	if strings.Contains(strings.Join(tt.Texts(), "\n"), "Distribution") {
		t.Error("a plugin with no profile shows a search choice")
	}
}

// The download page has what the specification names: a row of chips for each facet with its label, a button that clears the
// filters while one is on, the kinds of version (all, tagged, installed), and the install of a version by its name.
func TestTheDownloadPageHasWhatTheSpecNames(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")
	for _, want := range []string{"Architecture", "All", "Tagged", "Installed", "Install by name…"} {
		if !hasText(tt, want) {
			t.Errorf("the page has no %q; the frame shows %q", want, tt.Texts())
		}
	}
	if hasText(tt, "Clear filters") {
		t.Errorf("the page offers to clear filters that are off; the frame shows %q", tt.Texts())
	}
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatalf("Click(%s): %v; the frame shows %q", name, err, tt.Texts())
		}
		settle(tt)
	}
	shown := func(count string, versions ...string) {
		t.Helper()
		availWaitText(t, tt, count)
		for _, version := range []string{"1.22.0", "1.23.0", "1.24.0-rc"} {
			if want := slices.Contains(versions, version); hasText(tt, version) != want {
				t.Errorf("%s is shown = %v, want %v; the frame shows %q", version, !want, want, tt.Texts())
			}
		}
	}
	click("Tagged")
	shown("1 version", "1.23.0")
	click("Installed")
	shown("1 version", "1.23.0")
	click("All")
	shown("3 versions", "1.22.0", "1.23.0", "1.24.0-rc")
	click("arm64")
	shown("2 versions", "1.23.0", "1.24.0-rc")
	click("Clear filters")
	shown("3 versions", "1.22.0", "1.23.0", "1.24.0-rc")
	availShot(t, tt, "download-page-filters")
	click("Install by name…")
	availWaitText(t, tt, "Install go by name")
}

// A version can be installed by name while the list of versions cannot be read, which is when it is needed most.
func TestInstallingByNameIsOfferedWhileTheListFails(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.inventory = availGoInventory()
	f.versionsStatus = 500
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenAvailable(t, root, tt)
	availWaitText(t, tt, "Request failed.")
	if err := tt.Click("Install by name…"); err != nil {
		t.Fatalf("Click(Install by name…): %v; the frame shows %q", err, tt.Texts())
	}
	settle(tt)
	availWaitText(t, tt, "Install go by name")
}

// A name can be installed as a copy under a name of its own, in a part that is folded away until it is wanted.
func TestInstallingByNameCanMakeACopy(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenWay(t, root, tt, "Install by name…")
	availWaitText(t, tt, "Install go by name")
	if hasText(tt, "Name of the copy") {
		t.Errorf("the dialog shows the name of a copy before it is asked for; the frame shows %q", tt.Texts())
	}
	tt.Type("1.22.0")
	if err := tt.Click("Install as a copy…"); err != nil {
		t.Fatalf("Click(Install as a copy…): %v", err)
	}
	settle(tt)
	availWaitText(t, tt, "Name of the copy")
	install := func() {
		t.Helper()
		if err := tt.Click("Install"); err != nil {
			t.Fatalf("Click(Install): %v", err)
		}
		settle(tt)
	}
	install()
	availWaitText(t, tt, "Type a name for the copy.")
	press(t, root, tt, "", "Install as a copy…")
	settle(tt)
	press(t, root, tt, "", "Install as a copy…")
	settle(tt)
	fill := func(text string) {
		t.Helper()
		for _, n := range nodes(root, tt) {
			if n.Role == kit.RoleTextField && n.Name == "Name of the copy" {
				fillNode(t, tt, n, text, false)
				settle(tt)
				return
			}
		}
		t.Fatalf("no field of the name; the frame shows %q", tt.Texts())
	}
	fill("12")
	availWaitText(t, tt, "12 is only a version number: add letters, such as 12-copy.")
	install()
	if calls := f.recorded(); len(calls) != 0 {
		t.Fatalf("a name that cannot be was sent: %+v", calls)
	}
	fill("tools")
	install()
	calls := availWaitCalls(t, tt, f)
	if got, want := calls[0].Body, `{"operation":"install","sdk":"go","version":"1.22.0","as":"tools"}`; got != want {
		t.Errorf("the dialog sent %s, want %s", got, want)
	}
}

// The versions of the choice before go as soon as another one is picked, before the computer answers.
func TestTheListOfTheChoiceBeforeGoesAtOnce(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")
	if err := tt.Click("All distributions"); err != nil {
		t.Fatalf("Click(the choice in use): %v", err)
	}
	availWaitText(t, tt, "Distribution")
	release := f.holdReads(t)
	if err := tt.Click("LTS only"); err != nil {
		t.Fatalf("Click(LTS only): %v", err)
	}
	settle(tt)
	if hasText(tt, "3 versions") || hasText(tt, "1.22.0") {
		t.Errorf("the list of the choice before is still shown; the frame shows %q", tt.Texts())
	}
	if !hasText(tt, "LTS only") {
		t.Errorf("the button does not name the choice made; the frame shows %q", tt.Texts())
	}
	release()
	availWaitText(t, tt, "3 versions")
}

// A version that projects miss says which needs it among the versions to download.
func TestAVersionThatAProjectMissesSaysWhichNeedsIt(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Versions["go"] = []remote.AvailableVersion{{Version: "1.23.0"}, {Version: "1.22.0"}, {Version: "1.20.0"}}
	fake.Projects = &remote.Projects{Projects: []remote.Project{
		{Path: "/work/app", Name: "app", File: true, Missing: 1, Tools: []remote.ProjectTool{{Sdk: "go", Required: "1.23.0", Plugin: true}}},
		// One that has what it asks for needs nothing.
		{Path: "/work/web", Name: "web", File: true, Tools: []remote.ProjectTool{{Sdk: "go", Required: "1.22.0", Current: "1.22.0", Plugin: true}}},
	}}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
	sdkSettle(tt)
	sdkWaitText(t, tt, "1.20.0")
	sdkWaitText(t, tt, "app needs it")
	if sdkHasText(tt, "web needs it") {
		t.Errorf("a project that misses nothing needs a version; the frame shows %q", tt.Texts())
	}
	sdkShot(t, tt, "download-needed")
}
