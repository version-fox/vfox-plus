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

package measureapk

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// computerCode is the code that the computer draws for the link
// https://10.0.2.2:8369/auth/connect/0123456789abcdef0123456789abcdef, which mygo/pair.QRSVG made: the markup of the web
// interface, as it comes in the answer of POST /api/web/pairing. 45 modules a side, with the quiet zone of four.
const computerCode = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 45 45" shape-rendering="crispEdges" role="img"><rect width="45" height="45" fill="#fff"/><path fill="#000" d="M4 4h7v1h-7zM13 4h1v1h-1zM19 4h1v1h-1zM21 4h2v1h-2zM24 4h1v1h-1zM26 4h1v1h-1zM28 4h1v1h-1zM31 4h2v1h-2zM34 4h7v1h-7zM4 5h1v1h-1zM10 5h1v1h-1zM13 5h1v1h-1zM17 5h2v1h-2zM20 5h1v1h-1zM23 5h1v1h-1zM25 5h2v1h-2zM29 5h1v1h-1zM34 5h1v1h-1zM40 5h1v1h-1zM4 6h1v1h-1zM6 6h3v1h-3zM10 6h1v1h-1zM12 6h1v1h-1zM14 6h2v1h-2zM17 6h1v1h-1zM19 6h1v1h-1zM21 6h5v1h-5zM28 6h1v1h-1zM31 6h1v1h-1zM34 6h1v1h-1zM36 6h3v1h-3zM40 6h1v1h-1zM4 7h1v1h-1zM6 7h3v1h-3zM10 7h1v1h-1zM12 7h2v1h-2zM15 7h1v1h-1zM18 7h1v1h-1zM21 7h3v1h-3zM28 7h2v1h-2zM31 7h2v1h-2zM34 7h1v1h-1zM36 7h3v1h-3zM40 7h1v1h-1zM4 8h1v1h-1zM6 8h3v1h-3zM10 8h1v1h-1zM12 8h1v1h-1zM14 8h2v1h-2zM20 8h1v1h-1zM22 8h1v1h-1zM24 8h1v1h-1zM27 8h4v1h-4zM34 8h1v1h-1zM36 8h3v1h-3zM40 8h1v1h-1zM4 9h1v1h-1zM10 9h1v1h-1zM12 9h1v1h-1zM17 9h2v1h-2zM22 9h3v1h-3zM26 9h2v1h-2zM30 9h2v1h-2zM34 9h1v1h-1zM40 9h1v1h-1zM4 10h7v1h-7zM12 10h1v1h-1zM14 10h1v1h-1zM16 10h1v1h-1zM18 10h1v1h-1zM20 10h1v1h-1zM22 10h1v1h-1zM24 10h1v1h-1zM26 10h1v1h-1zM28 10h1v1h-1zM30 10h1v1h-1zM32 10h1v1h-1zM34 10h7v1h-7zM12 11h3v1h-3zM17 11h1v1h-1zM19 11h2v1h-2zM24 11h1v1h-1zM28 11h1v1h-1zM32 11h1v1h-1zM4 12h1v1h-1zM6 12h5v1h-5zM16 12h1v1h-1zM18 12h1v1h-1zM22 12h5v1h-5zM28 12h2v1h-2zM34 12h5v1h-5zM5 13h1v1h-1zM8 13h1v1h-1zM11 13h2v1h-2zM14 13h1v1h-1zM16 13h6v1h-6zM29 13h1v1h-1zM31 13h1v1h-1zM38 13h2v1h-2zM4 14h2v1h-2zM7 14h2v1h-2zM10 14h7v1h-7zM24 14h1v1h-1zM26 14h4v1h-4zM34 14h1v1h-1zM37 14h1v1h-1zM39 14h2v1h-2zM4 15h2v1h-2zM8 15h2v1h-2zM11 15h1v1h-1zM13 15h6v1h-6zM20 15h1v1h-1zM22 15h1v1h-1zM27 15h1v1h-1zM33 15h4v1h-4zM38 15h1v1h-1zM40 15h1v1h-1zM4 16h2v1h-2zM8 16h1v1h-1zM10 16h1v1h-1zM12 16h2v1h-2zM18 16h1v1h-1zM21 16h1v1h-1zM27 16h2v1h-2zM31 16h1v1h-1zM34 16h4v1h-4zM39 16h2v1h-2zM4 17h1v1h-1zM6 17h1v1h-1zM11 17h1v1h-1zM13 17h10v1h-10zM24 17h2v1h-2zM28 17h3v1h-3zM33 17h1v1h-1zM40 17h1v1h-1zM9 18h3v1h-3zM14 18h1v1h-1zM18 18h1v1h-1zM21 18h1v1h-1zM23 18h3v1h-3zM27 18h2v1h-2zM30 18h2v1h-2zM34 18h4v1h-4zM40 18h1v1h-1zM4 19h2v1h-2zM8 19h2v1h-2zM13 19h1v1h-1zM16 19h1v1h-1zM18 19h1v1h-1zM21 19h2v1h-2zM24 19h4v1h-4zM34 19h3v1h-3zM40 19h1v1h-1zM6 20h3v1h-3zM10 20h3v1h-3zM20 20h1v1h-1zM23 20h1v1h-1zM25 20h1v1h-1zM28 20h1v1h-1zM30 20h5v1h-5zM38 20h1v1h-1zM5 21h1v1h-1zM7 21h1v1h-1zM9 21h1v1h-1zM11 21h1v1h-1zM14 21h4v1h-4zM19 21h1v1h-1zM21 21h2v1h-2zM24 21h1v1h-1zM26 21h1v1h-1zM28 21h1v1h-1zM31 21h7v1h-7zM39 21h1v1h-1zM5 22h1v1h-1zM7 22h1v1h-1zM10 22h4v1h-4zM15 22h1v1h-1zM17 22h1v1h-1zM19 22h3v1h-3zM23 22h1v1h-1zM26 22h1v1h-1zM28 22h1v1h-1zM34 22h1v1h-1zM36 22h5v1h-5zM4 23h2v1h-2zM8 23h1v1h-1zM11 23h1v1h-1zM14 23h3v1h-3zM19 23h1v1h-1zM21 23h4v1h-4zM28 23h1v1h-1zM31 23h2v1h-2zM34 23h1v1h-1zM36 23h1v1h-1zM38 23h1v1h-1zM40 23h1v1h-1zM4 24h1v1h-1zM6 24h5v1h-5zM13 24h1v1h-1zM18 24h2v1h-2zM22 24h2v1h-2zM25 24h1v1h-1zM31 24h2v1h-2zM34 24h1v1h-1zM36 24h2v1h-2zM6 25h2v1h-2zM11 25h2v1h-2zM14 25h2v1h-2zM19 25h1v1h-1zM22 25h3v1h-3zM29 25h2v1h-2zM37 25h1v1h-1zM6 26h1v1h-1zM10 26h1v1h-1zM13 26h1v1h-1zM15 26h1v1h-1zM18 26h1v1h-1zM20 26h1v1h-1zM22 26h3v1h-3zM26 26h3v1h-3zM30 26h2v1h-2zM34 26h4v1h-4zM40 26h1v1h-1zM4 27h1v1h-1zM7 27h3v1h-3zM11 27h1v1h-1zM13 27h2v1h-2zM17 27h3v1h-3zM24 27h1v1h-1zM28 27h1v1h-1zM32 27h1v1h-1zM34 27h3v1h-3zM39 27h2v1h-2zM4 28h5v1h-5zM10 28h1v1h-1zM12 28h1v1h-1zM14 28h2v1h-2zM17 28h3v1h-3zM22 28h5v1h-5zM28 28h3v1h-3zM32 28h1v1h-1zM34 28h1v1h-1zM38 28h2v1h-2zM4 29h1v1h-1zM6 29h2v1h-2zM9 29h1v1h-1zM14 29h7v1h-7zM31 29h6v1h-6zM4 30h1v1h-1zM6 30h2v1h-2zM10 30h1v1h-1zM13 30h1v1h-1zM16 30h2v1h-2zM24 30h6v1h-6zM33 30h1v1h-1zM37 30h1v1h-1zM39 30h2v1h-2zM4 31h1v1h-1zM7 31h3v1h-3zM16 31h1v1h-1zM18 31h1v1h-1zM20 31h2v1h-2zM25 31h2v1h-2zM30 31h3v1h-3zM36 31h1v1h-1zM38 31h3v1h-3zM4 32h1v1h-1zM7 32h4v1h-4zM12 32h1v1h-1zM17 32h2v1h-2zM21 32h1v1h-1zM25 32h1v1h-1zM27 32h2v1h-2zM30 32h1v1h-1zM32 32h6v1h-6zM40 32h1v1h-1zM12 33h1v1h-1zM17 33h3v1h-3zM21 33h5v1h-5zM28 33h2v1h-2zM31 33h2v1h-2zM36 33h2v1h-2zM40 33h1v1h-1zM4 34h7v1h-7zM13 34h3v1h-3zM18 34h4v1h-4zM25 34h1v1h-1zM28 34h1v1h-1zM30 34h1v1h-1zM32 34h1v1h-1zM34 34h1v1h-1zM36 34h1v1h-1zM38 34h3v1h-3zM4 35h1v1h-1zM10 35h1v1h-1zM12 35h1v1h-1zM16 35h7v1h-7zM24 35h6v1h-6zM31 35h2v1h-2zM36 35h2v1h-2zM39 35h2v1h-2zM4 36h1v1h-1zM6 36h3v1h-3zM10 36h1v1h-1zM12 36h1v1h-1zM14 36h3v1h-3zM19 36h2v1h-2zM23 36h1v1h-1zM25 36h1v1h-1zM28 36h1v1h-1zM31 36h6v1h-6zM38 36h2v1h-2zM4 37h1v1h-1zM6 37h3v1h-3zM10 37h1v1h-1zM12 37h2v1h-2zM15 37h3v1h-3zM19 37h1v1h-1zM22 37h1v1h-1zM24 37h5v1h-5zM31 37h1v1h-1zM34 37h1v1h-1zM36 37h1v1h-1zM39 37h2v1h-2zM4 38h1v1h-1zM6 38h3v1h-3zM10 38h1v1h-1zM12 38h1v1h-1zM16 38h2v1h-2zM19 38h5v1h-5zM25 38h4v1h-4zM30 38h2v1h-2zM33 38h1v1h-1zM37 38h2v1h-2zM40 38h1v1h-1zM4 39h1v1h-1zM10 39h1v1h-1zM16 39h2v1h-2zM19 39h1v1h-1zM22 39h3v1h-3zM26 39h1v1h-1zM29 39h1v1h-1zM31 39h2v1h-2zM36 39h1v1h-1zM38 39h1v1h-1zM40 39h1v1h-1zM4 40h7v1h-7zM12 40h1v1h-1zM16 40h1v1h-1zM19 40h1v1h-1zM22 40h2v1h-2zM26 40h2v1h-2zM31 40h2v1h-2zM34 40h1v1h-1zM36 40h2v1h-2zM39 40h2v1h-2z"/></svg>`

