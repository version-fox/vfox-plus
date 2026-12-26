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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/automation"
)

// The checks of the motion are run here against a model of the application, with a clock of its own: a window that has the policy of
// awake on touch, and that a test breaks in one place. A check that the model of the policy passes and the model that breaks one rule
// of it does not fail is one that cannot fail, and the end-to-end scenario would pass whatever the application did.

// rules are how the model behaves. policy is the policy, and a test breaks one of its rules.
type rules struct {
	// Shown is how long a page that is shown holds its pictures awake, and Tail how long a touch does.
	Shown, Tail time.Duration
	// Never has the pictures ask for frames for ever.
	Never bool
	// PointerWakes has the pointer that comes to a picture wake it, PointerHolds has the pointer that is over it hold it awake,
	// KeyWakes has the keyboard that comes to it wake it, and WheelWakes has the wheel that turns over it wake it.
	PointerWakes, PointerHolds, KeyWakes, WheelWakes bool
	// Obeys has the pictures stay still with less motion, and RowsObey has the rows.
	Obeys, RowsObey bool
	// Ghost has the window ask for frames at rest: something that draws, which no picture counts.
	Ghost bool
	// Counts has the pictures say how many frames they drew.
	Counts bool
	// RowsAnswer has the window ask for a frame as the pointer comes to a row, RowsSettle has the rows that come in with their page
	// settle, and RowsRest has the window ask for none once the pointer has left them.
	RowsAnswer, RowsSettle, RowsRest bool
	// RowsBlip has a page that comes in under a pointer that stood still on a row light the row twice, a moment each, with a long
	// while between (the application does: the first as the page is drawn, the second when the pointer is found to be over the row).
	RowsBlip bool
	// Late has every picture draw one more frame this long after the window opened, as the application does when it reads what is
	// installed again after a task ended: a change of state, which the pictures draw with the motion reduced too.
	Late time.Duration
}

func policy() rules {
	return rules{
		Shown: 2 * time.Second, Tail: 2 * time.Second,
		PointerWakes: true, PointerHolds: true, KeyWakes: true, WheelWakes: true,
		Obeys: true, RowsObey: true, Counts: true,
		RowsAnswer: true, RowsSettle: true, RowsRest: true,
		RowsBlip: true, Late: 1100 * time.Millisecond,
	}
}

// A body is a picture of the model: it draws frames at its rate while it is awake, which is until the time of its last touch and its
// tail are over, and for as long as the pointer is over it.
type body struct {
	key    string
	label  string
	rate   float64
	bounds automation.Rect
	wheel  bool
	frames int
	owed   float64
	until  time.Time
	held   bool
}

// failure is the end of a scenario that a check ordered.
type failure string

// world is the application as a model, which is a window of the checks.
type world struct {
	rules     rules
	now       time.Time
	page      string
	reduced   bool
	pictures  []*body
	rows      []automation.Node
	rowsUntil time.Time
	rowsStuck bool
	// at is where the pointer was left, blips the moments that the row under it is lit as its page comes in, and born when the window
	// opened and late whether the frame that follows a change of state was drawn.
	at      point
	blips   []time.Time
	born    time.Time
	late    bool
	reports []string
}

var _ window = (*world)(nil)

// newWorld is an application on its overview, which has settled, on a computer that has installed something.
func newWorld(r rules) *world {
	rowAt := func(i int, key, label string) automation.Node {
		return automation.Node{Role: "button", Key: key, Label: label, Actions: []string{"press"},
			Bounds: automation.Rect{X: 164, Y: float64(120 + 70*i), Width: 1032, Height: 64}}
	}
	return &world{
		rules: r, now: time.Unix(1_000_000, 0), born: time.Unix(1_000_000, 0), page: appsession.Overview,
		pictures: []*body{
			{key: "activity conveyor", label: "nodejs 24.11.0 installed", rate: 30, wheel: true, bounds: automation.Rect{X: 164, Y: 100, Width: 1032, Height: 200}},
			{key: "atlas", label: "What is in use", rate: 24, bounds: automation.Rect{X: 164, Y: 330, Width: 1032, Height: 380}},
		},
		rows: []automation.Node{rowAt(0, "sdk:maven", "maven, 3.9.16"), rowAt(1, "sdk:mvn2", "mvn2, No version in use"), rowAt(2, "sdk:nodejs", "nodejs, 24.11.1")},
	}
}

func (w *world) Now() time.Time { return w.now }

