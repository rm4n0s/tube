// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/apptest"
)

// openDetails opens the page of the profile.
func openDetails(w *window, id string) {
	w.t.Helper()
	w.tap(keyProfileRow + id)
	w.tap(keyProfilesDetails)
	w.until("the profile's page", func() bool { return w.shell().page == pageProfile })
	w.ts.PumpAndSettle()
}

func TestTheProfilesPageOfAProfile(t *testing.T) {
	tests := []struct {
		name string
		id   string
		// change changes the sample before the window opens.
		change  func(f *apptest.Fake)
		want    []string
		wantNot []string
	}{
		{
			name: "a profile with a password", id: "id-work", change: func(*apptest.Fake) {},
			want: []string{
				"Work", "vpn1.example.com:1194 udp\nvpn2.example.com:443 tcp", "a user name and a password", "ada", "asked each time",
				"10.0.0.53", "3 days ago", "ca.crt, client.crt, client.key", "persist-key, persist-tun",
				"Rename", "User name", "DNS servers", "Delete", "Connect and run firefox",
			},
			wantNot: []string{"Forget the password"},
		},
		{
			name: "its password is remembered", id: "id-work",
			change:  func(f *apptest.Fake) { f.Snap.Profiles[2].HasPassword = true },
			want:    []string{"remembered", "Forget the password"},
			wantNot: []string{"asked each time"},
		},
		{
			name: "a profile with a certificate only", id: "id-home", change: func(*apptest.Fake) {},
			want:    []string{"Home", "home.example.net:1194 udp", "a certificate only", "not remembered", "from the VPN", "inside the profile"},
			wantNot: []string{"Password", "Ignored options", "Forget the password"},
		},
		{
			name: "without an application", id: "id-home", change: func(f *apptest.Fake) { f.Snap.Target = nil },
			want: []string{"Home"}, wantNot: []string{"Connect and run firefox"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Sample()
			tt.change(fake)
			w := open(t, fake, fake)
			openDetails(w, tt.id)
			for _, text := range tt.want {
				if !w.has(text) {
					t.Errorf("the page does not show %q", text)
				}
			}
			for _, text := range tt.wantNot {
				if w.has(text) {
					t.Errorf("the page shows %q", text)
				}
			}
		})
	}
}

func TestEnterOpensTheProfilesPageWithoutAnApplication(t *testing.T) {
	fake := apptest.Sample()
	fake.Snap.Target = nil
	w := open(t, fake, fake)
	// A double click is two clicks within half a second of the clock.
	w.tap(keyProfileRow + "id-work")
	w.clock.Advance(300 * time.Millisecond)
	w.tap(keyProfileRow + "id-work")
	if w.shell().page != pageProfile || w.shell().detailsID != "id-work" {
		t.Fatalf("a double click did not open the profile's page: page %v of %q", w.shell().page, w.shell().detailsID)
	}
	w.tap(keyProfileBack)
	if w.shell().page != pageProfiles {
		t.Fatal("the arrow did not go back")
	}
	// Two clicks that are far apart only select.
	w.tap(keyProfileRow + "id-home")
	w.clock.Advance(time.Second)
	w.tap(keyProfileRow + "id-home")
	if w.shell().page != pageProfiles {
		t.Error("two slow clicks opened the profile's page")
	}
}

func TestChangingATextOfAProfile(t *testing.T) {
	tests := []struct {
		name string
		// button opens the dialog; start is what its field has.
		button, start string
		typed         string
		wantCall      string
		wantMessage   string
	}{
		{"rename", keyProfileRename, "Work", " Office ", "RenameProfile(id-work, Office)", "The profile is renamed."},
		{"user name", keyProfileUsername, "ada", "grace", "SetUsername(id-work, grace)", "The user name is saved."},
		{"no user name", keyProfileUsername, "ada", "", "SetUsername(id-work, )", "The user name is saved."},
		{"DNS servers", keyProfileDNS, "10.0.0.53", "9.9.9.9 1.1.1.1", "SetDNS(id-work, 9.9.9.9 1.1.1.1)", "The DNS servers are saved."},
	}
	for _, tt := range tests {
		for _, save := range []bool{true, false} {
			name := tt.name + ", saved"
			if !save {
				name = tt.name + ", cancelled"
			}
			t.Run(name, func(t *testing.T) {
				w := sample(t)
				openDetails(w, "id-work")
				w.tap(tt.button)
				w.until("the dialog", func() bool { return w.ts.Exists(key(keyFieldText)) })
				field := w.ts.Widget(key(keyFieldText)).(*m.TextField)
				if got := field.Controller().Text(); got != tt.start {
					t.Errorf("the field starts with %q, want %q", got, tt.start)
				}
				w.ts.EnterText(key(keyFieldText), tt.typed)
				if !save {
					w.tap(keyFieldCancel)
					w.until("the dialog to close", func() bool { return !w.ts.Exists(key(keyFieldText)) })
					w.ts.Pump(50 * time.Millisecond)
					if len(w.fake.Calls()) != 0 {
						t.Errorf("the application was called after Cancel: %v", w.fake.Calls())
					}
					return
				}
				w.tap(keyFieldSave)
				w.until("the change", func() bool { return w.called(tt.wantCall) })
				w.until("the dialog to close", func() bool { return !w.ts.Exists(key(keyFieldText)) })
				w.until("the message", func() bool { return w.has(tt.wantMessage) })
			})
		}
	}
}

