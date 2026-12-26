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

package pages

// The motion of the tasks (docs/en/dev/design-system.md#the-tasks-and-the-dock): what the wave of a task, the row of its stages and its
// mark move by, as numbers. They are pure functions of the progress of a task, of the stage that it has reached and of the seconds since
// something happened to it, which the web interface repeats on the same numbers (mygo/web/src/task-motion.ts); a table of values that
// both test (taskmotion_test.go, task-motion.test.ts) keeps them alike.
//
// Every curve that is not a plain shape of the progress is a spring of the motion scheme (kit.Expressive): the check that draws itself, the ring
// of light that goes out from it and the shake of a failure are what such a spring does t seconds after it was let go.

import (
	"math"
	"time"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The metrics of the wave of a task, in dp.
const (
	// WaveLength is the length of one wave, WaveStroke how thick the line is and WaveAmplitude how high the largest wave is from
	// the middle of the line.
	WaveLength    = 36.0
	WaveStroke    = 4.0
	WaveAmplitude = 3.5
	// WaveGap is the room between the end of the wave and the start of the track that it has yet to cover.
	WaveGap = 5.0
	// WaveHeight is the height of the element of the wave: the stroke, the amplitude above and below, and the room that the bead and its
	// light have: the light of the bead goes dim before it reaches the edge of the element, so that it is not cut off.
	WaveHeight = 26.0
	// WaveGlow is the radius of the light of the bead at rest, and WaveGlowSwell how much more it has at full energy, in dp.
	WaveGlow      = 6.0
	WaveGlowSwell = 3.5
)

// WaveAmplitudeOf is the share of WaveAmplitude that the wave of a task has at progress: it is flat where the work begins, swells to its
// largest half way, and flattens again as the work comes to its end, so that a task that is done lies as straight as the track that it
// has covered. Work that does not say how far it has come (a negative progress) has a wave of seven tenths.
func WaveAmplitudeOf(progress float64) float64 {
	if progress < 0 {
		return 0.7
	}
	return math.Pow(math.Sin(math.Pi*unit(progress)), 0.6)
}

// WaveSpeedOf is how many wavelengths a second the wave runs at full energy at progress: it runs faster as the work comes nearer to its
// end, from 0.8 to 2.2, and 1.3 where the work does not say how far it has come.
func WaveSpeedOf(progress float64) float64 {
	if progress < 0 {
		return 1.3
	}
	return 0.8 + 1.4*unit(progress)
}

// WaveFloor is the share of the amplitude below which the wave of a task that still runs does not flatten: an installation that has downloaded
// all of its archive still unpacks it.
const WaveFloor = 0.15

// The stages of an installation, in the order that vfox says them (scene.Stage*): the row of the stages has a shape for each of the first four,
// and the end of the last is the check of the mark.
const (
	StageResolve  = "resolve"
	StageDownload = "download"
	StageVerify   = "verify"
	StageUnpack   = "unpack"
	StageDone     = "done"
	// StageCount is the number of shapes in the row.
	StageCount = 4
)

// StageReach is how far along the row of the stages an installation has come, from 0 to StageCount, which fills the shapes in turn: the stage
// that vfox said it reached, and for the download how much of it is done (negative where it does not say). A task that vfox has said nothing
// of yet has come a quarter of the first shape, one that has ended has filled them all.
func StageReach(stage string, progress float64) float64 {
	switch stage {
	case StageResolve:
		return 0.5
	case StageDownload:
		if progress < 0 {
			return 1.5
		}
		return 1 + unit(progress)
	case StageVerify:
		return 2.5
	case StageUnpack:
		return 3.5
	case StageDone:
		return StageCount
	}
	return 0.25
}

// StageFill is how full the shape of the stage with the index is when the installation has come to reach: it is empty before the stage, and full
// after it.
func StageFill(index int, reach float64) float64 { return unit(reach - float64(index)) }

// StageStep is how long after the shape before it a shape sets off to its fill, so that a row that fills at once, as on a task that ends, fills in
// turn.
const StageStep = 45 * time.Millisecond

// The time of the ring of light and of the check of a task that succeeded, and of the shake of one that failed, in seconds since it did.
//
// The numbers are what a spring does t seconds after it began, and begin with the first frame after the task changed.
const (
	// CheckDelay is how long the check waits for the disc to have come, before it draws itself.
	CheckDelay = 0.08
	// RingDelay is how long the second ring of light waits for the first.
	RingDelay = 0.14
	// RingSpan is how long the rings take to go out: all that the slow spatial spring needs to settle.
	RingSpan = 0.75
)

// MarkPop is how large the mark of a task is, as a share of its size, t seconds after the task changed state: it comes in from half its size on the
// fast spatial spring, which overshoots by a tenth.
func MarkPop(t float64) float64 {
	if t <= 0 {
		return 0.5
	}
	return 0.5 + 0.5*kit.Expressive.FastSpatial.Position(t)
}

// CheckDrawn is how much of the check is drawn, from 0 to 1, t seconds after the task succeeded: it draws itself on the default spatial spring, a
// moment after the disc has come.
func CheckDrawn(t float64) float64 {
	if t <= CheckDelay {
		return 0
	}
	return unit(kit.Expressive.DefaultSpatial.Position(t - CheckDelay))
}

// RingAt is the ring of light that goes out of a mark t seconds after its task succeeded, the first of two when later is false and the second, which
// follows it by RingDelay, when it is true: how far it has gone, as a multiple of the radius of the mark, and how bright it is, from 0 to 1. It goes out
// on the slow spatial spring, played at seven tenths of its speed, and goes dim as it goes: the share of its way that it has left.
func RingAt(t float64, later bool) (radius, alpha float64) {
	if later {
		t -= RingDelay
	}
	if t <= 0 || t >= RingSpan {
		return 1, 0
	}
	way := kit.Expressive.SlowSpatial.Position(t * RingSlow)
	return 1 + 0.85*way, unit(1 - way)
}

// RingSlow is how much slower than the slow spatial spring itself the rings go out: at seven tenths of its speed, which lets them be seen go.
const RingSlow = 0.7

// ShakeAt is how far a mark that failed is pulled to the side, from -1 to 1, t seconds after it did: a swing at the pace of ten a second, which the
// slow spatial spring lets die out. Each swing is as large as the spring has left.
func ShakeAt(t float64) float64 {
	if t <= 0 {
		return 0
	}
	return math.Sin(2*math.Pi*10*t) * math.Max(0, 1-kit.Expressive.SlowSpatial.Position(t))
}

// ShakeReachOf is how far the mark of a task that failed is pulled to the side by its first swing, in dp.
const ShakeReachOf = 5

// unit limits v to the range from 0 to 1 (the progress of a task, and a share of a way).
func unit(v float64) float64 { return math.Min(1, math.Max(0, v)) }
