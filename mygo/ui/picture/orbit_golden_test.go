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

package picture

// The numbers that the orbit is drawn with are the same in the web interface (mygo/web/src/orbit-*.ts): the tables, the functions of the
// places and the times, the springs, the story of the bead and the cast of a pipeline are computed here and there from the same inputs,
// and held to the same values (orbit-golden.test.ts has the table below, number for number), so that the two draw the same picture and
// cannot part. VFOX_PLUS_ORBIT_GOLDEN=print prints the table again, for the web's test, where a number was meant to change.

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// orbitGoldenEntry is a list of numbers that the orbit computes from inputs that the web's test has too.
type orbitGoldenEntry struct {
	name   string
	values []float64
}

// orbitGoldenTable is every list of numbers, in order: what the sky of the orbit draws with, and what its story does.
func orbitGoldenTable() []orbitGoldenEntry {
	var table []orbitGoldenEntry
	add := func(name string, values ...float64) { table = append(table, orbitGoldenEntry{name, values}) }
	flag := func(on bool) float64 {
		if on {
			return 1
		}
		return 0
	}

	// The stars: how many of each depth and tone, the sums of what each has, and a few of them whole.
	stars := orbitSkyStars()
	add("stars.count", float64(len(stars)))
	var depths, tones [3]float64
	var sums [6]float64
	for _, star := range stars {
		depths[star.depth]++
		tones[star.tone]++
		for k, value := range []float64{star.x, star.y, star.size, star.phase, float64(star.depth), float64(star.tone)} {
			sums[k] += value
		}
	}
	add("stars.depths", depths[:]...)
	add("stars.tones", tones[:]...)
	add("stars.sums", sums[:]...)
	for _, i := range []int{0, 1, 24, 37, 38, 45} {
		star := stars[i]
		add(fmt.Sprintf("stars[%d]", i), star.x, star.y, star.size, star.phase, float64(star.depth), float64(star.tone))
	}
	// The dust: the sums of the specks of each ring, and its first and its last.
	rings := orbitDust()
	for ring, specks := range rings {
		var sums [4]float64
		for _, speck := range specks {
			for k, value := range []float64{speck.angle, speck.size, speck.phase, float64(speck.tone)} {
				sums[k] += value
			}
		}
		add(fmt.Sprintf("dust[%d].sums", ring), append([]float64{float64(len(specks))}, sums[:]...)...)
		first, last := specks[0], specks[len(specks)-1]
		add(fmt.Sprintf("dust[%d].first", ring), first.angle, first.size, first.phase, float64(first.tone))
		add(fmt.Sprintf("dust[%d].last", ring), last.angle, last.size, last.phase, float64(last.tone))
	}

	// The tables.
	var list []float64
	for _, kind := range orbitDepths {
		list = append(list, float64(kind.count), kind.size, kind.spread, kind.alpha, kind.parallax, kind.drift, kind.twinkle)
	}
	add("table.depths", list...)
	list = nil
	for _, kind := range orbitDustRings {
		list = append(list, kind.rx, kind.ry, float64(kind.count), kind.sway, kind.tilt)
	}
	add("table.dustRings", list...)
	list = nil
	for _, cloud := range orbitClouds {
		list = append(list, cloud.x, cloud.up, cloud.reach, cloud.alpha, cloud.rate, cloud.phase, float64(cloud.tone), float64(cloud.plane))
	}
	add("table.clouds", list...)
	list = nil
	for _, ring := range orbitSkyRings {
		list = append(list, ring.share, ring.floor, ring.flat, ring.tilt, float64(ring.beads))
	}
	add("table.skyRings", list...)
	list = nil
	for _, moon := range orbitMoons {
		list = append(list, float64(moon.ring), moon.angle, moon.size, moon.rate, moon.reach, moon.phase, float64(moon.shape), float64(moon.tone))
	}
	add("table.moons", list...)
	add("table.kick", orbitKick[:]...)
	list = nil
	for _, slot := range orbitEchoSlots {
		list = append(list, float64(slot.ring), slot.angle)
	}
	add("table.echoSlots", list...)
	list = nil
	for _, bead := range orbitRingBeads {
		list = append(list, bead.angle, bead.size, bead.rate, bead.reach, bead.phase, float64(bead.tone))
	}
	add("table.ringBeads", list...)
	list = nil
	for _, piece := range orbitPieces {
		list = append(list, piece.angle, piece.far, piece.size, piece.spin)
	}
	add("table.pieces", list...)
	add("table.places", orbitPort, orbitSeat, orbitSwing, orbitAcross, orbitLock, orbitBloomLen, orbitFlareLen, orbitBurstLen, orbitShakeLen,
		orbitLungeReach, orbitLungeLen, orbitSpeed, orbitRingBeadCount, orbitOrbiting)
	add("table.times", orbitShockTime.Seconds(), orbitShockPace, orbitPopTime.Seconds(), orbitBloomFall)

	// The springs, which are those of the motion scheme: their figures and how far they have come at a few moments.
	springs := []kit.Spring{orbitFollow, orbitNear, orbitShock, orbitPop, orbitCross, orbitReach, orbitGather, orbitMoonSp, orbitHome}
	for i, spring := range springs {
		add(fmt.Sprintf("spring[%d]", i), spring.Damping, spring.Stiffness, spring.Position(0.05), spring.Position(0.1), spring.Position(0.3), spring.Position(0.8))
	}

	// The places.
	list = nil
	for _, c := range [][3]float64{{0, 1, 0}, {3, 0.5, 2.7}, {9, 1, 11.3}, {5, 0, 4}, {7, 0.8, 25}} {
		along, across, swing := orbitBeadSway(int(c[0]), c[1], c[2])
		list = append(list, along, across, swing)
	}
	add("sway", list...)
	list = nil
	for _, c := range []struct{ radius, m, along, across, swing float64 }{
		{108, orbitPort, 0, 0, 0}, {108, orbitSeat, 3, -2, 0.05}, {54, 0.3, -4, 1.5, -0.03}, {94, -1.2, 5, 2, 0.06},
	} {
		at := orbitSpot(point{200, 150}, float32(c.radius), c.m, c.along, c.across, c.swing)
		list = append(list, float64(at.x), float64(at.y))
	}
	add("spot", list...)
	list = nil
	for _, ph := range []float64{0, 1, 2.5, 7, 31.4} {
		list = append(list, orbitSwell(ph))
	}
	add("swell", list...)
	list = nil
	for _, c := range [][3]uint8{{0, 0, 0}, {255, 255, 255}, {120, 120, 120}, {128, 128, 128}, {250, 245, 235}, {27, 27, 31}} {
		list = append(list, flag(orbitDark(style.RGB(c[0], c[1], c[2]))))
	}
	add("dark", list...)
	list = nil
	for _, c := range [][7]float64{{100, 100, 150, 120, 1, 0.07, 80}, {100, 100, 400, 100, 0.5, 0.05, 120}, {10, 20, 10, 20, 1, 0.1, 70}, {0, 0, 5, 5, 0, 0.1, 70}} {
		dx, dy := orbitPull(float32(c[0]), float32(c[1]), float32(c[2]), float32(c[3]), c[4], c[5], c[6])
		list = append(list, float64(dx), float64(dy))
	}
	add("pull", list...)
	list = nil
	for _, c := range [][6]float64{{200, 100, 40, 0.3, 0.05, 1}, {300, 60, 100, -2, -0.04, 1}, {150, 30, 90, 1.57, 0.03, 1}, {400, 80, 12, 4.4, 0, 0}} {
		tiltSin, tiltCos := math.Sincos(c[4])
		if c[5] == 0 {
			tiltSin, tiltCos = 0, 1
		}
		x, y, depth := orbitEllipse(point{320, 150}, c[0], c[1], c[3], tiltSin, tiltCos)
		list = append(list, float64(x), float64(y), depth)
	}
	add("ellipse", list...)
	list = nil
	for _, bulge := range []float64{0.32, -0.32} {
		for _, t := range []float64{-0.1, 0, 0.3, 0.7, 1, 1.2} {
			at := orbitArc(point{100, 200}, point{240, 90}, bulge, t)
			list = append(list, float64(at.x), float64(at.y))
		}
	}
	add("arc", list...)
	list = nil
	for _, a := range []float64{-7, -math.Pi, -3, 0, 3, math.Pi, 3.5, 10} {
		list = append(list, orbitWrap(a))
	}
	add("wrap", list...)
	list = nil
	for _, c := range [][3]float64{{0.9, 1.5, 1}, {-2.55, 2.4, 0.5}, {2.5, 0, 0}, {0.1, -3, 2}, {1, 1.2, 0.2}} {
		list = append(list, float64(orbitMoonTarget(c[0], c[1], c[2])))
	}
	add("moonTarget", list...)
	list = nil
	for _, t := range []float64{-0.1, 0, 0.1, 0.3, 0.4, 0.8, 1.5} {
		list = append(list, orbitLunge(t))
	}
	add("lunge", list...)
	list = nil
	for _, t := range []float64{0, 0.2, 0.3, 0.4, 0.5, 0.6, 0.8, 1, 1.5} {
		list = append(list, orbitBloomAt(t), orbitFlareAt(t), orbitSpreadAt(t))
	}
	add("times", list...)

	// The story of the bead, frame by frame, of the cases of a use and an unuse that end, run, fail and are cancelled.
	for _, trace := range orbitGoldenTraces() {
		add("story."+trace.name, orbitGoldenStory(trace)...)
	}
	// Who is in the picture, for pipelines of each shape.
	for _, c := range orbitGoldenCasts() {
		cast := orbitCastOf(&frame{spec: ActivitySpec{Pipeline: c.pipeline}, has: c.shown != nil, parcel: orbitShown(c.shown)})
		add("cast."+c.name, flag(cast.has), flag(cast.waiting), float64(cast.parcel.Task), flag(cast.unuse), float64(cast.scope), flag(cast.running),
			flag(cast.done), flag(cast.failed), flag(cast.cancelled), flag(cast.seated), float64(len(cast.others)), float64(len(cast.echoes)))
	}
	return table
}

