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
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
)

// madvPageout is MADV_PAGEOUT of Linux 5.4: reclaim the pages of the range now, those that only
// this process maps.
const madvPageout = 21

// madvDontneed is MADV_DONTNEED: take the pages of the range out of the page tables of the process.
// Those of a file stay in the page cache of the system, and the process maps them again, from there,
// when it runs them.
const madvDontneed = 4

// trimCHeap gives the system back the pages that the heap of C keeps of what was freed, and reports
// whether it gave some.
//
// Every frame that mygo draws is copied into a texture of GTK that is as large as the window (4 MB at
// 1280 by 820), and the texture of the frame before is freed. glibc's malloc keeps what is freed for
// what is allocated next: once it has freed one such block, it takes the next ones from its heap
// rather than from the system, and keeps their room when they are freed, in the middle of the heap,
// where nothing gives it back. A window at rest, and one that closed, leave the heap as large as their
// frames made it, which is several times what the process holds there (docs/en/dev/memory.md).
// malloc_trim, which glibc has, tells the system that those pages are not wanted, in every arena of
// malloc; the room stays the heap's, and pages come back as it uses it again. Another C library, as
// musl, has no malloc_trim, and nothing happens.
func trimCHeap() bool {
	trim := mallocTrim()
	return trim != nil && trim(0) == 1
}

// mallocTrim is glibc's malloc_trim, nil where the C library has none.
var mallocTrim = sync.OnceValue(func() func(pad uintptr) int32 {
	libc, err := purego.Dlopen("libc.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	symbol, err := purego.Dlsym(libc, "malloc_trim")
	if err != nil {
		return nil
	}
	var trim func(pad uintptr) int32
	purego.RegisterFunc(&trim, symbol)
	return trim
})

// pageOutFiles tells the system that the pages of the files that the process maps are not wanted
// for now, and returns how many KB of them it asked it to take back.
//
// The resident set of the application is mostly such pages: a Go executable is mapped whole and
// fault-around maps sixteen pages for every one that runs, the toolkit maps the fonts, and each
// library maps its code. They are clean, the system can take them back whenever it needs the
// memory, and nothing runs most of them while the window is closed. Saying so lets it do that
// first, instead of the memory of other programs. They come back when something runs them.
//
// Only the mappings that cannot hold anything of the process's own are touched: the code and the
// read-only data of files, with no page that was written (the relocations of a library are, and
// writing them to swap and reading them again would only cost time), in memory or in swap. Pages that other programs map
// too, as those of the libraries of the desktop, are left where they are by the system.
func pageOutFiles() (kb int) { return adviseFiles(madvPageout) }

// unmapFiles takes the pages of the executable and of the libraries that the process maps out of its page tables,
// which pageOutFiles does not wait for the system to do, and returns how many KB of them it took.
//
// A start runs a great part of what the process maps once: the code of every package that initializes itself, of the
// toolkit that registers its types, of the libraries that the dynamic linker relocates, and the system maps sixteen
// pages around each page that runs, so that nearly the whole of the executable and of GTK's libraries is resident (about
// 50 MB of PSS in the sandbox) where the frames of the window run about a fifth of that (referenced pages: 12 MB). The pages
// stay in the page cache and come back, as page faults that read no disk, for the code that runs again, and what is not run
// again is no longer counted to the process. Unlike pageOutFiles it does not evict them, which would make the next window
// read them from the disk.
//
// MADV_DONTNEED destroys what the process wrote into a range, also what is in swap by now, as the relocations of a library
// that the system moved there: it is given only to ranges of which no page was written (pageableSpans), and that cannot
// have been replaced since smaps was read: the executable and the libraries are not unmapped as long as the process runs
// (nothing here unloads one), and each range is checked again, as one mapping of a file of the same kind, just before the
// call.
func unmapFiles() (kb int) {
	executable, _ := os.Readlink("/proc/self/exe")
	file, err := os.Open("/proc/self/smaps")
	if err != nil {
		return 0
	}
	defer func() { _ = file.Close() }()
	for _, r := range pageableSpansOf(file, func(path []byte) bool { return isProgramOrLibrary(string(path), executable) }) {
		if !stillMapped(r, executable) {
			continue
		}
		if _, _, errno := syscall.Syscall(syscall.SYS_MADVISE, r.start, r.end-r.start, madvDontneed); errno == 0 {
			kb += r.resident
		}
	}
	return kb
}

// isProgramOrLibrary tells whether the path in smaps is that of the executable or of a shared library.
func isProgramOrLibrary(path, executable string) bool {
	if path == executable || executable != "" && strings.HasPrefix(path, executable+" (") {
		return true
	}
	for i := strings.Index(path, ".so"); i >= 0; {
		// A library is named lib....so or lib....so.6.1.0.
		if rest := path[i+len(".so"):]; rest == "" || rest[0] == '.' || rest[0] == ' ' {
			return true
		}
		next := strings.Index(path[i+1:], ".so")
		if next < 0 {
			break
		}
		i += 1 + next
	}
	return false
}

// stillMapped tells whether the range is still, as it was when smaps was read, one mapping of the executable or of a library:
// the kernel shows the file mappings of the process as /proc/self/map_files/START-END, links that there are for a range
// that is exactly one mapping of a file, and not for one that was unmapped, or is anonymous memory now.
func stillMapped(r span, executable string) bool {
	var name [64]byte
	link := append(append(append(append(name[:0], "/proc/self/map_files/"...), strconv.FormatUint(uint64(r.start), 16)...), '-'), strconv.FormatUint(uint64(r.end), 16)...)
	target, err := os.Readlink(string(link))
	return err == nil && isProgramOrLibrary(target, executable)
}

// adviseFiles gives the system advice about every mapping that pageableSpans finds, and returns how many KB of
// them were resident.
func adviseFiles(advice uintptr) (kb int) {
	file, err := os.Open("/proc/self/smaps")
	if err != nil {
		return 0
	}
	defer func() { _ = file.Close() }()
	for _, r := range pageableSpans(file) {
		if _, _, errno := syscall.Syscall(syscall.SYS_MADVISE, r.start, r.end-r.start, advice); errno == 0 {
			kb += r.resident
		}
	}
	return kb
}

// pageableSpans finds in the text of smaps the mappings that may be paged out: the code and the
// read-only data of files, with no page of them that was written, and with something in memory. A
// page that was written is counted under Anonymous while it is in memory, and under Swap while the
// system has it out.
//
// The text is some 400 KB for a process like this one: it is read line by line and taken apart
// where it lies, so that reading it leaves no garbage for the heap to keep.
func pageableSpans(source io.Reader) []span { return pageableSpansOf(source, nil) }

// pageableSpansOf is pageableSpans for the mappings whose path keep accepts: all of them for nil.
func pageableSpansOf(source io.Reader, keep func(path []byte) bool) []span {
	var (
		reader    = bufio.NewReaderSize(source, 64*1024)
		spans     []span
		current   span
		eligible  bool
		anonymous int
		swapped   int
		inMapping bool
	)
	flush := func() {
		if inMapping && eligible && anonymous == 0 && swapped == 0 && current.resident > 0 {
			spans = append(spans, current)
		}
		inMapping = false
	}
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			// A line longer than the buffer is no line of smaps: skip what is left of it.
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = reader.ReadSlice('\n')
			}
			continue
		}
		if len(line) > 0 {
			switch {
			case isHex(line[0]):
				// A mapping: "start-end perms offset device inode path".
				flush()
				var ok bool
				if current.start, current.end, eligible, ok = parseMapping(line); ok {
					inMapping, anonymous, swapped, current.resident = true, 0, 0, 0
					if eligible && keep != nil {
						eligible = keep(mappingPath(line))
					}
				}
			case !inMapping:
			case bytes.HasPrefix(line, []byte("Anonymous:")):
				anonymous = kilobytes(line)
			case bytes.HasPrefix(line, []byte("Swap:")):
				swapped = kilobytes(line)
			case bytes.HasPrefix(line, []byte("Rss:")):
				current.resident = kilobytes(line)
			}
		}
		if err != nil {
			break
		}
	}
	flush()
	return spans
}

