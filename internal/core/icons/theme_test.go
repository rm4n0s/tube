// SPDX-License-Identifier: GPL-2.0-only

package icons

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadTheme(t *testing.T) {
	root := fixtureRoot(t)
	dirs := fixtureDirs(t, "")
	test := func(rel string, d Directory) Directory {
		d.Path = rel
		return d
	}
	tests := []struct {
		name         string
		theme        string
		wantInherits []string
		wantDirs     []Directory
		wantRoots    []string
	}{
		{
			name:         "Test: bad lines and bad groups skipped, ScaledDirectories merged",
			theme:        "Test",
			wantInherits: []string{"Parent"},
			wantDirs: []Directory{
				test("16x16/apps", Directory{Size: 16, Scale: 1, Type: DirFixed, MinSize: 16, MaxSize: 16, Threshold: 2}),
				test("48x48/apps", Directory{Size: 48, Scale: 1, Type: DirThreshold, MinSize: 48, MaxSize: 48, Threshold: 4}),
				test("48x48/extra", Directory{Size: 48, Scale: 1, Type: DirFixed, MinSize: 48, MaxSize: 48, Threshold: 2}),
				test("256x256/apps", Directory{Size: 256, Scale: 1, Type: DirFixed, MinSize: 256, MaxSize: 256, Threshold: 2}),
				test("128x128@2/apps", Directory{Size: 128, Scale: 2, Type: DirFixed, MinSize: 128, MaxSize: 128, Threshold: 2}),
				test("scalable/apps", Directory{Size: 48, Scale: 1, Type: DirScalable, MinSize: 8, MaxSize: 512, Threshold: 2}),
				test("256x256@2/apps", Directory{Size: 256, Scale: 2, Type: DirFixed, MinSize: 256, MaxSize: 256, Threshold: 2}),
			},
			wantRoots: []string{
				filepath.Join(root, "home/.icons/Test"),
				filepath.Join(root, "data/icons/Test"),
				filepath.Join(root, "sys/icons/Test"),
			},
		},
		{
			name:         "Parent inherits hicolor; its folder in ~/.icons has no index.theme",
			theme:        "Parent",
			wantInherits: []string{"hicolor"},
			wantDirs: []Directory{
				test("32x32/apps", Directory{Size: 32, Scale: 1, Type: DirFixed, MinSize: 32, MaxSize: 32, Threshold: 2}),
				test("scalable/apps", Directory{Size: 64, Scale: 1, Type: DirScalable, MinSize: 16, MaxSize: 256, Threshold: 2}),
			},
			wantRoots: []string{
				filepath.Join(root, "home/.icons/Parent"),
				filepath.Join(root, "sys/icons/Parent"),
			},
		},
		{
			name:         "invalid parent names are dropped",
			theme:        "LoopA",
			wantInherits: []string{"LoopB", "Missing"},
			wantDirs: []Directory{
				test("48x48/apps", Directory{Size: 48, Scale: 1, Type: DirThreshold, MinSize: 48, MaxSize: 48, Threshold: 2}),
			},
			wantRoots: []string{filepath.Join(root, "sys/icons/LoopA")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th, ok := LoadTheme(context.Background(), dirs, tt.theme)
			if !ok {
				t.Fatal("the theme was not loaded")
			}
			if th.Name != tt.theme {
				t.Errorf("Name = %q", th.Name)
			}
			if !reflect.DeepEqual(th.Inherits, tt.wantInherits) {
				t.Errorf("Inherits = %q, want %q", th.Inherits, tt.wantInherits)
			}
			if !reflect.DeepEqual(th.Directories, tt.wantDirs) {
				t.Errorf("Directories = %+v\nwant %+v", th.Directories, tt.wantDirs)
			}
			if !reflect.DeepEqual(th.roots, tt.wantRoots) {
				t.Errorf("roots = %q, want %q", th.roots, tt.wantRoots)
			}
		})
	}
}

func TestDirectoryPixels(t *testing.T) {
	tests := []struct {
		name string
		d    Directory
		want int
	}{
		{"fixed", Directory{Type: DirFixed, Size: 48, Scale: 1}, 48},
		{"scaled", Directory{Type: DirFixed, Size: 48, Scale: 2}, 96},
		{"threshold", Directory{Type: DirThreshold, Size: 32, Scale: 1, MaxSize: 99}, 32},
		{"scalable counts at MaxSize", Directory{Type: DirScalable, Size: 48, Scale: 1, MaxSize: 512}, 512},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.d.pixels(); got != tt.want {
				t.Errorf("pixels = %d, want %d", got, tt.want)
			}
		})
	}
}

// A theme that is not there, or that cannot be read, is no theme: the lookup goes on without it.
func TestLoadThemeFindsNoTheme(t *testing.T) {
	fixture := fixtureDirs(t, "")
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name  string
		ctx   context.Context
		setup func(t *testing.T, tmp string)
		theme string
	}{
		{name: "a folder without an index.theme", theme: "NoIndex"},
		{name: "no such theme", theme: "Nope"},
		{name: "not a name", theme: "../Test"},
		{name: "an empty name", theme: ""},
		{name: "a context that has ended", ctx: ended, theme: "Test"},
		{name: "an index.theme that is a folder", theme: "Broken", setup: func(t *testing.T, tmp string) {
			writeFile(t, filepath.Join(tmp, "sys/icons/Broken/index.theme/x"), "")
		}},
		{name: "a theme's folder that is a link to itself", theme: "Loop", setup: func(t *testing.T, tmp string) {
			symlinkToSelf(t, filepath.Join(tmp, "sys/icons/Loop"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs, ctx := fixture, tt.ctx
			if tt.setup != nil {
				var tmp string
				dirs, tmp = tempDirs(t)
				tt.setup(t, tmp)
			}
			if ctx == nil {
				ctx = context.Background()
			}
			if th, ok := LoadTheme(ctx, dirs, tt.theme); ok || !reflect.DeepEqual(th, Theme{}) {
				t.Errorf("LoadTheme = %+v, %v", th, ok)
			}
		})
	}
}

func TestLoadThemePassesOverAFileWhereTheFolderShouldBe(t *testing.T) {
	dirs, tmp := tempDirs(t)
	writeFile(t, filepath.Join(tmp, "home/.icons/Theme"), "a file")
	writeFile(t, filepath.Join(tmp, "sys/icons/Theme/index.theme"), "[Icon Theme]\nDirectories=\n")
	th, ok := LoadTheme(context.Background(), dirs, "Theme")
	if !ok {
		t.Fatal("the theme was not loaded")
	}
	if want := []string{filepath.Join(tmp, "sys/icons/Theme")}; !reflect.DeepEqual(th.roots, want) {
		t.Errorf("roots = %q, want %q", th.roots, want)
	}
}

// The directories of an index.theme are bounded: it is a file that anything installed could
// write.
func TestLoadThemeBoundsTheDirectories(t *testing.T) {
	dirs, tmp := tempDirs(t)
	var index, groups strings.Builder
	index.WriteString("[Icon Theme]\nDirectories=")
	for i := 0; i < maxDirectories+50; i++ {
		fmt.Fprintf(&index, "d%d,", i)
		fmt.Fprintf(&groups, "[d%d]\nSize=16\n", i)
	}
	writeFile(t, filepath.Join(tmp, "sys/icons/Many/index.theme"), index.String()+"\n"+groups.String())
	th, ok := LoadTheme(context.Background(), dirs, "Many")
	if !ok || len(th.Directories) != maxDirectories {
		t.Errorf("%d directories, %v", len(th.Directories), ok)
	}
}
