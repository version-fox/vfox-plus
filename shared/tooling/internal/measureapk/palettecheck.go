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

package measureapk

// With --check-palette the paired session searches the command palette of the phone as a person with a keyboard does
// (docs/en/dev/ui-spec.md#phone-app, mygo/phone/screens/palette.go): it presses Ctrl+K on the overview, types "install java 21"
// and looks for the entry that installs java 21 by its name, "Install java@21 by name". Then it does the same in Chinese, for
// the plan. Nothing but a device shows the whole of it: the tests of the screens have no keyboard that the system injects,
// no soft keyboard over the dialog, and no window that has the focus the key goes to.
//
// The keys are those that `adb shell input` makes. Ctrl+K is `input keycombination KEYCODE_CTRL_LEFT KEYCODE_K`, which gives
// the second key the state of the first (Android's InputShellCommand: "the order is important here, metaState could be updated
// and applied to the next key"), as a keyboard does, and which the activity of the app reads as Ctrl (SurfaceWindow.key of
// mygo: isCtrlPressed). Where the palette does not open with it within paletteOpens, the run says so with a line that begins
// "palette: warning:", opens it with the button of the header, which every tab has, and goes on: what the palette finds does
// not depend on the way it was opened, and the warning is what tells a run that proved the shortcut from one that did not.
//
// The text is typed by `input text`, which can type what the virtual keyboard of Android has keys for, which is ASCII (it fails
// on a character that has none, and no input method of the system is asked to). The query in Chinese of the plan, "预演", is
// therefore not typed: the screens of the app are put in Chinese, in its own settings, as a person does, and the palette is
// searched with "plan", the word that the entry of the plan has in English besides its name in the language of the screens (the
// entries of the commands are found by both: palette.go, commandEntries). What it has to show is the entry in Chinese, "预演安装计划",
// and none of the entry in English. The language of the screens is put back at the end, whatever came before.
//
// The palette is searched for the label of the entry, whose name is its title, and its subtitle after a comma where it has one.
// What is typed is read from the screen too, where the field shows it (a line of the log says whether it did), though no assertion is
// made of it: an entry that the palette offers for the words is what says that they were typed.

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	// paletteQuery is what is typed to find the entry that installs a version by its name, and planQuery what is typed in
	// the screens in Chinese to find the entry of the plan. Both are typed by `input text`, which spells a space as %s.
	paletteQuery = "install java 21"
	planQuery    = "plan"
	// paletteOpens is how long the tool waits for the palette to open after Ctrl+K, which opens it as soon as the key is read,
	// before it opens it with the button of the header, and paletteAnswers how long it waits for the entries of what was typed.
	paletteOpens   = 10 * time.Second
	paletteAnswers = 30 * time.Second
	// paletteKeys is Ctrl+K as `input keycombination` takes it: the keys are pressed in this order and let go in the reverse.
	paletteKeys = "KEYCODE_CTRL_LEFT KEYCODE_K"
)

var (
	// paletteTitleLabel is the name of the palette, which its field and its list carry.
	paletteTitleLabel = regexp.MustCompile(`^(Command palette|命令面板)$`)
	// paletteSearchLabel is the button of the header of a tab that opens the palette.
	paletteSearchLabel = regexp.MustCompile(`^(Search|搜索)$`)
	// installByNameLabel is the entry that installs java 21 by its name, and planEntryLabel the entry of the plan, each in the
	// language of the screens, with its subtitle where it has one.
	installByNameLabel = regexp.MustCompile(`^(Install java@21 by name|按名安装 java@21)(?:[,，].*)?$`)
	planEntryLabel     = regexp.MustCompile(`^预演安装计划(?:[,，].*)?$`)
	englishPlanLabel   = regexp.MustCompile(`^Preview a plan(?:[,，].*)?$`)
	// screenLanguageLabel is the title of the card of the settings that holds the language of the screens of the phone, which is
	// not the language of the application that the computer keeps: that is a card above it, with the same choices.
	screenLanguageLabel = regexp.MustCompile(`^(Interface language|界面语言)$`)
)

