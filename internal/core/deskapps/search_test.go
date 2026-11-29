// SPDX-License-Identifier: GPL-2.0-only

package deskapps

import (
	"reflect"
	"testing"
)

func TestSearch(t *testing.T) {
	apps := []App{
		{ID: "a.desktop", Kind: KindDesktop, Name: "Alpha Editor", GenericName: "Text Editor", Program: "/usr/bin/alpha", ProgramName: "alpha"},
		{ID: "curl", Kind: KindProgram, Name: "curl", Program: "/usr/bin/curl", ProgramName: "curl"},
		{ID: "f.desktop", Kind: KindDesktop, Name: "Firefox", Keywords: []string{"web", "Browser"}, Program: "/opt/moz/firefox", ProgramName: "firefox"},
		{ID: "h.desktop", Kind: KindDesktop, Name: "Helper", NoDisplay: true, Program: "/usr/bin/helper", ProgramName: "helper"},
		{ID: "t.desktop", Kind: KindDesktop, Name: "The Web Thing", Program: "/usr/bin/thing", ProgramName: "thing"},
		{ID: "web", Kind: KindProgram, Name: "web", Program: "/usr/bin/web", ProgramName: "web"},
	}
	tests := []struct {
		name   string
		text   string
		filter Filter
		hidden bool
		want   []string
	}{
		{"no text: the menu before the programs, each in its order", "", FilterAll, false, []string{"a.desktop", "f.desktop", "t.desktop", "curl", "web"}},
		{"the hidden ones", "", FilterAll, true, []string{"a.desktop", "f.desktop", "h.desktop", "t.desktop", "curl", "web"}},
		{"only the menu", "", FilterMenu, false, []string{"a.desktop", "f.desktop", "t.desktop"}},
		{"only the programs", "", FilterPrograms, false, []string{"curl", "web"}},
		{"the name, without case", "FIRE", FilterAll, false, []string{"f.desktop"}},
		{"the generic name", "text ed", FilterAll, false, []string{"a.desktop"}},
		{"a keyword, and names that begin with the text first", "web", FilterAll, false, []string{"web", "f.desktop", "t.desktop"}},
		{"the program's path", "/opt/moz", FilterAll, false, []string{"f.desktop"}},
		{"the program's name", "thing", FilterAll, false, []string{"t.desktop"}},
		{"spaces around the text", "  curl  ", FilterAll, false, []string{"curl"}},
		{"a filter with a text", "web", FilterMenu, false, []string{"f.desktop", "t.desktop"}},
		{"a hidden one is found only when asked for", "helper", FilterAll, false, []string{}},
		{"a hidden one, asked for", "helper", FilterAll, true, []string{"h.desktop"}},
		{"nothing matches", "zzz", FilterAll, true, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Search(apps, tt.text, tt.filter, tt.hidden)
			if !reflect.DeepEqual(ids(got), tt.want) {
				t.Errorf("Search = %v, want %v", ids(got), tt.want)
			}
		})
	}
	if got := Search(nil, "", FilterAll, true); got == nil || len(got) != 0 {
		t.Errorf("Search of nothing = %v", got)
	}
	if apps[0].ID != "a.desktop" || apps[5].ID != "web" {
		t.Error("Search changed the order of its input")
	}
}
