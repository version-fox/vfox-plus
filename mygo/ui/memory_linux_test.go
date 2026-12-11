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

package ui

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// smapsSample is what /proc/<pid>/smaps shows of a process, cut down to the lines that matter and
// a few that do not: the executable, a library with its relocated part, the heap, an anonymous
// mapping, a font, a mapping that nothing has loaded and the special ones of the kernel.
const smapsSample = `00400000-01400000 r--p 00000000 08:30 1001                               /usr/bin/vfox-plus
Size:              16384 kB
Rss:               12000 kB
Anonymous:             0 kB
VmFlags: rd mr mw me
01400000-02400000 r-xp 01000000 08:30 1001                               /usr/bin/vfox-plus
Size:              16384 kB
Rss:                8000 kB
Anonymous:             0 kB
02400000-02500000 rw-p 02000000 08:30 1001                               /usr/bin/vfox-plus
Size:               1024 kB
Rss:                 900 kB
Anonymous:           900 kB
7f0000000000-7f0000100000 r--p 00000000 08:30 2002                       /usr/lib/x86_64-linux-gnu/libgtk-3.so.0.2420.32
Size:                1024 kB
Rss:                 500 kB
Anonymous:             0 kB
Swap:                  0 kB
7f0000100000-7f0000200000 r--p 00100000 08:30 2002                       /usr/lib/x86_64-linux-gnu/libgtk-3.so.0.2420.32 (deleted)
Size:                1024 kB
Rss:                 100 kB
Anonymous:           100 kB
7f0000200000-7f0000300000 r--p 00200000 08:30 2002                       /usr/lib/x86_64-linux-gnu/libgtk-3.so.0.2420.32
Size:                1024 kB
Rss:                 200 kB
Anonymous:             0 kB
Swap:                 64 kB
SwapPss:               0 kB
7f0000300000-7f0000400000 r--p 00000000 08:30 3003                       /usr/share/fonts/truetype/ubuntu/UbuntuSans[wdth,wght].ttf
Size:                1024 kB
Rss:                 700 kB
Anonymous:             0 kB
7f0000500000-7f0000600000 r--p 00000000 08:30 4004                       /usr/lib/locale/locale-archive
Size:                1024 kB
Rss:                   0 kB
Anonymous:             0 kB
7f0000700000-7f0000800000 rw-p 00000000 00:00 0
Size:                1024 kB
Rss:                 800 kB
Anonymous:           800 kB
7f0000900000-7f0000a00000 r--p 00000000 00:00 0                          [anon: Go: heap]
Size:                1024 kB
Rss:                 800 kB
Anonymous:           800 kB
7f0000b00000-7f0000c00000 rw-s 00000000 00:01 5005                       /dev/shm/buffer
Size:                1024 kB
Rss:                 300 kB
Anonymous:             0 kB
7ffc00000000-7ffc00021000 rw-p 00000000 00:00 0                          [stack]
Size:                 132 kB
Rss:                  40 kB
Anonymous:            40 kB
7ffc10000000-7ffc10004000 r-xp 00000000 00:00 0                          [vdso]
Size:                  16 kB
Rss:                   8 kB
Anonymous:             0 kB
`

func TestOnlyTheCodeAndTheReadOnlyDataOfFilesArePagedOut(t *testing.T) {
	spans := pageableSpans(strings.NewReader(smapsSample))
	type want struct {
		start, end uintptr
		resident   int
	}
	expected := []want{
		{0x00400000, 0x01400000, 12000}, // The executable, read-only.
		{0x01400000, 0x02400000, 8000},  // Its code.
		{0x7f0000000000, 0x7f0000100000, 500},
		{0x7f0000300000, 0x7f0000400000, 700}, // A font that the toolkit mapped.
	}
	if len(spans) != len(expected) {
		t.Fatalf("%d spans, want %d: %+v", len(spans), len(expected), spans)
	}
	for i, w := range expected {
		if got := spans[i]; got.start != w.start || got.end != w.end || got.resident != w.resident {
			t.Errorf("span %d = %+v, want %+v", i, got, w)
		}
	}
	// What is not there: the data of the executable that the process wrote (rw-p), the relocated
	// part of a library (a page of it is the process's own, in memory or in swap), what no file
	// backs, the heap, the buffer that the window shares with the display (a file, but written),
	// the stack, the vdso, and what nothing has loaded.
}

