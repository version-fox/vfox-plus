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

// The picture that the camera of the emulator shows with --check-live-scan: the pairing code of the computer, as the
// computer draws it, on a white ground of the shape of a camera frame.
//
// The code is not made again here. The computer gives it with the link (POST /api/web/pairing answers {url, svg}, and the
// web interface draws the svg), so the picture is of the very code that a person scans from the screen of the computer, and
// of the same link that the dialog of the trust must then show. The svg is the one of mygo/pair.QRSVG: a viewBox of N by N
// modules, N with the quiet zone of four modules that a scanner needs, a white rect, and one path of a bar for each run of dark
// modules (M<x> <y>h<w>v1h-<w>z). This reads exactly that, with the standard library alone, and fails with a message of what it
// found where the markup is not that: a picture made from a code that was misread would only make the camera read nothing.
//
// The emulator reads the file of the picture as its back camera (-camera-back imagefile:FILE), and its preview does not show the
// picture whole: it shows a window of it, zoomed in, which calibration.go measures. A code that is in the middle of the picture is
// cut by the window (it was, on the emulator of CI: the code was clipped at the right edge of the preview, and nothing read it). The
// code is therefore drawn in the middle of the window, with a share of it that leaves room on each side; or, where the window is not
// known, drawn again and again over the whole picture, as many times as fit, so that some of them are whole in any window that is
// twice as wide and as high as one of them (the live reading of the app finds every code of a frame, not only the first).

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

const (
	// cameraWidth and cameraHeight are the size of the picture, a frame of 4:3 as the emulator's cameras give. The picture of the
	// calibration and the pictures of the codes have the same size, which is the one of the stream that the app asks for: the window
	// that the preview shows may depend on it.
	cameraWidth, cameraHeight = 1280, 960
	// cameraMinModule is the fewest pixels of the picture that a module has: the live reading is given the frames at 640 by 480, which
	// show about as much of the picture as the window does, and a decoder wants three pixels of a module or more.
	cameraMinModule = 4
	// quietModules is the quiet zone that the computer draws around the code, in modules.
	quietModules = 4
	// The least and the most modules of a side that a QR code has, with the quiet zone: version 1 is 21, version 40 is 177.
	minCodeModules = 21 + 2*quietModules
	maxCodeModules = 177 + 2*quietModules
)

var (
	codeViewBox = regexp.MustCompile(`viewBox="0 0 (\d+) (\d+)"`)
	// codeGround is the white rect that the code is drawn on, and codePath the tag of the path of its dark modules.
	codeGround = regexp.MustCompile(`<rect\b[^>]*\bfill="#fff"[^>]*>`)
	codePath   = regexp.MustCompile(`<path\b([^>]*)>`)
	// codeBar is one bar of the path: it starts at x, y, is w modules long, one high, and goes back.
	codeBar = regexp.MustCompile(`^M(\d+) (\d+)h(\d+)v1h-(\d+)z`)
)

// attribute returns the value of the attribute name in the attributes of a tag, "" for none.
func attribute(attributes, name string) string {
	match := regexp.MustCompile(`\b` + name + `="([^"]*)"`).FindStringSubmatch(attributes)
	if match == nil {
		return ""
	}
	return match[1]
}

// codeModules reads the modules of the code from its svg, by row, true for a dark one, with the quiet zone. It fails where the
// svg is not the one that the computer draws, or the code is not one: no finder patterns, or dark modules in the quiet zone.
func codeModules(svg string) ([][]bool, error) {
	box := codeViewBox.FindStringSubmatch(svg)
	if box == nil {
		return nil, errors.New(`the code has no viewBox="0 0 N N"`)
	}
	if box[1] != box[2] {
		return nil, fmt.Errorf("the code is not square: its viewBox is %s by %s", box[1], box[2])
	}
	n, err := strconv.Atoi(box[1])
	if err != nil || n < minCodeModules || n > maxCodeModules {
		return nil, fmt.Errorf("the code has %s modules a side, which no QR code has with its quiet zone (%d to %d)", box[1], minCodeModules, maxCodeModules)
	}
	if !codeGround.MatchString(svg) {
		return nil, errors.New(`the code has no white ground (<rect fill="#fff">): dark modules on a ground that is not white are not read as they are drawn`)
	}
	tag := codePath.FindStringSubmatch(svg)
	if tag == nil {
		return nil, errors.New("the code has no path of dark modules")
	}
	if fill := attribute(tag[1], "fill"); fill != "#000" {
		return nil, fmt.Errorf(`the modules of the code are not black (fill="%s")`, fill)
	}
	path := attribute(tag[1], "d")
	if path == "" {
		return nil, errors.New("the path of the code has no data")
	}
	matrix := make([][]bool, n)
	for y := range matrix {
		matrix[y] = make([]bool, n)
	}
	for rest, offset := path, 0; rest != ""; {
		bar := codeBar.FindStringSubmatch(rest)
		if bar == nil {
			return nil, fmt.Errorf("the path of the code is not a list of bars M<x> <y>h<w>v1h-<w>z: at %d it has %.24q", offset, rest)
		}
		x, _ := strconv.Atoi(bar[1])
		y, _ := strconv.Atoi(bar[2])
		w, _ := strconv.Atoi(bar[3])
		back, _ := strconv.Atoi(bar[4])
		if w != back || w < 1 || x+w > n || y >= n {
			return nil, fmt.Errorf("the bar %q of the code is not inside its %d by %d modules", bar[0], n, n)
		}
		for i := x; i < x+w; i++ {
			matrix[y][i] = true
		}
		rest, offset = rest[len(bar[0]):], offset+len(bar[0])
	}
	// What a scanner needs, which a code that was read wrong lacks: the quiet zone, and the finder patterns at the three corners.
	for y := range matrix {
		for x := range matrix[y] {
			if matrix[y][x] && (x < quietModules || y < quietModules || x >= n-quietModules || y >= n-quietModules) {
				return nil, fmt.Errorf("the code has a dark module at %d, %d, in its quiet zone of %d modules", x, y, quietModules)
			}
		}
	}
	for _, corner := range [][2]int{{quietModules, quietModules}, {n - quietModules - 1, quietModules}, {quietModules, n - quietModules - 1}} {
		if !matrix[corner[1]][corner[0]] {
			return nil, fmt.Errorf("the code has no finder pattern at the corner %d, %d: it is not a QR code", corner[0], corner[1])
		}
	}
	return matrix, nil
}

