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

package appsession

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/automation"
)

// The pages of the application, by the key of their button in the navigation,
// which does not depend on the language.
const (
	Overview  = "0"
	Projects  = "1"
	Toolchain = "2"
	Settings  = "3"
)

// failure is what a scenario that does not hold ends with.
type failure struct{ message string }

// Fail ends the scenario with a failure.
func (s *Session) Fail(format string, args ...any) { panic(failure{fmt.Sprintf(format, args...)}) }

// Check ends the scenario unless the condition holds.
func (s *Session) Check(condition bool, description string) {
	if !condition {
		s.Fail("Check failed: %s", description)
	}
}

// Step reports the progress of the scenario.
func (s *Session) Step(message string) { Report("%s", message) }

// Run runs the scenario against the application. A failed check, a wait that
// times out and the end of the application end it with an error, after what the
// window showed is reported.
func (s *Session) Run(name string, scenario func(*Session)) (err error) {
	Report("scenario %s started", name)
	started := time.Now()
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		var failed failure
		if f, ok := recovered.(failure); ok {
			failed = f
		} else {
			failed = failure{fmt.Sprint(recovered)}
		}
		err = errors.New(failed.message)
		Report("scenario %s FAILED: %v", name, err)
		s.dump()
	}()
	scenario(s)
	Report("scenario %s passed in %d s", name, int(time.Since(started).Seconds()+0.5))
	return nil
}

// dump reports what the window shows, to find out why a scenario failed, and what the application
// has written, which says what the window cannot: that it made no icon in the tray, or why vfox
// did not answer.
func (s *Session) dump() {
	if !s.Alive() {
		data, _ := os.ReadFile(s.Log)
		Report("the application has ended; it wrote:\n%s", strings.TrimSpace(string(data)))
		return
	}
	defer s.dumpLog()
	defer s.dumpStage()
	s.dumpWindows()
	tree, err := s.client.Tree()
	if err != nil {
		Report("the window cannot be read: %v", err)
		return
	}
	lines := strings.Split(tree.Describe(), "\n")
	const limit = 150
	if len(lines) > limit {
		lines = append(lines[:limit], fmt.Sprintf("… and %d more", len(lines)-limit))
	}
	Report("on screen:\n%s", strings.Join(lines, "\n"))
}

// dumpWindows reports whether each window is shown and has the keyboard. A window that has not is drawn as inactive, which pauses its
// pictures, and the desktop of a runner may not give it the keyboard: that is what a picture that does not move says nothing of.
func (s *Session) dumpWindows() {
	windows, err := s.client.Windows()
	if err != nil {
		return
	}
	for _, w := range windows {
		Report("the window %q is shown: %t, has the keyboard: %t, takes %.0f by %.0f dp", w.Title, w.Visible, w.Focused, w.ContentBounds.Width, w.ContentBounds.Height)
	}
}

// logLines is how many of the last lines of its log are reported of an application that runs.
const logLines = 40

// dumpLog reports the end of what the application has written, when it has written anything.
func (s *Session) dumpLog() {
	data, _ := os.ReadFile(s.Log)
	text := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	if text == "" {
		return
	}
	lines := strings.Split(text, "\n")
	heading := "the application wrote:"
	if len(lines) > logLines {
		lines = lines[len(lines)-logLines:]
		heading = fmt.Sprintf("the application wrote, the last %d lines:", logLines)
	}
	Report("%s\n%s", heading, strings.Join(lines, "\n"))
}

// Tree reads the elements of the window. A scenario fails when it cannot.
func (s *Session) Tree() automation.Tree {
	tree, err := s.client.Tree()
	if err != nil {
		if !s.Alive() {
			s.Fail("the application has ended: %v", s.explain(err))
		}
		s.Fail("%v", err)
	}
	return tree
}

// Settle waits for the window to draw the frames that it asked for, as a person
// waits for the screen to calm down. A window that never does, because
// something in it keeps moving, is not waited for longer than a moment.
func (s *Session) Settle() {
	err := s.client.Idle(1500 * time.Millisecond)
	if err != nil && !automation.IsCode(err, "timeout") {
		if !s.Alive() {
			s.Fail("the application has ended: %v", s.explain(err))
		}
		s.Fail("%v", err)
	}
}

