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

// Package programpages gives back to the system the pages of the program itself that the app has no use for while it
// rests.
//
// The phone app is one library of 18 MB, which Android maps from the APK. A start runs the initialization of every
// package and draws its first screens, which reads code, types and tables all over the file, and the system maps 64 KB
// around each page that a read takes, so the mapping of the library is resident nearly all of it, 16 MB of PSS at the
// first screen, against the 3 to 5 MB that the app reads at rest. Those are pages of a file that nothing has written:
// the system holds them in its page cache, and drops them from the mapping of the process when asked to, to read them
// again from the cache if the app comes to need them (docs/en/dev/memory.md#the-first-screen-against-the-client-it-replaced).
//
// Release asks for that, for the mappings of the program's file that nothing can have written to, and only for those:
// a mapping of which one page is a copy that the process made (the relocated tables of the library) is left alone,
// whether that page is in memory or in swap, since dropping it would bring back the page of the file.
package programpages

import (
	"bufio"
	"bytes"
	"io"
)

// mapping is a mapping of the process that /proc/self/smaps lists, with the sizes that matter here, in KB.
type mapping struct {
	start, end uintptr
	// perms are the permissions, such as "r-xp".
	perms [4]byte
	// path is the file that the mapping reads, "" for an anonymous one.
	path string
	// rss is what of it is resident, and anonymous what of that is a copy made by the process: a page of the file that
	// was written, or one that was never from a file.
	rss, anonymous int
	// swapped is what of it is such a copy that the system has out in swap, which is counted neither as resident nor as
	// anonymous.
	swapped int
}

// readOnlyFile reports whether m is a private mapping of a file that cannot be written through the mapping, which
// reads the file again for every page that is dropped.
func (m mapping) readOnlyFile(path string) bool {
	return m.path == path && m.perms[0] == 'r' && m.perms[1] == '-' && m.perms[3] == 'p'
}

// contains reports whether the mapping holds address.
func (m mapping) contains(address uintptr) bool {
	return m.start <= address && address < m.end
}

// parseSmaps reads the text of /proc/PID/smaps: a line for each mapping, "START-END PERMS OFFSET DEVICE INODE PATH", and the
// lines "Name: N kB" that follow it. A process of an app lists some two thousand mappings and forty thousand lines, and
// the reading happens while the app rests, to give memory back, so it keeps nothing of the lines that it does not use:
// a mapping costs a string for its path, and nothing else.
func parseSmaps(r io.Reader) ([]mapping, error) {
	mappings := make([]mapping, 0, 2048)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		if line[0] >= 'A' && line[0] <= 'Z' {
			// A size, "Rss:          4 kB". The sizes follow the line of their mapping.
			if len(mappings) == 0 {
				continue
			}
			current := &mappings[len(mappings)-1]
			switch {
			case bytes.HasPrefix(line, []byte("Rss:")):
				current.rss = sizeKB(line[len("Rss:"):], current.rss)
			case bytes.HasPrefix(line, []byte("Anonymous:")):
				current.anonymous = sizeKB(line[len("Anonymous:"):], current.anonymous)
			case bytes.HasPrefix(line, []byte("Swap:")):
				current.swapped = sizeKB(line[len("Swap:"):], current.swapped)
			}
			continue
		}
		if m, ok := parseMappingLine(line); ok {
			mappings = append(mappings, m)
		}
	}
	return mappings, scanner.Err()
}

// parseMappingLine reads "7f2b1c000000-7f2b1c021000 r-xp 00001000 fd:01 1234  /path/to/file".
func parseMappingLine(line []byte) (mapping, bool) {
	var m mapping
	var ok bool
	start, line, ok := hexField(line, '-')
	if !ok {
		return mapping{}, false
	}
	end, line, ok := hexField(line, ' ')
	if !ok || end <= start {
		return mapping{}, false
	}
	m.start, m.end = uintptr(start), uintptr(end)
	if len(line) < 5 || line[4] != ' ' {
		return mapping{}, false
	}
	copy(m.perms[:], line[:4])
	// The offset, the device and the inode, then the path, which may hold spaces.
	rest := line[5:]
	for range 3 {
		rest = bytes.TrimLeft(rest, " ")
		field := bytes.IndexByte(rest, ' ')
		if field < 0 {
			return m, len(bytes.TrimSpace(rest)) > 0
		}
		rest = rest[field:]
	}
	if path := bytes.TrimSpace(rest); len(path) > 0 {
		m.path = string(path)
	}
	return m, true
}

// hexField reads the hexadecimal number that line starts with, up to the byte end, and returns the rest of the line after it.
func hexField(line []byte, end byte) (uint64, []byte, bool) {
	var value uint64
	for i, c := range line {
		switch {
		case c == end:
			return value, line[i+1:], i > 0
		case c >= '0' && c <= '9':
			value = value<<4 | uint64(c-'0')
		case c >= 'a' && c <= 'f':
			value = value<<4 | uint64(c-'a'+10)
		default:
			return 0, nil, false
		}
	}
	return 0, nil, false
}

// sizeKB reads the number of a line of smaps, " 4 kB", in KB, and fallback for a line that holds none.
func sizeKB(rest []byte, fallback int) int {
	rest = bytes.TrimSpace(rest)
	number, unit, _ := bytes.Cut(rest, []byte(" "))
	if len(number) == 0 || (len(unit) > 0 && !bytes.Equal(unit, []byte("kB"))) {
		return fallback
	}
	kb := 0
	for _, c := range number {
		if c < '0' || c > '9' {
			return fallback
		}
		kb = kb*10 + int(c-'0')
	}
	return kb
}

// Report says what Release did.
type Report struct {
	// Mappings is how many mappings were given back, and KB the resident memory that they held, which the system
	// no longer counts to the process until the app reads those pages again.
	Mappings, KB int
}

// eligible returns the mappings that Release gives back: those of the file that holds the code at address, which can
// only be read.
func eligible(mappings []mapping, address uintptr) []mapping {
	var path string
	for _, m := range mappings {
		if m.contains(address) {
			path = m.path
			break
		}
	}
	// An anonymous mapping, or no mapping at all (an address that is not in the process), has no file to read the pages
	// from again.
	if path == "" || path[0] != '/' {
		return nil
	}
	var chosen []mapping
	for _, m := range mappings {
		if m.readOnlyFile(path) && m.anonymous == 0 && m.swapped == 0 && m.rss > 0 {
			chosen = append(chosen, m)
		}
	}
	return chosen
}