// language is a choice of the language of the screens: the button that makes it, and the title of that card once it is made.
type language struct {
	name    string
	segment *regexp.Regexp
	title   *regexp.Regexp
}

var (
	englishScreens = language{"English", regexp.MustCompile(`^English(?:[,，].*)?$`), regexp.MustCompile(`^Interface language$`)}
	chineseScreens = language{"Chinese", regexp.MustCompile(`^简体中文(?:[,，].*)?$`), regexp.MustCompile(`^界面语言$`)}
)

// languageRows are the rows that the title of the language of the screens is scrolled into: the buttons of its choices are
// under it, in the same card, and the bar of the tabs is under them.
var languageRows = rows{450, 1000}

// paletteFindsWhatIsTyped is --check-palette, as the documentation of this file says.
func (s *session) paletteFindsWhatIsTyped(c config) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("palette: %w", err)
		}
	}()
	fmt.Fprintf(s.log, "palette: START: Ctrl+K opens the command palette, %q has to offer %q, and in the screens in Chinese %q has to offer %q\n",
		paletteQuery, "Install java@21 by name", planQuery, "预演安装计划")
	// A check that came before and failed can have left a page above the tabs open, the list of tasks of the plan whose undoing was
	// not found, as a run on an emulator showed: the palette is looked for from a tab, so the pages are left first.
	if err := s.leavePages(c); err != nil {
		return err
	}
	if err := s.openTab(c, "overview"); err != nil {
		return err
	}
	opened, err := s.openPalette(c)
	if err != nil {
		return err
	}
	if err := s.searchPalette(c, "palette-install", paletteQuery, installByNameLabel, nil); err != nil {
		return err
	}
	if err := s.closePalette(c); err != nil {
		return err
	}

	// The screens of the app are put in Chinese, which the palette then answers in; whatever comes of it, they are put back.
	changed := false
	defer func() {
		if !changed {
			return
		}
		if restoreErr := s.restoreScreens(c); restoreErr != nil {
			fmt.Fprintf(s.log, "palette: warning: the screens of the app are left in Chinese: %v\n", restoreErr)
		}
	}()
	changed = true
	if err := s.chooseScreens(c, chineseScreens); err != nil {
		return err
	}
	fmt.Fprintln(s.log, "palette: the screens of the app are in Chinese now")
	if err := s.openTab(c, "overview"); err != nil {
		return err
	}
	if _, err := s.openPalette(c); err != nil {
		return err
	}
	if err := s.searchPalette(c, "palette-plan", planQuery, planEntryLabel, englishPlanLabel); err != nil {
		return err
	}
	if err := s.closePalette(c); err != nil {
		return err
	}
	fmt.Fprintf(s.log, "palette: PASS: opened with %s; %q offered \"Install java@21 by name\"; in Chinese, %q offered \"预演安装计划\" and not \"Preview a plan\"\n",
		opened, paletteQuery, planQuery)
	return nil
}

