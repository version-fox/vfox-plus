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

package pages_test

// The numbers that the wave, the stages and the mark of a task move by are the same in the web interface (mygo/web/src/task-motion.ts): the tables below are
// held to by this test and by task-motion.test.ts, which has the same numbers, so that the two cannot part.

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

func nearTable(t *testing.T, name string, got, want []float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d values, want %d", name, len(got), len(want))
	}
	for i := range got {
		if math.Abs(got[i]-want[i]) > 2e-6 {
			t.Errorf("%s[%d] = %.6f, want %.6f", name, i, got[i], want[i])
		}
	}
}

func TestTheWaveOfATaskIsTheWaveOfTheWebInterface(t *testing.T) {
	progress := []float64{-1, 0, 0.05, 0.1, 0.25, 0.5, 0.75, 0.9, 0.99, 1}
	var amplitude, speed []float64
	for _, p := range progress {
		amplitude = append(amplitude, pages.WaveAmplitudeOf(p))
		speed = append(speed, pages.WaveSpeedOf(p))
	}
	nearTable(t, "amplitude", amplitude, []float64{0.7, 0, 0.328548, 0.494299, 0.812252, 1, 0.812252, 0.494299, 0.125385, 0})
	nearTable(t, "speed", speed, []float64{1.3, 0.8, 0.87, 0.94, 1.15, 1.5, 1.85, 2.06, 2.186, 2.2})
}

func TestTheStagesOfATaskAreTheStagesOfTheWebInterface(t *testing.T) {
	reach := map[string][]float64{
		"":         {0.25, 0.25, 0.25},
		"resolve":  {0.5, 0.5, 0.5},
		"download": {1.5, 1.3, 2},
		"verify":   {2.5, 2.5, 2.5},
		"unpack":   {3.5, 3.5, 3.5},
		"done":     {4, 4, 4},
	}
	for stage, want := range reach {
		nearTable(t, "reach "+stage, []float64{pages.StageReach(stage, -1), pages.StageReach(stage, 0.3), pages.StageReach(stage, 1)}, want)
	}
	fills := []struct {
		reach float64
		want  []float64
	}{
		{0, []float64{0, 0, 0, 0}},
		{0.25, []float64{0.25, 0, 0, 0}},
		{0.5, []float64{0.5, 0, 0, 0}},
		{1, []float64{1, 0, 0, 0}},
		{1.5, []float64{1, 0.5, 0, 0}},
		{2.5, []float64{1, 1, 0.5, 0}},
		{3.5, []float64{1, 1, 1, 0.5}},
		{4, []float64{1, 1, 1, 1}},
	}
	for _, f := range fills {
		var got []float64
		for i := range pages.StageCount {
			got = append(got, pages.StageFill(i, f.reach))
		}
		nearTable(t, "fill", got, f.want)
	}
}

func TestTheMarkOfATaskIsTheMarkOfTheWebInterface(t *testing.T) {
	times := []float64{-0.1, 0, 0.02, 0.05, 0.08, 0.1, 0.14, 0.2, 0.3, 0.5, 0.75, 0.9, 1.5}
	var pop, check, radius1, alpha1, radius2, alpha2 []float64
	for _, at := range times {
		pop = append(pop, pages.MarkPop(at))
		check = append(check, pages.CheckDrawn(at))
		r, a := pages.RingAt(at, false)
		radius1, alpha1 = append(radius1, r), append(alpha1, a)
		r, a = pages.RingAt(at, true)
		radius2, alpha2 = append(radius2, r), append(alpha2, a)
	}
	nearTable(t, "pop", pop, []float64{0.5, 0.5, 0.562972, 0.763684, 0.936778, 1.005545, 1.047365, 1.015489, 0.996193, 1.000041, 1.000002, 1, 1})
	nearTable(t, "check", check, []float64{0, 0, 0, 0, 0, 0.061631, 0.362701, 0.772027, 1, 1, 0.999961, 1, 1})
	nearTable(t, "first ring radius", radius1, []float64{1, 1, 1.014984, 1.079764, 1.173722, 1.243631, 1.384678, 1.569160, 1.763567, 1.862275, 1, 1, 1})
	nearTable(t, "first ring light", alpha1, []float64{0, 0, 0.982372, 0.906160, 0.795621, 0.713376, 0.547437, 0.330399, 0.101685, 0, 0, 0, 0})
	nearTable(t, "second ring radius", radius2, []float64{1, 1, 1, 1, 1, 1, 1, 1.108847, 1.451120, 1.821178, 1.860199, 1, 1})
	nearTable(t, "second ring light", alpha2, []float64{0, 0, 0, 0, 0, 0, 0, 0.871945, 0.469271, 0.033908, 0, 0, 0})

	// A swing at ten a second, which the slow spatial spring lets die out: the times are off the half periods, where the sine is zero.
	shakes := []float64{0, 0.012, 0.025, 0.037, 0.075, 0.125, 0.175, 0.225, 0.3, 0.45, 0.6, 1}
	var shake []float64
	for _, at := range shakes {
		shake = append(shake, pages.ShakeAt(at))
	}
	nearTable(t, "shake", shake, []float64{0, 0.675546, 0.948311, 0.653685, -0.683435, 0.401596, -0.195275, 0.072604, 0, 0, 0, 0})
}