// codeSVG draws a matrix in the markup of mygo/pair.QRSVG, for the codes that a test makes up.
func codeSVG(matrix [][]bool) string {
	size := strconv.Itoa(len(matrix))
	var out strings.Builder
	out.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ` + size + " " + size + `" shape-rendering="crispEdges" role="img">`)
	out.WriteString(`<rect width="` + size + `" height="` + size + `" fill="#fff"/><path fill="#000" d="`)
	for y, row := range matrix {
		for x := 0; x < len(row); x++ {
			if !row[x] {
				continue
			}
			end := x
			for end < len(row) && row[end] {
				end++
			}
			out.WriteString("M" + strconv.Itoa(x) + " " + strconv.Itoa(y) + "h" + strconv.Itoa(end-x) + "v1h-" + strconv.Itoa(end-x) + "z")
			x = end
		}
	}
	out.WriteString(`"/></svg>`)
	return out.String()
}

// madeUpCode is a matrix of n modules a side that passes for a code: the quiet zone is clear, and the finder patterns are at
// the three corners. What is between them is not data.
func madeUpCode(n int) [][]bool {
	matrix := make([][]bool, n)
	for y := range matrix {
		matrix[y] = make([]bool, n)
	}
	finder := func(left, top int) {
		for y := range 7 {
			for x := range 7 {
				matrix[top+y][left+x] = true
			}
		}
	}
	finder(quietModules, quietModules)
	finder(n-quietModules-7, quietModules)
	finder(quietModules, n-quietModules-7)
	return matrix
}

