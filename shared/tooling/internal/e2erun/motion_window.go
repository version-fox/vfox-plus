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

package e2erun

import (
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/automation"
)

// liveWindow is the window of the application of a session: what the checks of the motion (motion_checks.go) ask of a window,
// done through the automation plugin as a person does it.
type liveWindow struct{ s *appsession.Session }

func (l liveWindow) Now() time.Time        { return time.Now() }
func (l liveWindow) Sleep(d time.Duration) { time.Sleep(d) }
func (l liveWindow) Tree() automation.Tree { return l.s.Tree() }

func (l liveWindow) View() automation.Rect {
	windows, err := l.s.Client().Windows()
	if err != nil || len(windows) == 0 {
		l.s.Fail("read the size of the window: %v", err)
	}
	return windows[0].ContentBounds
}

// Open chooses the page in the navigation, which waits for the window to settle for a moment: the page was shown some while after
// the time that it gives.
func (l liveWindow) Open(page string) time.Time {
	asked := time.Now()
	l.s.Navigate(page)
	return asked
}

// Reduce chooses Reduced for the motion, in the settings, where it stays.
func (l liveWindow) Reduce() {
	l.s.Navigate(appsession.Settings)
	l.s.ClickButton("Reduced")
}

func (l liveWindow) Pointer(at point) {
	l.send(automation.Event{Type: "pointerMove", X: at.X, Y: at.Y})
}

func (l liveWindow) Wheel(at point) {
	l.send(automation.Event{Type: "wheel", X: at.X, Y: at.Y, DY: 3, Precise: true})
}

func (l liveWindow) send(events ...automation.Event) {
	if err := l.s.Client().Input(events...); err != nil {
		l.s.Fail("send %+v to the window: %v", events, err)
	}
}

func (l liveWindow) Focus(key string)  { l.act(key, automation.Focus) }
func (l liveWindow) Reveal(key string) { l.act(key, automation.ScrollIntoView) }

// act does what the action is to the picture that has the key. The frame between the reading of the window and the action may have
// changed the ID of the element, as it does for the presses of a scenario: it is read again.
func (l liveWindow) act(key string, action automation.Action) {
	var failure error
	for range 3 {
		node, ok := pictureNode(l.s.Tree(), key)
		if !ok {
			l.s.Fail("the window has no picture with the key %q to %s", key, action)
		}
		if failure = l.s.Client().Act(node.ID, action, ""); failure == nil {
			return
		}
		if !automation.IsCode(failure, "no_element") {
			break
		}
	}
	l.s.Fail("%s the picture %q: %v", action, key, failure)
}

// Asks is whether the content of the window asks for a frame that it has not drawn: idle of the automation plugin answers once it
// asks for none, and a window that is given no time to answer in is one that asks for one now.
func (l liveWindow) Asks() bool {
	err := l.s.Client().Idle(time.Millisecond)
	switch {
	case err == nil:
		return false
	case automation.IsCode(err, "timeout"):
		return true
	}
	l.s.Fail("ask the window whether it settled: %v", err)
	return false
}

func (l liveWindow) Report(format string, args ...any) { appsession.Report(format, args...) }
func (l liveWindow) Fail(format string, args ...any)   { l.s.Fail(format, args...) }

// pictureNode finds the picture with the key in the tree: the node that counts frames and has the key, or the key and a word after it
// (the picture of the installations is `activity conveyor`, and `activity` is its key whatever its mode).
func pictureNode(tree automation.Tree, key string) (automation.Node, bool) {
	return tree.Find(func(n automation.Node) bool {
		_, counts := n.Frames()
		return counts && (n.KeyText() == key || strings.HasPrefix(n.KeyText(), key+" "))
	})
}

// pluginRows are the rows of the list of the plugins of the toolchain that the pointer is taken to: the first three.
func pluginRows(tree automation.Tree) []automation.Node {
	rows := tree.Filter(func(n automation.Node) bool { return n.Role == "button" && strings.HasPrefix(n.KeyText(), "sdk:") })
	return rows[:min(len(rows), 3)]
}
