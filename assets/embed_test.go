// SPDX-License-Identifier: GPL-2.0-only

package assets

import (
	"bytes"
	"image/png"
	"testing"
)

func TestTheTrayIconIsAPNGOf64Pixels(t *testing.T) {
	tests := []struct {
		name          string
		data          []byte
		width, height int
	}{
		{"the icon of the tray", TrayIcon(), 64, 64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, err := png.Decode(bytes.NewReader(tt.data))
			if err != nil {
				t.Fatalf("the image does not decode: %v", err)
			}
			if b := img.Bounds(); b.Dx() != tt.width || b.Dy() != tt.height {
				t.Errorf("the image is %dx%d, want %dx%d", b.Dx(), b.Dy(), tt.width, tt.height)
			}
			// The logo is not an empty picture: some pixel of it is drawn.
			drawn := false
			for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y && !drawn; y++ {
				for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
					if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
						drawn = true
						break
					}
				}
			}
			if !drawn {
				t.Error("the image is empty")
			}
		})
	}
}

func TestTheTrayIconIsACopy(t *testing.T) {
	first := TrayIcon()
	first[0] ^= 0xFF
	if second := TrayIcon(); second[0] == first[0] {
		t.Error("a change of the returned bytes changed the icon")
	}
}
