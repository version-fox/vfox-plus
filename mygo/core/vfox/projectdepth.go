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

// How deep a project file may nest, which bounds what reading it costs (see
// docs/en/dev/vfox-cli-contract.md#projects).

package vfox

import (
	"bytes"
	"fmt"
)

// MaxProjectDepth is the deepest that a .vfox.toml may nest. A level is a segment
// of the header of a table, a segment of a key (`a.b.c` has three) and each `[`
// and `{` that is open. A project file has three at most: the table `[tools]`, the
// name of the tool and the `{` of its table.
//
// BurntSushi/toml v1.6.0 takes time that grows with the square of that depth: a
// file of 8 KB that nests inline tables 2,000 deep takes 0.3 s, one of 16 KB 1.3 s
// and one of 32 KB 5 s, and a key of 40,000 segments, which has no bracket at all,
// more than fourteen minutes. The real vfox reads the file with the same parser,
// which the application asks in the folder of the project (version-fox/vfox#907).
// No release of the library has a limit; its master refuses a table deeper than
// 128. The guard can go when the one that the application uses has it.
//
// 32 is ten times what a project file needs. At it, a file of MaxProjectFile bytes
// whose every line nests as deep as it may takes 0.48 s to read at the most, eight
// times a file of that size that does not nest; the cost grows about as the limit
// does, 1.6 s at 128 (BenchmarkReadingTheDeepestProjectFile, and
// docs/en/dev/vfox-cli-contract.md#projects).
const MaxProjectDepth = 32

// ErrProjectTooDeep reports a project file that nests deeper than
// MaxProjectDepth.
var ErrProjectTooDeep = fmt.Errorf("the headers, keys and brackets nest deeper than %d levels", MaxProjectDepth)

// depthError says where a project file nests deeper than MaxProjectDepth.
type depthError struct{ line int }

func (e *depthError) Error() string { return fmt.Sprintf("line %d: %v", e.line, ErrProjectTooDeep) }

func (e *depthError) Unwrap() error { return ErrProjectTooDeep }

// checkDepth fails for a TOML document that nests deeper than MaxProjectDepth,
// before anything parses it. It reads the structure of the document only, and
// takes a document that is not valid for what it looks like: the parser says what
// is wrong with it, at a cost that the depth bounds. It takes time in proportion
// to the length of the document.
func checkDepth(content []byte) error {
	s := &depthScanner{text: content}
	if s.document() {
		return nil
	}
	return &depthError{line: 1 + bytes.Count(content[:min(s.pos, len(content))], []byte{'\n'})}
}

// depthScanner is a reader of the structure of a TOML document: it tells the
// tables, the keys and the values apart, skips comments and strings, and counts
// the levels that are open. Each of its methods that reads a part of the document
// reports false where it nests deeper than MaxProjectDepth.
type depthScanner struct {
	text []byte
	pos  int
}

func (s *depthScanner) done() bool { return s.pos >= len(s.text) }

func (s *depthScanner) at(c byte) bool { return s.pos < len(s.text) && s.text[s.pos] == c }

// skipSpace skips the spaces and tabs, and the carriage returns of the line ends
// of Windows, which are not on a line of their own.
func (s *depthScanner) skipSpace() {
	for s.pos < len(s.text) && (s.text[s.pos] == ' ' || s.text[s.pos] == '\t' || s.text[s.pos] == '\r') {
		s.pos++
	}
}

// skipBlank skips the white space, the line ends and the comments.
func (s *depthScanner) skipBlank() {
	for {
		s.skipSpace()
		switch {
		case s.at('\n'):
			s.pos++
		case s.at('#'):
			for s.pos < len(s.text) && s.text[s.pos] != '\n' {
				s.pos++
			}
		default:
			return
		}
	}
}

// document reads the tables and the pairs of keys and values of the document.
func (s *depthScanner) document() bool {
	table := 0 // The levels of the header of the table that is open.
	for {
		s.skipBlank()
		if s.done() {
			return true
		}
		start := s.pos
		if s.at('[') {
			// A table, or with a second bracket an array of tables.
			s.pos++
			if s.at('[') {
				s.pos++
			}
			table = s.key()
			if table > MaxProjectDepth {
				return false
			}
			for s.at(']') {
				s.pos++
			}
		} else {
			depth := table + s.key()
			if depth > MaxProjectDepth {
				return false
			}
			s.skipSpace()
			if s.at('=') {
				s.pos++
				if !s.value(depth) {
					return false
				}
			}
		}
		if s.pos == start {
			// What is no part of a document, left for the parser to refuse.
			s.pos++
		}
	}
}

