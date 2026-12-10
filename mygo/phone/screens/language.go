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
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// The screens say their texts in the language that package i18n holds, which any
// goroutine reads, and follow it as it changes in place: a binding that says a text
// with tr says it again in another language, and the views keep everything else, the
// scroll of a page, an open row, a draft and the focus. A text that a view's body says
// would be said once, and is said in a binding (kit.Text and the spec functions of kit,
// or msg); tr read in a body is a read of a signal that the checks of mygo report.
//
// What is said once on purpose is said with once: a message that a snack bar shows, a
// text made in a handler or on a goroutine, which stays in the language it was said in.
// The screens say no message with i18n.Text itself.

// spoken counts the changes of the language of the screens, which tr follows. It is the
// main thread's, as every signal is.
var spoken = ui.NewSignal(0)

// setLanguage has the screens say their texts in lang, in place. It is called on the
// main thread. The settings then tell the toolkit the language (applyUILanguage), which
// lays the window out again in it.
func setLanguage(lang i18n.Language) {
	i18n.SetLanguage(lang)
	spoken.Set(spoken.Peek() + 1)
}

// tr says the message of key, with the arguments of its placeholders given as names and
// values in turns (i18n.Text), in the language of the screens, and follows the language:
// a binding that calls it says its text again as the language changes. It is the main
// thread's; a goroutine says a message with once.
func tr(key string, pairs ...any) string {
	if heard != nil {
		heard.before()
	}
	spoken.Get()
	text := i18n.Text(key, pairs...)
	if heard != nil {
		heard.after(key, pairs, text)
	}
	return text
}

// speaking returns the language of the screens, and follows it as tr does: what a binding
// makes of the language otherwise, as the names of a profile that it picks in it, is made
// again in another language.
func speaking() i18n.Language {
	if heard != nil {
		heard.before()
	}
	spoken.Get()
	if heard != nil {
		heard.after("", nil, "")
	}
	return i18n.Current()
}

// msg is the message of key as a function, which what takes a kit.Text follows:
// kit.Label(k, msg("loading"), …).
func msg(key string, pairs ...any) func() string {
	return func() string { return tr(key, pairs...) }
}

// expandedWords is what TalkBack reads of the state of what shows something below it (kit.Discloses).
func expandedWords(open bool) string {
	if open {
		return tr("a11yExpanded")
	}
	return tr("a11yCollapsed")
}

// once says the message of key as it is said now, in the language of the screens, and
// follows nothing: a message that a snack bar shows, a text made in a handler or on a
// goroutine, which stays in the language it was said in.
func once(key string, pairs ...any) string {
	text := i18n.Text(key, pairs...)
	if heard != nil {
		heard.once(text)
	}
	return text
}

// sayer says a message, as tr does, which a binding follows, or once does, which is said
// once: what says a text both in a view and in a handler or on a goroutine takes one.
type sayer = func(key string, pairs ...any) string

// heard is told of what tr and once say, where it is set: the tests listen to the texts
// that the screens follow, to where they are said, and to those said once.
var heard interface {
	before()
	after(key string, pairs []any, text string)
	once(text string)
}