// orbitShown is the parcel that a frame shows, or none.
func orbitShown(parcel *scene.Parcel) scene.Parcel {
	if parcel == nil {
		return scene.Parcel{}
	}
	return *parcel
}

// orbitGoldenParcel is a parcel of the cases.
func orbitGoldenParcel(task int, operation, scope, status string) scene.Parcel {
	return scene.Parcel{Task: task, Sdk: "java", Version: "21", Operation: operation, Scope: scope, Status: status}
}

// orbitGoldenCast is a pipeline of the cases and the parcel that it shows (the one that runs, or else the newest that ended).
type orbitGoldenCast struct {
	name     string
	pipeline scene.Pipeline
	shown    *scene.Parcel
}

// orbitGoldenCasts are the pipelines of the cases, as the tasks of the family of the use give them.
func orbitGoldenCasts() []orbitGoldenCast {
	running := orbitGoldenParcel(9, "use", "global", scene.StatusRunning)
	project := orbitGoldenParcel(9, "unuse", "project", scene.StatusRunning)
	done := orbitGoldenParcel(9, "use", "project", scene.StatusSucceeded)
	failed := orbitGoldenParcel(8, "unuse", "global", scene.StatusFailed)
	cancelled := orbitGoldenParcel(7, "", "", scene.StatusCancelled)
	queued := []scene.Parcel{orbitGoldenParcel(10, "use", "global", scene.StatusQueued), orbitGoldenParcel(11, "unuse", "project", scene.StatusQueued),
		orbitGoldenParcel(12, "use", "", scene.StatusQueued)}
	earlier := []scene.Parcel{failed, cancelled, orbitGoldenParcel(6, "use", "global", scene.StatusSucceeded), orbitGoldenParcel(5, "use", "global", scene.StatusSucceeded)}
	return []orbitGoldenCast{
		{"nobody", scene.Pipeline{}, nil},
		{"waiting", scene.Pipeline{Queue: queued}, nil},
		{"running", scene.Pipeline{Current: &running, Queue: queued, Ended: earlier}, &running},
		{"unuse", scene.Pipeline{Current: &project}, &project},
		{"done", scene.Pipeline{Queue: queued[:1], Ended: append([]scene.Parcel{done}, earlier...)}, &done},
		{"failed", scene.Pipeline{Ended: earlier}, &earlier[0]},
		{"cancelled", scene.Pipeline{Ended: earlier[1:]}, &earlier[1]},
	}
}

