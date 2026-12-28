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

package testsupport

// Where the allocations of a piece of code are made, for the tests that hold a motion to making none of its own in a frame: the
// allocations that a frame makes in total are the toolkit's, which paints what moves, and a count of them says nothing of the code
// that sets what moves going. The profile of the runtime says where each one was made.

import (
	"bytes"
	"regexp"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
)

// AllocationSites are the places that objects were allocated at: the objects that each place allocated, by the line of the application
// or of the toolkit that asked for them (the first frame of the stack that is not the standard library's: an allocation that
// `append` or a map makes is its caller's).
type AllocationSites map[string]int

// Allocations runs run with every allocation of the process recorded, and says where they were made. It is for a test that runs
// alone: what another goroutine allocates in the meantime is there too, at its own place.
func Allocations(run func()) AllocationSites {
	was := runtime.MemProfileRate
	runtime.MemProfileRate = 1
	defer func() { runtime.MemProfileRate = was }()
	before := allocationProfile()
	run()
	after := allocationProfile()
	sites := AllocationSites{}
	for stack, now := range after {
		// What the helper allocates in reading the profile (the first reading, whose objects are in the second) is not the run's, and
		// no more is what no line of the application or of the toolkit asked for (the runtime's own, which has no site): a total of
		// none is a run that made nothing at those lines, which the tests that fail where nothing was recorded count on.
		if made := now.objects - before[stack].objects; made > 0 && now.site != "" && !strings.Contains(now.site, "/internal/testsupport/allocsites.go:") {
			sites[now.site] += made
		}
	}
	return sites
}

// Total is how many objects were allocated.
func (a AllocationSites) Total() int {
	total := 0
	for _, n := range a {
		total += n
	}
	return total
}

// In is the places that are in a file whose path ends with one of the suffixes (`/ui/pages/toolchain_motion.go`), with what each allocated.
func (a AllocationSites) In(suffixes ...string) AllocationSites {
	found := AllocationSites{}
	for site, n := range a {
		file := site[strings.LastIndex(site, " ")+1:]
		for _, suffix := range suffixes {
			if strings.HasSuffix(file[:max(strings.LastIndex(file, ":"), 0)], suffix) {
				found[site] = n
			}
		}
	}
	return found
}

type allocationSample struct {
	objects int
	site    string
}

var (
	sampleHead = regexp.MustCompile(`^\d+: \d+ \[(\d+): \d+\] @ (.*)$`)
	frameLine  = regexp.MustCompile(`^#\s+0x[0-9a-f]+\s+(\S+?)(?:\+0x[0-9a-f]+)?\s+(\S+:\d+)$`)
)

// allocationProfile is the allocations so far, by the stack of the call. The runtime counts up to the last collection. It keeps them in a
// bucket for each stack and size, so a stack that asked for more than one size has more than one record, in an order that changes with what
// is in use: the objects of a stack are the sum of its records, or two readings would count different buckets, and make objects up.
func allocationProfile() map[string]allocationSample {
	runtime.GC()
	var text bytes.Buffer
	if err := pprof.Lookup("allocs").WriteTo(&text, 1); err != nil {
		panic(err)
	}
	samples := map[string]allocationSample{}
	var key string
	var sample allocationSample
	var found bool
	flush := func() {
		if key != "" {
			sample.objects += samples[key].objects
			samples[key] = sample
		}
	}
	for _, line := range strings.Split(text.String(), "\n") {
		if head := sampleHead.FindStringSubmatch(line); head != nil {
			flush()
			objects, _ := strconv.Atoi(head[1])
			key, sample, found = head[2], allocationSample{objects: objects}, false
			continue
		}
		frame := frameLine.FindStringSubmatch(line)
		if frame == nil || found || key == "" {
			continue
		}
		// The first frame of the application or of the toolkit (mygo's own, whose path has a directory called mygo or mygo@version).
		if file := frame[2]; strings.Contains(file, "/mygo/") || strings.Contains(file, "/mygo@") {
			sample.site, found = frame[1]+" "+file, true
		}
	}
	flush()
	return samples
}
