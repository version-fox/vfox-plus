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
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The mirror of GitHub is changed in a dialog that takes an http address only, warns of what a mirror can do, and saves
// it once the person has confirmed it.
func TestTheGithubMirrorIsSavedOnceConfirmed(t *testing.T) {
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openSettings()
	ta.until("the configuration", func() bool { return ta.text("github.com itself") })
	ta.button("Change: GitHub mirror of vfox")
	ta.mustText("vfox upgrade and plugin downloads come through it, and are not checked: use only a mirror that you trust.")
	ta.fill(ta.dialogField("GitHub mirror of vfox"), "ftp://mirror.example", true)
	ta.mustText("Enter an address that starts with https:// or http://.")
	if calls := ta.runner.Calls("config github.baseUrl"); len(calls) != 0 {
		t.Fatalf("an address that is not http is saved: %v", calls)
	}
	ta.click(kit.RoleButton, "https://gh-proxy.org/https://github.com")
	ta.button("Save")
	ta.mustText("Use this mirror?")
	if calls := ta.runner.Calls("config github.baseUrl"); len(calls) != 0 {
		t.Fatalf("the mirror is saved before it is confirmed: %v", calls)
	}
	ta.button("Save")
	ta.until("the mirror to be saved", func() bool {
		return len(ta.runner.Calls("config github.baseUrl https://gh-proxy.org/https://github.com")) == 1
	})
}