func TestCodeModulesReadsTheCodeOfTheComputer(t *testing.T) {
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	if len(matrix) != 45 {
		t.Fatalf("the code has %d modules a side, want 45", len(matrix))
	}
	// The path begins with M4 4h7v1h-7z: the top row of the first finder pattern, and the module after it is light.
	for x := 4; x < 11; x++ {
		if !matrix[4][x] {
			t.Errorf("module %d, 4 is light: it is in the finder pattern", x)
		}
	}
	if matrix[4][11] {
		t.Error("module 11, 4 is dark: it is the separator of the finder pattern")
	}
	dark := 0
	for _, row := range matrix {
		if len(row) != 45 {
			t.Fatalf("a row has %d modules, want 45", len(row))
		}
		for _, on := range row {
			if on {
				dark++
			}
		}
	}
	// A code that has data is about half dark.
	if dark < 45*45/4 || dark > 45*45*3/4 {
		t.Errorf("%d of %d modules are dark: that is not a QR code", dark, 45*45)
	}
}

func TestCodeModulesRoundTripsWhatItIsGiven(t *testing.T) {
	want := madeUpCode(37)
	// Some data in the middle, in runs of different lengths.
	for _, bar := range [][3]int{{14, 12, 3}, {16, 13, 1}, {14, 20, 9}, {20, 21, 2}} {
		for x := bar[0]; x < bar[0]+bar[2]; x++ {
			want[bar[1]][x] = true
		}
	}
	got, err := codeModules(codeSVG(want))
	if err != nil {
		t.Fatal(err)
	}
	for y := range want {
		for x := range want[y] {
			if got[y][x] != want[y][x] {
				t.Fatalf("module %d, %d is %v, want %v", x, y, got[y][x], want[y][x])
			}
		}
	}
}

