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

package testsupport_test

import (
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
)

var kept [][]int

// grows allocates in the code of the test, through append, which the runtime does.
//
//go:noinline
func grows() {
	var list []int
	for i := range 64 {
		list = append(list, i)
	}
	kept = append(kept, list)
}

func TestAnAllocationIsFoundAtTheLineOfTheApplicationThatAskedForIt(t *testing.T) {
	sites := testsupport.Allocations(func() {
		for range 50 {
			grows()
		}
	})
	if sites.Total() == 0 {
		t.Fatal("nothing was recorded")
	}
	here := sites.In("/internal/testsupport/allocsites_test.go")
	if here.Total() < 50 {
		t.Errorf("%d objects were found in this file, want at least one for each call: %v", here.Total(), sites)
	}
	for site := range here {
		if !strings.Contains(site, "grows") {
			t.Errorf("the allocation %q is not in grows", site)
		}
	}
	if elsewhere := sites.In("/no/such/file.go"); len(elsewhere) != 0 {
		t.Errorf("found %v in a file that allocates nothing", elsewhere)
	}
}

// A run that allocates nothing records nothing: the helper reads the profile twice, and what its own reading allocates between the two is
// the helper's and not the run's, as is what the runtime allocates on its own meanwhile, at no line of the application. The tests that fail
// where the frames of a motion were not recorded (a total of none) could not tell it from a run that was recorded if those objects were in
// the total: the total would never be none, and the test would hold nothing.
func TestARunThatAllocatesNothingRecordsNothing(t *testing.T) {
	for range 5 {
		if sites := testsupport.Allocations(func() {}); sites.Total() != 0 {
			t.Fatalf("%d objects were recorded for a run that allocates nothing: %v", sites.Total(), sites)
		}
	}
}

// What no line of the application asked for is not the run's either. A goroutine that starts in the standard library has no line of the
// application in its stack, so what it allocates is at no place, as what the runtime allocates on its own, here and there, is: the test
// above met those objects now and then, and this one makes some every time, so that a count that took them in would not pass by luck.
func TestWhatNoLineOfTheApplicationAskedForIsNotTheRuns(t *testing.T) {
	sites := testsupport.Allocations(func() {
		go strings.Repeat("x", 1<<16)
		time.Sleep(50 * time.Millisecond)
	})
	// The statement that starts the goroutine allocates at its own line, which is in this file; the string that the goroutine makes is
	// at none, and is not in the sites.
	if elsewhere := sites.Total() - sites.In("/internal/testsupport/allocsites_test.go").Total(); elsewhere != 0 {
		t.Fatalf("%d objects were recorded at no line of this file, where the standard library made them: %v", elsewhere, sites)
	}
}
