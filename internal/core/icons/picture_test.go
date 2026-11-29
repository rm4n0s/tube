// SPDX-License-Identifier: GPL-2.0-only

package icons

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wellFormed fails the test when the text is not XML.
func wellFormed(t *testing.T, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		if _, err := dec.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("the picture is not XML: %v", err)
		}
	}
}

func TestPicture(t *testing.T) {
	tests := []struct {
		name string
		src  Source
		has  []string
		not  []string
	}{
		{"an SVG", srcIcon(t, "simple.svg"), []string{`<svg x="0" y="0" width="128" height="128"`}, []string{"tube-badge", MarkPrefix}},
		{"a PNG", srcIcon(t, "pixel.png"), []string{`xlink:href="data:image/png;base64,`}, []string{"tube-badge", MarkPrefix}},
		{
			"a hostile SVG is cleaned", srcIcon(t, "hostile.svg"), []string{"<svg"},
			[]string{"<script", "onload", "onclick", "javascript:", "http://", "https://", "file:", "foreignObject", "tube-badge", MarkPrefix},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Picture(t.Context(), tt.src)
			if !ok {
				t.Fatal("no picture")
			}
			wellFormed(t, got)
			if !bytes.HasPrefix(got, []byte(`<?xml version="1.0" encoding="UTF-8"?>`+"\n"+`<svg xmlns="http://www.w3.org/2000/svg"`)) || !bytes.HasSuffix(got, []byte("</svg>\n")) {
				t.Errorf("the picture does not begin and end as an SVG:\n%.200s", got)
			}
			for _, want := range tt.has {
				if !bytes.Contains(got, []byte(want)) {
					t.Errorf("the picture has no %q", want)
				}
			}
			// The namespaces of the root are the only addresses of the picture.
			body := strings.ReplaceAll(strings.ReplaceAll(string(got), `"`+nsSVG+`"`, ""), `"`+nsXLink+`"`, "")
			for _, bad := range tt.not {
				if strings.Contains(body, bad) {
					t.Errorf("the picture has %q", bad)
				}
			}
			again, _ := Picture(t.Context(), tt.src)
			if !bytes.Equal(got, again) {
				t.Error("the same file gave another picture")
			}
		})
	}
}

// An icon that gtube installed is drawn through Picture too: the application's icon, the letter
// and the badge stay in it.
func TestPictureOfAnInstalledIcon(t *testing.T) {
	for _, tt := range []struct {
		name string
		icon []byte
		has  []string
	}{
		{"with the application's icon", badgeIcon(t, srcIcon(t, "simple.svg")), []string{"tube-badge-sky", "tube-badge-pipe"}},
		{"with a letter", letterIcon(t, "tube-firefox", "Firefox (Tube)"), []string{"tube-badge-sky", ">F</text>", "linearGradient"}},
		{"with a PNG", badgeIcon(t, srcIcon(t, "pixel.png")), []string{"tube-badge-sky", "data:image/png;base64,"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tube-test.svg")
			if err := os.WriteFile(path, tt.icon, 0o644); err != nil {
				t.Fatal(err)
			}
			got, ok := Picture(t.Context(), Source{Path: path, Format: FormatSVG})
			if !ok {
				t.Fatal("no picture")
			}
			wellFormed(t, got)
			renderCheck(t, got, 64)
			for _, want := range tt.has {
				if !bytes.Contains(got, []byte(want)) {
					t.Errorf("the picture has no %q", want)
				}
			}
		})
	}
}

func TestPictureWithoutASourceThatCanBeUsed(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name string
		ctx  context.Context
		src  Source
	}{
		{"no source", t.Context(), Source{}},
		{"an XPM", t.Context(), Source{Path: "/usr/share/pixmaps/x.xpm", Format: FormatXPM}},
		{"a file that is not there", t.Context(), Source{Path: filepath.Join(t.TempDir(), "none.svg"), Format: FormatSVG}},
		{"not an SVG", t.Context(), srcIcon(t, "garbage.svg")},
		{"an SVG with a DTD", t.Context(), srcIcon(t, "dtd.svg")},
		{"an SVG without a size", t.Context(), srcIcon(t, "nosize.svg")},
		{"a PNG that is none", t.Context(), srcIconAt(t, filepath.Join(composeDir, "src", "simple.svg"), FormatPNG)},
		{"a context that has ended", cancelled, srcIcon(t, "simple.svg")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := Picture(tt.ctx, tt.src); ok || got != nil {
				t.Errorf("Picture = %d bytes, %v", len(got), ok)
			}
		})
	}
}
