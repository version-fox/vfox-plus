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

	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// A finding is ignored from the row of its notice or from its details, at once, and offered back; what is ignored is listed,
// folded, on the page of the notices, with the way to take it back, and its notice is not said to have been put right.
func TestAFindingIsIgnoredAndOfferedBack(t *testing.T) {
	fd := newPairDesktop(t)
	fd.doctor = reportOf(t, drifted("zig", "error"), drifted("deno", "warn"))
	root, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Ignore: zig@1.0.0 changed")
	pairWaitFor(t, tt, "Ignored: zig@1.0.0 changed")
	gone(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Undo")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	if want := []string{"POST sdk.drift:zig@1.0.0", "DELETE sdk.drift:zig@1.0.0"}; !slices.Equal(fd.ignored(), want) {
		t.Errorf("the computer was asked %q, want %q", fd.ignored(), want)
	}

	// From the details of a finding.
	envClick(t, tt, "deno@1.0.0 changed")
	pairWaitFor(t, tt, "Close")
	press(t, root, tt, "", "Ignore")
	gone(t, tt, "deno@1.0.0 changed")

	// The page of the notices lists it, folded, apart from what was put right.
	root.App().Push(app.Page{Kind: app.PageNotices})
	settle(tt)
	pairWaitFor(t, tt, "1 ignored finding")
	if hasText(tt, "deno@1.0.0 changed") || hasText(tt, "Resolved · 1") {
		t.Errorf("an ignored finding is shown outside its fold; the frame shows %q", tt.Texts())
	}
	envClick(t, tt, "1 ignored finding")
	pairWaitFor(t, tt, "deno@1.0.0 changed")
	pairSavePicture(t, tt, "notices-ignored")
	if !hasText(tt, "Undo") {
		t.Fatalf("the offer to undo is gone before the ignoring is taken back; the frame shows %q", tt.Texts())
	}
	envClick(t, tt, "Stop ignoring: deno@1.0.0 changed")
	gone(t, tt, "1 ignored finding")
	// The offer to undo the ignoring goes with it, as there is nothing left to take back.
	pairWaitFor(t, tt, "Shown again: deno@1.0.0 changed")
	if hasText(tt, "Undo") {
		t.Errorf("the offer to undo the ignoring stays; the frame shows %q", tt.Texts())
	}
	pairWaitFor(t, tt, "deno@1.0.0 changed")
	if want := "DELETE sdk.drift:deno@1.0.0"; !slices.Contains(fd.ignored(), want) {
		t.Errorf("the computer was asked %q, want %q among them", fd.ignored(), want)
	}
}

// With nothing else to say, the page of the notices still lists what is ignored.
func TestThePageOfTheNoticesListsWhatIsIgnoredWhenThereIsNothingElse(t *testing.T) {
	fd := newPairDesktop(t)
	one := drifted("zig", "error")
	one.Ignored, one.Rule = true, "sdk.drift:zig@1.0.0"
	other := drifted("deno", "warn")
	other.Ignored = true // What vfox itself ignores is not the application's to take back.
	fd.doctor = reportOf(t, one, other)
	root, tt := noticesPaired(t, fd)
	root.App().Push(app.Page{Kind: app.PageNotices})
	settle(tt)
	pairWaitFor(t, tt, "2 ignored findings")
	envClick(t, tt, "2 ignored findings")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	if !hasText(tt, "deno@1.0.0 changed") {
		t.Errorf("what vfox ignores is not listed; the frame shows %q", tt.Texts())
	}
	if buttons(root, tt, "Stop ignoring: zig@1.0.0 changed") != 1 || buttons(root, tt, "Stop ignoring: deno@1.0.0 changed") != 0 {
		t.Errorf("the rows offer to stop ignoring what they should not; the frame shows %q", tt.Texts())
	}
}

