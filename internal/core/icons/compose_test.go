// SPDX-License-Identifier: GPL-2.0-only

package icons

import (
	"bytes"
	"context"
	"encoding/xml"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/rm4n0s/tube/assets"
	"github.com/rm4n0s/tube/internal/core/errtest"
)

var updateGoldens = flag.Bool("update-goldens", false, "rewrite the golden files of testdata")

// composeDir is the folder of the golden SVGs and their sources.
var composeDir = filepath.Join("testdata", "compose")

// srcIcon is the source icon testdata/compose/src/file as Lookup would give it.
func srcIcon(t *testing.T, file string) Source {
	t.Helper()
	path, err := filepath.Abs(filepath.Join(composeDir, "src", file))
	if err != nil {
		t.Fatal(err)
	}
	format := Format(strings.TrimPrefix(filepath.Ext(file), "."))
	return Source{Path: path, Format: format}
}

// goldenSVG compares an icon with testdata/compose/name.svg byte for byte (or rewrites the
// file with -update-goldens), checks that it is well-formed XML that ends with a newline,
// and that librsvg renders it. It returns the golden text.
func goldenSVG(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join(composeDir, name+".svg")
	if *updateGoldens {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v (run with -update-goldens to make it)", err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("%s differs from the golden file.\n--- want\n%s--- got\n%s", name, want, got)
	}
	if !bytes.HasSuffix(got, []byte("</svg>\n")) {
		t.Errorf("%s does not end with a newline", name)
	}
	dec := xml.NewDecoder(bytes.NewReader(got))
	for {
		if _, err := dec.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("%s is not well-formed XML: %v", name, err)
		}
	}
}

// renderCheck renders an SVG to a PNG with rsvg-convert (librsvg, the renderer of GTK and GNOME)
// at the given width and returns the PNG. The test is skipped when rsvg-convert is missing.
func renderCheck(t *testing.T, svg []byte, width int) []byte {
	t.Helper()
	path, err := exec.LookPath("rsvg-convert")
	if err != nil {
		t.Skip("rsvg-convert is not installed")
	}
	var out, stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), path, "-f", "png", "-w", strconv.Itoa(width))
	cmd.Stdin = bytes.NewReader(svg)
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("rsvg-convert failed: %v: %s\n%s", err, stderr.String(), svg)
	}
	if stderr.Len() > 0 {
		t.Errorf("rsvg-convert warned: %s", stderr.String())
	}
	if _, err := png.Decode(bytes.NewReader(out.Bytes())); err != nil {
		t.Fatalf("rsvg-convert wrote no PNG: %v", err)
	}
	return out.Bytes()
}

// The launcher of the tests: its name is written into every icon, its menu name gives the letter.
const (
	testName   = "tube-test"
	testLetter = "Test (Tube)"
)

// badgeIcon composes the icon of the launcher of the tests from a source that can be used, and
// fails the test when the icon is a letter.
func badgeIcon(t *testing.T, src Source) []byte {
	t.Helper()
	got, note, err := Compose(t.Context(), src, assets.Badge(), testName, testLetter)
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	if note != "" {
		t.Fatalf("the icon is a letter: %s", note)
	}
	return got
}

// The three letter icons of the goldens.
var letterCases = []struct {
	golden string
	name   string
	letter string
}{
	{"letter-1", "tube-firefox", "Firefox (Tube)"},
	{"letter-2", "tube-code", "code"},
	{"letter-3", "tube-editeur", "\u00c9diteur (Tube)"},
}

// badgeAtCorner is how the badge is put on every icon: 45% of the canvas, over its lower right
// corner.
const badgeAtCorner = `<svg x="70.4" y="70.4" width="57.6" height="57.6" viewBox="0 0 64 64">`