// key reads a key, as the name of a pair or the header of a table, and returns
// the number of its segments: `a.b."c.d"` has three. A segment that is empty
// counts as well.
func (s *depthScanner) key() int {
	segments := 0
	for {
		s.skipSpace()
		if s.at('"') || s.at('\'') {
			s.str()
		} else {
			for s.pos < len(s.text) && !isKeyBoundary(s.text[s.pos]) {
				s.pos++
			}
		}
		segments++
		s.skipSpace()
		if !s.at('.') {
			return segments
		}
		s.pos++
	}
}

// isKeyBoundary reports whether c ends a bare segment of a key.
func isKeyBoundary(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\n', '.', '=', '#', '[', ']', '{', '}', ',', '"', '\'':
		return true
	}
	return false
}

// value reads a value, which is nested depth levels deep.
func (s *depthScanner) value(depth int) bool {
	s.skipSpace()
	switch {
	case s.done():
	case s.at('"') || s.at('\''):
		s.str()
	case s.at('['):
		return s.array(depth + 1)
	case s.at('{'):
		return s.table(depth + 1)
	default:
		// A number, a date or a boolean: what comes before what ends a value.
		for s.pos < len(s.text) && !isValueEnd(s.text[s.pos]) {
			s.pos++
		}
	}
	return true
}

// isValueEnd reports whether c ends a value that is not a string, an array or a
// table.
func isValueEnd(c byte) bool {
	switch c {
	case ',', ']', '}', '#', '\n':
		return true
	}
	return false
}

// array reads the values of an array, which is depth levels deep.
func (s *depthScanner) array(depth int) bool {
	if depth > MaxProjectDepth {
		return false
	}
	s.pos++
	for {
		s.skipBlank()
		switch {
		case s.done():
			return true
		case s.at(']'):
			s.pos++
			return true
		case s.at(','):
			s.pos++
		default:
			start := s.pos
			if !s.value(depth) {
				return false
			}
			if s.pos == start {
				s.pos++
			}
		}
	}
}

// table reads the pairs of an inline table, which is depth levels deep.
func (s *depthScanner) table(depth int) bool {
	if depth > MaxProjectDepth {
		return false
	}
	s.pos++
	for {
		s.skipBlank()
		switch {
		case s.done():
			return true
		case s.at('}'):
			s.pos++
			return true
		case s.at(','):
			s.pos++
		default:
			start := s.pos
			inner := depth + s.key()
			if inner > MaxProjectDepth {
				return false
			}
			s.skipSpace()
			if s.at('=') {
				s.pos++
				if !s.value(inner) {
					return false
				}
			}
			if s.pos == start {
				s.pos++
			}
		}
	}
}

// str skips a string, which starts at the quote that is at the position: one of
// a line between `"` or `'`, or of lines between three of them. A string of a
// line ends with the line, where the parser refuses it. In a string between `"`
// a backslash escapes the character after it, a quote too, and a run of up to
// five quotes ends a string of lines, as the last three of it do.
func (s *depthScanner) str() {
	quote := s.text[s.pos]
	if bytes.HasPrefix(s.text[s.pos:], []byte{quote, quote, quote}) {
		s.pos += 3
		for s.pos < len(s.text) {
			switch {
			case s.text[s.pos] == '\\' && quote == '"':
				s.pos += 2
			case s.text[s.pos] == quote:
				run := 0
				for s.pos+run < len(s.text) && s.text[s.pos+run] == quote {
					run++
				}
				s.pos += run
				if run >= 3 {
					return
				}
			default:
				s.pos++
			}
		}
		return
	}
	s.pos++
	for s.pos < len(s.text) {
		switch {
		case s.text[s.pos] == '\n':
			return
		case s.text[s.pos] == '\\' && quote == '"':
			s.pos += 2
		case s.text[s.pos] == quote:
			s.pos++
			return
		default:
			s.pos++
		}
	}
}