// A computer with an older vfox+ has no route to ignore a finding, so that none is offered to be ignored.
func TestAnOlderComputerIsOfferedNoIgnoring(t *testing.T) {
	fd := newPairDesktop(t)
	fd.inventory = strings.Replace(pairTestInventory, `,"ignoreFindings","moveStorage"`, "", 1)
	fd.doctor = reportOf(t, drifted("zig", "error"))
	root, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	settle(tt)
	if n := buttons(root, tt, "Ignore: zig@1.0.0 changed"); n != 0 {
		t.Errorf("%d buttons ignore a finding that the computer cannot ignore", n)
	}
	envClick(t, tt, "zig@1.0.0 changed")
	pairWaitFor(t, tt, "Close")
	settle(tt)
	if n := buttons(root, tt, "Ignore"); n != 0 {
		t.Errorf("the details offer to ignore it; the frame shows %q", tt.Texts())
	}
}

// The overview lists what is ignored under the notices that are new, folded, as the page of the notices does.
func TestTheOverviewListsWhatIsIgnored(t *testing.T) {
	fd := newPairDesktop(t)
	one := drifted("zig", "error")
	one.Ignored, one.Rule = true, "sdk.drift:zig@1.0.0"
	fd.doctor = reportOf(t, one, drifted("deno", "warn"))
	_, tt := noticesPaired(t, fd)
	pairWaitFor(t, tt, "deno@1.0.0 changed")
	pairWaitFor(t, tt, "1 ignored finding")
	envClick(t, tt, "1 ignored finding")
	pairWaitFor(t, tt, "zig@1.0.0 changed")
	envClick(t, tt, "Stop ignoring: zig@1.0.0 changed")
	gone(t, tt, "1 ignored finding")
	if want := []string{"DELETE sdk.drift:zig@1.0.0"}; !slices.Equal(fd.ignored(), want) {
		t.Errorf("the computer was asked %q, want %q", fd.ignored(), want)
	}
}

// What vfox itself ignores says that it is set in the configuration of vfox, which the application does not change.
func TestWhatVfoxIgnoresIsSaidToBeSetInItsConfiguration(t *testing.T) {
	fd := newPairDesktop(t)
	one := drifted("deno", "warn")
	one.Ignored = true
	fd.doctor = reportOf(t, one)
	root, tt := noticesPaired(t, fd)
	root.App().Push(app.Page{Kind: app.PageNotices})
	settle(tt)
	pairWaitFor(t, tt, "1 ignored finding")
	envClick(t, tt, "1 ignored finding")
	pairWaitFor(t, tt, "deno@1.0.0 changed")
	if !tt.HasText("Set in config.yaml.") {
		t.Errorf("the finding does not say that it is set in config.yaml; the frame shows %q", tt.Texts())
	}
}

// The version that a finding says is half installed, or changed, is not installed a second time while a task installs it: the
// button of its notice, and that of its details, wait for the task.
func TestAFindingIsNotInstalledASecondTimeWhileItIsInstalled(t *testing.T) {
	for name, tc := range map[string]struct{ finding, title, button string }{
		"an interrupted installation": {finding: vfox.FindingInstallInterrupted, title: "zig@1.0.0 is half installed", button: "Install"},
		"a version that changed":      {finding: vfox.FindingDrift, title: "zig@1.0.0 changed", button: "Reinstall"},
	} {
		t.Run(name, func(t *testing.T) {
			fd := newPairDesktop(t)
			one := drifted("zig", "error")
			one.ID = tc.finding
			fd.doctor = reportOf(t, one)
			fd.taskList = `[{"id":3,"operation":"installUse","sdk":"zig","version":"1.0.0","status":"running","log":[]}]`
			root, tt := noticesPaired(t, fd)
			// usable is how many buttons of the name can be pressed.
			usable := func() int {
				count := 0
				for _, n := range nodes(root, tt) {
					if n.Role == kit.RoleButton && n.Name == tc.button && n.Visible() && n.Enabled {
						count++
					}
				}
				return count
			}
			pairWaitFor(t, tt, tc.title)
			pairWaitFor(t, tt, "Install and use zig@1.0.0")
			if got := usable(); got != 0 {
				t.Errorf("the notice offers to install what is installed; the frame shows %q", tt.Texts())
			}
			envClick(t, tt, tc.title)
			pairWaitFor(t, tt, "Close")
			settle(tt)
			if got := usable(); got != 0 {
				t.Errorf("the details offer to install what is installed; the frame shows %q", tt.Texts())
			}
		})
	}
}