func TestBadgeIconGolden(t *testing.T) {
	tests := []struct {
		golden string
		file   string
		// has are texts the icon must contain, lacks texts it must not (in any letter case).
		has   []string
		lacks []string
	}{
		{golden: "simple", file: "simple.svg",
			has: []string{`viewBox="0 0 48 48"`, badgeAtCorner, "<svg xmlns=\"http://www.w3.org/2000/svg\" xmlns:xlink=\"http://www.w3.org/1999/xlink\" width=\"128\" height=\"128\" viewBox=\"0 0 128 128\">\n  <!-- tube-launcher: tube-test -->\n"}},
		{golden: "ids", file: "ids.svg",
			has: []string{`xlink:href="#`, `url(#`, `preserveAspectRatio="xMidYMid meet"`, `fill="none"`, "Hi ", "&amp; bye"},
			lacks: []string{"sodipodi", "inkscape", "metadata", "ignored", `id="base"`, `href="#base"`, `url(#base)`,
				`url('#`, ` href=`}},
		{golden: "hostile", file: "hostile.svg",
			has: []string{`url(#`, `stroke:#e53935`, `data:image/png;base64,iVBOR`},
			lacks: []string{"script", "alert", "onload", "onclick", "onmouseover", "foreignobject", "<style", "evil", "passwd",
				"javascript", "text/html", "<animate", "<set", "<title", "stylesheet", "doctype", "file:", `href="http`, "\\"}},
		{golden: "png", file: "pixel.png",
			has:   []string{`viewBox="0 0 16 16"`, `<image width="16" height="16" xlink:href="data:image/png;base64,iVBOR`},
			lacks: []string{"<script"}},
		{golden: "code", file: "code.svg", has: []string{`url(#s`}},
		{golden: "nowh", file: "nowh.svg", has: []string{`viewBox="0 0 64 32"`}},
		{golden: "breeze", file: "breeze.svg",
			has:   []string{`fill="currentColor" color="#232629"`, `color="#3daee9" fill-opacity="0.5"`},
			lacks: []string{"<style", "class=", "ColorScheme"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			got := badgeIcon(t, srcIcon(t, tt.file))
			goldenSVG(t, tt.golden, got)
			text := string(got)
			for _, s := range tt.has {
				if !strings.Contains(text, s) {
					t.Errorf("the icon lacks %q:\n%s", s, text)
				}
			}
			for _, s := range tt.lacks {
				if strings.Contains(strings.ToLower(text), strings.ToLower(s)) {
					t.Errorf("the icon has %q:\n%s", s, text)
				}
			}
			renderCheck(t, got, 128)
		})
	}
}

// idRE finds the id attributes and the references to ids of an icon.
var (
	idRE  = regexp.MustCompile(`\sid="([^"]*)"`)
	refRE = regexp.MustCompile(`(?:href="#|url\(#)([^")]*)`)
)

