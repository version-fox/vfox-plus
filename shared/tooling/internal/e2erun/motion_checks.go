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
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
	"github.com/version-fox/vfox-plus/shared/tooling/internal/automation"
)

// A point is a place in the window, in dp.
type point struct{ X, Y float64 }

// centre is the middle of what the node says that it takes.
func centre(n automation.Node) point {
	return point{n.Bounds.X + n.Bounds.Width/2, n.Bounds.Y + n.Bounds.Height/2}
}

// within says whether the point is in the rectangle, which the bounds of a node are.
func (p point) within(r automation.Rect) bool {
	return p.X >= r.X && p.X <= r.X+r.Width && p.Y >= r.Y && p.Y <= r.Y+r.Height
}

// A window is the application as the checks of the motion see it: what they read of it and what they do to it, and the time that they
// wait in, which a test keeps by itself so that it need not wait for seconds. The application is one (liveWindow, motion_window.go).
type window interface {
	// Now and Sleep are the clock of the checks.
	Now() time.Time
	Sleep(time.Duration)
	// Tree is what the window shows, and View the size of the window.
	Tree() automation.Tree
	View() automation.Rect
	// Open shows a page, as a person does by choosing it (appsession.Overview, ...), and gives the time that it was asked for: the page
	// is shown, and the window has settled, some while after. Reduce chooses Reduced for the motion, in the settings.
	Open(page string) time.Time
	Reduce()
	// Pointer moves the pointer to a place of the window, and Wheel turns the wheel over a place.
	Pointer(point)
	Wheel(point)
	// Focus gives the keyboard focus to the picture that has the key, and Reveal scrolls it into view.
	Focus(key string)
	Reveal(key string)
	// Asks says whether the window asks for a frame this moment.
	Asks() bool
	// Report says what was seen, and Fail ends the scenario with what was not.
	Report(format string, args ...any)
	Fail(format string, args ...any)
}

// awakeChecks are the checks of the policy, on a window.
type awakeChecks struct {
	w window
	t awakeTimings
}

// outside is a place out of the window, which lights nothing. The pointer of a display that no person is at lies where the display
// left it, in its middle, which is over a picture as like as not and holds it awake: the pointer is taken there before the pictures
// are watched at rest.
var outside = point{-100, -100}

// onAnApplicationThatHasInstalled is the first session: the application at the overview, which has both pictures. They come to rest
// after the entrance of the page and their tail, are awake under the pointer, at the keyboard and under the wheel and rest again, the
// rows of the toolchain ask for frames as the pointer comes to them and for none at rest, and the motion that the person sets to
// Reduced stops them.
func (c awakeChecks) onAnApplicationThatHasInstalled() {
	pictures := []awakePicture{installationsPicture, mapPicture}

	c.w.Report("the pictures of the overview come to rest, and stay at rest")
	c.w.Pointer(outside)
	mark := c.w.Open(appsession.Overview)
	c.restsAfterTheEntrance(mark, pictures...)
	// What the session left (the application reads what is installed again a second after a task ended, and draws the pictures once more
	// where that changed something) is over before they are watched at rest, as it is in the second session.
	c.settled("after the page came to rest", pictures...)
	c.staysAtRest("as the page left them", pictures...)

	c.w.Report("the picture of the installations is awake on touch")
	c.awakeOnTouch(installationsPicture, pictures...)
	c.w.Report("the map is awake on touch")
	c.awakeOnTouch(mapPicture, pictures...)

	c.w.Report("the rows of the toolchain ask for frames as the pointer comes to them, and for none at rest")
	c.rowsAreAwakeOnTouch(c.w.Open(appsession.Toolchain))

	c.w.Report("with the motion set to Reduced nothing moves")
	c.w.Reduce()
	c.w.Open(appsession.Overview)
	c.stillIsStill(pictures...)
}

// withLessMotionFromTheStart is the second session, which starts with the motion set to Reduced: its pictures are drawn still, and
// nothing that touches them moves them or has them ask for frames; nor do the rows of the toolchain. It begins once the installation
// that the session made has left what it leaves: the application reads what is installed again a second after a task ended, which draws
// the pictures once more, as a change of state does with the motion reduced too.
func (c awakeChecks) withLessMotionFromTheStart() {
	c.w.Report("with the motion set to Reduced from the start, nothing moves")
	c.w.Pointer(outside)
	c.settled("after the installation ended", installationsPicture, mapPicture)
	c.stillIsStill(installationsPicture, mapPicture)
	c.rowsAreStill("the toolchain", c.w.Open(appsession.Toolchain))
}

