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

// The check of a version that is listed as installed is stamped on where the progress of its installation was, and only then
// (docs/en/dev/design-system.md): within pages.CheckWindow of the end of the work, as the desktop does it. A row that is made at any
// other time, as the filters, a search and "show more" make rows, has its check as it is, at its own size from the first frame.

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// tagSizes is the width of the tag called label in the row of the version, in each of thirty frames from the one that shows it. A tag that is
// stamped on starts from half of its width and goes a little past it on its spring (pages.Stamp); one that is not is as wide in the first
// frame as in the last.
func tagSizes(t *testing.T, root *Root, tt *ui.Tester, row, label string) []float32 {
	t.Helper()
	const frames = 30
	var (
		sizes []float32
		tag   ui.Element
		have  bool
	)
	for i := 0; i < 600 && len(sizes) < frames; i++ {
		if !have {
			if tag, have = rowTag(root, tt, row, label); !have {
				time.Sleep(time.Millisecond)
				continue
			}
		}
		sizes = append(sizes, tag.Bounds().W)
		tt.Frame()
	}
	if len(sizes) < frames {
		t.Fatalf("the row of %s shows no tag %q: %.1f; the frame shows %q", row, label, sizes, tt.Texts())
	}
	return sizes
}

// requireNotStamped fails where the tag was not at its own size in every frame.
func requireNotStamped(t *testing.T, sizes []float32) {
	t.Helper()
	if low, high := slices.Min(sizes), slices.Max(sizes); high-low > 0.05 {
		t.Errorf("the tag goes from %.1f to %.1f dp wide, as one that is stamped on does: %.1f", low, high, sizes)
	}
}

// requireStamped fails where the tag did not start from about half of its width and go a little past its own.
func requireStamped(t *testing.T, sizes []float32) {
	t.Helper()
	last := sizes[len(sizes)-1]
	if sizes[0] > last*0.8 {
		t.Errorf("the tag starts %.1f dp wide, want about %.1f: %.1f", sizes[0], last*0.5, sizes)
	}
	if most := slices.Max(sizes); most <= last+0.1 || most > last*1.25 {
		t.Errorf("the tag goes to %.1f dp, which is not the little past %.1f that a stamp gives: %.1f", most, last, sizes)
	}
}

// A filter that leaves the installed version out takes its row away, and the filter that is taken off lists it again: the row is made
// anew, and the check that it has is not the end of any work that was just done.
func TestTheCheckOfAnInstalledVersionIsNotStampedOnWhereAFilterListsItAgain(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	f.versions["go"] = availGoVersions()
	f.inventory = availGoInventory()
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "3 versions")
	// The version 1.23.0 is installed and has the architecture arm64 only, so that the filter amd64 leaves it out.
	if err := tt.Click("amd64"); err != nil {
		t.Fatalf("Click(amd64): %v", err)
	}
	availWaitText(t, tt, "2 versions")
	settle(tt)
	if hasText(tt, "1.23.0") {
		t.Fatalf("the filter amd64 lists the version that has arm64 only: %q", tt.Texts())
	}
	if err := tt.Click("amd64"); err != nil {
		t.Fatalf("Click(amd64) again: %v", err)
	}
	availWaitText(t, tt, "3 versions")
	requireNotStamped(t, tagSizes(t, root, tt, "1.23.0", "Installed"))
}

// The versions that "show more" adds are made when it is pressed, and an installed one among them (the first of them, which comes in
// where the button was) has its check as it is.
func TestTheCheckOfAnInstalledVersionIsNotStampedOnWhereShowMoreListsIt(t *testing.T) {
	f := availNewComputer(t)
	f.profiles["go"] = availGoProfile()
	var versions []remote.AvailableVersion
	for i := range 300 {
		versions = append(versions, remote.AvailableVersion{Version: fmt.Sprintf("2.%d.0", i)})
	}
	f.versions["go"] = versions
	f.inventory = availGoInventory()
	f.inventory.Installed.Value[0].Versions = []string{"2.200.0"}
	f.inventory.Installed.Value[0].Current, f.inventory.Installed.Value[0].HasCurrent = "", false
	root := availRoot(t, f)
	tt := newTester(t, root, 480, 900)
	availOpenVersions(t, root, tt, "300 versions")
	if hasText(tt, "2.200.0") || !hasText(tt, "Show 100 more") {
		t.Fatalf("the first page is not the first 200 versions, with the button for the rest: %q", tt.Texts())
	}
	// The button is at the end of the list, which the window scrolls to.
	tt.Scroll(ui.Point{X: 240, Y: 500}, 0, 40000)
	tt.Frame()
	if err := tt.Click("Show 100 more"); err != nil {
		t.Fatalf("Click(show more): %v", err)
	}
	availWaitText(t, tt, "2.200.0")
	requireNotStamped(t, tagSizes(t, root, tt, "2.200.0", "Installed"))
}

// The check of a version is stamped on where its work ended a moment before, and not where the version is listed as installed long
// after: the list is read again at some time, and a check that comes then is not the end of that work.
func TestTheCheckOfAVersionIsNotStampedOnAfterTheWindowOfItsWork(t *testing.T) {
	fake := downloadFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
	sdkWaitText(t, tt, "1.26.0")
	sdkSettle(tt)
	if err := tt.Click("Install"); err != nil {
		t.Fatalf("Click(Install): %v", err)
	}
	sdkWait(t, tt, "the row does not show the progress", func() bool { _, ok := tt.Find("Cancel"); return ok })
	// The work ends, and the version is not listed as installed: the buttons are back.
	fake.mu.Lock()
	fake.Tasks[0].Status = remote.TaskSucceeded
	fake.mu.Unlock()
	root.Service().Refresh()
	sdkWait(t, tt, "the progress does not end", func() bool { _, ok := tt.Find("Cancel"); return !ok })
	// The computer lists the version as installed after the window of the work.
	tt.Advance(pages.CheckWindow + time.Second)
	fake.mu.Lock()
	fake.Inventory.Installed.Value[0].Versions = append(fake.Inventory.Installed.Value[0].Versions, "1.26.0")
	fake.mu.Unlock()
	root.Service().Refresh()
	requireNotStamped(t, tagSizes(t, root, tt, "1.26.0", "Installed"))
}

// The version that is listed as installed while its task still runs has its check stamped on as it comes: the work is not over, and the
// check is its result.
func TestTheCheckOfAVersionThatIsListedWhileItsWorkRunsIsStampedOn(t *testing.T) {
	fake := downloadFake(t)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageDownload, Name: "go"})
	sdkWaitText(t, tt, "1.26.0")
	sdkSettle(tt)
	if err := tt.Click("Install"); err != nil {
		t.Fatalf("Click(Install): %v", err)
	}
	sdkWait(t, tt, "the row does not show the progress", func() bool { _, ok := tt.Find("Cancel"); return ok })
	fake.mu.Lock()
	fake.Inventory.Installed.Value[0].Versions = append(fake.Inventory.Installed.Value[0].Versions, "1.26.0")
	fake.mu.Unlock()
	root.Service().Refresh()
	requireStamped(t, tagSizes(t, root, tt, "1.26.0", "Installed"))
}