func (w *world) Sleep(d time.Duration) {
	const step = 5 * time.Millisecond
	for d > 0 {
		dt := min(step, d)
		for _, b := range w.pictures {
			if w.page == appsession.Overview && w.awake(b) {
				b.owed += b.rate * dt.Seconds()
				whole := int(b.owed)
				b.frames, b.owed = b.frames+whole, b.owed-float64(whole)
			}
		}
		w.now = w.now.Add(dt)
		d -= dt
		if w.rules.Late > 0 && !w.late && !w.now.Before(w.born.Add(w.rules.Late)) {
			w.late = true
			for _, b := range w.pictures {
				b.frames++
			}
		}
	}
}

func (w *world) still() bool { return w.reduced && w.rules.Obeys }

// awake says whether the picture asks for a frame.
func (w *world) awake(b *body) bool {
	switch {
	case w.still():
		return false
	case w.rules.Never:
		return true
	}
	return w.now.Before(b.until) || (b.held && w.rules.PointerHolds)
}

// wake holds the picture awake for the time, from now.
func (w *world) wake(b *body, d time.Duration) {
	if until := w.now.Add(d); until.After(b.until) {
		b.until = until
	}
}

// touch is what a touch does to a picture: it paints the frame of the touch, and wakes the picture for its tail unless the motion is
// reduced.
func (w *world) touch(b *body) {
	b.frames++
	if !w.still() {
		w.wake(b, w.rules.Tail)
	}
}

func (w *world) Tree() automation.Tree {
	var nodes []automation.Node
	add := func(n automation.Node) {
		n.ID = fmt.Sprintf("n%d", len(nodes)+1)
		nodes = append(nodes, n)
	}
	for i, page := range []string{appsession.Overview, appsession.Projects, appsession.Toolchain, appsession.Settings} {
		add(automation.Node{Role: "button", Key: page, Label: "Page " + page, Actions: []string{"press"}, Bounds: automation.Rect{X: 0, Y: float64(100 + 70*i), Width: 80, Height: 60}})
	}
	title := map[string]string{appsession.Overview: "Overview", appsession.Toolchain: "Toolchain", appsession.Settings: "Settings"}[w.page]
	add(automation.Node{Role: "heading", Label: title, Bounds: automation.Rect{X: 164, Y: 20, Width: 200, Height: 40}})
	switch w.page {
	case appsession.Overview:
		for _, b := range w.pictures {
			n := automation.Node{Role: "button", Key: b.key, Label: b.label, Bounds: b.bounds, Actions: []string{"focus"}}
			if w.rules.Counts {
				n.Description = fmt.Sprintf("frames: %d", b.frames)
			}
			add(n)
		}
	case appsession.Toolchain:
		for _, row := range w.rows {
			add(row)
		}
	}
	return automation.Tree{Nodes: nodes}
}

func (w *world) View() automation.Rect { return automation.Rect{Width: 1280, Height: 800} }

// settle waits for the window to ask for no frame, as a press of a scenario does, for a moment at the most.
func (w *world) settle() {
	for waited := time.Duration(0); waited < 1500*time.Millisecond && w.Asks(); waited += 10 * time.Millisecond {
		w.Sleep(10 * time.Millisecond)
	}
}

func (w *world) Open(page string) time.Time {
	asked := w.now
	w.page, w.rowsStuck = page, false
	for _, b := range w.pictures {
		// What the pointer is over as the page is shown is under it, though it did not move.
		b.held = page == appsession.Overview && w.at.within(b.bounds)
	}
	switch page {
	case appsession.Overview:
		for _, b := range w.pictures {
			w.wake(b, w.rules.Shown)
		}
	case appsession.Toolchain:
		w.rowsUntil = w.now.Add(900 * time.Millisecond)
		w.rowsStuck = !w.rules.RowsSettle
		w.blips = nil
		if w.rules.RowsBlip && w.overARow() {
			w.blips = []time.Time{w.now, w.now.Add(1500 * time.Millisecond)}
		}
	}
	w.settle()
	return asked
}

// overARow says whether the pointer was left over a row of the toolchain.
func (w *world) overARow() bool {
	return slices.ContainsFunc(w.rows, func(row automation.Node) bool { return w.at.within(row.Bounds) })
}

// blipped says whether a row that the pointer that stood still is over is lit this moment: for a few milliseconds at each of the blips.
func (w *world) blipped() bool {
	return slices.ContainsFunc(w.blips, func(at time.Time) bool { return !w.now.Before(at) && w.now.Before(at.Add(50*time.Millisecond)) })
}

func (w *world) Reduce() {
	w.reduced = true
	w.Open(appsession.Settings)
}

