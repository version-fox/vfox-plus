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
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

const pages = 64

// mapped is a file of `pages` pages of known contents, mapped as the tests say.
type mapped struct {
	path string
	data []byte
}

// mapFile writes a file whose every page is filled with its own number, and maps it with prot.
func mapFile(t *testing.T, prot int) mapped {
	t.Helper()
	size := pages * os.Getpagesize()
	content := make([]byte, size)
	for page := range pages {
		for i := range os.Getpagesize() {
			content[page*os.Getpagesize()+i] = byte(page + 1)
		}
	}
	path := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path) //nolint:gosec // The file of the test.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	data, err := syscall.Mmap(int(file.Fd()), 0, size, prot, syscall.MAP_PRIVATE) //nolint:gosec // The size of the test.
	if err != nil {
		t.Skipf("no mapping of a file: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Munmap(data) })
	return mapped{path: path, data: data}
}

func (m mapped) address() uintptr {
	return uintptr(unsafe.Pointer(&m.data[0])) //nolint:gosec // The address of the mapping of the test.
}

// touch reads a byte of every page, as a program that runs its code does.
func (m mapped) touch() {
	sum := 0
	for page := range pages {
		sum += int(m.data[page*os.Getpagesize()])
	}
	if sum == 0 {
		panic("a page of the file reads as empty")
	}
}

// mapping returns what the kernel lists of the mapping of m.
func (m mapped) mapping(t *testing.T) mapping {
	t.Helper()
	file, err := os.Open("/proc/self/smaps")
	if err != nil {
		t.Skipf("no smaps: %v", err)
	}
	defer func() { _ = file.Close() }()
	mappings, err := parseSmaps(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, found := range mappings {
		if found.contains(m.address()) {
			return found
		}
	}
	t.Fatalf("no mapping holds %#x", m.address())
	return mapping{}
}

func TestReleaseGivesBackThePagesOfAFileThatWasOnlyRead(t *testing.T) {
	m := mapFile(t, syscall.PROT_READ)
	m.touch()
	before := m.mapping(t)
	if before.rss < pages*os.Getpagesize()/1024/2 {
		t.Skipf("the system mapped %d KB of the %d KB that were read", before.rss, pages*os.Getpagesize()/1024)
	}
	report := release(m.address())
	if report.Mappings != 1 || report.KB != before.rss {
		t.Errorf("the report is %+v, want the one mapping with its %d KB", report, before.rss)
	}
	if after := m.mapping(t); after.rss != 0 {
		t.Errorf("%d KB of the mapping are resident after the release, from %d KB", after.rss, before.rss)
	}
	// What the program reads next is what the file holds, as the first read was.
	for page := range pages {
		if got := m.data[page*os.Getpagesize()]; got != byte(page+1) {
			t.Fatalf("page %d reads %d after the release, want %d", page, got, page+1)
		}
	}
}

// The tables that the linker relocates are a copy of the pages of the file that the process made, and are then read only
// (RELRO): the mapping reads as the file does, and has pages that the file does not hold. Giving those back would bring
// the file's pages instead, and the program would run on tables that were never relocated.
func TestReleaseLeavesAMappingWithPagesThatTheProcessWrote(t *testing.T) {
	m := mapFile(t, syscall.PROT_READ|syscall.PROT_WRITE)
	m.touch()
	for page := range pages {
		m.data[page*os.Getpagesize()+1] = 0xee
	}
	if err := syscall.Mprotect(m.data, syscall.PROT_READ); err != nil {
		t.Skipf("no mprotect: %v", err)
	}
	before := m.mapping(t)
	if before.anonymous == 0 {
		t.Skipf("the system lists no pages that the process wrote: %+v", before)
	}
	if report := release(m.address()); report.Mappings != 0 {
		t.Errorf("the report is %+v for a mapping with pages of the process", report)
	}
	for page := range pages {
		if got := m.data[page*os.Getpagesize()+1]; got != 0xee {
			t.Fatalf("page %d reads %#x after the release, want the byte that the process wrote", page, got)
		}
	}
}

// The pages that the process wrote are still its own while the system has them out in swap, as Android does with an app in
// the background: smaps counts them under Swap then, and not under Anonymous, and giving the mapping back destroyed them.
func TestReleaseLeavesAMappingWithPagesThatTheProcessHasInSwap(t *testing.T) {
	m := mapFile(t, syscall.PROT_READ|syscall.PROT_WRITE)
	m.touch()
	// All pages but the last, which stays as the file holds it, and which the mapping has in memory.
	for page := range pages - 1 {
		m.data[page*os.Getpagesize()+1] = 0xee
	}
	if err := syscall.Mprotect(m.data, syscall.PROT_READ); err != nil {
		t.Skipf("no mprotect: %v", err)
	}
	const madvPageout = 21 // MADV_PAGEOUT of Linux 5.4.
	if err := syscall.Madvise(m.data, madvPageout); err != nil {
		t.Skipf("no MADV_PAGEOUT: %v", err)
	}
	// The compiler drops a read whose value goes nowhere.
	runtime.KeepAlive(m.data[(pages-1)*os.Getpagesize()])
	// Whether the system did is read here, not by what is under test.
	smaps, err := os.ReadFile("/proc/self/smaps")
	if err != nil {
		t.Skipf("no smaps: %v", err)
	}
	_, lines, found := strings.Cut(string(smaps), m.path+"\n")
	if _, after, ok := strings.Cut(lines, "\nSwap:"); !found || !ok || strings.HasPrefix(strings.TrimSpace(after), "0 kB") {
		t.Skip("the system swapped nothing of the mapping out")
	}
	if report := release(m.address()); report.Mappings != 0 {
		t.Errorf("the report is %+v for a mapping with pages of the process in swap", report)
	}
	for page := range pages - 1 {
		if got := m.data[page*os.Getpagesize()+1]; got != 0xee {
			t.Fatalf("page %d reads %#x after the release, want the byte that the process wrote", page, got)
		}
	}
}

func TestReleaseLeavesAMappingThatCanBeWritten(t *testing.T) {
	m := mapFile(t, syscall.PROT_READ|syscall.PROT_WRITE)
	m.touch()
	if report := release(m.address()); report.Mappings != 0 {
		t.Errorf("the report is %+v for a mapping that can be written", report)
	}
}

// The program's own mappings are given back too, and the program goes on: what it runs next is read from its file again.
func TestReleaseGivesBackTheProgramAndItGoesOn(t *testing.T) {
	report := Release()
	if report.Mappings == 0 {
		t.Skipf("the system lists no mapping of the program that is only read: %+v", report)
	}
	words := []string{"pear", "apple", "fig", "cherry"}
	sort.Strings(words)
	if got := strings.Join(words, ","); got != "apple,cherry,fig,pear" {
		t.Errorf("the program runs wrong after the release: %s", got)
	}
}