// frames reads the counts of the frames that the pictures drew, in one reading of the window.
func (c awakeChecks) frames(pictures ...awakePicture) []int {
	tree := c.w.Tree()
	counts := make([]int, len(pictures))
	for i, p := range pictures {
		node, ok := pictureNode(tree, p.Key)
		if !ok {
			c.w.Fail("the window tells no count of the frames of %s (the key %q): the build of the end-to-end scenarios ends the description of a "+
				"picture with the number of frames that it drew (`frames: 12`), and the window shows:\n%s", p.Name, p.Key, tree.Describe())
		}
		counts[i], _ = node.Frames()
	}
	return counts
}

// A reading is what the pictures counted at a time after a mark, and whether the window asked for a frame then, where it was asked.
type reading struct {
	at     time.Duration
	counts []int
	asked  bool
}

// watch reads the pictures every Poll for as long as d, from the mark, and gives the readings: the first is at the mark. The window is
// asked whether it asks for a frame in the readings that are probeFrom after the mark or later: a window that is awake builds the
// frame that it is asked about, which draws more frames than it would, so that it is asked where it is to be at rest only.
func (c awakeChecks) watch(mark time.Time, d, probeFrom time.Duration, pictures ...awakePicture) []reading {
	var readings []reading
	for {
		r := reading{at: c.w.Now().Sub(mark), counts: c.frames(pictures...)}
		if r.at >= probeFrom {
			r.asked = c.w.Asks()
		}
		readings = append(readings, r)
		if left := d - c.w.Now().Sub(mark); left > 0 {
			c.w.Sleep(min(c.t.Poll, left))
			continue
		}
		return readings
	}
}

// lastChange is when the count of the picture i last changed in the readings, and whether it changed at all.
func lastChange(readings []reading, i int) (time.Duration, bool) {
	for j := len(readings) - 1; j > 0; j-- {
		if readings[j].counts[i] != readings[j-1].counts[i] {
			return readings[j].at, true
		}
	}
	return 0, false
}

// between is how many frames the picture i drew between the first reading that is at or after from and the last that is at or before to.
func between(readings []reading, i int, from, to time.Duration) int {
	first, last := -1, -1
	for j, r := range readings {
		if r.at >= from && first < 0 {
			first = j
		}
		if r.at <= to {
			last = j
		}
	}
	if first < 0 || last < first {
		return 0
	}
	return readings[last].counts[i] - readings[first].counts[i] //nolint:gosec // Both are indexes of readings: the guard above saw to it.
}

// firstAsked is when the window first asked for a frame in the readings that probed it, and whether it did.
func firstAsked(readings []reading) (time.Duration, bool) {
	for _, r := range readings {
		if r.asked {
			return r.at, true
		}
	}
	return 0, false
}

// seconds says a duration in seconds, for a report.
func seconds(d time.Duration) float64 { return d.Seconds() }

// restsAfterTheEntrance has the pictures come to rest after the page that has them was shown, at the mark: the entrance of the page,
// which holds them awake, and their tail, are over by Entrance and Tail after it, and a computer that is busy may be Slack late. The
// pictures are watched for Quiet more, in which a picture that rests draws nothing. It says when each of them drew its last frame.
func (c awakeChecks) restsAfterTheEntrance(mark time.Time, pictures ...awakePicture) {
	latest := c.t.Entrance + c.t.Tail + c.t.Slack
	readings := c.watch(mark, latest+c.t.Quiet, latest+c.t.Quiet+1, pictures...)
	end := readings[len(readings)-1]
	for i, p := range pictures {
		last, moved := lastChange(readings, i)
		if moved && last > latest {
			c.w.Fail("%s drew a frame %.1f s after its page was shown (%d frames in all, and %d of them in the last %.0f s of the %.1f s that it was watched), "+
				"where the entrance of %.1f s and the tail of %.1f s that follows it end it by %.1f s, even on a computer that is busy: it never rests",
				p.Name, seconds(last), end.counts[i], between(readings, i, end.at-c.t.Quiet, end.at), seconds(c.t.Quiet), seconds(end.at),
				seconds(c.t.Entrance), seconds(c.t.Tail), seconds(latest))
		}
		said := "drew no frame after the first reading"
		if moved {
			said = fmt.Sprintf("drew its last frame %.1f s after the page was shown", seconds(last))
		}
		c.w.Report("%s %s (%d in all), within the %.1f s of the entrance and its tail", p.Name, said, end.counts[i], seconds(c.t.Entrance+c.t.Tail))
	}
}

