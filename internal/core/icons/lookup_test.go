// SPDX-License-Identifier: GPL-2.0-only

package icons

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

func TestLookup(t *testing.T) {
	root := fixtureRoot(t)
	dirs := fixtureDirs(t, "")
	tests := []struct {
		name   string
		theme  string
		value  string
		want   string // below testdata/fake; "" means absolute, see wantAbs
		format Format
		size   int
	}{
		// Absolute paths.
		{name: "absolute png", theme: "Test", value: filepath.Join(root, "abs/icon.png"), want: "abs/icon.png", format: FormatPNG},
		{name: "absolute svg", theme: "Test", value: filepath.Join(root, "abs/icon.svg"), want: "abs/icon.svg", format: FormatSVG},
		{name: "absolute xpm, upper case extension", theme: "Test", value: filepath.Join(root, "abs/ICON.XPM"), want: "abs/ICON.XPM", format: FormatXPM},

		// A name with an extension is the name.
		{name: "name with .png finds the svg", theme: "Test", value: "scalable-wins.png", want: "sys/icons/Test/scalable/apps/scalable-wins.svg", format: FormatSVG},
		{name: "name with .svg", theme: "Test", value: "fixed-largest.svg", want: "sys/icons/Test/256x256/apps/fixed-largest.png", format: FormatPNG, size: 256},
		{name: "dots that are not an extension stay", theme: "Test", value: "org.example.App", want: "sys/icons/hicolor/48x48/apps/org.example.App.png", format: FormatPNG, size: 48},

		// Size choice inside a theme.
		{name: "scalable svg beats a 256px png", theme: "Test", value: "scalable-wins", want: "sys/icons/Test/scalable/apps/scalable-wins.svg", format: FormatSVG},
		{name: "largest fixed size", theme: "Test", value: "fixed-largest", want: "sys/icons/Test/256x256/apps/fixed-largest.png", format: FormatPNG, size: 256},
		{name: "256px png beats a 48px svg", theme: "Test", value: "big-png-beats-small-svg", want: "sys/icons/Test/256x256/apps/big-png-beats-small-svg.png", format: FormatPNG, size: 256},
		{name: "svg before png at the same size", theme: "Test", value: "svg-before-png", want: "sys/icons/Test/48x48/apps/svg-before-png.svg", format: FormatSVG, size: 48},
		{name: "svg before png at the same size in another directory", theme: "Test", value: "tie", want: "sys/icons/Test/48x48/extra/tie.svg", format: FormatSVG, size: 48},
		{name: "svg in a fixed directory", theme: "Test", value: "svg-in-fixed", want: "sys/icons/Test/48x48/apps/svg-in-fixed.svg", format: FormatSVG, size: 48},
		{name: "size 128 at scale 2 counts as 256 and beats 16", theme: "Test", value: "scaled", want: "sys/icons/Test/128x128@2/apps/scaled.png", format: FormatPNG, size: 256},
		{name: "size 256 at scale 2 beats 256", theme: "Test", value: "scaled-more", want: "sys/icons/Test/256x256@2/apps/scaled-more.png", format: FormatPNG, size: 512},
		{name: "png in a scalable directory counts at its MaxSize", theme: "Test", value: "png-in-scalable", want: "sys/icons/Test/scalable/apps/png-in-scalable.png", format: FormatPNG, size: 512},
		{name: "only a small png", theme: "Test", value: "small-only", want: "sys/icons/Test/48x48/apps/small-only.png", format: FormatPNG, size: 48},

		// The theme chain.
		{name: "icon only in the parent", theme: "Test", value: "parent-only", want: "sys/icons/Parent/32x32/apps/parent-only.png", format: FormatPNG, size: 32},
		{name: "the first theme wins, even with a smaller icon", theme: "Test", value: "both-themes", want: "sys/icons/Test/16x16/apps/both-themes.png", format: FormatPNG, size: 16},
		{name: "the child's png beats the parent's svg", theme: "Test", value: "parent-scalable", want: "sys/icons/Test/256x256/apps/parent-scalable.png", format: FormatPNG, size: 256},
		{name: "icon only in hicolor, through the parent", theme: "Test", value: "hicolor-only", want: "sys/icons/hicolor/48x48/apps/hicolor-only.png", format: FormatPNG, size: 48},
		{name: "scalable icon only in hicolor", theme: "Test", value: "hicolor-only-svg", want: "sys/icons/hicolor/scalable/apps/hicolor-only-svg.svg", format: FormatSVG},
		{name: "hicolor is the last theme", theme: "Test", value: "test-and-hicolor", want: "sys/icons/Test/16x16/apps/test-and-hicolor.png", format: FormatPNG, size: 16},
		{name: "a theme that does not exist falls back to hicolor", theme: "Nope", value: "hicolor-only", want: "sys/icons/hicolor/48x48/apps/hicolor-only.png", format: FormatPNG, size: 48},
		{name: "an invalid theme name falls back to hicolor", theme: "../Test", value: "hicolor-only", want: "sys/icons/hicolor/48x48/apps/hicolor-only.png", format: FormatPNG, size: 48},
		{name: "an empty theme name falls back to hicolor", theme: "", value: "hicolor-only", want: "sys/icons/hicolor/48x48/apps/hicolor-only.png", format: FormatPNG, size: 48},
		{name: "hicolor asked for by name", theme: "hicolor", value: "hicolor-only", want: "sys/icons/hicolor/48x48/apps/hicolor-only.png", format: FormatPNG, size: 48},
		{name: "loop in Inherits ends and hicolor is still reached", theme: "LoopA", value: "loop-icon", want: "sys/icons/hicolor/48x48/apps/loop-icon.png", format: FormatPNG, size: 48},
		{name: "theme with no index.theme is skipped", theme: "NoIndex", value: "noindex-and-hicolor", want: "sys/icons/hicolor/48x48/apps/noindex-and-hicolor.png", format: FormatPNG, size: 48},

		// Base directories, in order.
		{name: "~/.icons comes first", theme: "Test", value: "dup", want: "home/.icons/Test/48x48/apps/dup.png", format: FormatPNG, size: 48},
		{name: "then $XDG_DATA_HOME/icons", theme: "Test", value: "dup-data", want: "data/icons/Test/48x48/apps/dup-data.png", format: FormatPNG, size: 48},
		{name: "a theme's folders are merged across base directories", theme: "Test", value: "in-dot-icons", want: "home/.icons/Test/48x48/apps/in-dot-icons.png", format: FormatPNG, size: 48},
		{name: "the parent's index.theme is in another base directory than its icons", theme: "Test", value: "dot-icons-parent", want: "home/.icons/Parent/32x32/apps/dot-icons-parent.png", format: FormatPNG, size: 32},

		// XPM.
		{name: "xpm only", theme: "Test", value: "xpm-only", want: "sys/icons/Test/48x48/apps/xpm-only.xpm", format: FormatXPM, size: 48},
		{name: "a png in the pixmaps folder beats a themed xpm", theme: "Test", value: "xpm-vs-pixmap", want: "sys/pixmaps/xpm-vs-pixmap.png", format: FormatPNG},
		{name: "an unthemed png beats a themed xpm", theme: "Test", value: "xpm-vs-unthemed", want: "sys/icons/xpm-vs-unthemed.png", format: FormatPNG},

		// The unthemed fallback.
		{name: "unthemed svg before png", theme: "Test", value: "unthemed-svg", want: "sys/icons/unthemed-svg.svg", format: FormatSVG},
		{name: "unthemed png", theme: "Test", value: "unthemed-png", want: "sys/icons/unthemed-png.png", format: FormatPNG},
		{name: "unthemed xpm", theme: "Test", value: "unthemed-xpm", want: "sys/icons/unthemed-xpm.xpm", format: FormatXPM},
		{name: "unthemed in $XDG_DATA_HOME/icons", theme: "Test", value: "unthemed-data", want: "data/icons/unthemed-data.png", format: FormatPNG},
		{name: "a theme folder is not an icon", theme: "Test", value: "Test", want: "sys/icons/Test.png", format: FormatPNG},
		{name: "pixmaps", theme: "Test", value: "pixmap-only", want: "sys/pixmaps/pixmap-only.png", format: FormatPNG},
		{name: "pixmaps svg before png", theme: "Test", value: "pixmap-svg", want: "sys/pixmaps/pixmap-svg.svg", format: FormatSVG},
		{name: "pixmaps xpm", theme: "Test", value: "pixmap-xpm", want: "sys/pixmaps/pixmap-xpm.xpm", format: FormatXPM},
		{name: "base directories come before pixmaps", theme: "Test", value: "shadowed", want: "sys/icons/shadowed.png", format: FormatPNG},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Lookup(context.Background(), dirs, tt.theme, tt.value)
			if err != nil {
				t.Fatalf("Lookup(%q, %q): %v", tt.theme, tt.value, err)
			}
			want := Source{Path: filepath.Join(root, tt.want), Format: tt.format, Size: tt.size}
			if got != want {
				t.Errorf("Lookup(%q, %q) = %+v, want %+v", tt.theme, tt.value, got, want)
			}
		})
	}
}

