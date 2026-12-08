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
	"testing"

	mygoi18n "github.com/egoist/mygo/i18n"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// lastTold is the language that the application told the toolkit last, and whether it told any.
func (ta *testApp) lastTold() (string, bool) {
	told := ta.desktop.toldLocales()
	if len(told) == 0 {
		return "", false
	}
	return told[len(told)-1], true
}

// mustTell fails unless the application told the toolkit the language last, by the frame after
// the one that took it.
func (ta *testApp) mustTell(want string) {
	ta.t.Helper()
	ta.frame()
	if got, ok := ta.lastTold(); !ok || got != want {
		ta.t.Fatalf("the toolkit is told %q (any: %t), want %q (all: %q)", got, ok, want, ta.desktop.toldLocales())
	}
}

// The toolkit takes a text for English unless it is told otherwise, and then draws the forms of
// Japanese for Chinese on a system whose locale writes no Chinese. The application tells it the
// language of the interface, and tells it again when that changes.
func TestTheToolkitIsToldTheLanguageOfTheInterface(t *testing.T) {
	ta := defaultApp(t)
	ta.mustTell("") // The system, which is English, as the interface follows it.
	for _, c := range []struct {
		language settings.LanguagePreference
		want     string
	}{
		{settings.LanguageSimplifiedChinese, "zh-CN"},
		{settings.LanguageEnglish, "en"},
		{settings.LanguageSimplifiedChinese, "zh-CN"},
		{settings.LanguageSystem, ""},
	} {
		ta.updateSettings(func(s *settings.AppSettings) { s.Language = c.language })
		ta.mustTell(c.want)
	}
	// Only a change is told: the frames in between tell nothing.
	told := len(ta.desktop.toldLocales())
	ta.settle()
	ta.settle()
	if got := len(ta.desktop.toldLocales()); got != told {
		t.Errorf("%d more were told by frames that changed nothing: %q", got-told, ta.desktop.toldLocales())
	}
}

// Every Chinese system gets the interface in Simplified Chinese, and its text in that language:
// the toolkit would take a system of Traditional Chinese for neither language it knows.
func TestAChineseSystemIsToldSimplifiedChinese(t *testing.T) {
	for _, system := range []string{"zh-Hans-CN", "zh-Hant-TW", "zh-HK"} {
		t.Run(system, func(t *testing.T) {
			ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, windowHeight, settings.NewMemorySettingsStore(settings.DefaultSettings()))
			ta.app.useSystemLanguages([]string{system})
			ta.start()
			ta.mustTell("zh-CN")
		})
	}
}

// A window that opens is told the language before it is made, so that its first frame is in it,
// also when the settings changed while there was no window, as another device can.
func TestAWindowOpensInTheLanguageOfTheInterface(t *testing.T) {
	ta := defaultApp(t)
	ta.app.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	ta.app.openWindow() // Without a frame between, as a window that opens again.
	ta.mustTell("zh-CN")
}

// Whatever the toolkit is told is one of the languages it knows, so that it shows it, and not
// another: "zh-CN" and not "zh-Hans", which still draws the ideographs of Japanese under Pango.
func TestTheToolkitIsToldALanguageThatItKnows(t *testing.T) {
	for _, preference := range []settings.LanguagePreference{settings.LanguageSystem, settings.LanguageEnglish, settings.LanguageSimplifiedChinese} {
		for _, language := range []i18n.SupportedLanguage{i18n.English, i18n.SimplifiedChinese} {
			tag := toolkitLocale(preference, language)
			if tag == "" {
				if preference != settings.LanguageSystem || language != i18n.English {
					t.Errorf("%s, %s: only an English interface that follows the system lets the toolkit follow it", preference, language)
				}
				continue
			}
			if got := mygoi18n.Match([]string{tag}, toolkitLanguages); got != tag {
				t.Errorf("%s, %s: the toolkit shows %q for %q", preference, language, got, tag)
			}
			if base := mygoi18n.Base(tag); base != string(language) {
				t.Errorf("%s, %s: %q is not the language of the interface", preference, language, tag)
			}
		}
	}
	if !slices.Contains(toolkitLanguages, "zh-CN") {
		t.Errorf("the toolkit does not know Simplified Chinese: %q", toolkitLanguages)
	}
}

// The toolkit says its own texts, as the menu of a text field, in the language of the interface.
func TestTheMenuOfATextFieldIsInTheLanguageOfTheInterface(t *testing.T) {
	// Tall enough for the fields of the settings.
	ta := newTestApp(t, testsupport.FixtureRunner(), windowWidth, 2000, settings.NewMemorySettingsStore(settings.DefaultSettings()))
	ta.start()
	ta.updateSettings(func(s *settings.AppSettings) { s.Language = settings.LanguageSimplifiedChinese })
	ta.frame() // The toolkit is told after the frame that took the language.
	ta.button("设置")
	var field *kit.Node
	for _, n := range ta.nodes() {
		if n.Role == kit.RoleTextField && n.Visible() {
			field = n
			break
		}
	}
	if field == nil {
		t.Fatalf("no field in view: %q", ta.texts())
	}
	ta.tester.RightClickAt(mui.Point{X: field.Rect.X + field.Rect.W/2, Y: field.Rect.Y + field.Rect.H/2})
	if menu := ta.tester.Menu(); !slices.Contains(menu, "粘贴") {
		t.Errorf("the menu of the field says %q", menu)
	}
}
