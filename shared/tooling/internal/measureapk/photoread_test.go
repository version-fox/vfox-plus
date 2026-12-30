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
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// photoRead runs checkPhotoRead on the scene, after tune.
func photoRead(t *testing.T, sc *scanScene) (*fakeDevice, string, error) {
	t.Helper()
	sc.m.screens["trust"] = sc.dialog
	var output strings.Builder
	d := &fakeDevice{machine: sc.m, fails: map[string]bool{}}
	s := d.session()
	s.log = &output
	codes := 0
	links := &pairingLinks{code: func() (string, string, error) {
		codes++
		return fmt.Sprintf("https://10.0.2.2:8369/auth/connect/tok%d", codes), computerCode, nil
	}}
	err := s.checkPhotoRead(config{shots: filepath.Join(t.TempDir(), "shots"), checkLiveScan: sc.file}, "dev.vfox.vfoxplus", links)
	return d, output.String(), err
}

func TestCheckPhotoReadTakesAPhotoOfAnInvertedCodeAndLeavesTheDialog(t *testing.T) {
	sc := newScanScene(t)
	d, output, err := photoRead(t, sc)
	if err != nil {
		t.Fatalf("checkPhotoRead = %v\n%s", err, output)
	}
	if want := []string{photoTap, shootTap, cancelTap}; !slices.Equal(d.taps, want) {
		t.Errorf("taps = %v, want %v", d.taps, want)
	}
	if len(sc.pictures) != 1 || !darkGround(decoded(t, sc.pictures[0])) {
		t.Errorf("the camera was not given one picture that is light on dark: %d", len(sc.pictures))
	}
}

func TestCheckPhotoReadFailsWhereThePhotoOpensNoDialog(t *testing.T) {
	sc := newScanScene(t)
	delete(sc.m.next["camera"], shootTap)
	_, output, err := photoRead(t, sc)
	if err == nil || !strings.Contains(err.Error(), "read no code of a photo in 3 tries") {
		t.Fatalf("checkPhotoRead = %v, want the photo that reads nothing\n%s", err, output)
	}
}

func TestCheckPhotoReadFailsWhereTheLiveReadingReadsTheCode(t *testing.T) {
	sc := newScanScene(t)
	sc.photoTo = "trust"
	_, output, err := photoRead(t, sc)
	if err == nil || !strings.Contains(err.Error(), "the live reading read the code") {
		t.Fatalf("checkPhotoRead = %v, want the live reading that reads the inverted code\n%s", err, output)
	}
}