func (w *world) Pointer(at point) {
	w.at = at
	if w.page == appsession.Toolchain && !w.overARow() {
		w.blips = nil // The pointer is no longer over a row that waits to be lit.
	}
	for _, b := range w.pictures {
		if w.page != appsession.Overview {
			break
		}
		switch inside := at.within(b.bounds); {
		case inside:
			b.held = true
			if w.rules.PointerWakes {
				w.touch(b)
			}
		case b.held:
			b.held = false
			if w.rules.PointerWakes && !w.still() {
				w.wake(b, w.rules.Tail)
			}
		}
	}
	if w.page != appsession.Toolchain {
		return
	}
	for _, row := range w.rows {
		if !at.within(row.Bounds) {
			continue
		}
		if w.reduced && w.rules.RowsObey {
			continue // A row is lit at once, in the frame of the pointer, and moves nothing.
		}
		if w.rules.RowsAnswer {
			w.rowsUntil = w.now.Add(250 * time.Millisecond)
		}
		w.rowsStuck = w.rowsStuck || !w.rules.RowsRest
	}
}

func (w *world) Wheel(at point) {
	for _, b := range w.pictures {
		if b.wheel && at.within(b.bounds) && w.rules.WheelWakes {
			w.touch(b)
		}
	}
}

func (w *world) Focus(key string) {
	for _, b := range w.pictures {
		if strings.HasPrefix(b.key, key) && w.rules.KeyWakes {
			w.touch(b)
		}
	}
}

// Reveal scrolls the page, which touches what is in it.
func (w *world) Reveal(string) {
	for _, b := range w.pictures {
		w.touch(b)
	}
}

func (w *world) Asks() bool {
	if w.rules.Ghost {
		return true
	}
	switch w.page {
	case appsession.Toolchain:
		return w.rowsStuck || w.now.Before(w.rowsUntil) || w.blipped()
	case appsession.Overview:
		return slices.ContainsFunc(w.pictures, w.awake)
	}
	return false
}

func (w *world) Report(format string, args ...any) {
	w.reports = append(w.reports, fmt.Sprintf(format, args...))
}

func (w *world) Fail(format string, args ...any) { panic(failure(fmt.Sprintf(format, args...))) }

// ended runs what ends a scenario with a failure of the checks, and gives the failure, "" where it ended well.
func ended(run func()) (message string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			f, ok := recovered.(failure)
			if !ok {
				panic(recovered)
			}
			message = string(f)
		}
	}()
	run()
	return ""
}

func checksOf(w *world) awakeChecks { return awakeChecks{w: w, t: desktopTimings} }

// The application that has the policy passes the whole of the first session, and says what it saw of each picture and of each row.
func TestTheChecksPassAnApplicationThatKeepsThePolicy(t *testing.T) {
	w := newWorld(policy())
	if message := ended(checksOf(w).onAnApplicationThatHasInstalled); message != "" {
		t.Fatalf("the checks fail an application that keeps the policy: %s\nreported:\n%s", message, strings.Join(w.reports, "\n"))
	}
	report := strings.Join(w.reports, "\n")
	for _, want := range []string{
		`the picture of the installations drew its last frame [12]\.[0-9] s after the page was shown`,
		`the map of what is in use drew its last frame`,
		`at rest, as the page left them: no frame in 3 s, from picture of the installations \d+, map of what is in use \d+, and none asked for`,
		`the picture of the installations under the pointer for 3 s: \d+ frames, \d+ a second`,
		`the picture of the installations stopped [12]\.[0-9] s after the pointer left it \(a tail of 2 s\), and neither it nor the window asked`,
		`the picture of the installations stopped [12]\.[0-9] s after the keyboard came to it`,
		`the picture of the installations stopped [12]\.[0-9] s after the wheel turned over it`,
		`the map of what is in use stopped [12]\.[0-9] s after the keyboard came to it`,
		`at rest, the toolchain, its rows in: the window asked for no frame in 3 s`,
		`the row "maven, 3\.9\.16" of the toolchain: the window asked for frames as the pointer came to it \(\d+ times in 0\.7 s\)`,
		`at rest, the toolchain, the pointer gone from its rows: the window asked for no frame in 3 s`,
		`the picture of the installations with less motion, the pointer over it: 1 frames in 3 s, and none asked for`,
		`the map of what is in use with less motion, the keyboard on it: 1 frames in 3 s, and none asked for`,
	} {
		if !regexp.MustCompile(want).MatchString(report) {
			t.Errorf("the checks did not report %q:\n%s", want, report)
		}
	}
	// The wheel does not wake the map, which it moves under the pointer: the checks do not turn it over it.
	for _, line := range w.reports {
		if strings.HasPrefix(line, "the map of what is in use stopped") && strings.Contains(line, "wheel") {
			t.Errorf("the checks turned the wheel over the map, which it does not wake: %s", line)
		}
	}
}

