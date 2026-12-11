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
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// progressNode is the widget of the frame that match finds, or fails the test.
func progressNode(t *testing.T, root *Root, tt *ui.Tester, what string, match func(n *kit.Node) bool) *kit.Node {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if match(n) {
			return n
		}
	}
	t.Fatalf("no %s; the frame shows %q", what, tt.Texts())
	return nil
}

// A task that reports its progress changes what shows of it in place, ten times a
// second as it may: the field that the person types in keeps the focus and its text,
// the row under the pointer stays the row it was, and the label of the progress is the
// label it was, with other words.
func TestProgressLeavesWhatThePersonDoesAlone(t *testing.T) {
	fake := newSDKFake(t)
	fake.Inventory = sdkInventoryFixture()
	progress := 0.5
	running := remote.Task{
		ID: 4, Operation: remote.OperationInstall, Sdk: "go", Version: "1.24", Status: remote.TaskRunning,
		Progress: &progress, Log: []string{},
	}
	fake.Tasks = []remote.Task{running}
	root := sdkRoot(t, fake)
	root.App().SelectTab(app.TabToolchain)
	tt := newTester(t, root, 480, 900)
	// Typed text goes to the window that has the keyboard.
	tt.SetFocused(true)
	sdkWaitText(t, tt, "2 versions")
	sdkWaitText(t, tt, taskStateText(running))
	sdkSettle(tt)

	hint := i18n.Text("phoneSearchSdks")
	if err := tt.Click(hint); err != nil {
		t.Fatalf("Click(the search): %v", err)
	}
	tt.Type("ja")
	sdkSettle(tt)
	field := progressNode(t, root, tt, "search", func(n *kit.Node) bool { return n.Role == kit.RoleTextField && n.Name == hint })
	row := progressNode(t, root, tt, "row of java", func(n *kit.Node) bool {
		return n.Role == kit.RoleListItem && strings.HasPrefix(n.Name, "java") && n.Visible()
	})
	tt.MoveTo(ui.Point{X: row.Rect.X + row.Rect.W/2, Y: row.Rect.Y + row.Rect.H/2})
	label := progressNode(t, root, tt, "progress", func(n *kit.Node) bool {
		return n.Role == kit.RoleText && n.Text == taskStateText(running)
	})

	for _, step := range []float64{0.6, 0.7, 0.8} {
		fake.mu.Lock()
		fake.Tasks[0].Progress = &step
		now := fake.Tasks[0]
		fake.mu.Unlock()
		root.Service().Refresh()
		sdkWaitText(t, tt, taskStateText(now))
		if active, _ := tt.TextInputActive(); !active || !tt.Focused(hint) {
			t.Fatalf("at %.0f %%, the search lost the focus", step*100)
		}
		after := progressNode(t, root, tt, "search", func(n *kit.Node) bool { return n.Role == kit.RoleTextField && n.Name == hint })
		if after.El != field.El || after.Text != "ja" {
			t.Errorf("at %.0f %%, the search was made anew (%v) or holds %q", step*100, after.El != field.El, after.Text)
		}
		if again := progressNode(t, root, tt, "row of java", func(n *kit.Node) bool {
			return n.Role == kit.RoleListItem && strings.HasPrefix(n.Name, "java") && n.Visible()
		}); again.El != row.El {
			t.Errorf("at %.0f %%, the row under the pointer was made anew", step*100)
		}
		if shown := progressNode(t, root, tt, "progress", func(n *kit.Node) bool {
			return n.Role == kit.RoleText && n.Text == taskStateText(now)
		}); shown.El != label.El {
			t.Errorf("at %.0f %%, the label of the progress was made anew", step*100)
		}
	}
	// The person goes on typing where they were.
	tt.Type("va")
	sdkSettle(tt)
	if got := progressNode(t, root, tt, "search", func(n *kit.Node) bool {
		return n.Role == kit.RoleTextField && n.Name == hint
	}).Text; got != "java" {
		t.Errorf("the search holds %q after the progress, want java", got)
	}
}