func TestAnErrorOfAChangeStaysInTheDialog(t *testing.T) {
	fake := apptest.Sample()
	fake.Fail = map[string]error{"RenameProfile": &errors.Error{Tag: "ProfileNameTaken", Message: "another profile has that name"}}
	w := open(t, fake, fake)
	openDetails(w, "id-work")
	w.tap(keyProfileRename)
	w.until("the dialog", func() bool { return w.ts.Exists(key(keyFieldText)) })
	w.ts.EnterText(key(keyFieldText), "Home")
	w.tap(keyFieldSave)
	w.until("the error", func() bool { return w.hasPart("Error:") })
	if !w.ts.Exists(key(keyFieldText)) {
		t.Error("the dialog closed on an error")
	}
	if w.has("The profile is renamed.") {
		t.Error("the page says that the profile was renamed")
	}
}

func TestForgetThePassword(t *testing.T) {
	const question = `Forget the password of "Work"? Tube will ask for it the next time.`
	tests := []struct {
		name   string
		answer string
		want   bool
	}{
		{"cancel", keyQuestionCancel, false},
		{"forget", keyQuestionYes, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Sample()
			fake.Snap.Profiles[2].HasPassword = true
			w := open(t, fake, fake)
			openDetails(w, "id-work")
			w.tap(keyProfileForget)
			w.until("the question", func() bool { return w.has(question) })
			w.tap(tt.answer)
			w.until("the question to close", func() bool { return !w.has(question) })
			if !tt.want {
				w.ts.Pump(50 * time.Millisecond)
				if w.called("ForgetPassword(id-work)") {
					t.Error("the password was forgotten after Cancel")
				}
				return
			}
			w.until("the forgetting", func() bool { return w.called("ForgetPassword(id-work)") })
			w.until("the message", func() bool { return w.has(forgotPassword) })
		})
	}
}

func TestDeleteFromTheProfilesPage(t *testing.T) {
	w := sample(t)
	openDetails(w, "id-work")
	w.tap(keyProfileDelete)
	w.until("the question", func() bool { return w.hasPart(`Delete the profile "Work"?`) })
	w.tap(keyQuestionYes)
	w.until("the delete", func() bool { return w.called("DeleteProfile(id-work)") })
	// The page of a profile that is gone closes.
	w.fake.Change(func(f *apptest.Fake) { f.Snap.Profiles = append(f.Snap.Profiles[:2:2], f.Snap.Profiles[3:]...) })
	w.fake.Emit()
	w.until("the profiles", func() bool { return w.shell().page == pageProfiles })
	if !w.has(`Deleted "Work".`) {
		t.Error("the message line does not say that it was deleted")
	}
}

func TestABrokenProfilesPage(t *testing.T) {
	w := sample(t)
	// Details cannot be pressed for a broken profile; the page is reached when a profile
	// breaks while its page is open.
	openDetails(w, "id-work")
	// The snapshot that the window has shares its profiles with the fake's: a new list.
	w.fake.Change(func(f *apptest.Fake) {
		f.Snap.Profiles = append([]app.Profile(nil), f.Snap.Profiles...)
		f.Snap.Profiles[2].Broken = "its profile cannot be read"
	})
	w.fake.Emit()
	w.until("the reason", func() bool { return w.has("its profile cannot be read") })
	for name, want := range map[string]bool{keyProfileRename: false, keyProfileDNS: false, keyProfileConnect: false} {
		var pressed func()
		switch b := w.ts.Widget(key(name)).(type) {
		case *m.OutlinedButton:
			pressed = b.OnPressed()
		case *m.FilledButton:
			pressed = b.OnPressed()
		}
		if got := pressed != nil; got != want {
			t.Errorf("%s can be pressed: %v, want %v", name, got, want)
		}
	}
	if w.ts.Widget(key(keyProfileDelete)).(*m.OutlinedButton).OnPressed() == nil {
		t.Error("a broken profile cannot be deleted")
	}
}

func TestGoldenProfile(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(w *window)
	}{
		{"profile", func(*window) {}},
		{"profile-rename", func(w *window) {
			w.tap(keyProfileRename)
			w.until("the dialog", func() bool { return w.ts.Exists(key(keyFieldText)) })
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sample(t)
			openDetails(w, "id-work")
			tt.prepare(w)
			w.ts.PumpAndSettle()
			w.ts.MatchesGolden(tt.name)
			if tt.name == "profile" {
				w.proof("9.3-profile")
			}
		})
	}
}
