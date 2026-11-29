// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/services"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/apptest"
)

func TestTheProfilesPageShowsTheSnapshot(t *testing.T) {
	w := sample(t)
	for _, want := range []string{
		"Home", "home.example.net:1194 udp", "1 hour ago",
		"Work", "vpn1.example.com:1194 udp +1", "asks for a password", "3 days ago",
		"work-backup", "backup.example.com:1194 udp", "never",
		"0123456789abcdef", "broken: its profile cannot be read: a mistake on line 3",
		"Connect and run firefox", "Add", "Details", "Delete",
	} {
		if !w.has(want) {
			t.Errorf("the page does not show %q", want)
		}
	}
	if w.has(noProfiles) {
		t.Error("the page says that there is no profile")
	}
}

func TestAProfileWhosePasswordIsRemembered(t *testing.T) {
	fake := apptest.Sample()
	fake.Snap.Profiles[2].HasPassword = true
	w := open(t, fake, fake)
	if !w.has("password remembered") || w.has("asks for a password") {
		t.Error("the row does not say that the password is remembered")
	}
}

func TestTheProfileUsedLastIsSelected(t *testing.T) {
	tests := []struct {
		name string
		// change changes the sample before the window opens.
		change func(f *apptest.Fake)
		want   string
	}{
		{"the one used last", func(*apptest.Fake) {}, "id-home"},
		{"another one used last", func(f *apptest.Fake) { f.Snap.Profiles[3].LastUsed = apptest.SampleTime }, "id-work-backup"},
		{"none was used: the first", func(f *apptest.Fake) {
			for i := range f.Snap.Profiles {
				f.Snap.Profiles[i].LastUsed = time.Time{}
			}
		}, "0123456789abcdef"},
		{"no profile", func(f *apptest.Fake) { f.Snap.Profiles = nil }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Sample()
			tt.change(fake)
			w := open(t, fake, fake)
			if got := w.shell().selected; got != tt.want {
				t.Errorf("selected %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAClickSelectsAProfile(t *testing.T) {
	w := sample(t)
	w.tap(keyProfileRow + "id-work")
	if got := w.shell().selected; got != "id-work" {
		t.Errorf("selected %q, want id-work", got)
	}
	// The selected row has a check mark: color is only an addition.
	row := gluttertest.Descendant(key(keyProfileRow+"id-work"), gluttertest.ByIcon(m.Icons.CheckCircle()))
	if !w.ts.Exists(row) {
		t.Error("the selected row has no check mark")
	}
	if w.ts.Exists(gluttertest.Descendant(key(keyProfileRow+"id-home"), gluttertest.ByIcon(m.Icons.CheckCircle()))) {
		t.Error("the row that is no longer selected has a check mark")
	}
}

func TestTheArrowsMoveTheSelection(t *testing.T) {
	w := sample(t)
	steps := []struct {
		key  services.LogicalKeyboardKey
		want string
	}{
		{services.LogicalKeyboardKeyArrowDown, "id-work"},
		{services.LogicalKeyboardKeyArrowDown, "id-work-backup"},
		{services.LogicalKeyboardKeyArrowUp, "id-work"},
		{services.LogicalKeyboardKeyArrowUp, "id-home"},
		{services.LogicalKeyboardKeyArrowUp, "0123456789abcdef"},
		{services.LogicalKeyboardKeyArrowUp, "0123456789abcdef"},
	}
	for i, st := range steps {
		w.ts.SendKeyEvent(st.key)
		w.ts.Pump()
		if got := w.shell().selected; got != st.want {
			t.Fatalf("step %d: selected %q, want %q", i, got, st.want)
		}
	}
}

func TestABrokenProfileCanOnlyBeDeleted(t *testing.T) {
	w := sample(t)
	w.tap(keyProfileRow + "0123456789abcdef")
	enabled := func(name string) bool {
		switch b := w.ts.Widget(key(name)).(type) {
		case *m.FilledButton:
			return b.OnPressed() != nil
		case *m.OutlinedButton:
			return b.OnPressed() != nil
		}
		t.Fatalf("%s is not a button", name)
		return false
	}
	for name, want := range map[string]bool{keyProfilesConnect: false, keyProfilesDetails: false, keyProfilesDelete: true} {
		if got := enabled(name); got != want {
			t.Errorf("%s can be pressed: %v, want %v", name, got, want)
		}
	}
}

func TestDeleteAsksFirst(t *testing.T) {
	const call = "DeleteProfile(id-home)"
	tests := []struct {
		name   string
		answer string
		want   bool
	}{
		{"cancel", keyQuestionCancel, false},
		{"delete", keyQuestionYes, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sample(t)
			w.tap(keyProfilesDelete)
			w.until("the question", func() bool { return w.hasPart(`Delete the profile "Home"?`) })
			if w.called(call) {
				t.Fatal("the profile was deleted before the answer")
			}
			w.tap(tt.answer)
			w.until("the question to close", func() bool { return !w.hasPart(`Delete the profile "Home"?`) })
			if !tt.want {
				w.ts.Pump(50 * time.Millisecond)
				if w.called(call) {
					t.Error("the profile was deleted after Cancel")
				}
				return
			}
			w.until("the delete", func() bool { return w.called(call) })
			// The application's change brings the list without the profile.
			w.fake.Change(func(f *apptest.Fake) { f.Snap.Profiles = append(f.Snap.Profiles[:1:1], f.Snap.Profiles[2:]...) })
			w.fake.Emit()
			w.until("the row to go", func() bool { return !w.has("home.example.net:1194 udp") })
			if !w.has(`Deleted "Home".`) {
				t.Error("the message line does not say that it was deleted")
			}
			// Another profile is selected now: the one that was used last of what is left.
			if got := w.shell().selected; got != "id-work" {
				t.Errorf("selected %q after the delete, want id-work", got)
			}
		})
	}
}

func TestAnErrorIsShownAndTheNextActionClearsIt(t *testing.T) {
	fake := apptest.Sample()
	fake.Fail = map[string]error{"DeleteProfile": &errors.Error{Tag: "TestRefused", Message: "the folder cannot be removed"}}
	w := open(t, fake, fake)
	w.tap(keyProfilesDelete)
	w.until("the question", func() bool { return w.hasPart(`Delete the profile "Home"?`) })
	w.tap(keyQuestionYes)
	w.until("the error", func() bool { return w.hasPart("Error: the folder cannot be removed") })
	if !w.has("Error: the folder cannot be removed (TestRefused)") {
		t.Error("the error is not the sentence of app.Explain")
	}
	// The buttons work again, and the next click clears the line.
	w.tap(keyProfileRow + "id-work")
	if w.hasPart("Error:") {
		t.Error("the error is still shown after a click")
	}
}

func TestNoProfiles(t *testing.T) {
	fake := apptest.Empty()
	w := open(t, fake, fake)
	if !w.has(noProfiles) {
		t.Errorf("the page does not say %q", noProfiles)
	}
	if got := w.ts.Widget(key(keyProfilesDelete)).(*m.OutlinedButton).OnPressed(); got != nil {
		t.Error("Delete can be pressed with no profile")
	}
}

func TestTheSnapshotIsReadAgainAfterAChange(t *testing.T) {
	w := sample(t)
	// The snapshot that the window has shares its profiles with the fake's: a new list.
	w.fake.Change(func(f *apptest.Fake) {
		f.Snap.Profiles = append([]app.Profile(nil), f.Snap.Profiles...)
		f.Snap.Profiles[1].Name = "Home (renamed)"
	})
	w.fake.Emit()
	w.until("the new name", func() bool { return w.has("Home (renamed)") })
}

// TestTheErrorOfACommandStartsAtThePage shows that the route of an error that a command of the
// application makes, in the goroutine that runs it, starts at the method of the shell that
// asked for the command (CLAUDE.md "Error handling", "Goroutines").
func TestTheErrorOfACommandStartsAtThePage(t *testing.T) {
	tests := []struct {
		name string
		on   string
		// ask makes the window ask for the command.
		ask func(w *window)
		// where reads the error where the window keeps it: the shell, when nil.
		where     func(w *window) error
		wantRoute string
	}{
		{
			name: "reading the snapshot", on: "Snapshot",
			ask:       func(w *window) { w.fake.Emit() },
			wantRoute: "shellState.reload->",
		},
		{
			name: "deleting a profile", on: "DeleteProfile",
			ask: func(w *window) {
				w.tap(keyProfilesDelete)
				w.until("the question", func() bool { return w.hasPart(`Delete the profile "Home"?`) })
				w.tap(keyQuestionYes)
			},
			wantRoute: "shellState.deleteProfile->",
		},
		{
			name: "adding a profile", on: "AddProfile",
			ask: func(w *window) {
				openAddDialog(w)
				w.ts.EnterText(key(keyAddFile), "/x/lab.ovpn")
				w.tap(keyAddSubmit)
			},
			where:     func(w *window) error { return addDialog(w).err },
			wantRoute: "addDialogState.submit->",
		},
		{
			name: "renaming a profile", on: "RenameProfile",
			ask:       func(w *window) { changeText(w, keyProfileRename) },
			where:     fieldError,
			wantRoute: "fieldDialogState.submit->",
		},
		{
			name: "setting the user name", on: "SetUsername",
			ask:       func(w *window) { changeText(w, keyProfileUsername) },
			where:     fieldError,
			wantRoute: "fieldDialogState.submit->",
		},
		{
			name: "setting the DNS servers", on: "SetDNS",
			ask:       func(w *window) { changeText(w, keyProfileDNS) },
			where:     fieldError,
			wantRoute: "fieldDialogState.submit->",
		},
		{
			name: "forgetting the password", on: "ForgetPassword",
			ask: func(w *window) {
				openDetails(w, "id-work")
				w.tap(keyProfileForget)
				w.until("the question", func() bool { return w.hasPart("Forget the password of") })
				w.tap(keyQuestionYes)
			},
			wantRoute: "shellState.forget->",
		},
		{
			name: "connecting", on: "Connect",
			ask:       func(w *window) { connectProfile(w, "id-home") },
			wantRoute: "shellState.startConnect->shellState.connect->",
		},
		{
			name: "starting the application", on: "Start",
			ask:       func(w *window) { connectProfile(w, "id-home") },
			wantRoute: "shellState.start->",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Sample()
			fake.Snap.Profiles[2].HasPassword = true
			bad := &failing{Fake: fake}
			w := open(t, bad, fake)
			bad.on = tt.on
			where := tt.where
			if where == nil {
				where = func(w *window) error { return w.shell().err }
			}
			tt.ask(w)
			w.until("the error", func() bool { return where(w) != nil })
			wantRoute(t, where(w), tt.wantRoute, "GoErr->", "failing."+tt.on+".TestCommandFailed")
			w.ts.Pump()
			if !w.hasPart("Error:") {
				t.Error("the error is not shown")
			}
		})
	}
}

func TestGoldenProfiles(t *testing.T) {
	tests := []struct {
		name string
		dark bool
		// prepare brings the window to what the image shows.
		prepare func(w *window)
	}{
		{"profiles", false, func(*window) {}},
		{"profiles-dark", true, func(*window) {}},
		{"profiles-question", false, func(w *window) {
			w.tap(keyProfileRow + "id-work")
			w.tap(keyProfilesDelete)
			w.until("the question", func() bool { return w.hasPart(`Delete the profile "Work"?`) })
			w.ts.PumpAndSettle()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Sample()
			w := open(t, fake, fake)
			if tt.dark {
				// The change of the theme is drawn over a moment.
				dark(w.ts)
				w.ts.PumpAndSettle()
			}
			tt.prepare(w)
			w.ts.MatchesGolden(tt.name)
			if tt.name == "profiles" {
				w.proof("9.2-profiles")
			}
		})
	}
}

func TestGoldenProfilesEmpty(t *testing.T) {
	fake := apptest.Empty()
	w := open(t, fake, fake)
	w.ts.MatchesGolden("profiles-empty")
}

// changeText opens the page of the profile Work and saves the dialog of one of its texts.
func changeText(w *window, button string) {
	w.t.Helper()
	openDetails(w, "id-work")
	w.tap(button)
	w.until("the dialog", func() bool { return w.ts.Exists(key(keyFieldText)) })
	w.tap(keyFieldSave)
}

// fieldError is the error that the open dialog of one text keeps.
func fieldError(w *window) error {
	return gluttertest.StateOf[*fieldDialogState](w.ts, gluttertest.ByType[*FieldDialog]()).err
}