// orbitGoldenTrace is a task that the story follows for a while: how it runs and ends, and when.
type orbitGoldenTrace struct {
	name string
	// frames says, for each frame of 16 ms, what the pipeline is: the parcels that the cast is made of.
	parcels []scene.Parcel
	pipes   []scene.Pipeline
	// at are the frames that are recorded.
	at []int
}

// orbitGoldenTraces are the cases of the story: a use that runs and succeeds, an unuse that does, a use that fails, one that is
// cancelled, a task that is over when the picture first sees it, and another task that takes the place of one that ended.
func orbitGoldenTraces() []orbitGoldenTrace {
	const frames = 200
	build := func(name string, parcelAt func(i int) *scene.Parcel) orbitGoldenTrace {
		trace := orbitGoldenTrace{name: name, at: []int{0, 5, 30, 59, 60, 61, 70, 90, 120, 199}}
		for i := range frames {
			parcel := parcelAt(i)
			var pipeline scene.Pipeline
			switch {
			case parcel == nil:
			case parcel.Status == scene.StatusRunning:
				pipeline.Current = parcel
			case parcel.Status == scene.StatusQueued:
				pipeline.Queue = []scene.Parcel{*parcel}
			default:
				pipeline.Ended = []scene.Parcel{*parcel}
			}
			trace.pipes = append(trace.pipes, pipeline)
			if parcel != nil {
				trace.parcels = append(trace.parcels, *parcel)
			} else {
				trace.parcels = append(trace.parcels, scene.Parcel{})
			}
		}
		return trace
	}
	ends := func(operation, status string) func(int) *scene.Parcel {
		return func(i int) *scene.Parcel {
			parcel := orbitGoldenParcel(9, operation, "global", scene.StatusRunning)
			if i >= 60 {
				parcel.Status = status
			}
			return &parcel
		}
	}
	return []orbitGoldenTrace{
		build("use", ends("use", scene.StatusSucceeded)),
		build("unuse", ends("unuse", scene.StatusSucceeded)),
		build("failed", ends("use", scene.StatusFailed)),
		build("cancelled", ends("unuse", scene.StatusCancelled)),
		build("over", func(int) *scene.Parcel {
			parcel := orbitGoldenParcel(9, "use", "project", scene.StatusSucceeded)
			return &parcel
		}),
		build("next", func(i int) *scene.Parcel {
			parcel := orbitGoldenParcel(9, "use", "global", scene.StatusSucceeded)
			if i >= 60 {
				parcel = orbitGoldenParcel(10, "unuse", "global", scene.StatusSucceeded)
			}
			return &parcel
		}),
		build("waiting", func(i int) *scene.Parcel {
			parcel := orbitGoldenParcel(9, "use", "global", scene.StatusQueued)
			if i >= 30 {
				parcel.Status = scene.StatusRunning
			}
			if i >= 90 {
				parcel.Status = scene.StatusSucceeded
			}
			return &parcel
		}),
	}
}