// staysAtRest has the pictures, which rest, watched for Rest: no count changes, and the window asks for no frame, in any reading.
func (c awakeChecks) staysAtRest(what string, pictures ...awakePicture) {
	readings := c.watch(c.w.Now(), c.t.Rest, 0, pictures...)
	for i, p := range pictures {
		if last, moved := lastChange(readings, i); moved {
			c.w.Fail("%s drew %d frames in the %.0f s that it was at rest (%s), the last of them %.1f s into it: a picture at rest asks for none",
				p.Name, readings[len(readings)-1].counts[i]-readings[0].counts[i], seconds(c.t.Rest), what, seconds(last))
		}
	}
	if at, asked := firstAsked(readings); asked {
		c.w.Fail("the window asked for a frame %.1f s into the %.0f s that it was at rest (%s), where the counts of its pictures stood still: "+
			"something in it that no picture counts keeps drawing", seconds(at), seconds(c.t.Rest), what)
	}
	counts := make([]string, len(pictures))
	for i, p := range pictures {
		counts[i] = fmt.Sprintf("%s %d", strings.TrimPrefix(p.Name, "the "), readings[0].counts[i])
	}
	c.w.Report("at rest, %s: no frame in %.0f s, from %s, and none asked for by the window", what, seconds(c.t.Rest), strings.Join(counts, ", "))
}

// quiet waits for what a scroll or a pointer that went by left to end: the counts of the pictures stand still, and the window asks for no
// frame, for Quiet (the bar of a scroll fades a moment after it, in a frame of its own, and a page that scrolls under a pointer that
// stands still has a picture come under it, which is awake until the pointer goes and its tail is over). It fails where that does not
// come within the tail that a touch holds a picture awake for. It is the way into a check of pictures at rest, which it does not make:
// the window is asked in it, which builds the frame that it asks for.
func (c awakeChecks) quiet(what string, pictures ...awakePicture) {
	c.quietFor(c.t.Quiet, what, pictures...)
}

// settled waits for what a change of state leaves to be over: the pictures draw no frame, and the window asks for none, for two Quiets
// together, which a frame that comes a Quiet after the change (as the one that the application draws a second after a task ended does)
// falls in.
func (c awakeChecks) settled(what string, pictures ...awakePicture) {
	c.quietFor(2*c.t.Quiet, what, pictures...)
}

// quietFor is quiet for the time that the counts and the window are to stand still for.
func (c awakeChecks) quietFor(d time.Duration, what string, pictures ...awakePicture) {
	mark := c.w.Now()
	last, drew, asked := c.frames(pictures...), mark, mark
	for {
		now := c.w.Now()
		if counts := c.frames(pictures...); !slices.Equal(counts, last) {
			last, drew = counts, now
		}
		if c.w.Asks() {
			asked = now
		}
		if now.Sub(drew) >= d && now.Sub(asked) >= d {
			return
		}
		if now.Sub(mark) > c.t.Tail+c.t.Slack+d {
			// It is the window that goes on where the counts of the pictures stand still: what draws is none of them.
			if asked.After(drew) {
				c.w.Fail("the window asked for frames for %.1f s %s, where the counts of its pictures stood still (%v frames): "+
					"something in it that no picture counts keeps drawing", seconds(now.Sub(mark)), what, last)
			}
			c.w.Fail("the pictures went on drawing frames for %.1f s %s (%v frames by then): they are to rest by their tail of %.0f s",
				seconds(now.Sub(mark)), what, last, seconds(c.t.Tail))
		}
		c.w.Sleep(c.t.Poll)
	}
}

