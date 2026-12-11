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

package ui

import (
	"slices"
	"strings"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// A finding is ignored from its row, without a question, and Undo brings it back; what is ignored is counted under the
// list, and taken back from there. A finding that is ignored is not listed as resolved: nothing was put right.
func TestAFindingIsIgnoredFromItsRowAndTakenBack(t *testing.T) {
	ta := systemApp(t, testsupport.SystemRunner())
	ta.until("the report", func() bool { return ta.text("java@11-system lost its folder") })
	ta.button("Ignore: java@11-system lost its folder")
	if ta.text("java@11-system lost its folder") {
		t.Errorf("the finding stays once ignored: %q", ta.texts())
	}
	ta.mustText("Ignored: java@11-system lost its folder")
	ta.mustText("1 ignored finding")
	if rules := ta.app.model().IgnoreRules(); len(rules) != 1 {
		t.Errorf("the rules are %v", rules)
	}
	ta.button("Undo")
	ta.until("the finding to be back", func() bool { return ta.text("java@11-system lost its folder") })
	if ta.text("1 ignored finding") {
		t.Errorf("nothing is ignored once it was taken back: %q", ta.texts())
	}

	ta.button("Ignore: java@11-system lost its folder")
	ta.button("1 ignored finding")
	ta.button("Stop ignoring: java@11-system lost its folder")
	ta.until("the finding to be back", func() bool { return ta.text("java@11-system lost its folder") })
	ta.mustText("Shown again: java@11-system lost its folder")
	if ta.text("Ignored: java@11-system lost its folder") {
		t.Errorf("the snack bar of ignoring stays once it was taken back: %q", ta.texts())
	}
	if rules := ta.app.model().IgnoreRules(); len(rules) != 0 {
		t.Errorf("the rules stay: %v", rules)
	}

	// The page of the notices lists no finding as resolved because it was ignored.
	ta.button("Ignore: java@11-system lost its folder")
	ta.app.showNotices()
	ta.settle()
	ta.noticesRead()
	for _, n := range ta.app.model().Notices.Snapshot().Notices {
		if n.Finding != nil && n.State == notice.StateResolved && strings.Contains(n.Finding.Message, "11-system") &&
			slices.ContainsFunc(ta.app.mirror.env(ta.app.model()).notices.Peek().Snapshot.Notices, func(m notice.Notice) bool { return m.ID == n.ID }) {
			t.Errorf("the ignored finding is listed as resolved: %+v", n)
		}
	}
	ta.mustText("1 ignored finding")
}

// The details of a finding ignore it too.
func TestAFindingIsIgnoredFromItsDetails(t *testing.T) {
	ta := systemApp(t, testsupport.SystemRunner())
	ta.until("the report", func() bool { return ta.text("java@11-system lost its folder") })
	ta.item("flutter@system changed")
	ta.button("Ignore")
	ta.settle()
	if ta.text("flutter@system changed") {
		t.Errorf("the finding stays once ignored: %q", ta.texts())
	}
	ta.mustText("Ignored: flutter@system changed")
	if _, ok := ta.find(kit.RoleButton, "1 ignored finding"); !ok {
		t.Errorf("nothing counts what is ignored: %q", ta.texts())
	}
}

// What vfox itself ignores (diagnostics.ignore) is listed as ignored, and is not taken back here.
func TestWhatVfoxIgnoresIsNotTakenBackHere(t *testing.T) {
	report := `{"ok":true,"findings":[{"id":"sdk.drift","severity":"warn","sdk":"flutter","version":"3.47.7-x64",` +
		`"message":"flutter@3.47.7-x64 has changed since vfox installed it (head: a -> b).","ignored":true}]}`
	runner := testsupport.FixtureRunner().On("doctor --json", core.ProcessOutput{Stdout: report})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.until("what is ignored", func() bool { return ta.text("1 ignored finding") })
	ta.button("1 ignored finding")
	ta.mustContain("Set in config.yaml.")
	if _, ok := ta.find(kit.RoleButton, "Stop ignoring: flutter@3.47.7-x64 changed"); ok {
		t.Errorf("what vfox ignores is taken back here: %q", ta.texts())
	}
}