// orbitGoldenStory runs the story of a trace, at 16 ms a frame and a phase of the clock that goes on as far, and gives what the
// springs of it are at the frames that it records: the trade of places, the scope, how far the bead has gathered and gone round, with
// how fast, and whether it saw the task end.
func orbitGoldenStory(trace orbitGoldenTrace) []float64 {
	var story orbitStory
	sky := &orbitSky{dt: 0.016}
	start := time.Unix(1000, 0)
	var values []float64
	for i := range trace.pipes {
		now := start.Add(time.Duration(i) * 16 * time.Millisecond)
		parcel := trace.parcels[i]
		pipeline := trace.pipes[i]
		shown, has := pipeline.Shown()
		if !has {
			shown = parcel
		}
		cast := orbitCastOf(&frame{spec: ActivitySpec{Pipeline: pipeline}, has: has, parcel: shown})
		if i == 0 {
			sky.dt = 0
		} else {
			sky.dt = 0.016
		}
		moving := story.step(sky, cast, false, float64(i)*0.016, now)
		for _, at := range trace.at {
			if at == i {
				ended := 0.0
				if !story.endedAt.IsZero() {
					ended = 1
				}
				values = append(values, float64(story.travel.x), float64(story.scope.x), float64(story.gather.x), float64(story.off.x), float64(story.off.v),
					ended, kitFlag(moving))
			}
		}
	}
	return values
}

