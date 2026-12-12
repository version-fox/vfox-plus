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

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// A version that the global settings ask for and that is not installed is said by its notice, by the list of the plugins and
// by the page of the plugin, and each of them installs it, or leads to where it is installed.
func TestAMissingGlobalVersionIsSaidAndInstalled(t *testing.T) {
	missingFake := func(t *testing.T) *sdkFake {
		fake := sdkDetailFake(t)
		fake.Inventory.Installed.Value[1].Missing = "21.0.5"
		return fake
	}
	install := remote.TaskRequest{Operation: remote.RequestInstall, Sdk: "java", Version: "21.0.5"}
	started := func(t *testing.T, tt *ui.Tester, fake *sdkFake) {
		t.Helper()
		sdkWait(t, tt, "the version is not installed", func() bool { return len(sdkTaskRequests(t, fake)) == 1 })
		if got := sdkTaskRequests(t, fake)[0]; got != install {
			t.Errorf("the task is %+v, want %+v", got, install)
		}
	}

	t.Run("the notice", func(t *testing.T) {
		fake := missingFake(t)
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		sdkWaitText(t, tt, "A global version is not installed")
		if !sdkHasText(tt, "java 21.0.5\nNew terminals have no version of these SDKs.") {
			t.Errorf("the notice does not say which version and what follows; the frame shows %q", tt.Texts())
		}
		sdkShot(t, tt, "overview-missing-version")
		press(t, root, tt, "", "Install")
		started(t, tt, fake)
		// A press on the row opens the page of the plugin.
		press(t, root, tt, "", "A global version is not installed")
		sdkSettle(tt)
		if top, ok := root.App().Top(); !ok || top != (app.Page{Kind: app.PageSDK, Name: "java"}) {
			t.Errorf("the page %v (%v), want that of java", top, ok)
		}
	})

	t.Run("the list of the plugins", func(t *testing.T) {
		fake := missingFake(t)
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().SelectTab(app.TabToolchain)
		sdkSettle(tt)
		sdkWaitText(t, tt, "Missing 21.0.5")
		sdkShot(t, tt, "toolchain-missing-version")
	})

	t.Run("the page of the plugin", func(t *testing.T) {
		fake := missingFake(t)
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().Push(app.Page{Kind: app.PageSDK, Name: "java"})
		sdkSettle(tt)
		sdkWaitText(t, tt, "21.0.5 is set globally but not installed")
		sdkShot(t, tt, "page-missing-version")
		press(t, root, tt, "", "Install")
		started(t, tt, fake)
		// While it installs, there is nothing to press again on the page. The overview, which is under it, keeps its own button.
		sdkWait(t, tt, "the button stays while the version installs", func() bool {
			return !slices.ContainsFunc(nodes(root, tt), func(n *kit.Node) bool {
				return n.Role == kit.RoleButton && n.Name == "Install" && n.Visible()
			})
		})
	})

	t.Run("while it is installed and used", func(t *testing.T) {
		fake := missingFake(t)
		fake.Tasks = []remote.Task{{ID: 1, Operation: remote.OperationInstallUse, Sdk: "java", Version: "21.0.5", Status: remote.TaskRunning,
			Log: []string{}}}
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		// usable is how many buttons of the window can be pressed to install it.
		usable := func() int {
			count := 0
			for _, n := range nodes(root, tt) {
				if n.Role == kit.RoleButton && n.Name == "Install" && n.Visible() && n.Enabled {
					count++
				}
			}
			return count
		}
		sdkWaitText(t, tt, "A global version is not installed")
		sdkWaitText(t, tt, "Install and use java@21.0.5")
		if usable() != 0 {
			t.Errorf("the notice offers to install it again; the frame shows %q", tt.Texts())
		}
		root.App().Push(app.Page{Kind: app.PageSDK, Name: "java"})
		sdkSettle(tt)
		sdkWaitText(t, tt, "21.0.5 is set globally but not installed")
		if usable() != 0 {
			t.Errorf("the page offers to install it again; the frame shows %q", tt.Texts())
		}
	})

	t.Run("a vfox that is only read", func(t *testing.T) {
		fake := missingFake(t)
		fake.Inventory.Vfox = remote.VfoxStatus{Availability: remote.AvailabilityOutdated, Version: "1.1.0"}
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().Push(app.Page{Kind: app.PageSDK, Name: "java"})
		sdkSettle(tt)
		sdkWaitText(t, tt, "21.0.5 is set globally but not installed")
		if buttons(root, tt, "Install") != 0 {
			t.Errorf("a vfox that is only read is offered an install; the frame shows %q", tt.Texts())
		}
	})
}
