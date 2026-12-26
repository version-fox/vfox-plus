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

// Package frametime holds what the tests that hold the time of a frame to a budget share: where they skip, the arithmetic of their
// measures, and how their budgets stretch for the machine that they run on.
//
// A budget (8 ms at the median and 16 ms at the 95th percentile of a frame, which is what a display of 60 Hz has, in a window of 1280 by
// 800 dp on the software renderer) is the number of the machine that it was set on: a processor of 2023 with nothing else running on it.
// A runner of CI is slower than that, and so is a machine that other work keeps busy, and a test that held its frames to the number would
// hold the machine to it and not what the frames cost. So a test measures the machine (Machine: what it takes to paint a window that holds
// nothing, and to do a fixed amount of the work that drawing asks of the processor) and holds its frames to the budgets stretched by how
// many times the machine is slower, up to three times (Machine.Budget): a frame that costs more than that is over its budget.
//
// Neither measure sees how many processors the process has, and the frames in which a page is drawn for the first time or a dialog opens
// cost more on fewer: up to 1.2 times as much on two as on four, and 1.6 to 1.9 times as much on one (on the runners of CI the 95th percentile
// of the page of the projects as it is shown is 7 to 9 ms on four, 8 to 9 on two and 14 to 15 on one). The application uses four at the most,
// so the budgets are held with four (ProcessorsReference): a test that times a frame keeps its process to four at the most (Skip, Measure), and
// on fewer the budgets stretch by how many times fewer they are, as they do by the speed of the machine, so twice on two. With one the
// tests skip (MinProcessors), as a budget stretched that far would hold nothing.
//
// The tests skip where a frame cannot be held to a time (Skip), and shared/scripts/test-mygo.sh runs them again without what makes them
// skip. TestTheTestsThatHoldAFrameToATimeRunWithoutTheCoverage (shared/tooling/internal/runtask) keeps the list that it runs whole.
//
// The package does not import the kit of the application, whose own tests would then import it in a cycle: the test package gives the
// measure what is its own, the window that is painted (a window with nothing in it, made with the tester of the package), and the work of
// the processor is written out here (work.go).
package frametime

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"testing"
	"time"
)

// The numbers of the machine that the budgets were set on, and of what measures a machine against it.
const (
	// EmptyReference is what the software renderer takes to paint a window of 1280 by 800 dp that holds nothing (EmptyWindow), on the
	// machine that the budgets were set on, a processor of 2023 with nothing else running on it (2.7 to 3.3 ms under a load of 2 to 4,
	// which is a quiet hour there). A machine that is slower at the empty window is slower at what a frame asks of the processor as well,
	// and a frame costs it as many times more, which is no cost of the frame: a runner of CI, whose cores are about 1.7 times slower, and
	// a machine that other work keeps busy are held to the budgets stretched by that (Machine.Stretch), and the machine of the budgets to
	// the budgets.
	EmptyReference = 2200 * time.Microsecond
	// CPUReference is what the work of the processor (CPURounds steps, CPUTries times, the least of the tries) takes on that machine: 5.7
	// to 5.9 ms, whatever else the machine is doing (a load of 12 to 15 on it moved the median, 5.9 to 7.7 ms, and not that). The budgets
	// stretch by how many times a machine takes more.
	CPUReference = 5600 * time.Microsecond
	// StretchLimit is how many times the budgets are stretched at the most for the speed of the machine: a machine that paints the empty
	// window more than three times slower than the machine of the budgets says nothing of the frames, and a frame that costs three times
	// its budget is over it. The processors stretch the budgets as well, and are not counted in it (ProcessorsStretch).
	StretchLimit = 3
	// ProcessorsReference is how many processors the budgets are held with: as many as the application uses at the most, which is what
	// its scheduler is kept to (maxProcessors of main.go, limitProcessors), whatever the machine has, unless the user chose a number with
	// GOMAXPROCS. A process with more is kept to these while its frames are timed (Skip, Measure), as the application would not use more,
	// and one with fewer is held to budgets that stretch by how many times fewer they are, down to MinProcessors.
	// TestTheProcessorsOfTheBudgetsAreThoseThatTheApplicationIsKeptTo keeps the two equal: the budgets would be held to what the
	// application does not run on, or to less than it does, if one moved without the other.
	ProcessorsReference = 4
	// MinProcessors is the fewest processors with which a frame is held to a time: with one, painting, the collector and the goroutines of
	// the program take turns on it, a frame costs several times what it does with four, and the ratios that a test holds between two states
	// of a page say nothing. It also keeps the budgets of a test that runs from being stretched more than six times in all (StretchLimit for
	// the speed times ProcessorsReference over MinProcessors).
	MinProcessors = 2
)