// kitFlag is 1 for true and 0 for false.
func kitFlag(on bool) float64 { return float64(kit.Flag(on)) }

// near says whether the two numbers are the same where the web, which has float64 only, has them from float32 of the desktop's.
func orbitGoldenNear(a, b float64) bool {
	return math.Abs(a-b) <= 2e-4+1e-6*math.Abs(b)
}

func TestTheNumbersOfTheOrbitAreThoseOfTheWebInterface(t *testing.T) {
	got := orbitGoldenTable()
	if os.Getenv("VFOX_PLUS_ORBIT_GOLDEN") == "print" {
		var out strings.Builder
		for _, entry := range got {
			fmt.Fprintf(&out, "%q: {", entry.name)
			for i, value := range entry.values {
				if i > 0 {
					out.WriteString(", ")
				}
				fmt.Fprintf(&out, "%.10g", value)
			}
			out.WriteString("},\n")
		}
		if err := os.WriteFile(os.Getenv("VFOX_PLUS_ORBIT_GOLDEN_OUT"), []byte(out.String()), 0o644); err != nil { //nolint:gosec // The numbers are for the developer to read and to commit, in the file that they named.
			t.Fatal(err)
		}
		return
	}
	if len(got) != len(orbitGoldenWant) {
		t.Fatalf("%d lists of numbers, want %d", len(got), len(orbitGoldenWant))
	}
	for _, entry := range got {
		want, ok := orbitGoldenWant[entry.name]
		if !ok {
			t.Errorf("%s: not in the table", entry.name)
			continue
		}
		if len(entry.values) != len(want) {
			t.Errorf("%s: %d numbers, want %d", entry.name, len(entry.values), len(want))
			continue
		}
		for i, value := range entry.values {
			if !orbitGoldenNear(value, want[i]) {
				t.Errorf("%s[%d] = %.9g, want %.9g", entry.name, i, value, want[i])
			}
		}
	}
}

