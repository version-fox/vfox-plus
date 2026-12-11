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

import (
	"time"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// longestStep is the most time that the springs of a picture take as one step, which a picture that the display paints
// slowly takes; firstStep is that of the first step of values that were at rest, which start as the frames of the
// display come, however long the picture painted nothing.
const (
	longestStep = 50 * time.Millisecond
	firstStep   = 16 * time.Millisecond
)

// springs are the values that a picture moves on the springs of the theme as it paints, by their names: each goes towards
// the target that the painting gives it, as far as the time since the last painting takes it, and starts at the first
// target that it is given. The picture paints again until they all rest (moving).
type springs struct {
	values map[string]*sprung
	// last is when the picture last painted, and dt the time since, in seconds.
	last time.Time
	dt   float64
	// still takes every value to its target at once, as with less motion.
	still bool
	// moving says that a value moved in this painting.
	moving bool
}

// sprung is a value on its spring: where it is and how fast it goes.
type sprung struct {
	x, v float32
}

// begin starts a painting at now: the values move as far as the time since the last one takes them. still takes them
// to their targets at once.
func (s *springs) begin(now time.Time, still bool) {
	if s.values == nil {
		s.values = map[string]*sprung{}
	}
	s.dt = 0
	if !s.last.IsZero() {
		step := longestStep
		if !s.moving {
			step = firstStep
		}
		s.dt = min(max(now.Sub(s.last), 0), step).Seconds()
	}
	s.last, s.still, s.moving = now, still, false
}

// to moves the value of key towards target on sp, and returns where it is.
func (s *springs) to(key string, target float32, sp kit.Spring) float32 {
	value, ok := s.values[key]
	if !ok {
		value = &sprung{x: target}
		s.values[key] = value
	}
	if value.x == target && value.v == 0 {
		return target
	}
	if s.still {
		value.x, value.v = target, 0
		return target
	}
	var rests bool
	value.x, value.v, rests = sp.Step(value.x, value.v, target, s.dt)
	if !rests {
		s.moving = true
	}
	return value.x
}

// jump puts the value of key at v, at rest.
func (s *springs) jump(key string, v float32) float32 {
	if s.values == nil {
		s.values = map[string]*sprung{}
	}
	s.values[key] = &sprung{x: v}
	return v
}
