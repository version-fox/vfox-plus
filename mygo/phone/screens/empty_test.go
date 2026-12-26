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
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
)

// A search that finds nothing offers the next step: the registry for the installed plugins, the source of a plugin for the
// registry, and the install by name for the versions to download.
func TestASearchThatFindsNothingOffersTheNextStep(t *testing.T) {
	search := func(t *testing.T, tt *ui.Tester, hint, text string) {
		t.Helper()
		if err := tt.Click(hint); err != nil {
			t.Fatalf("Click(%s): %v; the frame shows %q", hint, err, tt.Texts())
		}
		tt.Type(text)
		settle(tt)
	}

	t.Run("the installed plugins", func(t *testing.T) {
		fake := sdkDetailFake(t)
		fake.Inventory.Registry = pluginRegistry().Registry
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().SelectTab(app.TabToolchain)
		sdkSettle(tt)
		sdkWaitText(t, tt, "java")
		search(t, tt, "Search installed plugins…", "rus")
		sdkWaitText(t, tt, "Find “rus” in the plugin registry")
		sdkShot(t, tt, "toolchain-find-in-registry")
		if err := tt.Click("Find “rus” in the plugin registry"); err != nil {
			t.Fatalf("Click: %v", err)
		}
		sdkSettle(tt)
		if top, ok := root.App().Top(); !ok || top != (app.Page{Kind: app.PagePlugins, Search: "rus"}) {
			t.Errorf("the page %v (%v), want the registry searched for rus", top, ok)
		}
		// The registry is searched for it.
		sdkWaitText(t, tt, "example.com/rust")
		if sdkHasText(tt, "version-fox/vfox-go") {
			t.Errorf("the registry is not searched; the frame shows %q", tt.Texts())
		}
	})

	t.Run("the registry", func(t *testing.T) {
		fake := sdkDetailFake(t)
		fake.Inventory.Registry = pluginRegistry().Registry
		root := sdkRoot(t, fake)
		tt := sdkWindow(t, root)
		root.App().SelectTab(app.TabToolchain)
		root.App().Push(app.Page{Kind: app.PagePlugins, Search: "nothing-like-this"})
		sdkSettle(tt)
		sdkWaitText(t, tt, "No plugin matches “nothing-like-this”.")
		if buttons(root, tt, "Add from source") != 2 {
			t.Errorf("an empty search does not offer to add a plugin from its source; the frame shows %q", tt.Texts())
		}
		// The search is given back by a button, which lists the registry again.
		if err := tt.Click("Clear search"); err != nil {
			t.Fatalf("Click(Clear search): %v; the frame shows %q", err, tt.Texts())
		}
		sdkSettle(tt)
		if hasText(tt, "No plugin matches “nothing-like-this”.") || !hasText(tt, "rust") {
			t.Errorf("clearing the search does not list the registry again; the frame shows %q", tt.Texts())
		}
	})

	t.Run("the versions to download", func(t *testing.T) {
		f := availNewComputer(t)
		f.profiles["go"] = availGoProfile()
		f.versions["go"] = availGoVersions()
		f.inventory = availGoInventory()
		root := availRoot(t, f)
		tt := newTester(t, root, 480, 900)
		availOpenVersions(t, root, tt, "3 versions")
		search(t, tt, "Search versions…", "1.9")
		availWaitText(t, tt, "Install “1.9” by name…")
		if err := tt.Click("Install “1.9” by name…"); err != nil {
			t.Fatalf("Click: %v", err)
		}
		settle(tt)
		availWaitText(t, tt, "Install go by name")
		if !hasField(root, tt, "1.9") {
			t.Errorf("the dialog does not hold what was searched; the frame shows %q", tt.Texts())
		}
	})

	// The message of a plugin that lists no version is there before a name is typed: the button comes as one is, and goes as it is cleared.
	t.Run("a plugin that lists no version", func(t *testing.T) {
		f := availNewComputer(t)
		f.profiles["go"] = availGoProfile()
		f.inventory = availGoInventory()
		root := availRoot(t, f)
		tt := newTester(t, root, 480, 900)
		availOpenVersions(t, root, tt, "The plugin lists no versions.")
		if hasText(tt, "Install “1.9” by name…") || hasText(tt, "Install “” by name…") {
			t.Errorf("there is a name to install before one is typed; the frame shows %q", tt.Texts())
		}
		search(t, tt, "Search versions…", "1.9")
		availWaitText(t, tt, "Install “1.9” by name…")
		for range "1.9" {
			tt.Key(0, ui.KeyBackspace)
		}
		settle(tt)
		if hasText(tt, "Install “” by name…") {
			t.Errorf("there is a name to install once the search is cleared; the frame shows %q", tt.Texts())
		}
	})
}
