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
// The emulator reads the file of the picture as its back camera (-camera-back imagefile:FILE) and fits it to the frames that the
// app asks for, which it crops to the shape of the preview: a bare square code is clipped there (the blogs that describe the
// option put the code on a canvas as wide as a frame). The code is therefore drawn in the middle of a frame of 4:3, as high as
// 60 % of it, which stays whole when the frame is cropped to 16:9, to the square or to what is between.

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
	// cameraWidth and cameraHeight are the size of the picture, a frame of 4:3 as the emulator's cameras give.
	cameraWidth, cameraHeight = 1280, 960
	// cameraCodeSide is how many pixels the code, with its quiet zone, takes of the height of the picture at most: 60 %.
	cameraCodeSide = 576
	// cameraMinModule is the fewest pixels of the picture that a module has: a camera that reads at 640 by 480 sees it half as
	// wide, and a decoder wants three pixels of a module or more.
	cameraMinModule = 6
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

// cameraPicture draws the modules in the middle of a white picture of cameraWidth by cameraHeight, as a PNG. A module is a
// whole number of pixels, the most that fit in cameraCodeSide; it fails where that is fewer than cameraMinModule.
func cameraPicture(matrix [][]bool) (data []byte, module int, err error) {
	n := len(matrix)
	if n == 0 {
		return nil, 0, errors.New("the code has no modules")
	}
	module = cameraCodeSide / n
	if module < cameraMinModule {
		return nil, 0, fmt.Errorf("the code has %d modules a side, which are %d pixels each in %d: a camera could not read them (at least %d)",
			n, module, cameraCodeSide, cameraMinModule)
	}
	side := module * n
	left, top := (cameraWidth-side)/2, (cameraHeight-side)/2
	picture := image.NewRGBA(image.Rect(0, 0, cameraWidth, cameraHeight))
	for i := range picture.Pix {
		picture.Pix[i] = 0xff
	}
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
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		return nil, 0, err
	}
	return out.Bytes(), module, nil
}

// cameraPictureOf is the picture of a code, from its svg, with how many pixels a module of it has.
func cameraPictureOf(svg string) (data []byte, module int, err error) {
	matrix, err := codeModules(svg)
	if err != nil {
		return nil, 0, err
	}
	return cameraPicture(matrix)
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
