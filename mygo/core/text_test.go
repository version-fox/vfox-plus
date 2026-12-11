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

package core_test

import (
	"bytes"
	"errors"
	"testing"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// What the startup files of shells and the settings may be written in, and what is no text.
func TestTheEncodingsOfText(t *testing.T) {
	text := "# vfox 配置 😀\r\n"
	utf16le := []byte{0xFF, 0xFE, '#', 0, ' ', 0}
	for _, c := range []struct {
		name    string
		content []byte
		want    string
		as      core.TextEncoding
		fails   bool
	}{
		{"UTF-8", []byte(text), text, core.UTF8, false},
		{"UTF-8 with a mark", append([]byte{0xEF, 0xBB, 0xBF}, text...), text, core.UTF8, false},
		{"a code page", []byte{'#', ' ', 0xC5, 0xE4}, "# \xc5\xe4", core.UTF8, false},
		{"UTF-16", append([]byte{0xFF, 0xFE}, core.UTF16LE.Encode(text)...), text, core.UTF16LE, false},
		{"UTF-16 big endian", append([]byte{0xFE, 0xFF}, core.UTF16BE.Encode(text)...), text, core.UTF16BE, false},
		{"only a mark", []byte{0xFF, 0xFE}, "", core.UTF16LE, false},
		{"half a unit", append(utf16le, 'x'), "", core.UTF16LE, true},
		{"half a unit, big endian", []byte{0xFE, 0xFF, '#'}, "", core.UTF16BE, true},
		{"UTF-32", []byte{0xFF, 0xFE, 0, 0, '#', 0, 0, 0}, "", core.UTF8, true},
		{"UTF-32 big endian", []byte{0, 0, 0xFE, 0xFF, 0, 0, 0, '#'}, "", core.UTF8, true},
		{"binary", []byte{'a', 0, 'b'}, "", core.UTF8, true},
	} {
		got, as, err := core.DecodeText(c.content)
		if c.fails != (err != nil) || (c.fails && !errors.Is(err, core.ErrNotText)) || got != c.want || as != c.as {
			t.Errorf("%s: got %q %v %v", c.name, got, as, err)
		}
	}
	if got := core.UTF16BE.Encode("a"); !bytes.Equal(got, []byte{0, 'a'}) {
		t.Errorf("got %v", got)
	}
	if got := core.UTF16LE.Encode("a😀"); !bytes.Equal(got, []byte{'a', 0, 0x3D, 0xD8, 0x00, 0xDE}) {
		t.Errorf("got %v", got)
	}
	if got := core.UTF8.Encode(text); string(got) != text {
		t.Errorf("got %q", got)
	}
}

// What is known to be in an encoding is read in it, with or without its byte order mark, as wsl.exe writes UTF-16.
func TestDecodingInAKnownEncoding(t *testing.T) {
	for _, c := range []struct {
		name    string
		as      core.TextEncoding
		content []byte
		want    string
		fails   bool
	}{
		{"UTF-16 without a mark", core.UTF16LE, []byte{'U', 0, 'b', 0}, "Ub", false},
		{"UTF-16 with a mark", core.UTF16LE, []byte{0xFF, 0xFE, 'U', 0}, "U", false},
		{"UTF-16 that ends within a unit", core.UTF16LE, []byte{'U', 0, 'b'}, "", true},
		{"a surrogate alone", core.UTF16LE, []byte{0x3D, 0xD8, 'U', 0}, "�U", false},
		{"UTF-8 with a mark", core.UTF8, []byte("\xef\xbb\xbfUbuntu"), "Ubuntu", false},
		{"UTF-8", core.UTF8, []byte("Ubuntu"), "Ubuntu", false},
	} {
		got, err := c.as.Decode(c.content)
		if c.fails != (err != nil) || (c.fails && !errors.Is(err, core.ErrNotText)) || got != c.want {
			t.Errorf("%s: got %q %v", c.name, got, err)
		}
	}
}