func TestCodeModulesRefusesWhatTheComputerDoesNotDraw(t *testing.T) {
	good := codeSVG(madeUpCode(37))
	for _, tc := range []struct {
		name, svg, want string
	}{
		{"no viewBox", strings.Replace(good, `viewBox="0 0 37 37"`, "", 1), "no viewBox"},
		{"not square", strings.Replace(good, `viewBox="0 0 37 37"`, `viewBox="0 0 37 41"`, 1), "not square"},
		{"smaller than a QR code", strings.Replace(good, `viewBox="0 0 37 37"`, `viewBox="0 0 20 20"`, 1), "no QR code has"},
		{"larger than a QR code", strings.Replace(good, `viewBox="0 0 37 37"`, `viewBox="0 0 200 200"`, 1), "no QR code has"},
		{"no white ground", strings.Replace(good, `fill="#fff"`, `fill="#eee"`, 1), "no white ground"},
		{"no path", strings.Replace(good, "<path", "<g", 1), "no path"},
		{"modules that are not black", strings.Replace(good, `fill="#000"`, `fill="#00f"`, 1), "not black"},
		{"a path without data", strings.Replace(good, ` d="`, ` data="`, 1), "no data"},
		{"a command that is not a bar", strings.Replace(good, "M4 4h7v1h-7z", "M4 4L7 7z", 1), "not a list of bars"},
		{"a bar that goes back farther than it went", strings.Replace(good, "M4 4h7v1h-7z", "M4 4h7v1h-6z", 1), "not inside"},
		{"a bar that leaves the code", strings.Replace(good, "M4 4h7v1h-7z", "M34 4h7v1h-7z", 1), "not inside"},
		{"a bar below the code", strings.Replace(good, "M4 4h7v1h-7z", "M4 37h7v1h-7z", 1), "not inside"},
		{"a bar in the quiet zone", strings.Replace(good, "M4 4h7v1h-7z", "M0 4h7v1h-7z", 1), "quiet zone"},
		{"nothing but a quiet zone", codeSVG(func() [][]bool {
			m := madeUpCode(37)
			m[4][4] = false
			return m
		}()), "no finder pattern"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := codeModules(tc.svg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("codeModules: err = %v, want one that has %q", err, tc.want)
			}
		})
	}
}

