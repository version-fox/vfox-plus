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

package pairing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // registers the JPEG decoder of image.DecodeConfig
	_ "image/png"  // registers the PNG decoder of image.DecodeConfig

	"github.com/egoist/mygo/plugins/camera"
)

var (
	// ErrNoQRCode reports a picture that reads fine but holds no QR code that can
	// be read.
	ErrNoQRCode = errors.New("no QR code found in the picture")
	// ErrNotPicture reports data that the system does not read as a picture.
	ErrNotPicture = errors.New("the file is not a picture that the system reads")
	// ErrPictureTooLarge reports a picture that is past what the system reads.
	ErrPictureTooLarge = errors.New("the picture is too large to read; choose a smaller one")
)

// The bounds of the pictures that the system reads (camera.ReadCodes): a side of
// at most sidePixels and at most allPixels pixels, which it decodes smaller where
// they are many; an interlaced PNG, which it cannot, of at most wholePixels.
const (
	sidePixels  = 32768
	allPixels   = 256 << 20
	wholePixels = 16 << 20
)

// pastBounds reports whether data is a PNG or JPEG past what the system reads.
func pastBounds(data []byte) bool {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return false
	}
	pixels := int64(config.Width) * int64(config.Height)
	// The last byte of the header of a PNG, the 29th of the file, says whether it is interlaced.
	interlaced := format == "png" && len(data) > 28 && data[28] != 0
	return max(config.Width, config.Height) > sidePixels || pixels > allPixels || interlaced && pixels > wholePixels
}

// ReadCodes reads the texts of the QR codes of a picture, each once: none, and no
// error, where it holds no code, and an error that wraps camera.ErrBadImage where
// the picture cannot be read.
type ReadCodes func(ctx context.Context, data []byte) ([]string, error)

// SystemReadCodes reads with the system's reader (camera.ReadCodes), which an
// Android or an Apple system has and others report as errors.ErrUnsupported.
func SystemReadCodes(ctx context.Context, data []byte) ([]string, error) {
	codes, err := camera.ReadCodes(ctx, data)
	if err != nil {
		return nil, err
	}
	texts := make([]string, len(codes))
	for i, code := range codes {
		texts[i] = code.Text
	}
	return texts, nil
}

// ReadPicture returns the text of the QR code of the picture in data that read
// finds: the first that is a pairing link (ParseLink), where the picture holds
// several codes, else the first, which the caller says why it is no link. A
// picture that cannot be read is ErrNotPicture, or ErrPictureTooLarge where it is
// a PNG or JPEG past the bounds of the system; a picture with no readable code
// is ErrNoQRCode.
func ReadPicture(ctx context.Context, data []byte, read ReadCodes) (string, error) {
	texts, err := read(ctx, data)
	switch {
	case errors.Is(err, camera.ErrBadImage):
		if pastBounds(data) {
			return "", fmt.Errorf("%w: %w", ErrPictureTooLarge, err)
		}
		return "", fmt.Errorf("%w: %w", ErrNotPicture, err)
	case err != nil:
		return "", fmt.Errorf("%w: %w", ErrNoQRCode, err)
	case len(texts) == 0:
		return "", ErrNoQRCode
	}
	for _, text := range texts {
		if _, err := ParseLink(text); err == nil {
			return text, nil
		}
	}
	return texts[0], nil
}
