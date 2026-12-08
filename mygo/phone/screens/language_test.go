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
	"bytes"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// saidText is a message that tr said: its key and arguments, which say it in another
// language.
type saidText struct {
	key   string
	pairs []any
}

// listener hears what tr and once say (heard). It fails a test whose screens call tr on
// a goroutine of their own, where the signal of the language is not theirs to read, or
// in a view's body, where the text is said once: mygo reports such a read where tr reads
// the signal, and the listener names the caller. It keeps what tr said in each language,
// and what once said, for checkLanguage.
type listener struct {
	mu sync.Mutex
	// tests holds, by their numbers, the goroutines that called tr, and whether a test runs
	// each: the goroutine of a test is the main thread of its windows, and any other is the
	// app's.
	tests map[uint64]bool
	// probe counts the reads of signals that mygo reports as made in a view's body, and
	// reported is how many it had counted.
	probe    *ui.Tester
	reported int
	// faults are where tr was called on another goroutine or in a body.
	faults []string
	// said holds the texts that tr said, by language, and onced those that once said.
	said  map[i18n.Language]map[string]saidText
	onced map[string]bool
}

// screensHeard is the listener of the tests of the screens.
var screensHeard = &listener{tests: map[uint64]bool{}, said: map[i18n.Language]map[string]saidText{}, onced: map[string]bool{}}

func init() { heard = screensHeard }

// goroutine is the number of the goroutine that calls it, as its stack names it.
func goroutine() uint64 {
	var buf [64]byte
	fields := bytes.Fields(buf[:runtime.Stack(buf[:], false)])
	if len(fields) < 2 {
		return 0
	}
	id, _ := strconv.ParseUint(string(fields[1]), 10, 64)
	return id
}

// runsATest reports whether the goroutine that calls it is one that package testing runs a
// test or a subtest on, the main thread of the windows that the test makes: one that a
// goroutine of the app, or of a test, started is not.
func runsATest() bool {
	buf := make([]byte, 64<<10)
	for {
		n := runtime.Stack(buf, false)
		if n < len(buf) {
			return bytes.Contains(buf[:n], []byte("\ntesting.tRunner("))
		}
		buf = make([]byte, 2*len(buf))
	}
}

// isTest reports whether the goroutine numbered id runs a test, which it learns from the
// goroutine itself the first time that it asks (runsATest): the numbers of goroutines are
// not used again. It is called with mu held.
func (l *listener) isTest(id uint64) bool {
	test, known := l.tests[id]
	if !known {
		test = runsATest()
		l.tests[id] = test
	}
	return test
}

// begin forgets what the screens said before: a test begins, or opens another window.
// The faults stay until the windows of the test report them (take).
func (l *listener) begin() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.probe == nil {
		l.probe = ui.NewTester(func() {}, 1, 1)
	}
	l.reported = len(l.probe.Untracked())
	l.said = map[i18n.Language]map[string]saidText{}
	l.onced = map[string]bool{}
}

// onMain reports whether the goroutine that calls it is the main thread of the screens,
// one that runs a test, and notes the call of tr where it is not. It is called by before,
// which tr or speaking calls.
func (l *listener) onMain() bool {
	id := goroutine()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.isTest(id) {
		return true
	}
	l.faults = append(l.faults, "tr called on a goroutine of its own at "+caller(4))
	return false
}

// caller is where the caller of tr is, skip frames up, with the callers of that one in
// the screens, which name the view whose body called a function that says a text.
func caller(skip int) string {
	var pcs [8]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(skip+1, pcs[:])])
	var at []string
	for {
		f, more := frames.Next()
		if !strings.Contains(f.Function, "/phone/screens.") || strings.HasSuffix(f.File, "_test.go") {
			break
		}
		at = append(at, fmt.Sprintf("%s:%d", filepath.Base(f.File), f.Line))
		if !more || len(at) == 4 {
			break
		}
	}
	if len(at) == 0 {
		return "?"
	}
	return strings.Join(at, " < ")
}

func (l *listener) before() {
	if !l.onMain() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.probe != nil {
		l.reported = len(l.probe.Untracked())
	}
}

func (l *listener) after(key string, pairs []any, text string) {
	id := goroutine()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.isTest(id) {
		return
	}
	if l.probe != nil {
		if n := len(l.probe.Untracked()); n > l.reported {
			l.reported = n
			// after is called by tr or speaking, whose caller is two frames up.
			l.faults = append(l.faults, "said once in a view's body at "+caller(3))
		}
	}
	if key == "" {
		return
	}
	lang := i18n.Current()
	if l.said[lang] == nil {
		l.said[lang] = map[string]saidText{}
	}
	l.said[lang][text] = saidText{key: key, pairs: slices.Clone(pairs)}
}

func (l *listener) once(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.onced[text] = true
}

// take returns the faults, and forgets them.
func (l *listener) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	faults := l.faults
	l.faults = nil
	return faults
}

// leftover reports what of text, which shows with the screens in another language than
// was, tr said in was, and says otherwise in now: a message said once, which did not
// follow the language. A text that once said is no leftover: it is said once on purpose.
func (l *listener) leftover(was, now i18n.Language, text string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.onced[text] {
		return "", false
	}
	for said, s := range l.said[was] {
		if said == "" || i18n.TextIn(now, s.key, s.pairs...) == said {
			continue
		}
		// A message joined with other text counts where it says enough to be told from
		// data: two words, or a few characters of Chinese. A separator, as ", ", is no
		// word: the text may join its parts with one of its own.
		if text == said || (len(strings.Fields(said)) >= 2 || utf8.RuneCountInString(said) >= 4 && !isASCII(said)) && strings.Contains(text, said) {
			return said, true
		}
	}
	return "", false
}

// isASCII reports whether s is written in ASCII alone.
func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// checkLanguage changes the language of the screens in place, to the other language
// and back, as the settings do, and fails where a text that the screens said in the
// language they were in still shows in the other, but for what they said once on
// purpose (once): a text said in a view's body, or in a binding that does not follow
// the language. The tests run it on every screen that the census and the pictures take.
func checkLanguage(t testing.TB, tt *ui.Tester) {
	t.Helper()
	was := i18n.Current()
	now := i18n.Chinese
	if was == i18n.Chinese {
		now = i18n.English
	}
	speak(tt, now)
	checkLeftovers(t, tt, was)
	speak(tt, was)
}

// speak has the screens of the window of tt say their texts in lang, as the settings
// have them do (applyUILanguage): the screens follow the language in place, and the
// toolkit, told it, lays the window out again in it. The layout of what a scroll
// container holds out of view waits until it shows, and a size of such a part that
// two texts changed in, one after the other, stays as the first made it until the
// toolkit lays it out again.
func speak(tt *ui.Tester, lang i18n.Language) {
	setLanguage(lang)
	tt.SetLocale(toolkitLocale(i18n.PreferenceSystem, lang))
}

// checkLeftovers fails where the frame of tt still shows a text that the screens said in
// was, the language they were in before the one they are in now (see checkLanguage).
func checkLeftovers(t testing.TB, tt *ui.Tester, was i18n.Language) {
	t.Helper()
	now := i18n.Current()
	for _, text := range tt.Texts() {
		if said, left := screensHeard.leftover(was, now, text); left {
			t.Errorf("after the change of language from %s to %s, %q still says %q", was, now, text, said)
		}
	}
}