func TestTheChecksDoNotDependOnWhereThePointerWasLeft(t *testing.T) {
	// The pointer of a display that no person is at lies where the display left it, which is in its middle and so over a picture as
	// like as not: the picture is awake under it, and would never come to rest after the entrance of its page.
	w := newWorld(policy())
	w.at = centre(automation.Node{Bounds: w.pictures[0].bounds})
	w.pictures[0].held = true
	if message := ended(checksOf(w).onAnApplicationThatHasInstalled); message != "" {
		t.Errorf("the checks fail an application that keeps the policy, as the pointer was left over a picture: %s\nreported:\n%s", message,
			strings.Join(w.reports, "\n"))
	}
}

func TestTheChecksPassAnApplicationThatStartsWithLessMotion(t *testing.T) {
	w := newWorld(policy())
	w.reduced = true
	if message := ended(checksOf(w).withLessMotionFromTheStart); message != "" {
		t.Fatalf("the checks fail an application that keeps the policy with less motion: %s\nreported:\n%s", message, strings.Join(w.reports, "\n"))
	}
	report := strings.Join(w.reports, "\n")
	for _, want := range []string{
		"the picture of the installations with less motion, the wheel over it: 1 frames in 3 s",
		"at rest, the toolchain, with less motion: the window asked for no frame in 3 s",
		"at rest, the toolchain, with less motion and the pointer gone from its rows: the window asked for no frame in 3 s",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("the checks did not report %q:\n%s", want, report)
		}
	}
}

// A page that comes in under a pointer that stood still on a row lights the row twice, a moment each and a long while apart: the first
// answer of the window that it asks for no frame is not the end of it. The pointer is taken off the row first, and the window is waited
// for to be quiet for a second together. (Where the check took the first answer, the application failed it: its second light fell in the
// seconds that it watched the rows at rest.)
func TestTheRowsThatAStationaryPointerLightsAreWaitedFor(t *testing.T) {
	w := newWorld(policy())
	// The pictures left the pointer over what, in the toolchain, is the second row.
	w.Pointer(centre(w.rows[1]))
	mark := w.Open(appsession.Toolchain)
	if !w.overARow() || len(w.blips) != 2 {
		t.Fatalf("the model did not light the row under the pointer as its page came in: over a row %v, %d blips", w.overARow(), len(w.blips))
	}

	// What the check did before: it took the window that asked for no frame at the first answer, and watched it at rest.
	early := newWorld(policy())
	early.Pointer(centre(early.rows[1]))
	early.Open(appsession.Toolchain)
	if message := ended(func() { checksOf(early).rests("the toolchain, its rows in") }); !strings.Contains(message, "something in it keeps drawing") {
		t.Fatalf("the page lit under a pointer that stood still was at rest at once: %q", message)
	}

	if message := ended(func() { checksOf(w).rowsAreAwakeOnTouch("the toolchain", mark) }); message != "" {
		t.Errorf("the checks fail rows that come in under a pointer that stood still: %s\nreported:\n%s", message, strings.Join(w.reports, "\n"))
	}
	if !strings.Contains(strings.Join(w.reports, "\n"), "at rest, the toolchain, its rows in: the window asked for no frame in 3 s") {
		t.Errorf("the checks did not say that the rows were at rest:\n%s", strings.Join(w.reports, "\n"))
	}

	// The same rows with less motion.
	still := newWorld(policy())
	still.reduced = true
	still.Pointer(centre(still.rows[1]))
	stillMark := still.Open(appsession.Toolchain)
	if message := ended(func() { checksOf(still).rowsAreStill("the toolchain", stillMark) }); message != "" {
		t.Errorf("the checks fail rows that come in with less motion under a pointer that stood still: %s\nreported:\n%s", message, strings.Join(still.reports, "\n"))
	}
}

// A window whose rows never rest is not waited for for ever: the wait ends where the entrance and the tail of the page do.
func TestTheWaitForTheRowsEndsWhereTheEntranceAndTheTailDo(t *testing.T) {
	w := newWorld(policy())
	w.rules.RowsSettle = false
	mark := w.Open(appsession.Toolchain)
	message := ended(func() { checksOf(w).rowsAreAwakeOnTouch("the toolchain", mark) })
	if !strings.Contains(message, "the window still asked for a frame") || !strings.Contains(message, "by 4.4 s even on a computer that is busy") {
		t.Errorf("rows that never settle: %q", message)
	}
}