// openPalette opens the command palette with Ctrl+K, which opens it on the pages of the tabs, and returns how it was opened. A
// palette that does not open within paletteOpens is opened with the button of the header, with a line that says so: the keys that
// adb injects are not the keys of a keyboard in every system.
func (s *session) openPalette(c config) (string, error) {
	if _, err := s.adb("shell", "input keycombination "+paletteKeys); err != nil {
		fmt.Fprintf(s.log, "palette: warning: Ctrl+K was not pressed (%v): opening the palette with the button of the header (\"Search\") instead, which does not prove the shortcut\n", err)
	} else {
		if _, opened := s.awaitLabel(paletteTitleLabel, paletteOpens); opened {
			fmt.Fprintln(s.log, "palette: Ctrl+K opened the palette")
			return "Ctrl+K", nil
		}
		fmt.Fprintf(s.log, "palette: warning: Ctrl+K did not open the palette within %s: opening it with the button of the header (\"Search\") instead, which does not prove the shortcut\n", paletteOpens)
	}
	shot, err := s.tapOnPage(paletteSearchLabel, tabTimeout, "button of the header that searches")
	if err != nil {
		s.keepDump(c.shots, "palette-search-not-found", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, "palette-search-not-found.png"))
		return "", err
	}
	if shot, opened := s.awaitLabel(paletteTitleLabel, tabTimeout); !opened {
		s.keepDump(c.shots, "palette-not-opened", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, "palette-not-opened.png"))
		return "", fmt.Errorf("the palette did not open within %s of the tap on the button that searches: the screen has %s", tabTimeout, labelsOf(shot.elements))
	}
	fmt.Fprintln(s.log, `palette: the button of the header ("Search") opened the palette`)
	return `the button of the header ("Search")`, nil
}

// searchPalette types query in the palette that is open and waits for the entry that wanted names. An entry of unwanted that
// the palette shows as well fails the run, as the entry of the language that the screens are not in. The screen that shows the
// entry is kept, with a screenshot, as name.
func (s *session) searchPalette(c config, name, query string, wanted, unwanted *regexp.Regexp) error {
	// The field takes the focus as the palette opens, and its keyboard comes up with it.
	s.sleep(tabSettle)
	if err := s.typeText(query); err != nil {
		return err
	}
	shot, found := s.awaitLabel(wanted, paletteAnswers)
	if !found {
		s.keepDump(c.shots, name+"-not-found", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, name+"-not-found.png"))
		return fmt.Errorf("the palette offers no entry that matches %s within %s of %q being typed (the field shows what was typed: %t): the screen has %s",
			wanted, paletteAnswers, query, hasLabel(shot.elements, exactly(query)), labelsOf(shot.elements))
	}
	if unwanted != nil && hasLabel(shot.elements, unwanted) {
		s.keepDump(c.shots, name+"-wrong-language", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, name+"-wrong-language.png"))
		return fmt.Errorf("the palette offers an entry that matches %s as well, which the screens in this language do not have: the screen has %s", unwanted, labelsOf(shot.elements))
	}
	s.keepDump(c.shots, name, shot)
	_ = s.screenshotTo(filepath.Join(c.shots, name+".png"))
	fmt.Fprintf(s.log, "palette: %q was typed (the field shows it: %t), and the palette offers %s\n", query, hasLabel(shot.elements, exactly(query)), entryOf(shot, wanted))
	return nil
}

// exactly is the pattern of a label that is text, whole.
func exactly(text string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(text) + `$`)
}

// entryOf is the label of the first element of the screen that matches pattern, quoted, for a line of the output.
func entryOf(shot screen, pattern *regexp.Regexp) string {
	for _, e := range shot.elements {
		if label := strings.TrimSpace(e.label); pattern.MatchString(label) {
			return fmt.Sprintf("%q", label)
		}
	}
	return "nothing"
}

// typeTextPattern is what `input text` types, which has keys for letters, digits and the space.
var typeTextPattern = regexp.MustCompile(`^[A-Za-z0-9]+(?: [A-Za-z0-9]+)*$`)

// typeText types text into the field that has the focus, as a keyboard does. `input text` makes the key events of the virtual keyboard of
// Android, and a character that it has no key for ends the command with an error, so the text is only letters, digits and spaces
// (the space is spelled %s).
func (s *session) typeText(text string) error {
	if !typeTextPattern.MatchString(text) {
		return fmt.Errorf("%q cannot be typed with `input text`, which has keys for letters, digits and spaces only", text)
	}
	if _, err := s.adb("shell", "input text "+strings.ReplaceAll(text, " ", "%s")); err != nil {
		return fmt.Errorf("typing %q: %w", text, err)
	}
	return nil
}