// decoded is the picture of a PNG.
func decoded(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// grayAt is the gray of the picture at x, y, from 0 to 255; the picture is made of opaque grays alone.
func grayAt(t *testing.T, img image.Image, x, y int) uint8 {
	t.Helper()
	r, g, b, a := img.At(x, y).RGBA()
	if a != 0xffff || r != g || g != b {
		t.Fatalf("the pixel at %d, %d is not an opaque gray: %d %d %d %d", x, y, r, g, b, a)
	}
	return uint8(r >> 8) //nolint:gosec // RGBA gives 16 bits per channel, so the high byte fits
}

// measuredWindow is the part of the picture that the preview of the emulator of CI showed in the first run of --check-live-scan,
// where the picture had the code in its middle: 718 by 530 pixels, from the left edge and as high as the middle of the picture
// (the preview is 995 by 735 pixels on the screen, and a pixel of the picture is 1.385 of them). The tool measures the window, and
// does not know this one: the tests use it, and others, to check that the code is whole in whichever one it measures.
var measuredWindow = image.Rect(1, 214, 719, 744)

// darkBounds is the smallest rectangle that holds the dark pixels of a picture of the camera, and how many of them there are.
func darkBounds(t *testing.T, img image.Image) (image.Rectangle, int) {
	t.Helper()
	var bounds image.Rectangle
	count := 0
	for y := range cameraHeight {
		for x := range cameraWidth {
			if r, _, _, _ := img.At(x, y).RGBA(); r != 0 {
				continue
			}
			count++
			if bounds.Empty() {
				bounds = image.Rect(x, y, x+1, y+1)
			} else {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bounds, count
}

func TestCameraPictureInDrawsTheCodeInTheMiddleOfTheWindow(t *testing.T) {
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	data, module, at, err := cameraPictureIn(matrix, measuredWindow, 0.60)
	if err != nil {
		t.Fatal(err)
	}
	// 60% of the 530 pixels that the window is high are 318, which fit 45 modules of 7: 315 pixels, a little under 60%.
	if module != 7 {
		t.Fatalf("a module is %d pixels, want 7", module)
	}
	img := decoded(t, data)
	if size := img.Bounds().Size(); size.X != cameraWidth || size.Y != cameraHeight {
		t.Fatalf("the picture is %d by %d, want %d by %d", size.X, size.Y, cameraWidth, cameraHeight)
	}
	// The code, with its quiet zone, is 315 pixels wide in the middle of the window: 1 + (718-315)/2 from the left, 214 + (530-315)/2 from the top.
	left, top := 1+(718-315)/2, 214+(530-315)/2
	if want := image.Rect(left, top, left+315, top+315); at != want {
		t.Fatalf("the code is at %v, want %v", at, want)
	}
	for y := range matrix {
		for x, dark := range matrix[y] {
			want := uint8(0xff)
			if dark {
				want = 0
			}
			// The corners and the middle of the module.
			for _, p := range [][2]int{{0, 0}, {module - 1, 0}, {0, module - 1}, {module - 1, module - 1}, {module / 2, module / 2}} {
				if got := grayAt(t, img, left+x*module+p[0], top+y*module+p[1]); got != want {
					t.Fatalf("module %d, %d (dark: %v) has the pixel %d at %v, want %d", x, y, dark, got, p, want)
				}
			}
		}
	}
	// What is around the code is white, as far as the picture goes: the part of the picture that the window does not show too.
	for _, p := range [][2]int{{0, 0}, {cameraWidth - 1, 0}, {0, cameraHeight - 1}, {cameraWidth - 1, cameraHeight - 1}, {left - 1, top + 100}, {left + 315, top + 100}, {900, 480}} {
		if got := grayAt(t, img, p[0], p[1]); got != 0xff {
			t.Errorf("the pixel at %v is %d, want white", p, got)
		}
	}
}

// TestCameraPictureInKeepsTheCodeInTheWindowWhereverTheWindowIs is the reason of the window: the first run centred the code in the picture,
// and the window that the preview showed was not the middle of it. Wherever the window is, and whatever share of it the code takes,
// the dark modules are in it, with the quiet zone of the code between them and its edges.
func TestCameraPictureInKeepsTheCodeInTheWindowWhereverTheWindowIs(t *testing.T) {
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, window := range []image.Rectangle{
		measuredWindow,
		image.Rect(0, 0, 718, 538),
		image.Rect(281, 211, 999, 749),
		image.Rect(562, 422, 1280, 960),
		image.Rect(0, 0, cameraWidth, cameraHeight),
		image.Rect(300, 100, 900, 620),
		// A window that sticks out of the picture is cut to it.
		image.Rect(-200, 300, 700, 1200),
	} {
		for _, share := range []float64{0.45, 0.60, 0.80} {
			data, module, at, err := cameraPictureIn(matrix, window, share)
			if err != nil {
				t.Errorf("window %v, share %.2f: %v", window, share, err)
				continue
			}
			shown := window.Intersect(image.Rect(0, 0, cameraWidth, cameraHeight))
			if !at.In(shown) {
				t.Errorf("window %v, share %.2f: the code at %v is not in the window", window, share, at)
			}
			if side := at.Dx(); side > int(share*float64(min(shown.Dx(), shown.Dy()))) {
				t.Errorf("window %v, share %.2f: the code is %d pixels, more than the share of the window", window, share, side)
			}
			bounds, count := darkBounds(t, decoded(t, data))
			quiet := quietModules * module
			if count == 0 || !bounds.In(at.Inset(quiet)) {
				t.Errorf("window %v, share %.2f: the dark pixels %v (%d) are not in the code at %v without its quiet zone", window, share, bounds, count, at)
			}
			// It is in the middle, give or take a pixel of the whole numbers of modules.
			if dx, dy := (at.Min.X+at.Max.X)-(shown.Min.X+shown.Max.X), (at.Min.Y+at.Max.Y)-(shown.Min.Y+shown.Max.Y); dx < -1 || dx > 1 || dy < -1 || dy > 1 {
				t.Errorf("window %v, share %.2f: the code at %v is not in the middle of it", window, share, at)
			}
		}
	}
}

func TestCameraPictureInRefusesAWindowThatLeavesTooFewPixelsToAModule(t *testing.T) {
	// 60% of 120 is 72 pixels for 45 modules: a pixel each, where a camera at 640 by 480 would see half of one.
	_, _, _, err := cameraPictureIn(madeUpCode(45), image.Rect(0, 0, 160, 120), 0.60)
	if err == nil || !strings.Contains(err.Error(), "could not read") {
		t.Fatalf("cameraPictureIn of a window of 160 by 120: err = %v", err)
	}
	if _, _, _, err := cameraPictureIn(nil, measuredWindow, 0.60); err == nil {
		t.Fatal("cameraPictureIn of no modules did not fail")
	}
	// A window that is not in the picture at all has nothing to put the code in.
	if _, _, _, err := cameraPictureIn(madeUpCode(45), image.Rect(2000, 2000, 2500, 2500), 0.60); err == nil {
		t.Fatal("cameraPictureIn of a window outside the picture did not fail")
	}
}

func TestCameraPictureTiledHasWholeCodesInAnyWindowOfTwoCodes(t *testing.T) {
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	data, tiles, err := cameraPictureTiled(matrix, 5)
	if err != nil {
		t.Fatal(err)
	}
	// 45 modules of 5 pixels are 225: five of them across 1280 pixels, and four down 960.
	if len(tiles) != 20 {
		t.Fatalf("%d codes, want 5 by 4", len(tiles))
	}
	img := decoded(t, data)
	for i, tile := range tiles {
		if tile.Dx() != 225 || tile.Dy() != 225 || !tile.In(image.Rect(0, 0, cameraWidth, cameraHeight)) {
			t.Fatalf("code %d is at %v: not 225 pixels square in the picture", i, tile)
		}
		for j, other := range tiles[:i] {
			if tile.Overlaps(other) {
				t.Fatalf("codes %d and %d overlap: %v %v", j, i, other, tile)
			}
		}
		// Each is the code: its dark pixels are those of the matrix.
		for y := range matrix {
			for x, dark := range matrix[y] {
				want := uint8(0xff)
				if dark {
					want = 0
				}
				if got := grayAt(t, img, tile.Min.X+x*5+2, tile.Min.Y+y*5+2); got != want {
					t.Fatalf("code %d, module %d, %d (dark: %v) has the pixel %d", i, x, y, dark, got)
				}
			}
		}
	}
	// Any window that is as wide and as high as two codes has a whole one in it, wherever it is.
	for _, size := range []image.Point{{450, 450}, {718, 530}, {1280, 960}} {
		for top := 0; top+size.Y <= cameraHeight; top += 7 {
			for left := 0; left+size.X <= cameraWidth; left += 7 {
				window := image.Rectangle{Min: image.Pt(left, top), Max: image.Pt(left+size.X, top+size.Y)}
				whole := 0
				for _, tile := range tiles {
					if tile.In(window) {
						whole++
					}
				}
				if whole == 0 {
					t.Fatalf("the window %v has no whole code", window)
				}
			}
		}
	}
	// The window of the emulator of CI has four.
	whole := 0
	for _, tile := range tiles {
		if tile.In(measuredWindow) {
			whole++
		}
	}
	if whole != 4 {
		t.Errorf("%d whole codes in the window of the first run, want 4", whole)
	}
}

func TestCameraPictureTiledRefusesWhatDoesNotFit(t *testing.T) {
	matrix := madeUpCode(45)
	for _, module := range []int{3, 23, 100} {
		if _, _, err := cameraPictureTiled(matrix, module); err == nil {
			t.Errorf("cameraPictureTiled with a module of %d pixels did not fail", module)
		}
	}
	if _, _, err := cameraPictureTiled(nil, 5); err == nil {
		t.Error("cameraPictureTiled of no modules did not fail")
	}
}

func TestPutCameraPictureReplacesTheFileWhole(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "camera", "back.png")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("the picture of the start"), 0o600); err != nil {
		t.Fatal(err)
	}
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	data, _, _, err := cameraPictureIn(matrix, measuredWindow, 0.60)
	if err != nil {
		t.Fatal(err)
	}
	if err := putCameraPicture(path, data); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Errorf("the file holds %d bytes that are not the picture of %d bytes", len(got), len(data))
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
			t.Errorf("the file has the mode %v (%v), want 0644: the emulator is a process that reads it", info.Mode().Perm(), err)
		}
	}
	// A second picture takes the place of the first, and nothing else is left in the directory.
	if err := putCameraPicture(path, []byte("another")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "another" {
		t.Errorf("the file holds %q after the second picture", got)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the directory holds %d entries after the pictures, want the file alone", len(entries))
	}
}

func TestPutCameraPictureFailsWithoutItsDirectory(t *testing.T) {
	if err := putCameraPicture(filepath.Join(t.TempDir(), "missing", "back.png"), []byte("x")); err == nil {
		t.Fatal("putCameraPicture in a directory that is not there did not fail")
	}
}
