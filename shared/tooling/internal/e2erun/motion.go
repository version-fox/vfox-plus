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

// The motion scenario holds the desktop application to the policy that decides what moves by itself, awake on touch
// (docs/en/dev/design-system.md#awake-on-touch): a picture moves, and asks for frames, as its page is shown, while the pointer is over it
// and while the keyboard or the wheel touches it, and for a tail after the last of that; and then it rests, and asks for no frame at all.
// The unit tests of the clock step it with a clock of their own, and say nothing of the application that wires it, whose picture may
// keep a timer that nobody sees. This runs the built application, as a person uses it, and counts what it draws:
//
//   - the pictures of the overview, the picture of the installations and the map of what is in use, say how many frames they drew
//     in the build of the end-to-end scenarios, as the end of their description (`frames: 12`, picture.FramesPrefix;
//     automation.Tree.Frames). The scenario reads the count, waits as long as the case needs, and reads it again: at rest the counts
//     are the same, and under the pointer they are not;
//   - the rows of the toolchain have no such count, and the window has none, but the window can say whether it asks for a frame this
//     moment (idle of the automation plugin, which waits for the content to ask for none): it takes in every part of a page at once,
//     and a window at rest is asked a few times in a second for seconds, and says every time that it asks for none. That answer is
//     asked for only where the window is at rest: the plugin builds the frame that is asked for when it is asked, which a window that
//     is awake would draw more of than it does;
//   - with the motion set to Reduced nothing moves at all, in the window that the person switches it in and in the one that starts
//     that way.
//
// The checks (motion_checks.go) are written against a window, which the application is one of (motion_window.go), so that a test of
// them has a window of its own, with a clock of its own, and fails a picture that never rests, one that never wakes, one whose tail is
// long, one that has none, and one that moves where it should not (motion_test.go): a check that cannot fail is no check.

// awakeTimings are the numbers of the policy, which the scenario holds the application to. A test reads the constants of the
// application and fails where these differ from them (TestTheScenarioHoldsTheApplicationToItsOwnNumbers).
type awakeTimings struct {
	// Entrance is the longest burst of full energy that a picture has as its page is shown (kit.EntranceBurst), and Tail how long it
	// keeps moving after the last touch, with its energy easing to zero (kit.DesktopTail).
	Entrance, Tail time.Duration
	// Slack is how much later than the policy a picture may rest on a computer that is busy with other work: the clock of a picture is
	// the time, so that a busy computer draws fewer frames and not later ones, but the last frame has to be drawn.
	Slack time.Duration
	// Quiet is how long a count that does not change is taken for a picture that rests, as the page is shown.
	Quiet time.Duration
	// Rest is how long a picture at rest is watched, and how long a picture that is touched is, and Stops how long after the touch
	// the picture has come to rest by.
	Rest, Stops time.Duration
	// Poll is how often the pictures are read while they are watched, and Probe how often the window is asked whether it asks for a
	// frame, which is what its rows are watched by.
	Poll, Probe time.Duration
}

// desktopTimings are the numbers of the policy on the desktop.
var desktopTimings = awakeTimings{
	Entrance: 1400 * time.Millisecond, Tail: 2 * time.Second, Slack: time.Second, Quiet: time.Second,
	Rest: 3 * time.Second, Stops: 3 * time.Second, Poll: 100 * time.Millisecond, Probe: 50 * time.Millisecond,
}

// A picture is what the overview draws that moves by itself.
type awakePicture struct {
	// Name is how a report says it, Key its key in the window, which the count of its frames is read by.
	Name, Key string
	// Rate is how many frames a second it asks for while it is awake (kit.AwakeRate, and the flowRate of the map).
	Rate int
	// Wheel says that the wheel over it touches it, as it does the picture of the installations and not the map, which the
	// wheel moves under the pointer and does not wake.
	Wheel bool
}

// The pictures of the overview.
var (
	installationsPicture = awakePicture{Name: "the picture of the installations", Key: "activity", Rate: 30, Wheel: true}
	mapPicture           = awakePicture{Name: "the map of what is in use", Key: "atlas", Rate: 24}
)

// risesBy is how many frames a second a picture that is touched draws at the least: a sixth of what it asks for, which a computer that
// is busy with other work, or draws in software, still does, and which is many times what a picture at rest draws, which is none.
func (p awakePicture) risesBy() int { return max(p.Rate/6, 1) }

// stillBy is how many frames a picture that moves nothing may draw as it is touched: the one that the touch itself paints, and the
// one that the frame after it paints. A picture that moves draws as many as it asks for in a second.
const stillBy = 2

// installForThePicture installs a version of Node.js, as the scenario of the fake vfox does, so that the picture of the installations has
// one to show once the overview is opened again, and waits for the picture to say that it is installed: a picture of an installation
// that runs is held awake, which is what it is for.
func installForThePicture(s *appsession.Session) {
	s.Navigate(appsession.Toolchain)
	s.ClickItem("nodejs")
	s.WaitForText("22.21.0")
	s.ClickButton("Add version")
	s.WaitForText("26.15.0")
	s.Fill("Filter versions", "24.11.0", false)
	s.WaitForText("24.11.0")
	s.ClickButtonNear("24.11.0", "Install")
	s.WaitForTask("Install nodejs@24.11.0")
	s.Navigate(appsession.Overview)
	s.WaitUntil("the picture of the installations to say that the version is installed", 60*time.Second, func(t automation.Tree) bool {
		node, ok := pictureNode(t, installationsPicture.Key)
		return ok && strings.HasSuffix(node.Label, "installed")
	})
}

// motionScenario is the application on a computer that has installed something, whose overview has both pictures.
func motionScenario(s *appsession.Session) {
	s.WaitForText("In use")
	installForThePicture(s)
	awakeChecks{w: liveWindow{s}, t: desktopTimings}.onAnApplicationThatHasInstalled()
}

// reducedScenario is the application that starts with the motion set to Reduced, on a computer that has installed something.
func reducedScenario(s *appsession.Session) {
	s.WaitForText("In use")
	installForThePicture(s)
	awakeChecks{w: liveWindow{s}, t: desktopTimings}.withLessMotionFromTheStart()
}

// runMotion runs the motion scenario in sessions of its own, after those of the fake vfox: the pictures of an application that has the
// motion set to Full, and those of one that has it set to Reduced. The first does not leave it to the desktop, which a server has with
// its animations off (the Windows Server of a runner has): the motion of System is then Reduced, and the pictures stand still.
func runMotion(command []string, fixtures string, run runner) error {
	full := appsession.Config{Command: command, Fixtures: fixtures, Settings: map[string]any{"motion": "full"}}
	if err := run(full, "motion", motionScenario); err != nil {
		return err
	}
	config := appsession.Config{Command: command, Fixtures: fixtures, Settings: map[string]any{"motion": "reduced"}}
	return run(config, "motion-reduced", reducedScenario)
}