// TestBadgeIconIDs checks that every id of an icon has a prefix, that no two are the same, and
// that every reference points to an id of the icon: the ids of the source and the badge never
// clash, whatever the source's ids are.
func TestBadgeIconIDs(t *testing.T) {
	for _, file := range []string{"ids.svg", "hostile.svg", "code.svg"} {
		got := string(badgeIcon(t, srcIcon(t, file)))
		ids := map[string]bool{}
		for _, m := range idRE.FindAllStringSubmatch(got, -1) {
			if ids[m[1]] {
				t.Errorf("%s: id %q is used twice", file, m[1])
			}
			ids[m[1]] = true
			if !strings.HasPrefix(m[1], "tube-badge-") && !regexp.MustCompile(`^s[0-9a-f]{8}-`).MatchString(m[1]) {
				t.Errorf("%s: id %q has no prefix", file, m[1])
			}
		}
		for _, m := range refRE.FindAllStringSubmatch(got, -1) {
			if !ids[m[1]] {
				t.Errorf("%s: reference to %q, which is no id of the icon", file, m[1])
			}
		}
		if len(ids) == 0 {
			t.Errorf("%s: no ids at all", file)
		}
	}

	// A source whose ids are the badge's own ids must not clash with the badge.
	dir := t.TempDir()
	src := filepath.Join(dir, "clash.svg")
	const clash = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><defs><linearGradient id="tube-badge-sky"><stop offset="0" stop-color="red"/></linearGradient></defs><rect width="8" height="8" fill="url(#tube-badge-sky)"/></svg>`
	if err := os.WriteFile(src, []byte(clash), 0o600); err != nil {
		t.Fatal(err)
	}
	got := string(badgeIcon(t, Source{Path: src, Format: FormatSVG}))
	if strings.Count(got, `id="tube-badge-sky"`) != 1 || !regexp.MustCompile(`id="s[0-9a-f]{8}-tube-badge-sky"`).MatchString(got) {
		t.Errorf("the badge's id is not separate from the source's:\n%s", got)
	}
	for _, m := range idRE.FindAllStringSubmatch(got, -1) {
		if strings.Count(got, `id="`+m[1]+`"`) != 1 {
			t.Errorf("id %q is used twice", m[1])
		}
	}
}

func TestBadgeIconSourceIDsFollowTheSource(t *testing.T) {
	// The prefix comes from the bytes of the source: the same source gives the same ids, another
	// source another prefix.
	dir := t.TempDir()
	write := func(name, text string) Source {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return Source{Path: p, Format: FormatSVG}
	}
	const a = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect id="r" width="8" height="8"/></svg>`
	const b = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect id="r" width="8" height="9"/></svg>`
	one := string(badgeIcon(t, write("a.svg", a)))
	same := string(badgeIcon(t, write("a2.svg", a)))
	other := string(badgeIcon(t, write("b.svg", b)))
	re := regexp.MustCompile(`id="(s[0-9a-f]{8}-r)"`)
	p1, p2, p3 := re.FindStringSubmatch(one), re.FindStringSubmatch(same), re.FindStringSubmatch(other)
	if p1 == nil || p2 == nil || p3 == nil {
		t.Fatalf("no prefixed id found:\n%s", one)
	}
	if p1[1] != p2[1] || p1[1] == p3[1] {
		t.Errorf("prefixes: %q, %q, %q", p1[1], p2[1], p3[1])
	}
}

func TestBadgeIconDeterministic(t *testing.T) {
	for _, file := range []string{"ids.svg", "hostile.svg", "pixel.png"} {
		first := badgeIcon(t, srcIcon(t, file))
		second := badgeIcon(t, srcIcon(t, file))
		if !bytes.Equal(first, second) {
			t.Errorf("%s: two calls gave different bytes", file)
		}
	}
}

func TestBadgeIconNoViewBox(t *testing.T) {
	// A source with only width and height (here in pt) gets a view box in pixels.
	got := string(badgeIcon(t, srcIcon(t, "nowh.svg")))
	if !strings.Contains(got, `<svg x="0" y="0" width="128" height="128" viewBox="0 0 64 32">`) {
		t.Errorf("no synthesized view box:\n%s", got)
	}
}

// srcIconAt returns a Source for a path from the package folder.
func srcIconAt(t *testing.T, rel string, format Format) Source {
	t.Helper()
	path, err := filepath.Abs(rel)
	if err != nil {
		t.Fatal(err)
	}
	return Source{Path: path, Format: format}
}

// letterIcon composes an icon for a launcher without a source and fails the test on an error.
func letterIcon(t *testing.T, name, letter string) []byte {
	t.Helper()
	got, note, err := Compose(t.Context(), Source{}, assets.Badge(), name, letter)
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	if note != "The application has no icon, so the launcher's icon is a letter." {
		t.Errorf("note = %q", note)
	}
	return got
}

// A source that cannot be used is not a failure: the icon is a letter, and the note says why
// (docs/SPEC.md §21.5).
func TestComposeGivesALetterForASourceThatCannotBeUsed(t *testing.T) {
	dir := t.TempDir()
	// A file just over the limit, and a file that has the name of a PNG and is none.
	large := filepath.Join(dir, "large.svg")
	if err := os.WriteFile(large, bytes.Repeat([]byte(" "), maxSourceBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	fakePNG := filepath.Join(dir, "fake.png")
	if err := os.WriteFile(fakePNG, []byte("not a png"), 0o600); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(dir, "deep.svg")
	nest := strings.Repeat("<g>", maxDepth+1) + strings.Repeat("</g>", maxDepth+1)
	if err := os.WriteFile(deep, []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1">`+nest+`</svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty.svg")
	if err := os.WriteFile(empty, []byte("<!-- nothing -->\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(dir, "cut.svg")
	if err := os.WriteFile(cut, []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><g>`), 0o600); err != nil {
		t.Fatal(err)
	}
	bigPNG := filepath.Join(dir, "big.png")
	var enc bytes.Buffer
	if err := png.Encode(&enc, image.NewGray(image.Rect(0, 0, maxPNGSide+1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bigPNG, enc.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		src  Source
		why  string
	}{
		{"no icon", Source{}, "The application has no icon, so the launcher's icon is a letter."},
		{"xpm", srcIconAt(t, filepath.Join("testdata", "fake", "abs", "ICON.XPM"), FormatXPM), "is in a format that gtube cannot draw"},
		{"a format that is not known", Source{Path: "/x", Format: "bmp"}, "is in a format that gtube cannot draw"},
		{"a DTD with entities", srcIcon(t, "dtd.svg"), "declares entities of its own"},
		{"not XML", srcIcon(t, "garbage.svg"), "is not an SVG file"},
		{"XML that is not well-formed", Source{Path: cut, Format: FormatSVG}, "is not a well-formed SVG file"},
		{"not SVG", srcIcon(t, "notsvg.svg"), "is not an SVG file"},
		{"no size", srcIcon(t, "nosize.svg"), "has no size"},
		{"nested too deeply", Source{Path: deep, Format: FormatSVG}, "is nested too deeply"},
		{"an empty file", Source{Path: empty, Format: FormatSVG}, "is not an SVG file"},
		{"too large", Source{Path: large, Format: FormatSVG}, "is larger than 4 MiB"},
		{"a PNG that is none", Source{Path: fakePNG, Format: FormatPNG}, "is not a PNG image"},
		{"a PNG that is too wide", Source{Path: bigPNG, Format: FormatPNG}, "is wider or higher than 4096 pixels"},
		{"a file that is not there", Source{Path: filepath.Join(dir, "nothing.svg"), Format: FormatSVG}, "cannot be read"},
		{"a folder", Source{Path: dir, Format: FormatPNG}, "cannot be read"},
	}
	want := letterIcon(t, testName, testLetter)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, note, err := Compose(t.Context(), tt.src, assets.Badge(), testName, testLetter)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(note, tt.why) || !strings.HasSuffix(note, "so the launcher's icon is a letter.") {
				t.Errorf("note = %q, want it to say %q", note, tt.why)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("the icon is not the letter icon:\n%s", got)
			}
		})
	}
}