// The application reads what is installed again a second after a task ended, which draws the pictures once more, with the motion
// reduced too. The session that starts with the motion reduced and has installed something begins when that is over; and where it did
// not wait, the frame fell in the seconds that it watched the pictures at rest, which the application failed it for.
func TestTheFrameThatFollowsAnInstallationIsWaitedFor(t *testing.T) {
	w := newWorld(policy())
	w.reduced = true
	// The installation ended a moment ago: the frame that follows it comes in 1.1 s from the start of the window, as the model has it,
	// and the first thing that the check does with the pictures is to see whether they are at rest.
	if message := ended(checksOf(w).withLessMotionFromTheStart); message != "" {
		t.Fatalf("the checks fail an application that keeps the policy with less motion, with a frame late after its installation: %s\nreported:\n%s",
			message, strings.Join(w.reports, "\n"))
	}

	early := newWorld(policy())
	early.reduced = true
	message := ended(func() { checksOf(early).stillIsStill(installationsPicture, mapPicture) })
	if !strings.Contains(message, "a picture at rest asks for none") {
		t.Errorf("the pictures that were taken for ones at rest a moment after the installation: %q", message)
	}
}

// Each of these is an application that breaks one rule of the policy, which the end-to-end scenario would let pass if a check did not
// see it: the failure says which, and that it is the check that was meant to see it.
func TestTheChecksFailAnApplicationThatBreaksThePolicy(t *testing.T) {
	cases := []struct {
		name   string
		breaks func(*rules)
		want   string
	}{
		{"a picture that never rests", func(r *rules) { r.Never = true }, "it never rests"},
		{"a picture that rests long after its entrance and its tail", func(r *rules) { r.Shown = 6 * time.Second }, "it never rests"},
		{"a window that asks for frames that no picture counts", func(r *rules) { r.Ghost = true }, "something in it that no picture counts keeps drawing"},
		{"pictures that tell no count of frames", func(r *rules) { r.Counts = false }, "tells no count of the frames of the picture of the installations"},
		{"a pointer that does not wake the picture", func(r *rules) { r.PointerWakes, r.PointerHolds = false, false }, "the pointer does not hold it awake"},
		{"a pointer that wakes the picture for its tail only", func(r *rules) { r.PointerHolds = false }, "in second 3 of the 3 that the pointer was over it"},
		{"a tail that is too long", func(r *rules) { r.Tail = 5 * time.Second }, "they are to rest by their tail of 2 s"},
		{"a picture that is cut off where its tail should ease it out", func(r *rules) { r.Tail = 0 }, "which is no tail"},
		{"a keyboard that does not wake the picture", func(r *rules) { r.KeyWakes = false }, "after the keyboard came to it, where it asks for 30 a second"},
		{"a wheel that does not wake the picture", func(r *rules) { r.WheelWakes = false }, "after the wheel turned over it, where it asks for 30 a second"},
		{"a window with less motion that moves its pictures", func(r *rules) { r.Obeys = false }, "with the pointer over it and less motion"},
		{"rows that never come in", func(r *rules) { r.RowsSettle = false }, "where its rows come in within the entrance of 1.4 s and the tail of 2.0 s"},
		{"rows that do not answer the pointer", func(r *rules) { r.RowsAnswer = false }, "asked for no frame as the pointer came to the row"},
		{"rows that go on asking after the pointer left them", func(r *rules) { r.RowsRest = false }, "the pointer gone from its rows"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := policy()
			c.breaks(&r)
			w := newWorld(r)
			message := ended(checksOf(w).onAnApplicationThatHasInstalled)
			if message == "" {
				t.Fatalf("the checks pass an application with %s:\n%s", c.name, strings.Join(w.reports, "\n"))
			}
			if !strings.Contains(message, c.want) {
				t.Errorf("the failure is\n%s\nwant it to say %q", message, c.want)
			}
		})
	}
}

