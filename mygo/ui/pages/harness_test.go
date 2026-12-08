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

package pages_test

import (
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/assets"
	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// The pages are drawn in a window of the tests, with the icons and the catalogues that
// `vfxtool prepare` collected, as both applications draw them.

const testSeed = 0xFFF28C1B

var loadIconsOnce sync.Once

// loadIcons registers the icons of the interface.
func loadIcons(t testing.TB) {
	t.Helper()
	var err error
	loadIconsOnce.Do(func() {
		var table []byte
		var files fs.FS
		if table, err = assets.Files.ReadFile("icons.json"); err != nil {
			return
		}
		if files, err = fs.Sub(assets.Files, "icons"); err != nil {
			return
		}
		err = kit.LoadIcons(table, files)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// catalogue reads the messages of a language.
func catalogue(t testing.TB, language i18n.SupportedLanguage) i18n.ArbCatalogue {
	t.Helper()
	content, err := assets.Files.ReadFile("i18n/app_" + string(language) + ".arb")
	if err != nil {
		t.Fatal(err)
	}
	messages, err := i18n.ParseMessages(content)
	if err != nil {
		t.Fatal(err)
	}
	return messages
}

// textIn says the messages of the shared catalogues in a language, as the applications
// do, and fails the test for a key that no catalogue has.
func textIn(t testing.TB, language i18n.SupportedLanguage) pages.Text {
	t.Helper()
	english := catalogue(t, i18n.English)
	l10n := i18n.NewLocalizations(language, catalogue(t, language), english)
	return func(key string, pairs ...any) string {
		if _, ok := english[key]; !ok {
			t.Errorf("no catalogue has the message %q", key)
		}
		return l10n.T(key, i18n.Arguments(pairs...))
	}
}

// window draws build in a window of a phone's width, in the theme of the vfox orange;
// transitions draws the transitions that the desktop draws on a GPU. The registry of the window collects what it shows, for
// what a test asks of what is drawn as it goes. The test ends by checking that the window kept to the rules of mygo's
// signals (checkReactive).
func window(t testing.TB, transitions bool, build func(k kit.Ctx)) (*ui.Tester, *kit.Env) {
	t.Helper()
	loadIcons(t)
	theme := kit.NewTheme(testSeed, false, false, 1)
	theme.Transitions = transitions
	env := kit.NewEnv(theme)
	env.Reg.CollectText = true
	tt := ui.NewTester(func() { env.Window(func() { build(kit.Ctx{Env: env}) }) }, 412, 600)
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	return tt, env
}

// checkReactive holds what a window made to the rules of mygo's signals: nothing read once in a view's body that changes,
// no signal written in a body, an effect, a memo or a binding, no watch or effect that follows nothing, and no store
// written outside its Update.
func checkReactive(t testing.TB, tt *ui.Tester) {
	t.Helper()
	if found := tt.Untracked(); len(found) > 0 {
		t.Errorf("signals read once in a view's body: %q", found)
	}
	if found := tt.OwnedWrites(); len(found) > 0 {
		t.Errorf("signals written where they may not be: %q", found)
	}
	if found := tt.StaticEffects(); len(found) > 0 {
		t.Errorf("watches and effects that follow nothing: %q", found)
	}
	if found := tt.StoreWrites(); len(found) > 0 {
		t.Errorf("stores written outside their Update: %q", found)
	}
}

// shows reports whether the window shows the text, whole.
func shows(tt *ui.Tester, text string) bool {
	return slices.Contains(tt.Texts(), text)
}

// showing is what the window shows, for the message of a test that fails.
func showing(tt *ui.Tester) string {
	return strings.Join(tt.Texts(), " | ")
}