// Nothing found is no error: the Source is the zero one, and the launcher gets a letter.
func TestLookupFindsNothing(t *testing.T) {
	root := fixtureRoot(t)
	dirs := fixtureDirs(t, "")
	tests := []struct {
		name  string
		theme string
		value string
	}{
		{"no such name", "Test", "no-such-icon"},
		{"an empty value", "Test", ""},
		{"a name with a slash", "Test", "apps/hicolor-only"},
		{"a relative path", "Test", "./hicolor-only"},
		{"dot dot", "Test", ".."},
		{"only an extension", "Test", ".png"},
		{"an icon that is only in a theme without an index.theme", "NoIndex", "noindex-only"},
		{"a loop of themes", "LoopA", "no-such-icon"},
		{"an absolute path that is not there", "Test", filepath.Join(root, "abs/missing.png")},
		{"an absolute path of another format", "Test", filepath.Join(root, "abs/icon.txt")},
		{"an absolute path of a folder", "Test", filepath.Join(root, "abs")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Lookup(context.Background(), dirs, tt.theme, tt.value)
			if err != nil {
				t.Fatal(err)
			}
			if got.Found() || got != (Source{}) {
				t.Errorf("Lookup = %+v, want no icon", got)
			}
		})
	}
}

// A file or a folder that cannot be looked at is not an icon and not a theme, and the lookup
// goes on: with the icon of a later place when there is one, with nothing when there is none.
func TestLookupPassesOverWhatItCannotLookAt(t *testing.T) {
	const themeIndex = "[Icon Theme]\nDirectories=48x48/apps,scalable/apps\n\n[48x48/apps]\nSize=48\n\n[scalable/apps]\nSize=48\nType=Scalable\n"
	tests := []struct {
		name  string
		setup func(t *testing.T, tmp string) (themeName, value string)
		want  string
	}{
		{
			name: "an absolute path that is a link to itself",
			setup: func(t *testing.T, tmp string) (string, string) {
				symlinkToSelf(t, filepath.Join(tmp, "loop.png"))
				return "hicolor", filepath.Join(tmp, "loop.png")
			},
		},
		{
			name: "a folder with the name of an icon",
			setup: func(t *testing.T, tmp string) (string, string) {
				writeFile(t, filepath.Join(tmp, "icon.png", "x"), "")
				return "hicolor", filepath.Join(tmp, "icon.png")
			},
		},
		{
			name: "in a fixed directory, with the icon in the pixmaps",
			setup: func(t *testing.T, tmp string) (string, string) {
				writeFile(t, filepath.Join(tmp, "sys/icons/T/index.theme"), themeIndex)
				symlinkToSelf(t, filepath.Join(tmp, "sys/icons/T/48x48/apps/loop.png"))
				writeFile(t, filepath.Join(tmp, "sys/pixmaps/loop.png"), "")
				return "T", "loop"
			},
			want: "sys/pixmaps/loop.png",
		},
		{
			name: "in a scalable directory",
			setup: func(t *testing.T, tmp string) (string, string) {
				writeFile(t, filepath.Join(tmp, "sys/icons/T/index.theme"), themeIndex)
				symlinkToSelf(t, filepath.Join(tmp, "sys/icons/T/scalable/apps/loop.svg"))
				return "T", "loop"
			},
		},
		{
			name: "without a theme",
			setup: func(t *testing.T, tmp string) (string, string) {
				symlinkToSelf(t, filepath.Join(tmp, "sys/icons/loop.svg"))
				writeFile(t, filepath.Join(tmp, "sys/pixmaps/loop.svg"), "")
				return "T", "loop"
			},
			want: "sys/pixmaps/loop.svg",
		},
		{
			name: "an index.theme that is a folder",
			setup: func(t *testing.T, tmp string) (string, string) {
				writeFile(t, filepath.Join(tmp, "sys/icons/T/index.theme/x"), "")
				writeFile(t, filepath.Join(tmp, "sys/icons/hicolor/index.theme"), themeIndex)
				writeFile(t, filepath.Join(tmp, "sys/icons/hicolor/48x48/apps/anything.png"), "")
				return "T", "anything"
			},
			want: "sys/icons/hicolor/48x48/apps/anything.png",
		},
		{
			name: "a theme's folder that is a link to itself",
			setup: func(t *testing.T, tmp string) (string, string) {
				symlinkToSelf(t, filepath.Join(tmp, "sys/icons/T"))
				return "T", "anything"
			},
		},
		{
			name: "an index.theme of more than 1 MiB",
			setup: func(t *testing.T, tmp string) (string, string) {
				writeFile(t, filepath.Join(tmp, "sys/icons/T/index.theme"), themeIndex+strings.Repeat("# a comment\n", maxIndexBytes/12))
				writeFile(t, filepath.Join(tmp, "sys/icons/T/48x48/apps/big.png"), "")
				return "T", "big"
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs, tmp := tempDirs(t)
			theme, value := tt.setup(t, tmp)
			got, err := Lookup(context.Background(), dirs, theme, value)
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			if tt.want != "" {
				want = filepath.Join(tmp, tt.want)
			}
			if got.Path != want {
				t.Errorf("Lookup = %+v, want %q", got, want)
			}
		})
	}
}