func TestTheChecksFailAnApplicationThatMovesWithLessMotion(t *testing.T) {
	cases := []struct {
		name   string
		breaks func(*rules)
		want   string
	}{
		{"pictures that move", func(r *rules) { r.Obeys = false }, "nothing is to move"},
		{"rows that ask for frames", func(r *rules) { r.RowsObey = false }, "a row is lit at once and moves nothing"},
		{"a window that asks for frames at rest", func(r *rules) { r.Ghost = true }, "something in it that no picture counts keeps drawing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := policy()
			c.breaks(&r)
			w := newWorld(r)
			w.reduced = true
			message := ended(checksOf(w).withLessMotionFromTheStart)
			if message == "" {
				t.Fatalf("the checks pass an application with %s:\n%s", c.name, strings.Join(w.reports, "\n"))
			}
			if !strings.Contains(message, c.want) {
				t.Errorf("the failure is\n%s\nwant it to say %q", message, c.want)
			}
		})
	}
}

// The failures of one of the sessions are those of the check that was meant to see them: an application that breaks one rule is not
// told for another.
func TestTheChecksFailInTheStepThatSeesTheRuleBroken(t *testing.T) {
	r := policy()
	r.KeyWakes = false
	w := newWorld(r)
	if message := ended(checksOf(w).onAnApplicationThatHasInstalled); message == "" {
		t.Fatal("the checks pass an application whose keyboard wakes nothing")
	}
	steps := strings.Join(w.reports, "\n")
	for _, passed := range []string{"the pictures of the overview come to rest", "the picture of the installations is awake on touch"} {
		if !strings.Contains(steps, passed) {
			t.Errorf("the checks do not come to %q before the failure:\n%s", passed, steps)
		}
	}
	for _, never := range []string{"the map is awake on touch", "the rows of the toolchain", "with the motion set to Reduced"} {
		if strings.Contains(steps, never) {
			t.Errorf("the checks go on to %q after the failure:\n%s", never, steps)
		}
	}
}

// A picture that rests by the entrance and the tail of the policy, or a moment after it on a computer that is busy, is no failure, and
// one that goes on after that is: the numbers of the scenario are the policy's, with the slack that it says, and not more.
func TestTheEntranceAndTheTailAreHeldToTheBoundOfThePolicy(t *testing.T) {
	policyEnds := desktopTimings.Entrance + desktopTimings.Tail
	for _, c := range []struct {
		shown time.Duration
		fails bool
	}{
		{policyEnds - time.Second, false},
		{policyEnds, false},
		{policyEnds + desktopTimings.Slack/2, false},
		{policyEnds + desktopTimings.Slack + 600*time.Millisecond, true},
		{2 * policyEnds, true},
	} {
		r := policy()
		r.Shown = c.shown
		w := newWorld(r)
		message := ended(func() {
			checksOf(w).restsAfterTheEntrance(w.Open(appsession.Overview), installationsPicture, mapPicture)
		})
		if (message != "") != c.fails {
			t.Errorf("pictures that rest %.1f s after their page was shown (the policy: %.1f s, and %.1f s of slack): failed %q, want a failure: %v",
				seconds(c.shown), seconds(policyEnds), seconds(desktopTimings.Slack), message, c.fails)
		}
	}
}

func TestBetweenAndLastChangeReadWhatWasWatched(t *testing.T) {
	at := func(ms int, counts ...int) reading {
		return reading{at: time.Duration(ms) * time.Millisecond, counts: counts}
	}
	readings := []reading{at(0, 10, 5), at(500, 12, 5), at(1000, 15, 5), at(1500, 15, 5), at(2000, 15, 5)}
	if got := between(readings, 0, 0, time.Second); got != 5 {
		t.Errorf("between 0 and 1 s: %d, want 5", got)
	}
	if got := between(readings, 0, 1500*time.Millisecond, 2*time.Second); got != 0 {
		t.Errorf("between 1.5 and 2 s: %d, want 0", got)
	}
	if got := between(readings, 0, 3*time.Second, 4*time.Second); got != 0 {
		t.Errorf("between 3 and 4 s, where nothing was read: %d, want 0", got)
	}
	if last, moved := lastChange(readings, 0); !moved || last != time.Second {
		t.Errorf("the first picture last changed at %v (%v), want 1 s", last, moved)
	}
	if last, moved := lastChange(readings, 1); moved || last != 0 {
		t.Errorf("the second picture last changed at %v (%v), want never", last, moved)
	}
	if _, asked := firstAsked(readings); asked {
		t.Error("a window that was not asked is one that asked for a frame")
	}
	readings[3].asked = true
	if at, asked := firstAsked(readings); !asked || at != 1500*time.Millisecond {
		t.Errorf("the window first asked at %v (%v), want 1.5 s", at, asked)
	}
}

