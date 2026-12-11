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

// Package i18n says the messages of the phone app in the language of its screens,
// English or Simplified Chinese. The messages are those of the ARB catalogues of
// shared/i18n, which the desktop application reads too, through core/i18n: the
// same ICU messages under the same keys, and the phone's own under keys that start
// with "phone" (see docs/en/dev/i18n.md). The app reads the copies that
// `vfxtool prepare` collects into package assets. Every message of the app is read
// through Text, TextIn or Refusal, and nowhere else; RefusalMessage gives the key and
// the arguments of the words of a refusal, for Text.
package i18n

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	mygoi18n "github.com/egoist/mygo/i18n"

	"github.com/version-fox/vfox-plus/mygo/assets"
	core "github.com/version-fox/vfox-plus/mygo/core/i18n"
)

// Language is a language the interface is written in.
type Language string

// The languages of the interface, which are those of the catalogues.
const (
	English = Language(core.English)
	Chinese = Language(core.SimplifiedChinese)
)

// Preference is the language the user chose: the system's, or one of the
// languages. Its values are those of the web interface's page language.
type Preference string

// The preferences of the language.
const (
	PreferenceSystem  Preference = "system"
	PreferenceEnglish Preference = "en"
	PreferenceChinese Preference = "zh"
)

// current is the language that Text uses, a Language; English until SetLanguage.
var current atomic.Value

// Resolve returns the language for a preference. The system's preference
// follows the first of the languages the system reads, as BCP 47 tags, and is
// Chinese when that tag starts with zh, English otherwise.
func Resolve(preference Preference, systemLanguages []string) Language {
	switch preference {
	case PreferenceEnglish:
		return English
	case PreferenceChinese:
		return Chinese
	}
	if len(systemLanguages) > 0 && strings.HasPrefix(strings.ToLower(systemLanguages[0]), "zh") {
		return Chinese
	}
	return English
}

// SetLanguage makes Text answer in lang. A language that the app does not have
// makes it answer in English.
func SetLanguage(lang Language) {
	if lang != Chinese {
		lang = English
	}
	current.Store(lang)
}

// Current returns the language that Text answers in.
func Current() Language {
	if lang, ok := current.Load().(Language); ok {
		return lang
	}
	return English
}

// Text returns the message of key in the current language, with the arguments of
// its placeholders given as names and values in turns, as the desktop gives them:
// Text("tasksDockRunning", "count", 2). A number is written the way of the
// language (1,234), and a plural chooses its case by it; a text is put as it is.
func Text(key string, pairs ...any) string {
	return TextIn(Current(), key, pairs...)
}

// TextIn returns the message of key in lang, with its arguments, as Text does.
// Where lang has no message for the key, it returns the English one, and for a
// key that no catalogue has, the key itself, so that a missing message shows as
// its name; Missing then lists the key.
func TextIn(lang Language, key string, pairs ...any) string {
	c := catalogueOf(lang)
	if _, ok := c.messages[key]; !ok {
		// English is read for a language that lacks the key, and not before: the
		// catalogues have the same keys, and a phone in Chinese keeps one of them.
		c = catalogueOf(English)
		if _, ok := c.messages[key]; !ok {
			missing.Store(key, true)
		}
	}
	return c.localizations.T(key, core.Arguments(pairs...))
}

// Has reports whether the catalogue of lang, or the English one, has a message
// for key.
func Has(lang Language, key string) bool {
	if _, ok := catalogueOf(lang).messages[key]; ok {
		return true
	}
	_, ok := catalogueOf(English).messages[key]
	return ok
}

// missing holds the keys that Text and TextIn were asked for and that no
// catalogue has.
var missing sync.Map

// Missing returns the keys that Text and TextIn were asked for and that no
// catalogue has, in sorted order. Each is a mistake of the code, which shows the
// key in place of a message; the tests of the screens fail on any.
func Missing() []string {
	var keys []string
	missing.Range(func(key, _ any) bool {
		keys = append(keys, key.(string))
		return true
	})
	slices.Sort(keys)
	return keys
}

// catalogue is the catalogue of a language, read when it is first asked for.
type catalogue struct {
	once sync.Once
	// messages are the messages of the catalogue, without their metadata.
	messages core.ArbCatalogue
	// localizations format them.
	localizations *core.Localizations
}

// catalogues are the catalogues of the languages, each read once, when a message
// of its language is first asked for: a phone that answers in Chinese reads the
// English one only for a key that the Chinese one lacks, which the tests of the
// catalogues see that none does.
var catalogues = map[Language]*catalogue{English: {}, Chinese: {}}

// catalogueOf returns the catalogue of lang, which it reads the first time. A
// language that the app does not have is English. A catalogue that cannot be read
// is a mistake of the build, as the catalogues are compiled in: the app stops.
func catalogueOf(lang Language) *catalogue {
	c, ok := catalogues[lang]
	if !ok {
		lang, c = English, catalogues[English]
	}
	c.once.Do(func() {
		content, err := assets.Files.ReadFile("i18n/app_" + string(lang) + ".arb")
		if err == nil {
			c.messages, err = core.ParseMessages(content)
		}
		if err != nil {
			panic("i18n: the catalogue of " + string(lang) + " cannot be read: " + err.Error())
		}
		// TextIn falls back to English itself, so that a catalogue does not keep the
		// English one for a fallback that it does not need.
		c.localizations = core.NewLocalizations(core.SupportedLanguage(lang), c.messages, nil)
	})
	return c
}

// arguments returns the names of the arguments of the message of key in lang,
// nested ones too, or false where no catalogue has the key or its message does not
// parse.
func arguments(lang Language, key string) ([]string, bool) {
	source, ok := catalogueOf(lang).messages[key].(string)
	if !ok {
		source, ok = catalogueOf(English).messages[key].(string)
	}
	if !ok {
		return nil, false
	}
	message, err := mygoi18n.ParseMessage(source)
	if err != nil {
		return nil, false
	}
	var names []string
	for _, argument := range message.Args() {
		names = append(names, argument.Name)
	}
	return names, true
}