func TestComposeErrors(t *testing.T) {
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	tests := []struct {
		name     string
		ctx      context.Context
		badge    []byte
		launcher string
		route    string
	}{
		{"a context that has ended", cancelled, assets.Badge(), testName, "Compose.IconComposeCancelled"},
		{"an empty name", t.Context(), assets.Badge(), "", "Compose.IconNameInvalid"},
		{"a name with a capital", t.Context(), assets.Badge(), "Tube-firefox", "Compose.IconNameInvalid"},
		{"a name that begins with a hyphen", t.Context(), assets.Badge(), "-tube", "Compose.IconNameInvalid"},
		{"a name that would end the comment", t.Context(), assets.Badge(), "a--><script/>", "Compose.IconNameInvalid"},
		{"two hyphens in a row", t.Context(), assets.Badge(), "tube--firefox", "Compose.IconNameInvalid"},
		{"a name of 65 characters", t.Context(), assets.Badge(), strings.Repeat("a", 65), "Compose.IconNameInvalid"},
		{"a name with a new line", t.Context(), assets.Badge(), "tube\nfirefox", "Compose.IconNameInvalid"},
		{"a badge that is no SVG", t.Context(), []byte("not an svg"), testName, "Compose.IconBadgeUnusable"},
		{"no badge", t.Context(), nil, testName, "Compose.IconBadgeUnusable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, note, err := Compose(tt.ctx, srcIcon(t, "simple.svg"), tt.badge, tt.launcher, testLetter)
			errtest.Route(t, err, tt.route)
			if got != nil || note != "" {
				t.Errorf("a result with the error: %q, %s", note, got)
			}
		})
	}
	// A name of 64 characters, with single hyphens, is a launcher name.
	if _, _, err := Compose(t.Context(), Source{}, assets.Badge(), strings.Repeat("a-", 31)+"ab", testLetter); err != nil {
		t.Error(err)
	}
}

