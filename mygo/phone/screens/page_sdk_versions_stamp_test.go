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

// The tag Global of the version in use is stamped on where the version becomes the one in use while its row is there, and only then, as the
// desktop does it (installedVersionRow in ui/detail.go): a row that is made with the mark has it at its own size from the first frame,
// whenever the row is made. "Show more" lists rows long after the page arrived, a tab that comes back makes them anew, and a second line that
// comes to a row makes the parts of the row again, the mark with them.

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// sdkUseVersion is what the computer says where version of go becomes the one in use, which the phone reads at its next refresh.
func sdkUseVersion(fake *sdkFake, root *Root, version string) {
	fake.mu.Lock()
	fake.Inventory.Installed.Value[0].Current = version
	fake.mu.Unlock()
	root.Service().Refresh()
}

// sdkOpenVersions shows the page of go and lets its arrival end: the rows are there, in their places, and a row that is made after this
// is not one that comes in with the page.
func sdkOpenVersions(t *testing.T, root *Root) *ui.Tester {
	t.Helper()
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkWaitText(t, tt, "Global")
	sdkSettle(tt)
	return tt
}

// The versions that "show more" adds are made when it is pressed, and the one among them that is in use (the first of them, which comes in
// where the button was) has its mark as it is: the version did not become the one in use as the row was made.
func TestTheMarkOfTheVersionInUseIsNotStampedOnWhereShowMoreListsItOnThePhone(t *testing.T) {
	fake := sdkDetailFake(t)
	var versions []string
	for i := range 60 {
		versions = append(versions, fmt.Sprintf("2.%d.0", i))
	}
	fake.Inventory.Installed.Value[0] = remote.InstalledSdk{Name: "go", Versions: versions, Current: "2.50.0", HasCurrent: true}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkWaitText(t, tt, "2.0.0")
	sdkSettle(tt)
	// The header says which version is in use, so that the row of it is told by its mark: no row has it before "show more" lists the row.
	if sdkHasText(tt, "Global") || !sdkHasText(tt, "Show 10 more") {
		t.Fatalf("the first page is not the first %d versions, with the button for the rest: %q", sdkPageSize, tt.Texts())
	}
	sdkClickScrolled(t, tt, "Show 10 more")
	requireNotStamped(t, tagSizes(t, root, tt, "2.50.0", "Global"))
}

// A row that gets a second line after the page arrived (the computer says that its version is a link, as it says what the profile of the
// plugin holds of it) is made again in its parts, the mark with them, and the mark is the same as it was: it is not stamped on once more.
func TestTheMarkOfTheVersionInUseIsNotStampedOnWhereASecondLineComesToItsRowOnThePhone(t *testing.T) {
	fake := sdkDetailFake(t)
	// The profile says of 1.22.0 only, so that 1.21.0, which is in use, has no second line.
	fake.Inventory.Installed.Value[0].Current = "1.21.0"
	root := sdkRoot(t, fake)
	tt := sdkOpenVersions(t, root)
	fake.mu.Lock()
	fake.Inventory.Installed.Value[0].Marks = map[string]remote.VersionMarks{"1.21.0": {LinkedTo: "/opt/go1.21"}}
	fake.mu.Unlock()
	root.Service().Refresh()
	sdkWaitText(t, tt, "/opt/go1.21")
	requireNotStamped(t, tagSizes(t, root, tt, "1.21.0", "Global"))
}

// The versions come back as the tab of the versions does, made anew, and the mark that the one in use comes with is in its place.
func TestTheMarkOfTheVersionInUseIsNotStampedOnWhereTheTabOfTheVersionsComesBackOnThePhone(t *testing.T) {
	root := sdkRoot(t, sdkDetailFake(t))
	tt := sdkOpenVersions(t, root)
	if err := tt.Click("Options"); err != nil {
		t.Fatalf("Click(Options): %v", err)
	}
	sdkWait(t, tt, "the tab of the options does not take the place of the versions", func() bool { return !sdkHasText(tt, "Global") })
	sdkSettle(tt)
	if err := tt.Click("Versions (2)"); err != nil {
		t.Fatalf("Click(Versions (2)): %v", err)
	}
	requireNotStamped(t, tagSizes(t, root, tt, "1.22.0", "Global"))
}

// The version that becomes the one in use while its row is there gets the mark stamped on.
func TestTheMarkOfTheVersionInUseIsStampedOnWhereTheVersionBecomesItWhileItsRowIsThereOnThePhone(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkOpenVersions(t, root)
	sdkUseVersion(fake, root, "1.21.0")
	requireStamped(t, tagSizes(t, root, tt, "1.21.0", "Global"))
}

// A version that had the mark, lost it to another and has it back is a version that becomes the one in use while its row is there: the
// mark is stamped on again, though the row was made with it.
func TestTheMarkOfTheVersionInUseIsStampedOnAgainWhereTheVersionGetsItBackOnThePhone(t *testing.T) {
	fake := sdkDetailFake(t)
	root := sdkRoot(t, fake)
	tt := sdkOpenVersions(t, root)
	sdkUseVersion(fake, root, "1.21.0")
	sdkWait(t, tt, "the version that was in use keeps its mark", func() bool {
		_, has := rowTag(root, tt, "1.22.0", "Global")
		return !has
	})
	sdkSettle(tt)
	sdkUseVersion(fake, root, "1.22.0")
	requireStamped(t, tagSizes(t, root, tt, "1.22.0", "Global"))
}
