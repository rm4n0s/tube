// SPDX-License-Identifier: GPL-2.0-only

package assets

import (
	"bytes"
	"encoding/xml"
	"image/png"
	"io"
	"strings"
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

// The badge is an SVG 1.1 drawing of 64 by 64 whose ids cannot meet the ids of an icon that it is
// put on, and it refers to nothing outside itself (docs/SPEC.md §21.5).
func TestTheBadgeIsASmallSVGOfItsOwn(t *testing.T) {
	dec := xml.NewDecoder(bytes.NewReader(Badge()))
	elements, ids := 0, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("the badge is not well-formed XML: %v", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		elements++
		if start.Name.Space != "http://www.w3.org/2000/svg" {
			t.Errorf("<%s> is not an element of SVG", start.Name.Local)
		}
		switch start.Name.Local {
		case "script", "foreignObject", "use", "image", "style", "a":
			t.Errorf("the badge has a <%s>", start.Name.Local)
		}
		attrs := map[string]string{}
		for _, a := range start.Attr {
			attrs[a.Name.Local] = a.Value
			if a.Name.Local == "href" || strings.HasPrefix(a.Name.Local, "on") {
				t.Errorf("<%s> has the attribute %s", start.Name.Local, a.Name.Local)
			}
			if strings.Contains(a.Value, "url(") && !strings.Contains(a.Value, "url(#tube-badge-") {
				t.Errorf("<%s> refers to %s", start.Name.Local, a.Value)
			}
		}
		if id, ok := attrs["id"]; ok {
			ids++
			if !strings.HasPrefix(id, "tube-badge-") {
				t.Errorf("the id %q does not begin with tube-badge-", id)
			}
		}
		if elements == 1 && (start.Name.Local != "svg" || attrs["viewBox"] != "0 0 64 64" || attrs["width"] != "64" || attrs["height"] != "64") {
			t.Errorf("the root is <%s> with %v", start.Name.Local, attrs)
		}
	}
	if elements < 10 || ids != 2 {
		t.Errorf("the badge has %d elements and %d ids", elements, ids)
	}
}

func TestTheBadgeIsACopy(t *testing.T) {
	first := Badge()
	first[0] ^= 0xFF
	if second := Badge(); second[0] == first[0] {
		t.Error("a change of the returned bytes changed the badge")
	}
}