// closePalette closes the palette with the key of Android that goes back, as a person does: where the keyboard of the field is shown,
// the first key closes that and the second the palette. The key is pressed only where the screen shows the palette, as one on the page
// of a tab leaves the app.
func (s *session) closePalette(c config) error {
	for attempt := 1; attempt <= dialogAttempts+1; attempt++ {
		shot, err := s.dump()
		if err != nil {
			s.sleep(pollInterval)
			continue
		}
		if !hasLabel(shot.elements, paletteTitleLabel) {
			return nil
		}
		if _, err := s.adb("shell", "input", "keyevent", keyBack); err != nil {
			return err
		}
		s.sleep(tabSettle)
	}
	shot, err := s.dump()
	if err == nil && !hasLabel(shot.elements, paletteTitleLabel) {
		return nil
	}
	s.keepDump(c.shots, "palette-not-closed", shot)
	_ = s.screenshotTo(filepath.Join(c.shots, "palette-not-closed.png"))
	return fmt.Errorf("the palette is still open after %d tries to close it: the screen has %s", dialogAttempts+1, labelsOf(shot.elements))
}

// chooseScreens puts the screens of the app in the language, with the buttons of the card of the language of the screens on the
// Settings tab. That card is under the one of the language of the application, which the computer keeps and which has the same
// buttons: it is the one whose title is above the button, and the closest button under the title is tapped.
func (s *session) chooseScreens(c config, to language) error {
	if err := s.openTab(c, "settings"); err != nil {
		return err
	}
	title := control{screenLanguageLabel, "title of the language of the screens", "screen-language"}
	if _, err := s.scrollTo(c, title, languageRows); err != nil {
		return err
	}
	shot, err := s.dump()
	if err != nil {
		return err
	}
	above, ok := highest(shot.elements, screenLanguageLabel)
	if !ok {
		s.keepDump(c.shots, "screen-language-not-found", shot)
		return fmt.Errorf("the title of the language of the screens is not on the screen: it has %s", labelsOf(shot.elements))
	}
	button, ok := closestBelow(shot.elements, above, to.segment)
	if !ok {
		s.keepDump(c.shots, "screen-language-choice-not-found", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, "screen-language-choice-not-found.png"))
		return fmt.Errorf("no button %s under the title of the language of the screens: the screen has %s", to.segment, labelsOf(shot.elements))
	}
	x, y := button.center()
	if _, err := s.adb("shell", fmt.Sprintf("input tap %d %d", x, y)); err != nil {
		return err
	}
	if shot, shown := s.awaitLabel(to.title, tabTimeout); !shown {
		s.keepDump(c.shots, "screen-language-not-changed", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, "screen-language-not-changed.png"))
		return fmt.Errorf("the screens did not turn to %s within %s of the tap on its button: the screen has %s", to.name, tabTimeout, labelsOf(shot.elements))
	}
	return nil
}

// restoreScreens puts the screens of the app back in English, from wherever the run left them: a palette that is open is closed first.
func (s *session) restoreScreens(c config) error {
	if err := s.closePalette(c); err != nil {
		return err
	}
	if err := s.chooseScreens(c, englishScreens); err != nil {
		return err
	}
	fmt.Fprintln(s.log, "palette: the screens of the app are in English again")
	return nil
}

// closestBelow returns the clickable element whose label matches pattern, under the element above (its middle is lower on the
// screen) and the closest to it, and whether there is one.
func closestBelow(elements []element, above element, pattern *regexp.Regexp) (element, bool) {
	_, top := above.center()
	var best element
	found := false
	for _, e := range elements {
		if !e.clickable || e.right <= e.left || e.bottom <= e.top || !pattern.MatchString(strings.TrimSpace(e.label)) {
			continue
		}
		_, y := e.center()
		if y <= top {
			continue
		}
		if _, by := best.center(); !found || y < by {
			best, found = e, true
		}
	}
	return best, found
}