// span is a range of the address space that is to be paged out, with what of it is resident in KB.
type span struct {
	start, end uintptr
	resident   int
}

// isHex tells whether c starts the address of a mapping in smaps, which is written in lower case:
// the other lines start with the name of a measure, in capitals.
func isHex(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' }

// parseMapping reads the line of a mapping: its bounds, and whether it is the code or the
// read-only data of a file, which is what may be paged out.
func parseMapping(line []byte) (start, end uintptr, eligible, ok bool) {
	rest := line
	next := func() []byte {
		rest = bytes.TrimLeft(rest, " ")
		i := bytes.IndexAny(rest, " \n")
		if i < 0 {
			i = len(rest)
		}
		field := rest[:i]
		rest = rest[i:]
		return field
	}
	bounds, perms := next(), next()
	next() // The offset,
	next() // the device
	next() // and the inode.
	path := bytes.TrimRight(bytes.TrimLeft(rest, " "), "\n")
	dash := bytes.IndexByte(bounds, '-')
	if dash < 0 {
		return 0, 0, false, false
	}
	low, errLow := parseHex(bounds[:dash])
	high, errHigh := parseHex(bounds[dash+1:])
	if errLow || errHigh {
		return 0, 0, false, false
	}
	eligible = len(path) > 0 && path[0] == '/' && (string(perms) == "r-xp" || string(perms) == "r--p")
	return uintptr(low), uintptr(high), eligible, true
}

// mappingPath returns the path at the end of the line of a mapping, "" where there is none.
func mappingPath(line []byte) []byte {
	rest := line
	for range 5 {
		rest = bytes.TrimLeft(rest, " ")
		i := bytes.IndexAny(rest, " \n")
		if i < 0 {
			return nil
		}
		rest = rest[i:]
	}
	return bytes.TrimRight(bytes.TrimLeft(rest, " "), "\n")
}

// parseHex reads an address; failed is true when it is none.
func parseHex(digits []byte) (value uint64, failed bool) {
	if len(digits) == 0 {
		return 0, true
	}
	for _, c := range digits {
		switch {
		case c >= '0' && c <= '9':
			value = value<<4 | uint64(c-'0')
		case c >= 'a' && c <= 'f':
			value = value<<4 | uint64(c-'a'+10)
		default:
			return 0, true
		}
	}
	return value, false
}

// kilobytes reads the number of a line such as "Rss:        1234 kB".
func kilobytes(line []byte) int {
	n := 0
	for _, c := range line[bytes.IndexByte(line, ':')+1:] {
		switch {
		case c >= '0' && c <= '9':
			n = n*10 + int(c-'0')
		case n > 0:
			return n
		}
	}
	return n
}
