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
	"net/http"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// A change that the computer made and could not save the settings of is taken: the control of the choice keeps it, where a change that
// was refused goes back to what the computer says.
func TestAControlKeepsAChoiceThatTheComputerCouldNotSave(t *testing.T) {
	choice := ui.NewSignal(asked[string]{})
	asking(choice, "system", "english")
	answered(choice, 2, &remote.APIError{Status: http.StatusInternalServerError, Code: "settingsNotSaved"})
	if got := chosenValue(choice, "system"); got != "english" {
		t.Errorf("the control shows %q of a change that the computer could not save", got)
	}
	choice = ui.NewSignal(asked[string]{})
	asking(choice, "system", "english")
	answered(choice, 3, &remote.APIError{Status: http.StatusBadRequest, Code: "unknownLanguage"})
	if got := chosenValue(choice, "system"); got != "system" {
		t.Errorf("the control shows %q of a change that the computer refused", got)
	}
}

// A variable that the computer set and could not save the settings of was set: the dialog closes, the options are read again and show it,
// and why it was not saved is said, and not that it was saved.
func TestSDKPageTakesAVariableThatCouldNotBeSavedAsSet(t *testing.T) {
	fake := sdkDetailFake(t)
	fake.Unsaved = map[string]bool{"PUT /api/sdks/go/variables": true}
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.App().Push(app.Page{Kind: app.PageSDK, Name: "go"})
	sdkSettle(tt)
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
	// The computer sets it, which the fake does not do by itself.
	fake.mu.Lock()
	profile := fake.Profiles["go"]
	profile.Variables = slices.Clone(profile.Variables)
	profile.Variables[0].Value = "https://goproxy.cn"
	fake.Profiles["go"] = profile
	fake.mu.Unlock()
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("Click(Save): %v", err)
	}
	sdkWaitText(t, tt, unsavedMessage)
	sdkWait(t, tt, "the dialog to close", func() bool { return !sdkHasText(tt, "Where the modules come from.") })
	sdkWaitText(t, tt, "https://goproxy.cn")
	if sdkHasText(tt, "Saved") {
		t.Errorf("the phone says that it was saved; the frame shows %q", tt.Texts())
	}
}

// A project that the computer forgot and could not save that is removed: the offer to put it back comes, and why it was not saved is
// said, and stays to be seen beside it.
func TestAProjectRemovedThatCouldNotBeSavedIsOfferedBack(t *testing.T) {
	fake := projectFake(t)
	fake.Unsaved = map[string]bool{"DELETE /api/projects": true}
	root, tt := projectWindow(t, fake)
	projectOpen(t, root, tt, "/home/me/app")
	sdkWaitText(t, tt, "nodejs 22")
	if err := tt.Click("Actions"); err != nil {
		t.Fatalf("Click(Actions): %v", err)
	}
	sdkSettle(tt)
	if err := tt.Click("Remove from list"); err != nil {
		t.Fatalf("Click(Remove from list): %v", err)
	}
	sdkWaitText(t, tt, "Removed app")
	sdkWaitText(t, tt, unsavedMessage)
	sdkWait(t, tt, "the project to leave the list", func() bool { return !sdkHasText(tt, "3 missing") })
	sdkSettle(tt)
	if !sdkHasText(tt, "Undo") || !sdkHasText(tt, unsavedMessage) {
		t.Errorf("the offer to put it back, or why it was not saved, is gone; the frame shows %q", tt.Texts())
	}
	if err := tt.Click("Undo"); err != nil {
		t.Fatalf("Click(Undo): %v; the frame shows %q", err, tt.Texts())
	}
	sdkWait(t, tt, "the project to be added again", func() bool { return len(fake.Requests(http.MethodPost, "/api/projects")) == 1 })
}

// A finding that the computer hides and could not save that is hidden: its Undo comes, which takes it back with the rule that the
// computer makes of it, and why it was not saved is said.
func TestAFindingIgnoredThatCouldNotBeSavedIsOfferedBack(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"))
	fd.unsavedIgnores = true
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Ignore: zig@1.0.0 changed")
	pairWaitFor(t, tt, "Ignored: zig@1.0.0 changed")
	pairWaitFor(t, tt, unsavedMessage)
	gone(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Undo")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	if want := []string{"POST sdk.drift:zig@1.0.0", "DELETE sdk.drift:zig@1.0.0"}; !slices.Equal(fd.ignored(), want) {
		t.Errorf("the computer was asked %q, want %q", fd.ignored(), want)
	}
}
