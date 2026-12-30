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

package pairing_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"testing"

	"github.com/egoist/mygo/plugins/camera"

	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
)

// reader is a reader of codes that finds texts, or fails with err.
func reader(err error, texts ...string) pairing.ReadCodes {
	return func(context.Context, []byte) ([]string, error) { return texts, err }
}

func TestReadPicturePicksThePairingLinkAmongTheCodes(t *testing.T) {
	link := "https://192.168.1.10:8369/auth/connect/" + sampleToken
	other := "https://example.com/menu"
	for name, tc := range map[string]struct {
		texts []string
		want  string
	}{
		"one link":              {[]string{link}, link},
		"a link among others":   {[]string{other, link, "text"}, link},
		"the first of two":      {[]string{link, "https://10.0.0.1/auth/connect/x"}, link},
		"no link: the first":    {[]string{other, "text"}, other},
		"a code that is no URL": {[]string{"text"}, "text"},
	} {
		got, err := pairing.ReadPicture(t.Context(), nil, reader(nil, tc.texts...))
		if err != nil || got != tc.want {
			t.Errorf("%s: ReadPicture = %q, %v; want %q", name, got, err, tc.want)
		}
	}
}

func TestReadPictureSaysWhyThereIsNoCode(t *testing.T) {
	encode := func(width, height int) []byte {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	for name, tc := range map[string]struct {
		data []byte
		read pairing.ReadCodes
		want error
	}{
		"no code":             {encode(64, 64), reader(nil), pairing.ErrNoQRCode},
		"not a picture":       {[]byte("text"), reader(camera.ErrBadImage), pairing.ErrNotPicture},
		"a broken picture":    {encode(64, 64)[:40], reader(camera.ErrBadImage), pairing.ErrNotPicture},
		"too large":           {encode(33000, 1), reader(camera.ErrBadImage), pairing.ErrPictureTooLarge},
		"large and damaged":   {encode(5000, 4000), reader(camera.ErrBadImage), pairing.ErrNotPicture},
		"large interlaced":    {interlaced(encode(5000, 4000)), reader(camera.ErrBadImage), pairing.ErrPictureTooLarge},
		"a reader that fails": {nil, reader(errors.ErrUnsupported), pairing.ErrNoQRCode},
	} {
		if text, err := pairing.ReadPicture(t.Context(), tc.data, tc.read); !errors.Is(err, tc.want) || text != "" {
			t.Errorf("%s: ReadPicture = %q, %v; want %v", name, text, err, tc.want)
		}
	}
}

// interlaced marks the PNG in data as interlaced, with the checksum of its header.
func interlaced(data []byte) []byte {
	data[28] = 1
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}
