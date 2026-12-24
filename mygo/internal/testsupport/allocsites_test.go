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
