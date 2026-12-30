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

// This file checks, as the first part of --check-live-scan, that the app reads the pairing code of a photo that it takes, which
// is the reading of the system (camera.ReadCodes of mygo: ZXing on Android) and not the live one, on an emulator, the one place
// where CI has that reader. The camera shows the code light on dark: the live reading of the frames, which tries neither
// inverted codes nor hard, passes it by, and the reading of a photo does not. So the dialog of the trust that opens after the
// tap on Take the photo is the work of the reading of the photo alone. The code is over the whole picture, as many times as
// fit, as the photo may show another part of it than the preview does. The dialog is closed again without pairing.

package measureapk

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// photoSettle is what the preview is given before the photo is taken: the camera has to be bound and to give frames.
const photoSettle = 3 * time.Second

// shootLabel is the button over the preview that takes the photo of the code.
var shootLabel = regexp.MustCompile(`^(Take the photo|拍摄)$`)

// invertedCameraPicture is the picture of cameraPictureTiled with its colours turned over: light codes on a dark ground.
func invertedCameraPicture(matrix [][]bool) ([]byte, error) {
	data, _, err := cameraPictureTiled(matrix, scanTileModule)
	if err != nil {
		return nil, err
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	picture := image.NewRGBA(decoded.Bounds())
	draw.Draw(picture, picture.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	for i := 0; i < len(picture.Pix); i += 4 {
		for j := range 3 {
			picture.Pix[i+j] = 0xff - picture.Pix[i+j]
		}
	}
	return encodeCameraPicture(picture)
}

// checkPhotoRead has the app take a photo of a code that its live reading does not read, and fails unless the dialog of the trust
// opens with the address of the code. It leaves the pairing page with the camera off and no dialog. Like the live scan, it is
// given a new code up to scanTries times where the app reads nothing.
func (s *session) checkPhotoRead(c config, pkg string, links *pairingLinks) (err error) {
	var report strings.Builder
	defer func() {
		if err != nil {
			s.keepCameraEvidence(c.shots, report.String())
			err = fmt.Errorf("live scan: photo: %w", err)
		}
	}()
	if err := s.prepareCamera(c, pkg); err != nil {
		return err
	}
	s.scanNote(&report, "live scan: START: first the app has to read, from a photo that it takes, a code that its live reading does not read")
	for try := 1; ; try++ {
		err = s.photoReadOnce(c, links, try, &report)
		var retry scanRetry
		if err == nil || !errors.As(err, &retry) {
			return err
		}
		if try == scanTries {
			return fmt.Errorf("the app read no code of a photo in %d tries, the last: %w", scanTries, retry.error)
		}
		s.scanNote(&report, "live scan: photo: try %d of %d failed: %v: trying again with a new code", try, scanTries, retry.error)
		s.sleep(retryPause)
	}
}

// photoReadOnce is one try of checkPhotoRead.
func (s *session) photoReadOnce(c config, links *pairingLinks, try int, report *strings.Builder) error {
	name := fmt.Sprintf("photo-read-%d", try)
	if err := s.cameraOff(c); err != nil {
		return err
	}
	link, svg, err := links.nextCode()
	if err != nil {
		return err
	}
	address, ok := hostPort(link)
	if !ok {
		return errors.New("the link of the computer names no host and port")
	}
	matrix, err := codeModules(svg)
	if err != nil {
		return err
	}
	data, err := invertedCameraPicture(matrix)
	if err != nil {
		return err
	}
	// The picture is put in place with the camera off: the emulator reads the file when the camera opens.
	if err := putCameraPicture(c.checkLiveScan, data); err != nil {
		return err
	}
	if c.shots != "" {
		_ = writeFile(filepath.Join(c.shots, name+"-picture.png"), string(data))
	}
	s.scanNote(report, "live scan: photo: try %d of %d: the camera shows the code of %s light on dark, which the live reading does not read; tapping Photo, then Take the photo", try, scanTries, address)
	if _, err := s.tapOnPage(photoLabel, "button that opens the camera"); err != nil {
		return err
	}
	if err := s.awaitPreview(c, name); err != nil {
		return err
	}
	s.sleep(photoSettle)
	if _, err := s.tapOnPage(shootLabel, "button that takes the photo"); err != nil {
		return err
	}
	shot, err := s.awaitScan(c, scanTry{name: name, report: report}, scanTimeout)
	if err != nil {
		return err
	}
	if _, err := trustDialogShows(shot, address); err != nil {
		s.keepDump(c.shots, name+"-dialog", shot)
		return fmt.Errorf("the dialog that the photo opened is not as it should be: %w", err)
	}
	s.scanNote(report, "live scan: photo: the app read the code of the photo and asks whether to trust %s", address)
	return s.cameraOff(c)
}

// awaitPreview waits for the preview of the camera to say where to point it, answering the dialog of the system that asks for
// the camera. A dialog of the trust here is a live reading that read the code that it was not to read, which leaves the photo
// unchecked.
func (s *session) awaitPreview(c config, name string) error {
	deadline := s.now().Add(scanTimeout)
	var last screen
	for {
		if shot, err := s.dump(); err == nil {
			last = shot
			switch scanScreen(shot) {
			case scanAiming:
				return nil
			case scanAsking:
				if err := s.allowCamera(shot); err != nil {
					return err
				}
			case scanTrust, scanProbing, scanUnreachable:
				return errors.New("the live reading read the code that is light on dark, so the photo is not checked: show the camera a code that only the reading of a photo reads")
			case scanDenied, scanNoCamera:
				s.keepDump(c.shots, name+"-no-camera", shot)
				return fmt.Errorf("the app has no camera to use: the screen is %s (the emulator is to be started with -camera-back imagefile:FILE)", scanScreen(shot))
			}
		}
		if !s.now().Before(deadline) {
			s.keepDump(c.shots, name+"-no-preview", last)
			return scanRetry{fmt.Errorf("no preview of the camera within %s: the screen has %s", scanTimeout, labelsOf(last.elements))}
		}
		s.sleep(pollInterval)
	}
}