func TestLetterIconGolden(t *testing.T) {
	for _, tt := range letterCases {
		t.Run(tt.golden, func(t *testing.T) {
			got := letterIcon(t, tt.name, tt.letter)
			goldenSVG(t, tt.golden, got)
			text := string(got)
			for _, want := range []string{badgeAtCorner, `id="tube-badge-sky"`, `id="tube-letter-background"`, "<!-- tube-launcher: " + tt.name + " -->", `rx="28"`} {
				if !strings.Contains(text, want) {
					t.Errorf("the icon lacks %s:\n%s", want, text)
				}
			}
			renderCheck(t, got, 128)
		})
	}
}

// The letter icon is the same for the same launcher, its color follows from the launcher's name
// alone, and its letter from the menu name alone.
func TestLetterIconFollowsTheName(t *testing.T) {
	stop := regexp.MustCompile(`stop-color="(#\w+)"`)
	colors := map[string]bool{}
	for i := 0; i < 200; i++ {
		name := "tube-app-" + strconv.Itoa(i)
		got := letterIcon(t, name, "App")
		if !bytes.Equal(got, letterIcon(t, name, "App")) {
			t.Fatalf("%s: two calls gave different icons", name)
		}
		other := letterIcon(t, name, "Zed")
		if stop.FindString(string(got)) != stop.FindString(string(other)) || !strings.Contains(string(other), ">Z</text>") {
			t.Fatalf("%s: the color follows the letter, or the letter is wrong", name)
		}
		colors[stop.FindString(string(got))] = true
	}
	if len(colors) != len(palette) {
		t.Errorf("%d of the %d colors were used", len(colors), len(palette))
	}
}

func TestInitial(t *testing.T) {
	tests := []struct{ name, want string }{
		{"firefox", "F"},
		{"Code", "C"},
		{"éditeur", "É"},
		{"  spaced", "S"},
		{"日本語", "日"},
		{"", "?"},
		{"   ", "?"},
		{"\x00zero", "?"},
		{"\xffbad", "?"},
		{"<tag>", "<"},
		{"&amp", "&"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := initial(tt.name); got != tt.want {
				t.Errorf("initial(%q) = %q, want %q", tt.name, got, tt.want)
			}
			svg := letterIcon(t, testName, tt.name)
			var found bool
			dec := xml.NewDecoder(bytes.NewReader(svg))
			var inText bool
			for {
				tok, err := dec.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("not well-formed: %v\n%s", err, svg)
				}
				switch e := tok.(type) {
				case xml.StartElement:
					inText = e.Name.Local == "text"
				case xml.EndElement:
					inText = false
				case xml.CharData:
					if inText && string(e) == tt.want {
						found = true
					}
				}
			}
			if !found {
				t.Errorf("the letter %q is not the text of the icon:\n%s", tt.want, svg)
			}
		})
	}
}