// windowQuiet waits for the window to ask for no frame for Quiet together, after the page that has no counts of frames was shown at the
// mark: the rows that come in settle within the entrance of the page and the tail of what touched them, and a computer that is busy may
// be Slack late. A single answer that says that the window asks for none is not enough, for a row that was lit in one frame is lit in
// the next one a moment later, which the page that comes in under a pointer that stood still does.
func (c awakeChecks) windowQuiet(mark time.Time, page string) {
	latest := c.t.Entrance + c.t.Tail + c.t.Slack
	last := c.w.Now()
	for {
		now := c.w.Now()
		if c.w.Asks() {
			last = now
		}
		if now.Sub(last) >= c.t.Quiet {
			return
		}
		if last.Sub(mark) > latest {
			c.w.Fail("the window still asked for a frame %.1f s after %s was shown, where its rows come in within the entrance of %.1f s and the tail of %.1f s "+
				"that follows it, by %.1f s even on a computer that is busy: something in it keeps drawing",
				seconds(last.Sub(mark)), page, seconds(c.t.Entrance), seconds(c.t.Tail), seconds(latest))
		}
		c.w.Sleep(c.t.Probe)
	}
}

// reveal scrolls the picture into view, and gives the middle of it, which the pointer is moved to.
func (c awakeChecks) reveal(p awakePicture) point {
	c.w.Reveal(p.Key)
	node, ok := pictureNode(c.w.Tree(), p.Key)
	if !ok {
		c.w.Fail("the window has no %s (the key %q)", p.Name, p.Key)
	}
	at, view := centre(node), c.w.View()
	if at.Y < 0 || at.Y > view.Height || at.X < 0 || at.X > view.Width {
		c.w.Fail("the middle of %s is at (%.0f, %.0f), outside the window of %.0f by %.0f: it cannot be pointed at", p.Name, at.X, at.Y, view.Width, view.Height)
	}
	return at
}

// awayFrom is a place of the window that the pointer lights nothing at: the middle of a title that is in view, and that no picture and
// nothing that can be pressed covers.
func (c awakeChecks) awayFrom(pictures ...awakePicture) point {
	tree, view := c.w.Tree(), c.w.View()
	var covered []automation.Rect
	for _, p := range pictures {
		if node, ok := pictureNode(tree, p.Key); ok {
			covered = append(covered, node.Bounds)
		}
	}
	for _, n := range tree.Nodes {
		if n.CanDo(automation.Press) {
			covered = append(covered, n.Bounds)
		}
	}
	for _, n := range tree.Nodes {
		at := centre(n)
		if n.Role != "heading" || n.Bounds.Width == 0 || at.Y < 0 || at.Y > view.Height || at.X < 0 || at.X > view.Width {
			continue
		}
		if !slices.ContainsFunc(covered, at.within) {
			return at
		}
	}
	c.w.Fail("the window has no title in view that nothing covers, to take the pointer to:\n%s", tree.Describe())
	return point{}
}

// holds has the pointer over the picture for Rest, and sees it draw frames at its rate in every second of that: a picture that the
// pointer is over is awake for as long as the pointer is over it, and not for a tail only.
func (c awakeChecks) holds(p awakePicture, at point) {
	c.w.Pointer(at)
	readings := c.watch(c.w.Now(), c.t.Rest, c.t.Rest+1, p)
	for s := range int(c.t.Rest / time.Second) {
		got := between(readings, 0, time.Duration(s)*time.Second, time.Duration(s+1)*time.Second)
		if got < p.risesBy() {
			c.w.Fail("%s drew %d frames in second %d of the %.0f that the pointer was over it, where it asks for %d a second and the least that is "+
				"taken is %d: the pointer does not hold it awake", p.Name, got, s+1, seconds(c.t.Rest), p.Rate, p.risesBy())
		}
	}
	total := readings[len(readings)-1].counts[0] - readings[0].counts[0]
	c.w.Report("%s under the pointer for %.0f s: %d frames, %d a second", p.Name, seconds(c.t.Rest), total, total/int(c.t.Rest/time.Second))
}

// afterTouch watches a picture from the mark, at which a touch began that ended there: for Stops, by which it has come to rest, and Rest
// more, in which it is at rest, and in which the window is asked whether it asks for a frame.
func (c awakeChecks) afterTouch(p awakePicture, mark time.Time) []reading {
	return c.watch(mark, c.t.Stops+c.t.Rest, c.t.Stops, p)
}