// whiteCameraPicture is a white picture of cameraWidth by cameraHeight.
func whiteCameraPicture() *image.RGBA {
	picture := image.NewRGBA(image.Rect(0, 0, cameraWidth, cameraHeight))
	for i := range picture.Pix {
		picture.Pix[i] = 0xff
	}
	return picture
}

// drawCode draws the dark modules of the code, module pixels each, with the top left corner of the code (of its quiet zone) at left, top.
func drawCode(picture *image.RGBA, matrix [][]bool, module, left, top int) {
	dark := color.RGBA{A: 0xff}
	for y, row := range matrix {
		for x, on := range row {
			if !on {
				continue
			}
			for dy := range module {
				for dx := range module {
					picture.SetRGBA(left+x*module+dx, top+y*module+dy, dark)
				}
			}
		}
	}
}

// encodeCameraPicture is the picture as a PNG.
func encodeCameraPicture(picture image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// cameraPictureIn draws the modules in the middle of window, a part of a white picture of cameraWidth by cameraHeight, as a PNG. The
// code, with its quiet zone, takes at most share of the shorter side of the window, in whole pixels of a module, the most that fit:
// there is room for the code to be a little off its place, and for the quiet zone to be seen on each side. It returns the module, and
// the rectangle that the code and its quiet zone are in. It fails where a module is fewer than cameraMinModule pixels.
func cameraPictureIn(matrix [][]bool, window image.Rectangle, share float64) (data []byte, module int, at image.Rectangle, err error) {
	n := len(matrix)
	if n == 0 {
		return nil, 0, image.Rectangle{}, errors.New("the code has no modules")
	}
	window = window.Intersect(image.Rect(0, 0, cameraWidth, cameraHeight))
	room := int(share * float64(min(window.Dx(), window.Dy())))
	module = room / n
	if module < cameraMinModule {
		return nil, 0, image.Rectangle{}, fmt.Errorf("the code has %d modules a side, which are %d pixels each in the %d that %.0f%% of a window of %d by %d pixels is: a camera could not read them (at least %d)",
			n, module, room, 100*share, window.Dx(), window.Dy(), cameraMinModule)
	}
	side := module * n
	left, top := window.Min.X+(window.Dx()-side)/2, window.Min.Y+(window.Dy()-side)/2
	at = image.Rect(left, top, left+side, top+side)
	picture := whiteCameraPicture()
	drawCode(picture, matrix, module, left, top)
	data, err = encodeCameraPicture(picture)
	return data, module, at, err
}

// cameraPictureTiled draws the code as many times as fit in a white picture of cameraWidth by cameraHeight, each with its quiet zone next
// to that of the next, module pixels to a module, in rows and columns that are in the middle of the picture. It returns the picture as a
// PNG, and the rectangle of each code with its quiet zone. It fails where fewer than a row and a column of them fit.
func cameraPictureTiled(matrix [][]bool, module int) (data []byte, tiles []image.Rectangle, err error) {
	n := len(matrix)
	if n == 0 {
		return nil, nil, errors.New("the code has no modules")
	}
	if module < cameraMinModule {
		return nil, nil, fmt.Errorf("a module of %d pixels is fewer than the %d that a camera could read", module, cameraMinModule)
	}
	side := module * n
	columns, rows := cameraWidth/side, cameraHeight/side
	if columns < 1 || rows < 1 {
		return nil, nil, fmt.Errorf("a code of %d modules of %d pixels is %d pixels wide, which does not fit a picture of %d by %d", n, module, side, cameraWidth, cameraHeight)
	}
	left0, top0 := (cameraWidth-columns*side)/2, (cameraHeight-rows*side)/2
	picture := whiteCameraPicture()
	for row := range rows {
		for column := range columns {
			left, top := left0+column*side, top0+row*side
			drawCode(picture, matrix, module, left, top)
			tiles = append(tiles, image.Rect(left, top, left+side, top+side))
		}
	}
	data, err = encodeCameraPicture(picture)
	return data, tiles, err
}

// putCameraPicture makes data the file that the emulator reads as its camera: it is written beside it and moved over it, so that
// the camera never reads half of a picture, and no camera that is open keeps the old file under its new name.
func putCameraPicture(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".camera-*.png")
	if err != nil {
		return err
	}
	name := file.Name()
	_, err = file.Write(data)
	if closed := file.Close(); err == nil {
		err = closed
	}
	if err == nil {
		// The emulator is a process of the same user, and a temporary file is made for its maker alone.
		err = os.Chmod(name, 0o644)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