// Pause waits for the given time, as a person looking at the screen does.
func (s *Session) Pause(duration time.Duration) { time.Sleep(duration) }

// defaultWait is how long a scenario waits for something to show, and taskWait how
// long for a task to finish. They are variables so that tests need not wait.
var (
	defaultWait = 30 * time.Second
	taskWait    = 60 * time.Second
)

// WaitUntil polls the elements of the window until the condition holds.
func (s *Session) WaitUntil(description string, timeout time.Duration, condition func(automation.Tree) bool) automation.Tree {
	deadline := time.Now().Add(timeout)
	for {
		tree := s.Tree()
		if condition(tree) {
			return tree
		}
		if time.Now().After(deadline) {
			s.Fail("Timed out waiting for %s", description)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// WaitFor polls a condition that is about something else than the window, such as
// a file or what vfox says.
func (s *Session) WaitFor(description string, timeout time.Duration, condition func() bool) {
	deadline := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(deadline) {
			s.Fail("Timed out waiting for %s", description)
		}
		if !s.Alive() {
			s.Fail("the application has ended while waiting for %s", description)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// WaitForText waits until something in the window says the text.
func (s *Session) WaitForText(text string) {
	s.WaitUntil(fmt.Sprintf("the text %q", text), defaultWait, func(t automation.Tree) bool { return t.Shows(text) })
}

// WaitForTextContaining waits until something in the window says something with
// the text in it, as the output of a task does.
func (s *Session) WaitForTextContaining(text string) {
	s.WaitUntil(fmt.Sprintf("a text with %q", text), defaultWait, func(t automation.Tree) bool { return t.ShowsContaining(text) })
}

// WaitForTextGone waits until nothing in the window says the text, such as the
// count of a list that a filter narrows.
func (s *Session) WaitForTextGone(text string) {
	s.WaitUntil(fmt.Sprintf("the text %q to go away", text), defaultWait, func(t automation.Tree) bool { return !t.Shows(text) })
}

// WaitForTask waits until the task with the title (in English) has succeeded. The
// application tells it in a snack bar, "<title>: done", except on the list of the tasks,
// where the row of the task says "<title>, Done". It fails when the task failed, which a
// snack bar and the task dock say "<title> failed".
func (s *Session) WaitForTask(title string) {
	snackDone, snackFailed := title+": done", title+" failed"
	rowDone, rowFailed := title+", Done", title+", Failed"
	s.WaitUntil(fmt.Sprintf("the task %q to finish", title), taskWait, func(t automation.Tree) bool {
		for _, node := range t.Nodes {
			switch {
			case node.Role == "status" && strings.HasPrefix(node.Label, snackFailed),
				isPressable(node) && (strings.HasPrefix(node.Label, rowFailed) || node.Label == snackFailed || strings.HasPrefix(node.Label, snackFailed+", ")):
				s.Fail("%s", strings.ReplaceAll(node.Label, "\n", ": "))
			case node.Role == "status" && strings.HasPrefix(node.Label, snackDone), isPressable(node) && strings.HasPrefix(node.Label, rowDone):
				return true
			}
		}
		return false
	})
}

// pressWhere presses the first element that matches, once there is one.
func (s *Session) pressWhere(description string, match func(automation.Tree, automation.Node) bool) {
	s.pressWhereThen(description, match, false)
}

// pressWhereThen presses what match finds, and reads the window again after it, unless the press ends the application: then the
// window is gone, and so may be the connection before the answer to the press, which is the end that the press brings about (the
// scenario checks with WaitExit that the application ended) and not a failure of it.
func (s *Session) pressWhereThen(description string, match func(automation.Tree, automation.Node) bool, ends bool) {
	var lastErr error
	for range 3 {
		var found automation.Node
		s.WaitUntil(description, defaultWait, func(t automation.Tree) bool {
			node, ok := t.Find(func(n automation.Node) bool { return match(t, n) })
			found = node
			return ok
		})
		if found.Has("offscreen") {
			_ = s.client.Act(found.ID, automation.ScrollIntoView, "")
		}
		lastErr = s.client.Act(found.ID, automation.Press, "")
		if lastErr == nil {
			if !ends {
				s.Settle()
			}
			return
		}
		if ends && automation.Gone(lastErr) {
			return
		}
		// The frame between the reading and the action may have changed the
		// element's ID: read it again.
		if !automation.IsCode(lastErr, "no_element") {
			break
		}
	}
	s.Fail("press %s: %v", description, lastErr)
}

// isPressable reports whether the element is a button, or one that holds what it says and
// can be pressed: an item of a list, as a row that holds buttons is, or a group, as the
// task dock is. Where no other task runs or waits, the dock is the only thing that says
// that a task failed: no snack bar says it again.
func isPressable(n automation.Node) bool {
	return n.Role == "button" || (n.Role == "listItem" || n.Role == "group") && n.CanDo(automation.Press)
}

// isButton reports whether the element is called name and is pressed as a button is. So
// are an item of a menu, a toggle button (a filter chip, a segment of a connected group),
// a radio button (a color swatch) and a disclosure (a button that shows something below it).
func isButton(n automation.Node, name string) bool {
	return n.Label == name && isButtonRole(n)
}

// isButtonRole reports whether a node of this role is a button a scenario presses.
func isButtonRole(n automation.Node) bool {
	if !n.CanDo(automation.Press) {
		return false
	}
	switch n.Role {
	case "button", "menuItem", "toggleButton", "radio", "disclosure":
		return true
	}
	return false
}

// buttonNamed reports whether n is the button that name calls. A button of a row says which row it is of, as "Install 24.11.0"
// in the row of 24.11.0, so a label that starts with name and a space is that button too; a button with the label exactly
// wins over those, where inScope allows it.
func buttonNamed(t automation.Tree, n automation.Node, name string, inScope func(automation.Node) bool) bool {
	if !isButtonRole(n) || !inScope(n) {
		return false
	}
	if n.Label == name {
		return true
	}
	if !strings.HasPrefix(n.Label, name+" ") {
		return false
	}
	for _, m := range t.Nodes {
		if m.Label == name && isButtonRole(m) && inScope(m) {
			return false
		}
	}
	return true
}

// PressKey presses the first element with the key that the application gave it.
func (s *Session) PressKey(key string) {
	s.pressWhere(fmt.Sprintf("the element with the key %q", key), func(_ automation.Tree, n automation.Node) bool {
		return n.KeyText() == key && n.CanDo(automation.Press)
	})
}

// ClickButton presses the button that is called name: its label, or its tooltip
// for a button with an icon only.
func (s *Session) ClickButton(name string) {
	s.pressWhere(fmt.Sprintf("the button %q", name), func(t automation.Tree, n automation.Node) bool {
		return buttonNamed(t, n, name, func(automation.Node) bool { return true })
	})
}

// ClickButtonThatEnds presses the button that is called name, which ends the application as it is pressed: the
// window is not read after it, since it is gone. The application may end before it has answered the press, so that the connection
// closes with no answer (automation.Gone): that is taken for the end that the press asks for, and a scenario sees that the application
// ended with WaitExit, as the one that chooses Quit in the menu of the tray does.
func (s *Session) ClickButtonThatEnds(name string) {
	// The choice that asked the question is taken on the main thread, so the window that shows it may come
	// after the choice: a read of the window before it is there would fail at once, not wait.
	s.WaitFor("the window that asks the question", defaultWait, s.HasWindow)
	s.pressWhereThen(fmt.Sprintf("the button %q", name), func(t automation.Tree, n automation.Node) bool {
		return buttonNamed(t, n, name, func(automation.Node) bool { return true })
	}, true)
}

// ClickItem presses the list item whose title starts with title.
func (s *Session) ClickItem(title string) {
	s.pressWhere(fmt.Sprintf("the item %q", title), func(_ automation.Tree, n automation.Node) bool {
		return n.CanDo(automation.Press) && strings.HasPrefix(n.Label, title) && (n.Role == "button" || n.Role == "listItem")
	})
}

// ClickButtonNear presses the button name in the list item that is titled row.
func (s *Session) ClickButtonNear(row, name string) {
	inRow := func(t automation.Tree, n automation.Node) bool {
		return t.Within(n, func(parent automation.Node) bool { return t.HasTitle(parent, row) })
	}
	s.pressWhere(fmt.Sprintf("the button %q next to %q", name, row), func(t automation.Tree, n automation.Node) bool {
		return buttonNamed(t, n, name, func(m automation.Node) bool { return inRow(t, m) })
	})
}

// Navigate chooses a page (Overview, Projects, ...) in the navigation: its
// buttons are in the landmark of the navigation, and what has the same key
// elsewhere is no page of it.
func (s *Session) Navigate(page string) {
	s.pressWhere("the page with the key "+page, func(t automation.Tree, n automation.Node) bool {
		return n.Role == "button" && n.KeyText() == page && n.CanDo(automation.Press) &&
			t.Within(n, func(parent automation.Node) bool { return parent.Role == "navigation" })
	})
}

// OpenRegistry opens the registry of the plugins, which the toolchain adds
// plugins from.
func (s *Session) OpenRegistry() {
	s.Navigate(Toolchain)
	s.PressKey("add-plugin")
}

// OpenTasks opens the list of the tasks from the overview, which leads to it once
// there is a task.
func (s *Session) OpenTasks() {
	s.Navigate(Overview)
	s.PressKey("all-tasks")
}

// Fill puts the value into the text field that is labelled or hinted label, that is
// in the list item titled label, or that follows the text label (a setting), and
// with submit presses Enter.
func (s *Session) Fill(label, value string, submit bool) {
	var field automation.Node
	s.WaitUntil(fmt.Sprintf("the field %q", label), defaultWait, func(t automation.Tree) bool {
		node, ok := t.Find(func(n automation.Node) bool {
			return n.Role == "textField" && n.CanDo(automation.SetValue) &&
				(n.Label == label || n.Placeholder == label || t.Within(n, func(parent automation.Node) bool { return t.HasTitle(parent, label) }))
		})
		if !ok {
			node, ok = t.FieldAfter(label)
		}
		field = node
		return ok
	})
	if err := s.client.Act(field.ID, automation.SetValue, value); err != nil {
		s.Fail("fill %q: %v", label, err)
	}
	s.Settle()
	if submit {
		if err := s.client.Input(automation.Event{Type: "key", Key: "Enter"}); err != nil {
			s.Fail("submit %q: %v", label, err)
		}
		s.Settle()
	}
}

// isDialog says what the dialogs are.
func isDialog(n automation.Node) bool { return n.Role == "dialog" || n.Role == "alertDialog" }

// TapDialog presses the confirm or the cancel button of the dialog that is open.
func (s *Session) TapDialog(confirm bool) {
	s.WaitUntil("a dialog", defaultWait, func(t automation.Tree) bool {
		_, ok := t.Find(isDialog)
		return ok
	})
	key := "cancel"
	if confirm {
		key = "confirm"
	}
	s.pressWhere(fmt.Sprintf("the %s button of the dialog", key), func(t automation.Tree, n automation.Node) bool {
		return n.KeyText() == key && n.CanDo(automation.Press) && t.Within(n, isDialog)
	})
}

// ChooseMenuItem opens the menu of the button that is called menuButton and
// chooses the item.
func (s *Session) ChooseMenuItem(menuButton, item string) {
	s.ClickButton(menuButton)
	s.pressWhere(fmt.Sprintf("the menu item %q", item), func(t automation.Tree, n automation.Node) bool {
		return isButton(n, item) && t.Within(n, func(parent automation.Node) bool { return parent.Role == "popup" || parent.Role == "menu" })
	})
}

// CheckNoTaskFailed fails the scenario when a task is announced as failed: the snack
// bar of a failure stays until it is closed, or the task dock says it, and the list
// of the tasks shows the row.
func (s *Session) CheckNoTaskFailed() {
	for _, node := range s.Tree().Nodes {
		if (node.Role == "status" || isPressable(node)) && saysFailed(node.Label) ||
			isPressable(node) && strings.Contains(node.Label, ", Failed") {
			s.Fail("%s", strings.ReplaceAll(node.Label, "\n", ": "))
		}
	}
}

// saysFailed reports whether a label says that a task failed as a snack bar and the task
// dock say it, "<title> failed": on the first line of the message of the snack bar, which
// what vfox said follows, and before the ", " after which the dock names what vfox said.
func saysFailed(label string) bool {
	first, _, _ := strings.Cut(label, "\n")
	title, _, _ := strings.Cut(first, ", ")
	return strings.HasSuffix(title, " failed")
}

// PressShortcut presses the keys of a shortcut of the window, as a person does with the keyboard: Alt+P, or Enter, written as the
// menu accelerators of mygo are.
func (s *Session) PressShortcut(keys string) {
	if err := s.client.Input(automation.Event{Type: "key", Key: keys}); err != nil {
		s.Fail("press %s: %v", keys, err)
	}
	s.Settle()
}

// ChooseMenuItemOf opens the menu of the icon button with the key and chooses the item of the menu: the buttons of icons only
// have no label to call them by, and the key is what they are given.
func (s *Session) ChooseMenuItemOf(key, item string) {
	s.PressKey(key)
	s.pressWhere(fmt.Sprintf("the menu item %q of the button with the key %q", item, key), func(t automation.Tree, n automation.Node) bool {
		return isButton(n, item) && t.Within(n, func(parent automation.Node) bool { return parent.Role == "popup" || parent.Role == "menu" })
	})
}

// HasKey tells whether an element has the key.
func HasKey(t automation.Tree, key string) bool {
	_, ok := t.Find(func(n automation.Node) bool { return n.KeyText() == key })
	return ok
}

// WaitForKey waits until an element has the key that the application gave it.
func (s *Session) WaitForKey(key string) automation.Tree {
	return s.WaitUntil(fmt.Sprintf("the element with the key %q", key), defaultWait, func(t automation.Tree) bool { return HasKey(t, key) })
}

// WaitForKeyGone waits until no element has the key: a dialog that was open is closed.
func (s *Session) WaitForKeyGone(key string) {
	s.WaitUntil(fmt.Sprintf("the element with the key %q to go away", key), defaultWait, func(t automation.Tree) bool { return !HasKey(t, key) })
}

// Snack is the text of a snack bar that starts with the text, "" where none does.
func Snack(t automation.Tree, text string) (string, bool) {
	for _, node := range t.Nodes {
		if node.Role == "status" && strings.HasPrefix(node.Label, text) {
			return node.Label, true
		}
	}
	return "", false
}

// WaitForSnack waits until a snack bar says something that starts with the text, and returns what it says.
func (s *Session) WaitForSnack(text string) string {
	var said string
	s.WaitUntil(fmt.Sprintf("a message that starts with %q", text), defaultWait, func(t automation.Tree) bool {
		var ok bool
		said, ok = Snack(t, text)
		return ok
	})
	return said
}

// ValueOf is the text that the element with the key holds: the value of a field, the label of a dropdown or a text, "" where no
// element has the key.
func ValueOf(t automation.Tree, key string) string {
	node, ok := t.Find(func(n automation.Node) bool { return n.KeyText() == key })
	if !ok {
		return ""
	}
	if node.Value != "" {
		return node.Value
	}
	return node.Label
}

// PressDialogKey presses the element of the dialog that is open that has the key: a dialog has buttons that others have the
// key of too (close), which a snack bar or the page behind it may come before.
func (s *Session) PressDialogKey(key string) {
	s.pressWhere(fmt.Sprintf("the element with the key %q in the dialog", key), func(t automation.Tree, n automation.Node) bool {
		return n.KeyText() == key && n.CanDo(automation.Press) && t.Within(n, isDialog)
	})
}

// ClickSnackAction presses the button of the snack bar that says something that starts with the message (Undo, Cancel, Settings).
func (s *Session) ClickSnackAction(message, action string) {
	s.pressWhere(fmt.Sprintf("the button %q of the message %q", action, message), func(t automation.Tree, n automation.Node) bool {
		return isButton(n, action) && t.Within(n, func(parent automation.Node) bool {
			return parent.Role == "status" && strings.HasPrefix(parent.Label, message)
		})
	})
}

// KeysWith lists the keys of the elements whose key starts with the prefix, in the order of the tree: the rows of a list that
// are keyed by what they stand for (member:<folder>).
func KeysWith(t automation.Tree, prefix string) []string {
	var keys []string
	for _, node := range t.Nodes {
		if key := node.KeyText(); strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	return keys
}

// WaitUntilKeys waits until at least count elements have a key that starts with the prefix, such as the rows of a list.
func (s *Session) WaitUntilKeys(description, prefix string, count int) automation.Tree {
	return s.WaitUntil(description, defaultWait, func(t automation.Tree) bool { return len(KeysWith(t, prefix)) >= count })
}