// The least that a touched picture draws in each second of the touch is a sixth of what it asks for, and one frame where that is less:
// the numbers that the documents give, and well under what the picture draws on a computer that is not busy.
func TestAPictureIsTouchedAtASixthOfItsRateAtTheLeast(t *testing.T) {
	for _, c := range []struct {
		p    awakePicture
		want int
	}{
		{installationsPicture, 5},
		{mapPicture, 4},
		{awakePicture{Rate: 3}, 1},
	} {
		if got := c.p.risesBy(); got != c.want {
			t.Errorf("a picture that asks for %d frames a second must rise by %d in each, got %d", c.p.Rate, c.want, got)
		}
	}
}

// fixedTree is a window that shows the tree that it is given.
type fixedTree struct {
	*world
	tree automation.Tree
}

func (f fixedTree) Tree() automation.Tree { return f.tree }

func TestTheCheckTakesThePointerToATitleThatNothingCovers(t *testing.T) {
	box := func(x, y float64) automation.Rect { return automation.Rect{X: x, Y: y, Width: 400, Height: 100} }
	card := automation.Node{Role: "button", Actions: []string{"press"}, Bounds: box(100, 0)}
	picture := automation.Node{Role: "button", Key: "atlas conveyor", Description: "frames: 3", Bounds: box(500, 0)}
	title := func(label string, x, y float64) automation.Node {
		return automation.Node{Role: "heading", Label: label, Bounds: automation.Rect{X: x, Y: y, Width: 100, Height: 20}}
	}
	var failure string
	away := func(nodes ...automation.Node) point {
		failure = ""
		var at point
		w := fixedTree{world: newWorld(policy()), tree: automation.Tree{Nodes: nodes}}
		failure = ended(func() { at = (awakeChecks{w: w, t: desktopTimings}).awayFrom(mapPicture) })
		return at
	}

	// The first title is under a card that can be pressed, the second is under the picture that the pointer is taken from, the third is
	// out of the window, and the fourth is what nothing covers: it has the pointer.
	if at := away(card, title("under the card", 150, 30), picture, title("under the picture", 550, 30), title("out of the window", 600, 900), title("free", 1000, 300)); at != (point{1050, 310}) {
		t.Errorf("the pointer is taken to %v (%s), want the middle of the title that nothing covers (1050, 310)", at, failure)
	}
	if away(card, title("under the card", 150, 30), picture, title("under the picture", 550, 30)); !strings.Contains(failure, "no title in view that nothing covers") {
		t.Errorf("a window with no such title is not a failure of the check: %q", failure)
	}
}

func TestTheToolchainRowsThePointerIsTakenToAreTheFirstThreePlugins(t *testing.T) {
	button := func(key string) automation.Node { return automation.Node{Role: "button", Key: key} }
	tree := automation.Tree{Nodes: []automation.Node{
		button("0"), button("sdk:maven"), {Role: "text", Key: "sdk:not-a-button"}, button("sdk:mvn2"), button("sdk:nodejs"), button("sdk:zig"), button("add-plugin"),
	}}
	var keys []string
	for _, row := range pluginRows(tree) {
		keys = append(keys, row.KeyText())
	}
	if want := []string{"sdk:maven", "sdk:mvn2", "sdk:nodejs"}; !slices.Equal(keys, want) {
		t.Errorf("the rows are %q, want %q", keys, want)
	}
	if rows := pluginRows(automation.Tree{Nodes: []automation.Node{button("0")}}); len(rows) != 0 {
		t.Errorf("a toolchain that lists no plugin has rows %v", rows)
	}
}

func TestTheChecksFailWhereTheToolchainListsNoPlugin(t *testing.T) {
	w := newWorld(policy())
	w.rows = nil
	if message := ended(func() { checksOf(w).rowsAreAwakeOnTouch("the toolchain", w.Open(appsession.Toolchain)) }); !strings.Contains(message, "lists no plugin") {
		t.Errorf("the failure is %q, want one that the toolchain lists no plugin", message)
	}
}