// The wave swells and dies out as the work comes to its end, whatever the progress that is said, and the shapes of the stages fill in the order of the
// stages: no stage is fuller than the one before it.
func TestTheWaveAndTheStagesStayWithinTheirBounds(t *testing.T) {
	for p := -0.5; p <= 1.5; p += 0.01 {
		if a := pages.WaveAmplitudeOf(p); a < 0 || a > 1 {
			t.Fatalf("WaveAmplitudeOf(%.2f) = %.4f, outside 0..1", p, a)
		}
		if v := pages.WaveSpeedOf(p); v < 0.8 || v > 2.2 {
			t.Fatalf("WaveSpeedOf(%.2f) = %.4f, outside 0.8..2.2", p, v)
		}
	}
	for reach := -1.0; reach <= 5; reach += 0.05 {
		previous := 1.0
		for i := range pages.StageCount {
			fill := pages.StageFill(i, reach)
			if fill < 0 || fill > 1 || fill > previous+1e-9 {
				t.Fatalf("at reach %.2f stage %d is filled %.3f, after one filled %.3f", reach, i, fill, previous)
			}
			previous = fill
		}
	}
	for _, at := range []float64{0, 0.01, 0.1, 0.5, 1, 5} {
		if shake := pages.ShakeAt(at); math.Abs(shake) > 1 {
			t.Errorf("ShakeAt(%.2f) = %.3f, outside -1..1", at, shake)
		}
	}
}

// The metrics, the times and the distances of the motion of the tasks are those of the web interface (mygo/web/src/task-motion.ts), which does the same on the same
// springs: each is a line of the form `export const NAME = number;` there, and what the two sides say is the same number.
func TestTheNumbersOfTheMotionOfTheTasksAreTheWebInterfaces(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "web", "src", "task-motion.ts"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]float64{}
	for _, match := range regexp.MustCompile(`(?m)^export const ([A-Z_]+) = (-?[0-9.]+);`).FindAllStringSubmatch(string(source), -1) {
		value, err := strconv.ParseFloat(match[2], 64)
		if err != nil {
			t.Fatalf("%s is no number: %v", match[1], err)
		}
		found[match[1]] = value
	}
	millis := func(d time.Duration) float64 { return float64(d / time.Millisecond) }
	for name, want := range map[string]float64{
		"WAVE_LENGTH":      pages.WaveLength,
		"WAVE_STROKE":      pages.WaveStroke,
		"WAVE_AMPLITUDE":   pages.WaveAmplitude,
		"WAVE_GAP":         pages.WaveGap,
		"WAVE_HEIGHT":      pages.WaveHeight,
		"WAVE_GLOW":        pages.WaveGlow,
		"WAVE_GLOW_SWELL":  pages.WaveGlowSwell,
		"WAVE_FLOOR":       pages.WaveFloor,
		"TASK_WAVE_WIDTH":  pages.TaskWaveWidth,
		"STAGE_COUNT":      pages.StageCount,
		"STAGE_SIZE":       pages.StageSize,
		"STAGE_GAP":        pages.StageGap,
		"STAGES_WIDTH":     pages.StagesWidth,
		"STAGES_HEIGHT":    pages.StagesHeight,
		"STAGE_STEP":       millis(pages.StageStep),
		"CHECK_DELAY":      pages.CheckDelay,
		"RING_DELAY":       pages.RingDelay,
		"RING_SPAN":        pages.RingSpan,
		"RING_SLOW":        pages.RingSlow,
		"TASK_SHAKE_REACH": pages.ShakeReachOf,
		"AFTERGLOW":        millis(pages.Afterglow),
		"ROW_RISE":         pages.RowRise,
		"ROW_SCALE":        pages.RowScale,
		"ROW_SHAKE":        pages.RowShake,
		"SHAKE_STEP":       millis(pages.RowShakeStep),
	} {
		if got, ok := found[name]; !ok || math.Abs(got-want) > 1e-12 {
			t.Errorf("%s is %v in task-motion.ts and %v in the pages", name, got, want)
		}
	}
	list := regexp.MustCompile(`(?m)^export const SHAKE_KICKS[^=]*= \[([^\]]*)\];`).FindStringSubmatch(string(source))
	if list == nil {
		t.Fatal("task-motion.ts has no SHAKE_KICKS")
	}
	kicks := strings.Split(list[1], ",")
	if len(kicks) != len(pages.RowShakeKicks) {
		t.Fatalf("the shake of a row has %d kicks in task-motion.ts and %d in taskrow.go", len(kicks), len(pages.RowShakeKicks))
	}
	for i, text := range kicks {
		got, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil || math.Abs(got-float64(pages.RowShakeKicks[i])) > 1e-6 {
			t.Errorf("the kick %d of the shake of a row is %q in task-motion.ts and %v in taskrow.go", i, text, pages.RowShakeKicks[i])
		}
	}
}
