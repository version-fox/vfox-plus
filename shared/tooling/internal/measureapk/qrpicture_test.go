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
	return uint8(r >> 8)
}

func TestCameraPictureDrawsTheCodeInTheMiddleOfAFrame(t *testing.T) {
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	data, module, err := cameraPicture(matrix)
	if err != nil {
		t.Fatal(err)
	}
	// 576 pixels fit 45 modules of 12.
	if module != 12 {
		t.Fatalf("a module is %d pixels, want 12", module)
	}
	img := decoded(t, data)
	if size := img.Bounds().Size(); size.X != cameraWidth || size.Y != cameraHeight {
		t.Fatalf("the picture is %d by %d, want %d by %d", size.X, size.Y, cameraWidth, cameraHeight)
	}
	// The code takes 540 pixels, in the middle: 370 from the left, 210 from the top.
	left, top := (cameraWidth-540)/2, (cameraHeight-540)/2
	if left != 370 || top != 210 {
		t.Fatalf("the code is at %d, %d, want 370, 210", left, top)
	}
	for y := range matrix {
		for x, dark := range matrix[y] {
			want := uint8(0xff)
			if dark {
				want = 0
			}
			// The corners and the middle of the module.
			for _, at := range [][2]int{{0, 0}, {module - 1, 0}, {0, module - 1}, {module - 1, module - 1}, {module / 2, module / 2}} {
				if got := grayAt(t, img, left+x*module+at[0], top+y*module+at[1]); got != want {
					t.Fatalf("module %d, %d (dark: %v) has the pixel %d at %v, want %d", x, y, dark, got, at, want)
				}
			}
		}
	}
	// What is around the code is white, as far as the frame goes.
	for _, at := range [][2]int{{0, 0}, {cameraWidth - 1, 0}, {0, cameraHeight - 1}, {cameraWidth - 1, cameraHeight - 1}, {left - 1, top + 100}, {left + 540, top + 100}} {
		if got := grayAt(t, img, at[0], at[1]); got != 0xff {
			t.Errorf("the pixel at %v is %d, want white", at, got)
		}
	}
}

// TestCameraPictureStaysWholeWhenTheFrameIsCropped is the reason of the size of the code: the emulator crops the picture to
// the shape of the preview, and a code that the crop cuts into is not read.
func TestCameraPictureStaysWholeWhenTheFrameIsCropped(t *testing.T) {
	data, _, err := cameraPictureOf(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, data)
	// The rows and the columns that hold dark pixels.
	minX, minY, maxX, maxY := cameraWidth, cameraHeight, 0, 0
	for y := range cameraHeight {
		for x := range cameraWidth {
			if r, _, _, _ := img.At(x, y).RGBA(); r == 0 {
				minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
			}
		}
	}
	// The quiet zone is part of the code, so the dark modules are four modules inside the 540 pixels.
	for _, crop := range []struct {
		name          string
		width, height int
	}{{"4:3", 4, 3}, {"16:9", 16, 9}, {"1:1", 1, 1}, {"3:4 (a portrait)", 3, 4}} {
		// The largest frame of that shape that fits in the picture, in its middle ("cover" shows the frame that fits the other way).
		w, h := cameraWidth, cameraWidth*crop.height/crop.width
		if h > cameraHeight {
			w, h = cameraHeight*crop.width/crop.height, cameraHeight
		}
		left, top := (cameraWidth-w)/2, (cameraHeight-h)/2
		if minX < left || maxX >= left+w || minY < top || maxY >= top+h {
			t.Errorf("the crop %s (%d by %d at %d, %d) cuts the code, which is from %d, %d to %d, %d", crop.name, w, h, left, top, minX, minY, maxX, maxY)
		}
	}
}

func TestCameraPictureRefusesACodeThatHasTooFewPixels(t *testing.T) {
	// 576 / 97 is 5 pixels a module: a camera at 640 by 480 would see two and a half.
	_, _, err := cameraPicture(madeUpCode(97))
	if err == nil || !strings.Contains(err.Error(), "could not read") {
		t.Fatalf("cameraPicture of a code of 97 modules: err = %v", err)
	}
	if _, _, err := cameraPicture(nil); err == nil {
		t.Fatal("cameraPicture of no modules did not fail")
	}
}

func TestCameraPictureOfRefusesABadCode(t *testing.T) {
	if _, _, err := cameraPictureOf("<svg/>"); err == nil || !strings.Contains(err.Error(), "viewBox") {
		t.Fatalf("cameraPictureOf a code that has no viewBox: err = %v", err)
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
	data, _, err := cameraPictureOf(computerCode)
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