// luminance is the relative luminance of "#rrggbb" (WCAG 2.x).
func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	var c [3]float64
	for i := range c {
		v, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		f := float64(v) / 255
		if f <= 0.03928 {
			c[i] = f / 12.92
		} else {
			c[i] = math.Pow((f+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func TestPaletteContrast(t *testing.T) {
	seen := map[[2]string]bool{}
	for _, pair := range palette {
		if seen[pair] || pair[0] == pair[1] {
			t.Errorf("pair %v is repeated or flat", pair)
		}
		seen[pair] = true
		for _, c := range pair {
			ratio := (1 + 0.05) / (luminance(t, c) + 0.05)
			if ratio < 4.5 {
				t.Errorf("%s has contrast %.2f with white, want at least 4.5", c, ratio)
			}
		}
	}
}

// The badge is the file that Compose trusts: it parses, has nothing that the cleaning removes,
// and is drawn.
func TestTheBadgeRenders(t *testing.T) {
	data := assets.Badge()
	src, reason := parseSVG(data, "x-")
	if src == nil {
		t.Fatal(reason)
	}
	if src.viewBox != "0 0 64 64" {
		t.Errorf("viewBox = %q", src.viewBox)
	}
	for _, bad := range []string{"<script", "<style", "<foreignObject", "<filter", " on", "url(http"} {
		if strings.Contains(string(data), bad) {
			t.Errorf("the badge has %q", bad)
		}
	}
	renderCheck(t, data, 64)
}

// pixelAt returns the colour of the pixel x, y of a PNG as "#rrggbb".
func pixelAt(t *testing.T, data []byte, x, y int) string {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(x, y).RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// writeSVG writes an SVG source into a temporary folder and returns it as an Icon.
func writeSVG(t *testing.T, text string) Source {
	t.Helper()
	p := filepath.Join(t.TempDir(), "source.svg")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return Source{Path: p, Format: FormatSVG}
}

func TestBadgeIconColourScheme(t *testing.T) {
	// The Breeze colour-scheme pattern draws in the scheme's colours, not in black.
	got := badgeIcon(t, srcIcon(t, "breeze.svg"))
	data := renderCheck(t, got, 128) // 22 units become 128 px
	if c := pixelAt(t, data, 20, 64); c != "#232629" {
		t.Errorf("the ColorScheme-Text rectangle is %s, want #232629", c)
	}
	if c := pixelAt(t, data, 64, 40); c != "#3daee9" {
		t.Errorf("the ColorScheme-Highlight circle is %s, want #3daee9", c)
	}
}

func TestBadgeIconStylePrecedence(t *testing.T) {
	// Three rects of 4x4 units on a 12x4 view box (10.67 px per unit), all with the class a, whose
	// rule sets the fill to green. In the cascade a style rule beats the presentation attribute
	// fill="red" and loses to the style attribute (blue). The pixel colours are what librsvg draws.
	src := writeSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 4">
  <style>.a { fill: #00ff00 }</style>
  <rect class="a" x="0" width="4" height="4" fill="#ff0000"/>
  <rect class="a" x="4" width="4" height="4" fill="#ff0000" style="fill:#0000ff"/>
  <rect class="a" x="8" width="4" height="4"/>
</svg>`)
	got := badgeIcon(t, src)
	text := string(got)
	for _, want := range []string{`fill="#00ff00"`, `style="fill:#0000ff"`} {
		if !strings.Contains(text, want) {
			t.Errorf("the icon lacks %s:\n%s", want, text)
		}
	}
	if n := strings.Count(text, `fill="#ff0000"`); n != 1 {
		t.Errorf("%d rects keep fill=#ff0000, want 1 (the one with a style attribute):\n%s", n, text)
	}
	data := renderCheck(t, got, 128)
	for i, want := range []string{"#00ff00", "#0000ff", "#00ff00"} {
		if c := pixelAt(t, data, 21+43*i, 64); c != want {
			t.Errorf("rect %d is %s, want %s", i, c, want)
		}
	}
}

func TestBadgeIconStyleBlocks(t *testing.T) {
	// Every <style> that is not the plain colour pattern is dropped as a whole, and so are
	// the class attributes: the rect keeps only its own attributes.
	tests := []struct{ name, style string }{
		{"url", `.a { fill: url(http://evil.example/x.svg#a); }`},
		{"import", `@import url(http://evil.example/e.css); .a { fill: #abcdef }`},
		{"at-rule", `@media print { .a { fill: #abcdef } }`},
		{"element selector", `rect { fill: #abcdef }`},
		{"id selector", `#r { fill: #abcdef }`},
		{"descendant", `.b .a { fill: #abcdef }`},
		{"list", `.a, .b { fill: #abcdef }`},
		{"pseudo class", `.a:hover { fill: #abcdef }`},
		{"comment", `.a { fill: #abcdef } /* x */`},
		{"escape", `.a { fill: #abcdef; stroke: \72 ed }`},
		{"unknown property", `.a { fill: #abcdef; filter: none }`},
		{"behavior", `.a { fill: #abcdef; behavior: url(x.htc) }`},
		{"bad hex", `.a { fill: #abcde }`},
		{"hex with garbage", `.a { fill: #abcdeg }`},
		{"name with digit", `.a { fill: red2 }`},
		{"important", `.a { fill: #abcdef !important }`},
		{"function", `.a { fill: rgb(1,2,3) }`},
		{"opacity out of range", `.a { fill: #abcdef; opacity: 2 }`},
		{"opacity as colour", `.a { fill: #abcdef; opacity: red }`},
		{"colour as opacity", `.a { fill: #abcdef; fill-opacity: #fff }`},
		{"empty rule", `.a { }  .b { fill: #abcdef }`},
		{"no colon", `.a { fill #abcdef }`},
		{"bad class", `.1a { fill: #abcdef }`},
		{"nested rule", `.a { .b { fill: #abcdef } }`},
		{"unclosed", `.a { fill: #abcdef`},
		{"text before", `x .a { fill: #abcdef }`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := writeSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><style>`+tt.style+
				`</style><rect id="r" class="a b" width="4" height="4" fill="#123456"/></svg>`)
			text := string(badgeIcon(t, src))
			for _, bad := range []string{"<style", "class=", "abcdef", "evil", "@", `\`} {
				if strings.Contains(text, bad) {
					t.Errorf("the icon has %q:\n%s", bad, text)
				}
			}
			if !strings.Contains(text, `fill="#123456"`) {
				t.Errorf("the rect lost its fill:\n%s", text)
			}
		})
	}

	t.Run("type other than css", func(t *testing.T) {
		src := writeSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><style type="text/javascript">.a { fill: #abcdef }</style><rect class="a" width="4" height="4"/></svg>`)
		if text := string(badgeIcon(t, src)); strings.Contains(text, "abcdef") {
			t.Errorf("the rule was applied:\n%s", text)
		}
	})
	t.Run("element inside style", func(t *testing.T) {
		src := writeSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><style>.a { fill: #abcdef }<g/></style><rect class="a" width="4" height="4"/></svg>`)
		if text := string(badgeIcon(t, src)); strings.Contains(text, "abcdef") {
			t.Errorf("the rule was applied:\n%s", text)
		}
	})
	t.Run("one bad style does not cancel a good one", func(t *testing.T) {
		src := writeSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><style>.a { fill: #abcdef }</style><style>@import url(x);</style><rect class="a" width="4" height="4"/></svg>`)
		if text := string(badgeIcon(t, src)); !strings.Contains(text, `fill="#abcdef"`) || strings.Contains(text, "<style") {
			t.Errorf("unexpected icon:\n%s", text)
		}
	})
	t.Run("a style in a foreignObject is no style", func(t *testing.T) {
		src := writeSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><foreignObject><style>.a { fill: #abcdef }</style></foreignObject><rect class="a" width="4" height="4"/></svg>`)
		if text := string(badgeIcon(t, src)); strings.Contains(text, "abcdef") {
			t.Errorf("the rule was applied:\n%s", text)
		}
	})
	t.Run("later rule wins and the root gets rules too", func(t *testing.T) {
		src := writeSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4" class="r"><style>.a { fill: #111111 } .b { fill: #222222; stroke: none } .r { color: blue }</style><rect class="b a" width="4" height="4"/></svg>`)
		text := string(badgeIcon(t, src))
		if !strings.Contains(text, `fill="#222222" stroke="none"`) || !strings.Contains(text, `color="blue"`) || strings.Contains(text, "111111") {
			t.Errorf("unexpected icon:\n%s", text)
		}
	})
}
