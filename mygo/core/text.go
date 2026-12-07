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

// Reading text that a program of Windows may have written: with a byte order
// mark, or in UTF-16.

package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

// TextEncoding is how a file or a program writes its text.
type TextEncoding int

const (
	// UTF8 is UTF-8, or a code page of Windows, which writes ASCII alike.
	UTF8 TextEncoding = iota
	// UTF16LE is the little-endian UTF-16 of Windows, which Windows PowerShell
	// writes where it appends to a file, and wsl.exe before WSL_UTF8.
	UTF16LE
	// UTF16BE is big-endian UTF-16.
	UTF16BE
)

// ErrNotText says that content is in an encoding that the application neither
// reads nor writes.
var ErrNotText = errors.New("the file is neither UTF-8 nor UTF-16 text")

// The byte order marks.
var (
	utf8Mark    = []byte{0xEF, 0xBB, 0xBF}
	utf16LEMark = []byte{0xFF, 0xFE}
	utf16BEMark = []byte{0xFE, 0xFF}
)

// DecodeText is the text of content, and the encoding that it is in: UTF-16
// where content starts with the byte order mark of UTF-16 of either order, and
// UTF-8 otherwise. The byte order mark is not part of the text. It fails with
// ErrNotText for what is no text: UTF-32, whose byte order mark starts as that of
// UTF-16, UTF-16 that ends within a unit, and UTF-8 that holds a NUL. The encoding
// is returned with the error too.
func DecodeText(content []byte) (string, TextEncoding, error) {
	switch {
	case bytes.HasPrefix(content, []byte{0xFF, 0xFE, 0, 0}), bytes.HasPrefix(content, []byte{0, 0, 0xFE, 0xFF}):
		return "", UTF8, ErrNotText
	case bytes.HasPrefix(content, utf16LEMark):
		text, err := UTF16LE.Decode(content)
		return text, UTF16LE, err
	case bytes.HasPrefix(content, utf16BEMark):
		text, err := UTF16BE.Decode(content)
		return text, UTF16BE, err
	case bytes.IndexByte(content, 0) >= 0:
		return "", UTF8, ErrNotText
	}
	text, err := UTF8.Decode(content)
	return text, UTF8, err
}

// Decode is content, which is in the encoding, as text, without the byte order
// mark of the encoding that it may start with. UTF-16 that ends within a unit
// fails with ErrNotText; what does not encode a character becomes U+FFFD.
func (e TextEncoding) Decode(content []byte) (string, error) {
	if e == UTF8 {
		return string(bytes.TrimPrefix(content, utf8Mark)), nil
	}
	order, mark := e.order()
	content = bytes.TrimPrefix(content, mark)
	if len(content)%2 != 0 {
		return "", ErrNotText
	}
	units := make([]uint16, len(content)/2)
	for i := range units {
		units[i] = order.Uint16(content[2*i:])
	}
	return string(utf16.Decode(units)), nil
}

// Encode is text in the encoding, without a byte order mark: what is appended to
// a file that is in it.
func (e TextEncoding) Encode(text string) []byte {
	if e == UTF8 {
		return []byte(text)
	}
	order, _ := e.order()
	units := utf16.Encode([]rune(text))
	content := make([]byte, 0, 2*len(units))
	for _, unit := range units {
		content = order.AppendUint16(content, unit)
	}
	return content
}

// byteOrder reads and appends the units of UTF-16.
type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

// order is the byte order of UTF-16 of the encoding, and its byte order mark.
func (e TextEncoding) order() (byteOrder, []byte) {
	if e == UTF16BE {
		return binary.BigEndian, utf16BEMark
	}
	return binary.LittleEndian, utf16LEMark
}