// orbitGoldenWant is the table of the numbers, which the web's test has number for number.
var orbitGoldenWant = map[string][]float64{
	"stars.count":     {46},
	"stars.depths":    {24, 14, 8},
	"stars.tones":     {20, 14, 12},
	"stars.sums":      {25.01308847, 25.91271395, 105.1909937, 157.2476352, 30, 38},
	"stars[0]":        {0.2357351249, 0.1183907609, 1.779184752, 3.620453271, 0, 2},
	"stars[1]":        {0.3400637857, 0.7575666495, 1.974083287, 6.147670986, 0, 1},
	"stars[24]":       {0.7565430654, 0.191424157, 2.461255902, 5.879131959, 1, 1},
	"stars[37]":       {0.5728399712, 0.1271620262, 2.479753251, 4.239730781, 1, 2},
	"stars[38]":       {0.2093227878, 0.4867027742, 3.097704149, 4.757648105, 2, 1},
	"stars[45]":       {0.09181723697, 0.7514033746, 3.012715744, 4.454668393, 2, 0},
	"dust[0].sums":    {44, 135.0417962, 76.9267784, 123.1500004, 44},
	"dust[0].first":   {0.01067117278, 1.708952034, 0.3288010466, 2},
	"dust[0].last":    {6.097510953, 1.573026355, 0.1157992965, 1},
	"dust[1].sums":    {30, 90.96525002, 48.39134333, 106.0221053, 23},
	"dust[1].first":   {-0.01409468538, 1.640613791, 2.13719348, 0},
	"dust[1].last":    {6.074268249, 1.338514728, 5.311397304, 1},
	"dust[2].sums":    {46, 141.4064416, 75.10614878, 155.2631595, 44},
	"dust[2].first":   {0.03882506033, 1.137867315, 5.83824217, 2},
	"dust[2].last":    {6.156564042, 1.192067068, 6.167448115, 2},
	"table.depths":    {24, 1.5, 0.6, 0.42, 3, 1.2, 0.55, 14, 2.1, 0.7, 0.58, 7, 2.6, 0.45, 8, 3, 1, 0.85, 14, 4.2, 0.35},
	"table.dustRings": {1.32, 0.28, 44, 0.05, -0.1, 2.45, 0.52, 30, 0.035, 0.07, 0.78, 0.15, 46, 0.03, -0.05},
	"table.clouds":    {0.07, 0.2, 78, 0.3, 0.21, 0.4, 1, 0, 0.19, -0.34, 66, 0.24, 0.17, 2.1, 0, 0, 0.31, 0.38, 58, 0.2, 0.25, 4, 2, 0, 0.69, -0.36, 60, 0.2, 0.23, 1.3, 2, 0, 0.81, 0.32, 70, 0.26, 0.19, 5.2, 0, 0, 0.93, -0.22, 80, 0.3, 0.15, 3.3, 1, 0, 0.03, -0.05, 96, 0.13, 0.12, 0.9, 0, 1, 0.5, -0.46, 110, 0.07, 0.1, 3.9, 2, 1, 0.97, 0.12, 96, 0.13, 0.13, 2.7, 1, 1},
	"table.skyRings":  {0.42, 1.75, 0.2, 0.05, 56, 0.62, 2.15, 0.19, -0.04, 80, 0.82, 2.55, 0.18, 0.03, 104},
	"table.moons":     {0, 0.9, 12, 0.55, 0.34, 0.5, 0, 0, 1, -2.55, 14, 0.42, 0.4, 2.2, 1, 1, 2, 2.5, 11, 0.33, 0.3, 4.1, 2, 2},
	"table.kick":      {9, -11, 8},
	"table.echoSlots": {1, 0.35, 1, 2.85, 1, -0.6},
	"table.ringBeads": {-3.05, 8, 1.15, 5, 0.2, 0, -1.95, 12, 1.55, 4, 1.4, 1, -1.45, 7, 1.9, 5, 2.6, 2, -0.95, 14, 1.3, 4.5, 3.1, 0, -0.35, 8.5, 1.7, 5.5, 4.4, 1, 0.2, 11, 1.25, 4, 5.3, 2, 1.3, 7, 1.8, 5, 0.9, 1, 1.75, 13, 1.35, 4, 2, 0, 2.35, 8, 1.6, 5, 3.6, 2, 2.8, 10, 1.45, 4.5, 4.9, 1},
	"table.pieces":    {0.2, 0.95, 5.5, 3, 0.55, 0.62, 4, -4, 0.95, 0.85, 3.2, 5, 1.35, 0.5, 4.6, -3, 1.8, 0.92, 3.6, 4, 2.2, 0.7, 5, -5, 2.55, 0.97, 3.4, 3, 2.9, 0.55, 4.2, -4, 3.3, 0.9, 5.2, 5, 3.65, 0.66, 3.8, -3, 4, 0.99, 4.4, 4, 4.3, 0.52, 3.2, -5, 4.65, 0.88, 5.4, 3, 5, 0.72, 3.6, -4, 5.35, 0.94, 4.8, 5, 5.7, 0.58, 4, -3, 6.05, 0.82, 3.4, 4, 0.05, 0.4, 3, -5},
	"table.places":    {-2.35, 0.7915926536, 0.06, 0.55, 0.3, 0.55, 0.5, 1.1, 0.6, 0.42, 0.3, 1.1, 96, 4},
	"table.times":     {0.9, 0.6, 0.7, 0.26},
	"spring[0]":       {0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054},
	"spring[1]":       {0.8, 380, 0.28017744, 0.6598310577, 1.013122652, 1.000003464},
	"spring[2]":       {0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054},
	"spring[3]":       {0.6, 800, 0.5273674995, 1.011090735, 0.9923850498, 0.9999997163},
	"spring[4]":       {0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054},
	"spring[5]":       {0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054},
	"spring[6]":       {0.8, 380, 0.28017744, 0.6598310577, 1.013122652, 1.000003464},
	"spring[7]":       {0.8, 200, 0.1706441282, 0.4640157838, 1.002656253, 0.9998217054},
	"spring[8]":       {0.8, 380, 0.28017744, 0.6598310577, 1.013122652, 1.000003464},
	"sway":            {4.900332889, 0.5463406597, 0.01623506257, 2.130906868, 0.3972720932, -0.0201728628, -3.423900303, 1.606047721, 0.01245356534, -0, -0, 0, -1.181937995, -1.635547104, 0.02218512203},
	"spot":            {124.106987, 73.16088104, 268.3881531, 231.0435791, 253.2999268, 162.6760101, 243.9350433, 64.82406616},
	"swell":           {0.5, 0.9919929734, 0.02818890385, 0.3444403225, 0.0001941916901},
	"dark":            {1, 0, 1, 1, 0, 1},
	"pull":            {2.790443182, 1.11617732, 0.3295269907, 0, 0, 0, 0, 0},
	"ellipse":         {509.351532, 189.0644684, 0.2955202067, 193.0740814, 100.4782257, -0.9092974268, 319.2195435, 179.9900818, 0.9999996829, 197.0668488, 73.8718338, -0.9516020739},
	"arc":             {93.7440033, 220.8560028, 100, 200, 127.2160034, 148.1840057, 183.2160034, 104.1839981, 240, 90, 284.8959961, 89.5039978, 78.2559967, 201.1439972, 100, 200, 156.7839966, 185.8159943, 212.7839966, 141.8159943, 240, 90, 251.1040039, 46.49599838},
	"wrap":            {-0.7168146928, 3.141592654, -3, 0, 3, 3.141592654, -2.783185307, -2.566370614},
	"moonTarget":      {0.3000000119, -0.174999997, 0, -0.349999994, 0.01999999955},
	"lunge":           {0, 0, 0.21, 0.42, -0.004658108584, -3.465228709e-05, 1.449682308e-10},
	"times":           {0, 0, 0, 0, 0, 0, 0, 0, 0, 0.9084218056, 0.2261540673, 0.4640157838, 0.9969808363, 0.02325564763, 0.8754557954, 0.687505559, 0.001958571092, 1.002656253, 0.008777074281, 0, 1.005734813, 0, 0, 0.9998209324, 0, 0, 1.000002086},
	"story.use":       {0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0.08799999952, 1.100000024, 0, 1, 0, 0, 1, 0.5279999971, 1.100000024, 0, 1, 0, 0, 1, 1.038400173, 1.100000024, 0, 1, 0.0226765275, 0.0226765275, 0.9588580728, 1.009311914, -4.261130333, 1, 1, 0.08026862144, 0.08026862144, 0.8610348105, 0.9149736166, -7.192234516, 1, 1, 0.807950139, 0.807950139, 0.04558181018, 0.05267164856, -2.031782389, 1, 1, 1.006032467, 1.006032467, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 0},
	"story.unuse":     {1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 0.08799999952, 1.100000024, 0, 1, 1, 1, 1, 0.5279999971, 1.100000024, 0, 1, 1, 1, 1, 1.038400173, 1.100000024, 0, 1, 0.9773234725, 0.9773234725, 0.9588580728, 1.009311914, -4.261130333, 1, 1, 0.9197313786, 0.9197313786, 0.8610348105, 0.9149736166, -7.192234516, 1, 1, 0.1920499057, 0.1920499057, 0.04558181018, 0.05267164856, -2.031782389, 1, 1, -0.006032586563, -0.006032586563, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0},
	"story.failed":    {0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0.08799999952, 1.100000024, 0, 1, 0, 0, 1, 0.5279999971, 1.100000024, 0, 1, 0, 0, 1, 1.038400173, 1.100000024, 0, 1, 0, 0, 0.9588580728, 1.009311914, -4.261130333, 1, 1, 0, 0, 0.8610348105, 0.9149736166, -7.192234516, 1, 1, 0, 0, 0.04558181018, 0.05267164856, -2.031782389, 1, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0},
	"story.cancelled": {1, 1, 1, 0, 0, 0, 0, 1, 1, 1, 0.08799999952, 1.100000024, 0, 1, 1, 1, 1, 0.5279999971, 1.100000024, 0, 1, 1, 1, 1, 1.038400173, 1.100000024, 0, 1, 1, 1, 0.9588580728, 1.009311914, -4.261130333, 1, 1, 1, 1, 0.8610348105, 0.9149736166, -7.192234516, 1, 1, 1, 1, 0.04558181018, 0.05267164856, -2.031782389, 1, 1, 1, 1, 0, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 0, 1, 1, 0, 0, 0, 1, 0},
	"story.over":      {1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0},
	"story.next":      {1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0.9773234725, 0.9773234725, 0, 0, 0, 1, 1, 0.9197313786, 0.9197313786, 0, 0, 0, 1, 1, 0.1920499057, 0.1920499057, 0, 0, 0, 1, 1, -0.006032586563, -0.006032586563, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 0},
	"story.waiting":   {0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0.04114192724, 0.0175999999, 1.100000024, 0, 1, 0, 0, 1.000023842, 0.5279999971, 1.100000024, 0, 1, 0, 0, 1, 0.545599997, 1.100000024, 0, 1, 0, 0, 1, 0.5631999969, 1.100000024, 0, 1, 0, 0, 1, 0.7215999961, 1.100000024, 0, 1, 0.0226765275, 0.0226765275, 0.9588580728, 1.026187897, -4.344022751, 1, 1, 1.006032467, 1.006032467, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 1, 0},
	"cast.nobody":     {0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	"cast.waiting":    {1, 1, 10, 0, 1, 0, 0, 0, 0, 0, 2, 0},
	"cast.running":    {1, 0, 9, 0, 1, 1, 0, 0, 0, 0, 3, 4},
	"cast.unuse":      {1, 0, 9, 1, 2, 1, 0, 0, 0, 1, 0, 0},
	"cast.done":       {1, 0, 9, 0, 2, 0, 1, 0, 0, 1, 1, 4},
	"cast.failed":     {1, 0, 8, 1, 1, 0, 0, 1, 0, 1, 0, 3},
	"cast.cancelled":  {1, 0, 7, 0, 0, 0, 0, 0, 1, 0, 0, 2},
}
