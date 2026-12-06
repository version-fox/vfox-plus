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
	// The toolkit says its own texts, as the menu of a text field, in Simplified Chinese too,
	// which the interface is written in besides English.
	_ "github.com/egoist/mygo/locales/zh-Hans"

	"github.com/version-fox/vfox-plus/mygo/core/i18n"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
)

// chineseTag is Simplified Chinese as the toolkit is told it. The language of a text decides
// which forms of the characters that Chinese and Japanese share are drawn, and which fonts the
// system falls back to. The toolkit takes a text for English unless it is told otherwise, and a
// system whose locale writes no Chinese then draws the Japanese forms; and where Pango draws the
// text, "zh-Hans" still takes the Japanese face for the ideographs, which "zh-CN" does not.
const chineseTag = "zh-CN"

// toolkitLanguages are the languages that the interface is written in, as the toolkit knows them
// (mygo.App.SetLanguages), its own, English, first.
var toolkitLanguages = []string{"en", chineseTag}

// toolkitLocale is what the toolkit is told (mygo.App.SetLocale) for an interface in language,
// which the preference of the settings asked for. A Chinese interface is told chineseTag also
// where it follows the system: every Chinese system gets Simplified Chinese here, where the
// toolkit would take a system of Traditional Chinese for neither of its languages and draw the
// text as English. An English interface that follows the system leaves the toolkit to follow
// it too, which "" says.
func toolkitLocale(preference settings.LanguagePreference, language i18n.SupportedLanguage) string {
	switch {
	case language == i18n.SimplifiedChinese:
		return chineseTag
	case preference == settings.LanguageSystem:
		return ""
	default:
		return "en"
	}
}

// newToolkitLocale is what the toolkit is to be told for the language of the interface, and
// whether it differs from what it was told last, which it notes: the caller tells it.
func (a *App) newToolkitLocale() (string, bool) {
	tag := toolkitLocale(a.workspace.Settings.Settings().Language, a.l10n.Load().Language)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.toolkit != nil && *a.toolkit == tag {
		return tag, false
	}
	a.toolkit = &tag
	return tag, true
}
