// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"reflect"
	"testing"

	"github.com/rm4n0s/tube/internal/core/errtest"
)

func envOf(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want Dirs
	}{
		{
			name: "only a home",
			vars: map[string]string{"HOME": "/home/ada"},
			want: Dirs{
				Applications:     []string{"/home/ada/.local/share/applications", "/usr/local/share/applications", "/usr/share/applications"},
				IconBases:        []string{"/home/ada/.icons", "/home/ada/.local/share/icons", "/usr/local/share/icons", "/usr/share/icons"},
				Pixmaps:          []string{"/usr/local/share/pixmaps", "/usr/share/pixmaps"},
				ConfigHome:       "/home/ada/.config",
				Bin:              "/home/ada/.local/bin",
				UserApplications: "/home/ada/.local/share/applications",
				UserIcons:        "/home/ada/.local/share/icons/hicolor/scalable/apps",
				UserIconTheme:    "/home/ada/.local/share/icons/hicolor",
			},
		},
		{
			name: "every variable",
			vars: map[string]string{
				"HOME": "/home/ada/", "XDG_DATA_HOME": "/data//home", "XDG_DATA_DIRS": "/opt/share:relative::/usr/share/",
				"XDG_CONFIG_HOME": "/cfg", "XDG_BIN_HOME": "/home/ada/bin", "PATH": "/usr/bin::bin:/home/ada/bin/",
			},
			want: Dirs{
				Applications:     []string{"/data/home/applications", "/opt/share/applications", "/usr/share/applications"},
				IconBases:        []string{"/home/ada/.icons", "/data/home/icons", "/opt/share/icons", "/usr/share/icons"},
				Pixmaps:          []string{"/opt/share/pixmaps", "/usr/share/pixmaps"},
				ConfigHome:       "/cfg",
				Bin:              "/home/ada/bin",
				UserApplications: "/data/home/applications",
				UserIcons:        "/data/home/icons/hicolor/scalable/apps",
				UserIconTheme:    "/data/home/icons/hicolor",
				Path:             []string{"/usr/bin", "bin", "/home/ada/bin/"},
			},
		},
		{
			name: "variables that are not absolute are ignored",
			vars: map[string]string{
				"HOME": "/home/ada", "XDG_DATA_HOME": "data", "XDG_DATA_DIRS": "a:b", "XDG_CONFIG_HOME": "", "XDG_BIN_HOME": "bin",
			},
			want: Dirs{
				Applications:     []string{"/home/ada/.local/share/applications", "/usr/local/share/applications", "/usr/share/applications"},
				IconBases:        []string{"/home/ada/.icons", "/home/ada/.local/share/icons", "/usr/local/share/icons", "/usr/share/icons"},
				Pixmaps:          []string{"/usr/local/share/pixmaps", "/usr/share/pixmaps"},
				ConfigHome:       "/home/ada/.config",
				Bin:              "/home/ada/.local/bin",
				UserApplications: "/home/ada/.local/share/applications",
				UserIcons:        "/home/ada/.local/share/icons/hicolor/scalable/apps",
				UserIconTheme:    "/home/ada/.local/share/icons/hicolor",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(envOf(tt.vars))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Resolve:\n got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestResolveNeedsAHome(t *testing.T) {
	for _, vars := range []map[string]string{{}, {"HOME": ""}, {"HOME": "home/ada"}} {
		_, err := Resolve(envOf(vars))
		errtest.Route(t, err, "Resolve.HomeNotAbsolute")
	}
}

func TestBinInPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		{"in PATH", "/usr/bin:/home/ada/.local/bin", true},
		{"with a slash at the end", "/home/ada/.local/bin/:/usr/bin", true},
		{"not in PATH", "/usr/bin:/home/ada/bin", false},
		{"an empty PATH", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := Resolve(envOf(map[string]string{"HOME": "/home/ada", "PATH": tt.path}))
			if err != nil {
				t.Fatal(err)
			}
			if got := d.BinInPath(); got != tt.want {
				t.Errorf("BinInPath = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLocale(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"nothing", nil, ""},
		{"LANG", map[string]string{"LANG": "de_DE.UTF-8"}, "de_DE.UTF-8"},
		{"LC_MESSAGES before LANG", map[string]string{"LANG": "de_DE.UTF-8", "LC_MESSAGES": "fr_FR"}, "fr_FR"},
		{"LC_ALL before both", map[string]string{"LANG": "de_DE.UTF-8", "LC_MESSAGES": "fr_FR", "LC_ALL": "el_GR.UTF-8@euro"}, "el_GR.UTF-8@euro"},
		{"an empty LC_ALL is passed over", map[string]string{"LC_ALL": "", "LANG": "de"}, "de"},
		{"C is no locale", map[string]string{"LANG": "C"}, ""},
		{"C with an encoding", map[string]string{"LC_ALL": "C.UTF-8", "LANG": "de"}, ""},
		{"POSIX", map[string]string{"LC_MESSAGES": "POSIX", "LANG": "de"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Locale(envOf(tt.vars)); got != tt.want {
				t.Errorf("Locale = %q, want %q", got, tt.want)
			}
		})
	}
}