// restedBy says why the picture is not one that came to rest after a touch, from the readings of afterTouch, or reports how it did: it
// drew its last frame by Stops after the touch, drew none for Rest more, and the window asked for none either.
func (c awakeChecks) restedBy(what string, p awakePicture, readings []reading) {
	last, moved := lastChange(readings, 0)
	if late := between(readings, 0, c.t.Stops, c.t.Stops+c.t.Rest); late != 0 {
		c.w.Fail("%s drew %d frames between %.0f and %.0f s after %s, the last of them %.1f s after it: it is to have rested %.0f s after the touch, "+
			"which its tail of %.0f s ends by", p.Name, late, seconds(c.t.Stops), seconds(c.t.Stops+c.t.Rest), what, seconds(last), seconds(c.t.Stops),
			seconds(c.t.Tail))
	}
	if at, asked := firstAsked(readings); asked {
		c.w.Fail("the window asked for a frame %.1f s after %s, where %s drew its last at %.1f s: something keeps it drawing", seconds(at), what, p.Name, seconds(last))
	}
	if !moved {
		last = 0
	}
	c.w.Report("%s stopped %.1f s after %s (a tail of %.0f s), and neither it nor the window asked for a frame in the %.0f s after that",
		p.Name, seconds(last), what, seconds(c.t.Tail), seconds(c.t.Rest))
}

// leaves has the pointer leave the picture, which it was over: the picture does not stop at once, as the energy of its motion would be
// cut off, but eases out for a tail (a few frames in the second after the pointer left), and it rests Stops after it left.
func (c awakeChecks) leaves(p awakePicture, away point) {
	mark := c.w.Now()
	c.w.Pointer(away)
	readings := c.afterTouch(p, mark)
	if got := between(readings, 0, 0, time.Second); got < p.risesBy()/2 {
		c.w.Fail("%s drew %d frames in the second after the pointer left it, which is no tail: its motion is cut off where the energy should ease out",
			p.Name, got)
	}
	c.restedBy("the pointer left it", p, readings)
}

// wakes touches the picture for a moment, with what the person does with the keyboard or the wheel, and sees it wake and rest again.
func (c awakeChecks) wakes(p awakePicture, how string, touch func()) {
	mark := c.w.Now()
	touch()
	readings := c.afterTouch(p, mark)
	if got := between(readings, 0, 0, time.Second); got < p.risesBy() {
		c.w.Fail("%s drew %d frames in the second after %s, where it asks for %d a second and the least that is taken is %d: it is not woken by it",
			p.Name, got, how, p.Rate, p.risesBy())
	}
	c.restedBy(how, p, readings)
}

// awakeOnTouch is a picture from its first touch to its rest: it is at rest, the pointer comes to it and it is awake for as long as the
// pointer is over it, the pointer goes and it rests after its tail, and the keyboard and the wheel wake it for a moment.
func (c awakeChecks) awakeOnTouch(p awakePicture, pictures ...awakePicture) {
	over := c.reveal(p)
	away := c.awayFrom(pictures...)
	c.w.Pointer(away)
	// The scroll that brought it into view drew it, and the pointer that went by: the pictures rest before one is touched.
	c.quiet("after "+p.Name+" was scrolled to", pictures...)
	c.staysAtRest("before the pointer came to "+p.Name, pictures...)

	c.holds(p, over)
	c.leaves(p, away)
	c.wakes(p, "the keyboard came to it", func() { c.w.Focus(p.Key) })
	if p.Wheel {
		c.wakes(p, "the wheel turned over it", func() { c.w.Wheel(over) })
	}
}

// plugins are the rows of the list of the plugins of the toolchain that the pointer is taken to.
func (c awakeChecks) plugins() []automation.Node {
	tree := c.w.Tree()
	rows := pluginRows(tree)
	if len(rows) == 0 {
		c.w.Fail("the toolchain lists no plugin to take the pointer to:\n%s", tree.Describe())
	}
	return rows
}

