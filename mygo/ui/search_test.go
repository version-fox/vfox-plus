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
	"sync"
	"testing"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

// typeEach types text into the field that has the keyboard focus, one character at a time and settling after each, as a person
// does. It reports the first character after which the field does not hold what it held before and what was typed so far: a field
// that lost the focus takes no more of it.
func (ta *testApp) typeEach(text string, held func() string) (typed string, ok bool) {
	ta.t.Helper()
	before := held()
	for _, character := range text {
		ta.tester.Type(string(character))
		ta.settle()
		typed += string(character)
		if held() != before+typed {
			return typed, false
		}
	}
	return typed, true
}

// backspace presses Backspace as often as count says, settling after each.
func (ta *testApp) backspace(count int) {
	ta.t.Helper()
	for range count {
		ta.tester.Key(0, mui.KeyBackspace)
		ta.settle()
	}
}

// The search field of the toolchain keeps the keyboard focus while no plugin matches what was typed: the message that says so is
// a row of the list, below the field, and not another layout that builds the field anew.
func TestTheSearchFieldOfTheToolchainKeepsTheFocusWhileNothingMatches(t *testing.T) {
	ta := defaultApp(t)
	ta.button("Toolchain")
	query := func() string { return ta.app.pages.sdksQuery.Peek() }
	ta.clickInto(ta.field("Search installed plugins"))

	// "nodejs" matches, and every letter after it matches nothing.
	if typed, ok := ta.typeEach("nodejsxyz", query); !ok {
		t.Fatalf("the field lost the focus after %q: it holds %q", typed, query())
	}
	ta.mustText("No plugin matches “nodejsxyz”.")
	ta.snapshot("toolchain-no-match")
	// Backspace works where nothing matches, and the list is back when something does.
	ta.backspace(3)
	if got := query(); got != "nodejs" {
		t.Fatalf("Backspace left %q, want %q", got, "nodejs")
	}
	if ta.text("No plugin matches “nodejs”.") {
		t.Error("the message stays while a plugin matches")
	}
	ta.mustText("In use: 24.11.1\n2 versions installed")

	// A first letter that matches nothing is no different.
	ta.backspace(len("nodejs"))
	if typed, ok := ta.typeEach("zqxw", query); !ok {
		t.Fatalf("the field lost the focus after %q: it holds %q", typed, query())
	}
	ta.mustText("No plugin matches “zqxw”.")
	// The field is the one that was there: it holds the query and shows the button that clears it.
	if field := ta.field("Search installed plugins"); field.Text != "zqxw" {
		t.Errorf("the field holds %q", field.Text)
	}
}

// The search field of the registry keeps the keyboard focus while no plugin matches either.
func TestTheSearchFieldOfThePluginRegistryKeepsTheFocusWhileNothingMatches(t *testing.T) {
	ta := defaultApp(t)
	ta.openRegistry()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	ta.settle()
	query := func() string { return ta.app.pages.pluginsQuery.Peek() }
	ta.clickInto(ta.field("Search plugins"))

	if typed, ok := ta.typeEach("zqxw", query); !ok {
		t.Fatalf("the field lost the focus after %q: it holds %q", typed, query())
	}
	ta.mustText("No plugin matches your search.")
	ta.snapshot("plugins-no-match")
	// Backspace works where nothing matches, and what is typed after it finds a plugin again.
	ta.backspace(4)
	ta.mustText("dotnet")
	if typed, ok := ta.typeEach("dotnex", query); !ok {
		t.Fatalf("the field lost the focus after %q: it holds %q", typed, query())
	}
	ta.mustText("No plugin matches your search.")
	ta.backspace(1)
	ta.tester.Type("t")
	ta.settle()
	ta.mustText("version-fox/vfox-dotnet")
}

// The field that is typed into while the registry loads is the one that holds the text, and has the focus, once it has loaded.
func TestTheSearchFieldOfThePluginRegistryKeepsTheFocusWhileItLoads(t *testing.T) {
	loaded := make(chan struct{})
	var release sync.Once
	finish := func() { release.Do(func() { close(loaded) }) }
	t.Cleanup(finish)
	runner := testsupport.FixtureRunner().OnDynamic("available", func() core.ProcessOutput {
		<-loaded
		return testsupport.FixtureOutput("available", 0)
	})
	ta := newTestApp(t, runner, windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.openRegistry()
	ta.until("the request for the registry", func() bool { return len(ta.runner.Calls("available")) > 0 })
	ta.settle()
	if ta.app.model().Registry.HasValue() {
		t.Fatal("the registry loaded before the test let it")
	}
	query := func() string { return ta.app.pages.pluginsQuery.Peek() }
	ta.snapshot("plugins-loading")
	ta.clickInto(ta.field("Search plugins"))
	if typed, ok := ta.typeEach("dot", query); !ok {
		t.Fatalf("the field lost the focus after %q: it holds %q", typed, query())
	}

	finish()
	ta.until("the registry", func() bool { return ta.app.model().Registry.HasValue() })
	ta.settle()
	ta.mustText("version-fox/vfox-dotnet")
	// What is typed after the registry has loaded goes where the first letters went.
	if typed, ok := ta.typeEach("ne", query); !ok {
		t.Fatalf("the field lost the focus after the registry loaded, and %q: it holds %q", typed, query())
	}
	if got := ta.field("Search plugins").Text; got != "dotne" {
		t.Errorf("the field holds %q", got)
	}
}
