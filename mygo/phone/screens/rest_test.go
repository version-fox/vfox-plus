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

package screens

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The memory that frames leave in the heap is freed once the window has drawn none for a while, and not while it
// builds its view or paints without building it.
func TestTheMemoryOfTheFramesIsFreedOnceTheWindowRests(t *testing.T) {
	// Long, so that a frame that a loaded machine takes long to build does not pass for a rest.
	previous := restDelay
	restDelay = time.Second
	t.Cleanup(func() { restDelay = previous })
	root := newRoot(t)
	var freed atomic.Int32
	root.free = func() { freed.Add(1) }
	tt := ui.NewTester(root.View, 480, 900)
	// Frames that build the view, and then, for longer than the delay, only frames that paint.
	for frame := range 12 {
		time.Sleep(restDelay / 6)
		if frame < 4 {
			tt.Frame()
		} else {
			root.env.PaintsAgain()
		}
	}
	if got := freed.Load(); got != 0 {
		t.Fatalf("freed %d times while frames were drawn", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for freed.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(2 * restDelay)
	if got := freed.Load(); got != 1 {
		t.Errorf("freed %d times once the window rested, want once", got)
	}
}