// rowsAreAwakeOnTouch has the rows of a list, which have no count of frames, ask for none at rest and for some as the pointer comes to
// them: the window says whether it asks for a frame. The page was shown at the mark.
func (c awakeChecks) rowsAreAwakeOnTouch(mark time.Time) {
	const page = "the toolchain"
	// The pointer that the pictures left where it was is over whatever the page has there, a row of it too, which is lit as the page comes
	// in: it is taken to a place that nothing covers, and the rows that come in settle within the entrance of the page.
	away := c.awayFrom()
	c.w.Pointer(away)
	c.windowQuiet(mark, page)
	c.rests(page + ", its rows in")

	for _, row := range c.plugins() {
		c.w.Pointer(centre(row))
		moved, asked := c.w.Now(), 0
		for c.w.Now().Sub(moved) < c.t.Entrance/2 {
			if c.w.Asks() {
				asked++
			}
			c.w.Sleep(c.t.Probe / 2)
		}
		if asked == 0 {
			c.w.Fail("the window asked for no frame as the pointer came to the row %q of %s: a row answers the pointer that is over it", row.Label, page)
		}
		c.w.Report("the row %q of %s: the window asked for frames as the pointer came to it (%d times in %.1f s)", row.Label, page, asked,
			seconds(c.t.Entrance/2))
	}
	c.w.Pointer(away)
	c.w.Sleep(c.t.Stops)
	c.rests(page + ", the pointer gone from its rows")
}

// rests has the window asked, every Probe for Rest, whether it asks for a frame: it never does.
func (c awakeChecks) rests(what string) {
	mark := c.w.Now()
	for c.w.Now().Sub(mark) < c.t.Rest {
		if c.w.Asks() {
			c.w.Fail("the window asked for a frame %.1f s into the %.0f s that it was at rest (%s): something in it keeps drawing",
				seconds(c.w.Now().Sub(mark)), seconds(c.t.Rest), what)
		}
		c.w.Sleep(c.t.Probe)
	}
	c.w.Report("at rest, %s: the window asked for no frame in %.0f s", what, seconds(c.t.Rest))
}

// stillIsStill has the pictures that the person asked to keep still stay still: what touches them (the pointer, the keyboard, the
// wheel) paints the frame that it paints, and no more, and the window asks for none.
func (c awakeChecks) stillIsStill(pictures ...awakePicture) {
	for _, p := range pictures {
		over := c.reveal(p)
		away := c.awayFrom(pictures...)
		c.w.Pointer(away)
		c.quiet("with less motion", pictures...)
		c.staysAtRest("with less motion, before "+p.Name+" is touched", pictures...)
		touches := []struct {
			how   string
			touch func()
		}{
			{"the pointer over it", func() { c.w.Pointer(over) }},
			{"the keyboard on it", func() { c.w.Focus(p.Key) }},
		}
		if p.Wheel {
			touches = append(touches, struct {
				how   string
				touch func()
			}{"the wheel over it", func() { c.w.Wheel(over) }})
		}
		for _, t := range touches {
			before := c.frames(p)[0]
			t.touch()
			readings := c.watch(c.w.Now(), c.t.Rest, c.t.Quiet, p)
			drew := readings[len(readings)-1].counts[0] - before
			if drew > stillBy {
				c.w.Fail("%s drew %d frames in %.0f s with %s and less motion, where the one that the touch paints is all that is taken (%d): nothing is to move",
					p.Name, drew, seconds(c.t.Rest), t.how, stillBy)
			}
			if at, asked := firstAsked(readings); asked {
				c.w.Fail("the window asked for a frame %.1f s after %s with less motion: nothing is to ask for frames", seconds(at), t.how)
			}
			c.w.Report("%s with less motion, %s: %d frames in %.0f s, and none asked for", p.Name, t.how, drew, seconds(c.t.Rest))
		}
		c.w.Pointer(away)
	}
}

// rowsAreStill has the rows of a list stay still where the motion is Reduced: the pointer that comes to them is shown at once, and the
// window asks for no frame as it does.
func (c awakeChecks) rowsAreStill(page string, mark time.Time) {
	away := c.awayFrom()
	c.w.Pointer(away)
	c.windowQuiet(mark, page)
	c.rests(page + ", with less motion")
	for _, row := range c.plugins() {
		c.w.Pointer(centre(row))
		moved := c.w.Now()
		for c.w.Now().Sub(moved) < c.t.Entrance/2 {
			if c.w.Asks() {
				c.w.Fail("the window asked for a frame %.2f s after the pointer came to the row %q of %s, with less motion: a row is lit at once and moves nothing",
					seconds(c.w.Now().Sub(moved)), row.Label, page)
			}
			c.w.Sleep(c.t.Probe / 2)
		}
	}
	c.w.Pointer(away)
	c.rests(page + ", with less motion and the pointer gone from its rows")
}