func TestParsingTheLinesOfSmaps(t *testing.T) {
	start, end, eligible, ok := parseMapping([]byte("7f0000300000-7f0000400000 r--p 00000000 08:30 3003                       /usr/share/fonts/UbuntuSans[wdth,wght].ttf\n"))
	if !ok || start != 0x7f0000300000 || end != 0x7f0000400000 || !eligible {
		t.Errorf("a font = %x %x %t %t", start, end, eligible, ok)
	}
	for line, want := range map[string]bool{
		"00400000-00401000 r-xp 00000000 08:30 1 /bin/vfox-plus\n":                    true,
		"00400000-00401000 r--p 00000000 08:30 1 /bin/vfox-plus\n":                    true,
		"00400000-00401000 rw-p 00000000 08:30 1 /bin/vfox-plus\n":                    false,
		"00400000-00401000 r--s 00000000 08:30 1 /bin/vfox-plus\n":                    false,
		"00400000-00401000 r--p 00000000 00:00 0 [vvar]\n":                            false,
		"00400000-00401000 r--p 00000000 00:00 0\n":                                   false,
		"00400000-00401000 r-xp 00000000 08:30 1 /tmp/a file with spaces (deleted)\n": true,
		"00400000-00401000 r--p 00000000 08:30 1 /usr/lib/locale/locale-archive":      true, // The last line may have no newline.
	} {
		if _, _, eligible, ok := parseMapping([]byte(line)); !ok || eligible != want {
			t.Errorf("parseMapping(%q) = eligible %t, ok %t, want eligible %t", line, eligible, ok, want)
		}
	}
	for _, bad := range []string{"no-dash 1 2 3 4\n", "zz-yy r--p 0 0 0\n", "-1000 r--p 0 0 0\n", "1000- r--p 0 0 0\n"} {
		if _, _, _, ok := parseMapping([]byte(bad)); ok {
			t.Errorf("parseMapping(%q) succeeded", bad)
		}
	}
	for line, want := range map[string]int{
		"Rss:               12000 kB\n": 12000,
		"Anonymous:             0 kB\n": 0,
		"Rss:                   7 kB":   7,
		"Rss:\n":                        0,
	} {
		if got := kilobytes([]byte(line)); got != want {
			t.Errorf("kilobytes(%q) = %d, want %d", line, got, want)
		}
	}
	for c, want := range map[byte]bool{'0': true, '9': true, 'a': true, 'f': true, 'g': false, 'A': false, 'R': false, 'V': false, ' ': false} {
		if got := isHex(c); got != want {
			t.Errorf("isHex(%q) = %t, want %t", c, got, want)
		}
	}
}

func TestALongLineIsNoMappingAndDoesNotStopTheReading(t *testing.T) {
	long := strings.Repeat("x", 200*1024)
	sample := "00400000-00401000 r--p 00000000 08:30 1 /bin/a\nRss: 4 kB\nAnonymous: 0 kB\n" +
		"VmFlags: " + long + "\n" +
		"00500000-00501000 r--p 00000000 08:30 2 /bin/b\nRss: 8 kB\nAnonymous: 0 kB\n"
	spans := pageableSpans(strings.NewReader(sample))
	if len(spans) != 2 || spans[0].resident != 4 || spans[1].resident != 8 {
		t.Fatalf("spans = %+v, want the two mappings around the long line", spans)
	}
}

func TestPagingOutTheFilesOfThisProcessLeavesItWorking(t *testing.T) {
	if _, err := os.Stat("/proc/self/smaps"); err != nil {
		t.Skip("no /proc/self/smaps")
	}
	// The test binary is a Go executable like the application: its code is mapped and some of
	// it is resident. Paging it out must leave the process as it was, and the code comes back
	// when it runs.
	if kb := pageOutFiles(); kb <= 0 {
		t.Errorf("pageOutFiles = %d KB: a running program has code in memory", kb)
	}
	total := 0
	for i := range 1000 {
		total += i
	}
	if total != 499500 {
		t.Errorf("the arithmetic of the process went wrong after the paging: %d", total)
	}
	if kb := pageOutFiles(); kb < 0 {
		t.Errorf("a second paging = %d", kb)
	}
}