func TestLookupBrokenIndexThemeIsNotFatal(t *testing.T) {
	dirs, tmp := tempDirs(t)
	// Garbage, a directory group without a Size, and a Size that is not a number: nothing
	// that can be used, and the lookup goes on to the next theme.
	writeFile(t, filepath.Join(tmp, "sys/icons/Broken/index.theme"),
		"\xff\xfe garbage\n[Icon Theme]\nInherits=hicolor\nDirectories=a,b,c\n[a]\nType=Fixed\n[b]\nSize=big\n")
	writeFile(t, filepath.Join(tmp, "sys/icons/Broken/a/x.png"), "")
	writeFile(t, filepath.Join(tmp, "sys/icons/hicolor/index.theme"), "[Icon Theme]\nDirectories=48x48/apps\n[48x48/apps]\nSize=48\n")
	writeFile(t, filepath.Join(tmp, "sys/icons/hicolor/48x48/apps/x.png"), "")
	got, err := Lookup(context.Background(), dirs, "Broken", "x")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(tmp, "sys/icons/hicolor/48x48/apps/x.png"); got.Path != want || got.Size != 48 {
		t.Errorf("Lookup = %+v, want %s at 48", got, want)
	}
}

// Wherever the context ends, the lookup stops and says so, by one route.
func TestLookupCancelled(t *testing.T) {
	dirs := fixtureDirs(t, "")

	// How many times a whole lookup of an icon that is not there asks the context.
	probe := newCancelAt(1 << 30)
	if got, err := Lookup(probe, dirs, "Test", "no-such-icon"); err != nil || got.Found() {
		t.Fatalf("Lookup = %+v, %v", got, err)
	}
	total := int(probe.calls.Load())
	if total < 10 {
		t.Fatalf("the lookup asked the context %d times", total)
	}
	for after := 1; after <= total; after++ {
		got, err := Lookup(newCancelAt(after), dirs, "Test", "no-such-icon")
		errtest.Route(t, err, "Lookup.IconLookupCancelled")
		if !errors.Is(err, context.Canceled) {
			t.Errorf("after %d: the error does not hold context.Canceled: %v", after, err)
		}
		if got != (Source{}) {
			t.Errorf("after %d: a source with the error: %+v", after, got)
		}
	}

	t.Run("a context that ended before the call", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		got, err := Lookup(ctx, dirs, "Test", "scalable-wins")
		errtest.Route(t, err, "Lookup.IconLookupCancelled")
		if got.Found() {
			t.Errorf("a source with the error: %+v", got)
		}
	})
}

func TestLookupIsStateless(t *testing.T) {
	// Two calls with a file added in between: nothing is remembered.
	dirs, tmp := tempDirs(t)
	if got, err := Lookup(context.Background(), dirs, "hicolor", "late"); err != nil || got.Found() {
		t.Fatalf("found an icon that is not there yet: %+v, %v", got, err)
	}
	writeFile(t, filepath.Join(tmp, "sys/pixmaps/late.png"), "")
	got, err := Lookup(context.Background(), dirs, "hicolor", "late")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(tmp, "sys/pixmaps/late.png"); got.Path != want {
		t.Errorf("Path = %s, want %s", got.Path, want)
	}
}
