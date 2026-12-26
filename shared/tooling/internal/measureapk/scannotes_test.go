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
	"path/filepath"
	"strings"
	"testing"
)

// TestAScanThatPassedKeepsTheWindowThatWasMeasuredAndWhereTheCameraReadTheCode is the run of CI that passed and left nothing to
// compare with: live-scan-camera.txt was written for a scan that failed alone. It now says, for a scan that passed too, what the
// calibration measured of the window that the preview shows, and where in the picture the code was that the camera read.
func TestAScanThatPassedKeepsTheWindowThatWasMeasuredAndWhereTheCameraReadTheCode(t *testing.T) {
	sc := newScanScene(t)
	r := sc.run(t, nil)
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	r.has(t, "live-scan-camera.txt")
	notes := readText(t, filepath.Join(r.shots, "live-scan-camera.txt"))
	for _, want := range []string{
		scanNotesHeader,
		"live scan: try 1 of 3: calibration: the preview, ",
		"live scan: try 1 of 3: the camera read the code that was put at x ",
		"of the picture (",
		"pixels a module), in the middle of the window x ",
		"that the calibration measured: the preview, ",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("live-scan-camera.txt has no %q:\n%s", want, notes)
		}
	}
	// The window is said twice, by the calibration and next to the code that was read, with the same numbers: the file is for comparing the
	// window with the place that worked, from one run to the next.
	if got := strings.Count(notes, "shows x from "); got != 2 {
		t.Errorf("live-scan-camera.txt says what the window shows %d times, want 2 (the calibration, and the line of the code that was read):\n%s", got, notes)
	}
	// What a failure leaves of the camera is not there: the device was not asked about its cameras.
	if strings.Contains(notes, "dumpsys") {
		t.Errorf("live-scan-camera.txt of a scan that passed has the report of the cameras of the device:\n%s", notes)
	}
}

// TestAScanThatPassedOnItsSecondTryKeepsBothTries is the first try that read nothing and the second that did: both are in the notes, and
// the line of the code that was read is the one of the second, which has no window to measure.
func TestAScanThatPassedOnItsSecondTryKeepsBothTries(t *testing.T) {
	sc := newScanScene(t, false, true)
	r := sc.run(t, nil)
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	notes := readText(t, filepath.Join(r.shots, "live-scan-camera.txt"))
	for _, want := range []string{
		"live scan: try 1 of 3 failed: no dialog of the trust within 45s",
		"live scan: try 2 of 3: the camera read a picture of 1280 by 960 pixels with the code 20 times over it, 5 pixels a module, which needs no window",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("live-scan-camera.txt has no %q:\n%s", want, notes)
		}
	}
	if strings.Contains(notes, "try 1 of 3: the camera read") {
		t.Errorf("live-scan-camera.txt says that the camera read the code of the first try, which it did not:\n%s", notes)
	}
}

// TestAScanThatFailsStillKeepsWhatExplainsTheCamera is the notes of a scan that failed: the tries first, and what the device says of its
// cameras after them, as before.
func TestAScanThatFailsStillKeepsWhatExplainsTheCamera(t *testing.T) {
	sc := newScanScene(t, false, false, false)
	r := sc.run(t, nil)
	if r.err == nil {
		t.Fatalf("pairByScan paired where the camera read nothing\n%s", r.output)
	}
	notes := readText(t, filepath.Join(r.shots, "live-scan-camera.txt"))
	if !strings.HasPrefix(notes, scanNotesHeader+"\n") {
		t.Errorf("live-scan-camera.txt does not begin with the notes of the tries:\n%s", notes)
	}
	if strings.Contains(notes, "the camera read the code") {
		t.Errorf("live-scan-camera.txt says that the camera read a code where it read none:\n%s", notes)
	}
}