// A file that the process has read is mapped by it no more once the files are unmapped, and what it holds is still there
// to read: the pages are mapped again from the page cache.
func TestUnmappingTheFilesLeavesTheirContentToReadAgain(t *testing.T) {
	if _, err := os.Stat("/proc/self/smaps"); err != nil {
		t.Skip("no /proc/self/smaps")
	}
	const size = 1 << 20
	content := make([]byte, size)
	for i := range content {
		content[i] = byte(i * 7)
	}
	// Named as a library, which is what the files are unmapped of.
	file, err := os.Create(filepath.Join(t.TempDir(), "libmapped.so.1"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := file.Write(content); err != nil {
		t.Fatal(err)
	}
	mapped, err := syscall.Mmap(int(file.Fd()), 0, size, syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Munmap(mapped) }()
	sum := func() (total int) {
		for _, b := range mapped {
			total += int(b)
		}
		return total
	}
	want := sum()
	before := residentKB(t, addressOf(mapped))
	if before < size/1024/2 {
		t.Fatalf("the file has %d KB resident after it was read", before)
	}
	if kb := unmapFiles(); kb < before {
		t.Errorf("unmapFiles took %d KB, the file alone had %d", kb, before)
	}
	if after := residentKB(t, addressOf(mapped)); after != 0 {
		t.Errorf("the file has %d KB resident once the files were unmapped", after)
	}
	if got := sum(); got != want {
		t.Errorf("the file reads %d once it is mapped again, it read %d", got, want)
	}
	if again := residentKB(t, addressOf(mapped)); again == 0 {
		t.Error("the pages of the file did not come back when it was read")
	}
}

func TestOnlyTheExecutableAndTheLibrariesAreUnmapped(t *testing.T) {
	const executable = "/usr/bin/vfox-plus"
	for path, want := range map[string]bool{
		executable:                 true,
		executable + " (deleted)":  true,
		"/usr/bin/vfox-plus-other": false,
		"/usr/lib/x86_64-linux-gnu/libgtk-4.so.1.2200.4":             true,
		"/usr/lib/x86_64-linux-gnu/libc.so.6":                        true,
		"/usr/lib/x86_64-linux-gnu/libfoo.so":                        true,
		"/usr/lib/x86_64-linux-gnu/libfoo.so (deleted)":              true,
		"/usr/share/fonts/truetype/ubuntu/UbuntuSans[wdth,wght].ttf": false, // A font is unmapped by the library that uses it.
		"/usr/lib/locale/locale-archive":                             false,
		"/var/cache/fontconfig/0bd3-le64.cache-9":                    false,
		"/home/user/some.software/data":                              false, // ".so", but not the end of a name.
		"/home/user/some.software/libx.so.1":                         true,
	} {
		if got := isProgramOrLibrary(path, executable); got != want {
			t.Errorf("isProgramOrLibrary(%q) = %t, want %t", path, got, want)
		}
	}
	line := []byte("7f0000300000-7f0000400000 r--p 00000000 08:30 3003                       /usr/share/a font.ttf\n")
	if got := string(mappingPath(line)); got != "/usr/share/a font.ttf" {
		t.Errorf("mappingPath = %q", got)
	}
	if got := mappingPath([]byte("7f0000300000-7f0000400000 r--p 00000000 00:00 0\n")); len(got) != 0 {
		t.Errorf("mappingPath of an anonymous mapping = %q", got)
	}
	spans := pageableSpansOf(strings.NewReader(smapsSample), func(path []byte) bool { return strings.Contains(string(path), "libgtk") })
	if len(spans) != 1 || spans[0].start != 0x7f0000000000 {
		t.Errorf("the spans of the libraries only = %+v", spans)
	}
}

// addressOf is the address of the first byte of a mapped file.
func addressOf(mapped []byte) uintptr {
	return uintptr(unsafe.Pointer(&mapped[0])) //nolint:gosec // G103: the address of a mapping, which is only read from smaps.
}

// residentKB is how much of the mapping that holds the address the process has resident, in KB.
func residentKB(t *testing.T, address uintptr) int {
	t.Helper()
	file, err := os.Open("/proc/self/smaps")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	var inside bool
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if start, end, _, ok := parseMapping([]byte(line)); ok && isHex(line[0]) {
			inside = start <= address && address < end
			continue
		}
		if fields := strings.Fields(line); inside && len(fields) >= 2 && fields[0] == "Rss:" {
			kb, err := strconv.Atoi(fields[1])
			if err != nil {
				t.Fatal(err)
			}
			return kb
		}
	}
	t.Fatalf("no mapping holds %#x", address)
	return 0
}

// The heap of C gives back what was freed in it once it is trimmed: blocks freed between blocks that stay, which glibc keeps
// in its heap, as it keeps the room of the textures of the frames of the window.
func TestTrimmingTheHeapOfCGivesBackWhatWasFreedInIt(t *testing.T) {
	if mallocTrim() == nil {
		t.Skip("the C library has no malloc_trim")
	}
	libc, err := purego.Dlopen("libc.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	var malloc func(size uintptr) unsafe.Pointer
	var free func(block unsafe.Pointer)
	purego.RegisterLibFunc(&malloc, libc, "malloc")
	purego.RegisterLibFunc(&free, libc, "free")
	// One thread, one arena of malloc, where the blocks lie one after the other. They are below the size above which glibc
	// maps a block of its own, which it gives back as it is freed.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const size, count = 64 << 10, 512
	blocks := make([]unsafe.Pointer, count)
	for i := range blocks {
		blocks[i] = malloc(size)
		if blocks[i] == nil {
			t.Fatal("malloc failed")
		}
		// In memory: a block that malloc of C gave, of size bytes.
		clear(unsafe.Slice((*byte)(blocks[i]), size)) //nolint:gosec // G103: the block is C memory, which the test writes.
	}
	// Every other block is freed, the last one stays: what is freed lies between blocks in use, where free gives
	// nothing back, and not at the top of the heap, which it would.
	for i := 0; i < count; i += 2 {
		free(blocks[i])
	}
	defer func() {
		for i := 1; i < count; i += 2 {
			free(blocks[i])
		}
	}()
	debug.FreeOSMemory()
	before := anonymousKB(t)
	if !trimCHeap() {
		t.Error("the trim says that it gave nothing back")
	}
	freedKB := count / 2 * size / 1024
	if given := before - anonymousKB(t); given < freedKB/2 {
		t.Errorf("the trim gave %d KB back of the %d KB freed", given, freedKB)
	}
}

// anonymousKB is the anonymous memory of the process, in KB: its heaps and its stacks.
func anonymousKB(t *testing.T) int {
	t.Helper()
	file, err := os.Open("/proc/self/smaps_rollup")
	if err != nil {
		t.Skip("no /proc/self/smaps_rollup")
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if fields := strings.Fields(scanner.Text()); len(fields) >= 2 && fields[0] == "Anonymous:" {
			kb, err := strconv.Atoi(fields[1])
			if err != nil {
				t.Fatal(err)
			}
			return kb
		}
	}
	t.Fatal("no Anonymous in /proc/self/smaps_rollup")
	return 0
}

// What the process wrote into a mapping of a library is its own, as the relocated part of one that the dynamic linker
// leaves read-only, also while it is out in swap, where smaps counts it under Swap and not under Anonymous. Taking such
// a range out of the page tables destroyed what was written, and the next use of it read what the file holds.
func TestUnmappingTheFilesKeepsWhatWasSwappedOut(t *testing.T) {
	page := os.Getpagesize()
	path := filepath.Join(t.TempDir(), "libswapped.so.1")
	if err := os.WriteFile(path, bytes.Repeat([]byte{'f'}, 4*page), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path) //nolint:gosec // The file of the test.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	mapping, err := syscall.Mmap(int(file.Fd()), 0, 4*page, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = syscall.Munmap(mapping) }()
	// Three pages that the process writes, and a fourth that it only reads, which the mapping has in memory.
	for i := range 3 * page {
		mapping[i] = 'w'
	}
	if err := syscall.Mprotect(mapping, syscall.PROT_READ); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Madvise(mapping, madvPageout); err != nil {
		t.Skip("no MADV_PAGEOUT:", err)
	}
	runtime.KeepAlive(mapping[3*page])
	smaps, err := os.ReadFile("/proc/self/smaps")
	if err != nil {
		t.Skip("no /proc/self/smaps")
	}
	_, rest, found := strings.Cut(string(smaps), path+"\n")
	if _, after, ok := strings.Cut(rest, "\nSwap:"); !found || !ok || strings.HasPrefix(strings.TrimSpace(after), "0 kB") {
		t.Skip("the system swapped nothing of the mapping out")
	}
	unmapFiles()
	for i, c := range mapping {
		if want := byte('w'); i < 3*page && c != want {
			t.Fatalf("byte %d is %q after the files are unmapped, want %q", i, c, want)
		}
	}
}