// The numbers of the scenario are those of the application, and the keys that it finds the pictures by are the application's.
func TestTheScenarioHoldsTheApplicationToItsOwnNumbers(t *testing.T) {
	root, err := appsession.FindRepoRoot()
	if err != nil {
		t.Skipf("no repository to read the application from: %v", err)
	}
	source := func(path string) string {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	number := func(text, name string) int {
		match := regexp.MustCompile(`(?m)^\s*` + name + `\s*=\s*(\d+)\b`).FindStringSubmatch(text)
		if match == nil {
			t.Fatalf("no constant %s in the application", name)
		}
		n, _ := strconv.Atoi(match[1])
		return n
	}
	duration := func(text, name string) time.Duration {
		match := regexp.MustCompile(`(?m)^\s*` + name + `\s*=\s*(\d+) \* time\.(Second|Millisecond)\b`).FindStringSubmatch(text)
		if match == nil {
			t.Fatalf("no duration %s in the application", name)
		}
		n, _ := strconv.Atoi(match[1])
		if match[2] == "Second" {
			return time.Duration(n) * time.Second
		}
		return time.Duration(n) * time.Millisecond
	}

	awake := source("mygo/ui/kit/awake.go")
	if got := duration(awake, "DesktopTail"); got != desktopTimings.Tail {
		t.Errorf("the tail of the desktop is %v in the application and %v in the scenario", got, desktopTimings.Tail)
	}
	if got := duration(awake, "EntranceBurst"); got != desktopTimings.Entrance {
		t.Errorf("the entrance is %v in the application and %v in the scenario", got, desktopTimings.Entrance)
	}
	if got := number(awake, "AwakeRate"); got != installationsPicture.Rate {
		t.Errorf("the picture of the installations asks for %d frames a second in the application and %d in the scenario", got, installationsPicture.Rate)
	}
	if got := number(source("mygo/ui/picture/atlas.go"), "flowRate"); got != mapPicture.Rate {
		t.Errorf("the map asks for %d frames a second in the application and %d in the scenario", got, mapPicture.Rate)
	}
	pictures := source("mygo/ui/pictures.go")
	for _, p := range []awakePicture{installationsPicture, mapPicture} {
		if !strings.Contains(pictures, `ID: "`+p.Key+`"`) {
			t.Errorf("the application has no picture with the key %q, which the scenario finds %s by", p.Key, p.Name)
		}
	}
	// The scenario waits as long as the policy says and not longer: a slack of more than the second that a busy computer needs would
	// let a picture rest late.
	if desktopTimings.Slack > time.Second || desktopTimings.Rest < 3*time.Second || desktopTimings.Stops != 3*time.Second {
		t.Errorf("the scenario waits %+v, where the policy is 3 s to rest after a touch with a slack of 1 s at the most", desktopTimings)
	}
	if desktopTimings.Stops < desktopTimings.Tail+time.Second/2 {
		t.Errorf("a picture is to have rested %v after the touch, and its tail is %v: the scenario allows it no time to ease out", desktopTimings.Stops, desktopTimings.Tail)
	}
}

// The scenario is two sessions: the first starts with the motion set to Full, whatever the desktop of the computer asks (the Windows
// Server of a runner has the animations off, and the motion of System is Reduced there, with the pictures standing still), and the
// second with the motion set to Reduced.
func TestTheMotionScenarioRunsTwoSessionsTheFirstWithFullMotionAndTheSecondWithLess(t *testing.T) {
	var names []string
	var configs []appsession.Config
	run := func(failing string) runner {
		return func(config appsession.Config, name string, scenario func(*appsession.Session)) error {
			names, configs = append(names, name), append(configs, config)
			if scenario == nil {
				t.Errorf("the session %s has no scenario", name)
			}
			if name == failing {
				return errors.New("the session failed")
			}
			return nil
		}
	}
	if err := runMotion([]string{"application", "--flag"}, "fixtures", run("")); err != nil {
		t.Fatal(err)
	}
	if want := []string{"motion", "motion-reduced"}; !slices.Equal(names, want) {
		t.Fatalf("the sessions are %q, want %q", names, want)
	}
	for _, config := range configs {
		if !slices.Equal(config.Command, []string{"application", "--flag"}) || config.Fixtures != "fixtures" || config.NoSettings {
			t.Errorf("a session is given %+v, want the command and the fixtures of the scenario, and settings", config)
		}
	}
	if got := configs[0].Settings["motion"]; got != "full" {
		t.Errorf("the first session starts with the motion set to %v, want full: System would follow a desktop that has its animations off", got)
	}
	if got := configs[1].Settings["motion"]; got != "reduced" {
		t.Errorf("the second session starts with the motion set to %v, want reduced", got)
	}

	// A first session that fails ends the scenario: the second is not run on an application that is known not to rest.
	names = nil
	if err := runMotion([]string{"application"}, "fixtures", run("motion")); err == nil {
		t.Error("a failure of the first session is not a failure of the scenario")
	}
	if want := []string{"motion"}; !slices.Equal(names, want) {
		t.Errorf("the sessions after a failure are %q, want %q", names, want)
	}
}