// What a measure of the machine is made of.
const (
	// Frames is how many frames of the empty window EmptyWindow paints.
	Frames = 120
	// CPURounds is how many steps of the work of the processor one try takes, and CPUTries how many times it is tried: the least of the
	// tries is the time, so that what else the machine does does not count.
	CPURounds = 30000
	CPUTries  = 5
)

// Skip skips the test where a frame cannot be held to a time: with the race detector, which draws many times slower; with the counters of
// the coverage, which the unit tests of CI count with, and which slow down the code that is drawn, that they count, and not the painting of
// the window around it nor the work that the machine is measured with, which they do not (the budgets stretch with those two, and cannot
// stretch for the counters: they are the budgets of frames that are not counted); and with fewer than MinProcessors processors. A test that
// goes on has its process kept to ProcessorsReference processors at the most until it ends, as the application is, so that a runner with
// more does not time its frames faster than the application draws them. shared/scripts/test-mygo.sh runs the tests that measure a frame
// again without the counters, and TestTheTestsThatHoldAFrameToATimeRunWithoutTheCoverage (shared/tooling) keeps its list whole and sees
// that each test that times a frame calls this first.
func Skip(t testing.TB) {
	t.Helper()
	if reason := reasonToSkip(raceDetector, testing.CoverMode(), runtime.GOMAXPROCS(0)); reason != "" {
		t.Skip(reason)
	}
	keepProcessors(t)
}

// reasonToSkip is why the times of the frames of a test would say nothing, or "" where they say something.
func reasonToSkip(race bool, coverMode string, processors int) string {
	switch {
	case race:
		return "the race detector draws many times slower"
	case coverMode != "":
		return "the counters of the coverage slow down the code that the budgets are held to, which they cannot stretch for: they are held without them"
	case processors < MinProcessors:
		return fmt.Sprintf("the process has %d processor, and a frame is held to a time with %d at the least: painting, the collector and the "+
			"goroutines of the program take turns on one, so that a frame costs several times what it does with four and the ratios that a test "+
			"holds between two states of a page say nothing (the runners of CI have four)", processors, MinProcessors)
	}
	return ""
}

// keepProcessors keeps the process to the processors that the application uses at the most (ProcessorsReference, maxProcessors of main.go)
// until the test ends. A process that has no more is left as it is, so that a measure that a test makes again adds nothing.
func keepProcessors(t testing.TB) {
	t.Helper()
	if was := runtime.GOMAXPROCS(0); was > ProcessorsReference {
		runtime.GOMAXPROCS(ProcessorsReference)
		t.Cleanup(func() { runtime.GOMAXPROCS(was) })
	}
}

// Percentile is the time that share of the frames took less than.
func Percentile(times []time.Duration, share float64) time.Duration {
	if len(times) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(times))
	return sorted[min(int(float64(len(sorted))*share), len(sorted)-1)]
}

// Machine is how slow the machine that the budgets are held on is: what it takes to paint an empty window (EmptyWindow) and to do the
// work of the processor that drawing asks of it (Least of a loop of CPURounds steps), and how many processors the process had as it was
// measured, which neither of the two sees. Measured makes one that has them all.
type Machine struct {
	Empty, CPU time.Duration
	// Processors is how many processors the process could use (runtime.GOMAXPROCS), or 0 where it was not told: a machine that does not
	// say is not stretched for them, which holds a frame to the budgets of four processors and no less.
	Processors int
}

// Measured is the machine that took empty to paint the empty window and cpu to do the work of the processor, with the processors that
// the process has now: the numbers are measured in the process that they stretch the budgets of.
func Measured(empty, cpu time.Duration) Machine {
	return Machine{Empty: empty, CPU: cpu, Processors: runtime.GOMAXPROCS(0)}
}

