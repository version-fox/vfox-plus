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

//go:build linux

package programpages

import (
	"os"
	"reflect"
	"syscall"
)

// madvDontneed is MADV_DONTNEED: the pages of the range leave the mapping of the process. For a private mapping of a file
// that nothing has written, which is all that Release asks it for, the next read takes them from the file again, as the
// first one did.
const madvDontneed = 4

// Release gives back the pages of the program's file that the process has mapped and can only read (see the package),
// and says how many. It reads the mappings of the process, which is a few milliseconds, so it is for the moments when the
// app rests. A system that does not tell the mappings, or has no madvise, gives back nothing.
func Release() Report {
	return release(reflect.ValueOf(Release).Pointer())
}

// release gives back the mappings of the file that holds the code at address.
func release(address uintptr) Report {
	file, err := os.Open("/proc/self/smaps")
	if err != nil {
		return Report{}
	}
	defer func() { _ = file.Close() }()
	mappings, err := parseSmaps(file)
	if err != nil {
		return Report{}
	}
	var report Report
	for _, m := range eligible(mappings, address) {
		if _, _, errno := syscall.Syscall(syscall.SYS_MADVISE, m.start, m.end-m.start, madvDontneed); errno != 0 {
			continue
		}
		report.Mappings++
		report.KB += m.rss
	}
	return report
}