// String says what the machine takes and how much it stretches the budgets (what the budgets that are logged were stretched by), which
// is the stretch for the speed of the machine times the stretch for its processors, each of them said: a log that is read for why a
// frame was over its budget has to tell a slow core from few of them.
func (m Machine) String() string {
	say := fmt.Sprintf("the empty window takes %v and the work of the shapes %v, which stretches the budgets %.2f times",
		m.Empty.Round(10*time.Microsecond), m.CPU.Round(10*time.Microsecond), m.Stretch())
	if m.Processors > 0 {
		noun := "processors"
		if m.Processors == 1 {
			noun = "processor"
		}
		say += fmt.Sprintf(" (%.2f for the speed of the machine x %.2f for its %d %s)", m.SpeedStretch(), ProcessorsStretch(m.Processors), m.Processors, noun)
	}
	return say
}

// SpeedStretch is how many times the budgets are stretched for how slow one core of the machine is: once on the machine of the budgets or
// on a faster one, and up to StretchLimit times on a slower, by the slower of what it takes to paint the empty window and to do the work
// of the processor.
func (m Machine) SpeedStretch() float64 {
	return min(StretchLimit, max(1, float64(m.Empty)/float64(EmptyReference), float64(m.CPU)/float64(CPUReference)))
}

// ProcessorsStretch is how many times the budgets are stretched for a process that has that many processors: ProcessorsReference over
// them where they are fewer (3 stretch by 4/3, 2 by 2, 1 by 4), and not at all where they are as many or more, which the application
// does not use. It is not held to StretchLimit: it is the most that fewer processors can cost, as what four share one does alone. A test
// that times a frame skips below MinProcessors (Skip), so that for the processors the budgets of one that runs are stretched twice at the
// most. A number that is not one (0, where the machine was not told) stretches nothing.
func ProcessorsStretch(processors int) float64 {
	if processors < 1 {
		return 1
	}
	return float64(ProcessorsReference) / float64(min(processors, ProcessorsReference))
}

// ProcessorsNow is ProcessorsStretch of the processors that the process has now: what a test that holds a frame to a rule of its own,
// which is not a Machine's, stretches that rule by, the budgets and the ratios to the frames that it is drawn beside, as the Machine of
// the other tests does by the processors that it was measured with.
func ProcessorsNow() float64 {
	return ProcessorsStretch(runtime.GOMAXPROCS(0))
}

// Stretch is how many times the budgets are stretched for the machine: for the speed of its cores (SpeedStretch, which StretchLimit
// holds) times its processors (ProcessorsStretch).
func (m Machine) Stretch() float64 {
	return m.SpeedStretch() * ProcessorsStretch(m.Processors)
}

// Budget is budget for the machine.
func (m Machine) Budget(budget time.Duration) time.Duration {
	return time.Duration(float64(budget) * m.Stretch())
}

// Fastest is the machine that is as fast as the faster of the two was at each of the things that it is measured by: where a test keeps
// the best of its attempts, the machine that its budgets are for is the best of the machines that it measured, as the frames are. The
// one with more processors is the faster at them.
func (m Machine) Fastest(other Machine) Machine {
	return Machine{Empty: min(m.Empty, other.Empty), CPU: min(m.CPU, other.CPU), Processors: max(m.Processors, other.Processors)}
}

// Measure measures the machine that the budgets are held on, with the processors that the frames are timed with: what the software renderer
// takes to paint a window of 1280 by 800 dp that holds nothing (EmptyWindow), which frame draws and image paints, and what the processor
// takes to do the work of drawing (work.go), the least of CPUTries tries. It keeps the process to the processors of the application first, as
// Skip does, until the test ends.
func Measure(t testing.TB, frame, image func()) Machine {
	t.Helper()
	keepProcessors(t)
	return Measured(EmptyWindow(frame, image), Least(CPUTries, drawingWork()))
}

// EmptyWindow is what the software renderer takes to paint a window of 1280 by 800 dp that holds nothing, at the median of Frames
// frames: frame draws the next frame of the window, and image paints it, which is what is timed.
func EmptyWindow(frame, image func()) time.Duration {
	times := make([]time.Duration, 0, Frames)
	for range Frames {
		frame()
		start := time.Now()
		image()
		times = append(times, time.Since(start))
	}
	return Percentile(times, 0.5)
}

// Least is the least time that work took in tries tries, so that what else the machine does does not count. The work of the processor
// that a machine is measured by is a loop of CPURounds steps of what drawing asks of it (the curves of a shape turned and scaled, work.go),
// tried CPUTries times.
func Least(tries int, work func()) time.Duration {
	least := time.Duration(math.MaxInt64)
	for range tries {
		start := time.Now()
		work()
		least = min(least, time.Since(start))
	}
	return least
}
