// SPDX-License-Identifier: GPL-2.0-only

package gui

import (
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/tube/internal/app"
	"github.com/rm4n0s/tube/internal/app/apptest"
)

// openAddDialog opens the add dialog of the window.
func openAddDialog(w *window) {
	w.t.Helper()
	w.tap(keyProfilesAdd)
	w.until("the add dialog", func() bool { return w.has("Add a profile") })
	w.ts.PumpAndSettle()
}

// addDialog is the state of the open add dialog.
func addDialog(w *window) *addDialogState {
	w.t.Helper()
	return gluttertest.StateOf[*addDialogState](w.ts, gluttertest.ByType[*AddDialog]())
}

func TestAddWithATypedPath(t *testing.T) {
	tests := []struct {
		name            string
		path, as, dns   string
		wantCall        string
		wantMessage     string
		submitWithEnter bool
	}{
		{"only the file", "/home/ada/vpn/lab.ovpn", "", "", "AddProfile(/home/ada/vpn/lab.ovpn, , , false)", `Added "lab".`, false},
		{"with a name and DNS servers", " ~/work.ovpn ", " Office ", "10.0.0.53, 9.9.9.9", "AddProfile(~/work.ovpn, Office, 10.0.0.53, 9.9.9.9, false)", `Added "Office".`, false},
		{"enter in the field adds", "/x/y.OVPN", "", "", "AddProfile(/x/y.OVPN, , , false)", `Added "y".`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sample(t)
			openAddDialog(w)
			w.ts.EnterText(key(keyAddFile), tt.path)
			w.ts.EnterText(key(keyAddName), tt.as)
			w.ts.EnterText(key(keyAddDNS), tt.dns)
			// The application has the new profile once it was added: the fake's snapshot is
			// read again only after the add.
			w.fake.Change(func(f *apptest.Fake) {
				f.Snap.Profiles = append(f.Snap.Profiles, app.Profile{ID: "id-new", Name: "new"})
			})
			if tt.submitWithEnter {
				addDialog(w).submit(false)
			} else {
				w.tap(keyAddSubmit)
			}
			w.until("the add", func() bool { return w.called(tt.wantCall) })
			w.until("the dialog to close", func() bool { return !w.has("Add a profile") })
			w.until("the message", func() bool { return w.has(tt.wantMessage) })
			w.until("the new profile in the list", func() bool { return w.has("new") })
			if got := w.shell().selected; got != "id-new" {
				t.Errorf("selected %q, want the new profile", got)
			}
		})
	}
}

func TestAddWithTheFileChooser(t *testing.T) {
	fake := apptest.Sample()
	fake.Snap.AddFolder = "/home/ada/Downloads"
	w := open(t, fake, fake)
	fd := w.ts.FakeDesktop()
	openAddDialog(w)
	w.tap(keyAddBrowse)
	fd.WaitFor("the file chooser", func() bool { return fd.PendingFileChoosers() == 1 })
	chooser := fd.FileChoosers()[0]
	if chooser.CurrentFolder != "/home/ada/Downloads" {
		t.Errorf("the chooser opens in %q, want the folder of the last add", chooser.CurrentFolder)
	}
	if chooser.Title != "Add an OpenVPN profile" || chooser.Multiple || chooser.Directory {
		t.Errorf("the chooser is %+v", chooser)
	}
	if len(chooser.Filters) != 2 || chooser.Filters[0].Name != "OpenVPN profiles (*.ovpn)" || chooser.Filters[1].Name != "All files" {
		t.Errorf("the filters are %+v", chooser.Filters)
	}
	fd.AnswerFileChooser("/home/ada/Downloads/my vpn.ovpn")
	w.until("the path in the field", func() bool { return addDialog(w).file.Text() == "/home/ada/Downloads/my vpn.ovpn" })
	// The hint of the name follows the file.
	if !w.has("my vpn") {
		t.Error("the name field does not hint the name of the file")
	}
	w.tap(keyAddSubmit)
	w.until("the add", func() bool { return w.called("AddProfile(/home/ada/Downloads/my vpn.ovpn, , , false)") })
}

func TestAddWithTheFileChooserCancelled(t *testing.T) {
	w := sample(t)
	fd := w.ts.FakeDesktop()
	openAddDialog(w)
	w.tap(keyAddBrowse)
	fd.WaitFor("the file chooser", func() bool { return fd.PendingFileChoosers() == 1 })
	fd.CancelFileChooser()
	w.until("the dialog to take clicks again", func() bool { return !addDialog(w).busy })
	if got := addDialog(w).file.Text(); got != "" {
		t.Errorf("the field has %q after a cancelled chooser", got)
	}
	if addDialog(w).problem != "" {
		t.Errorf("a cancelled chooser is shown as an error: %s", addDialog(w).problem)
	}
}

func TestAddWithoutAFile(t *testing.T) {
	w := sample(t)
	openAddDialog(w)
	w.tap(keyAddSubmit)
	if !w.has(noFile) {
		t.Errorf("the dialog does not say %q", noFile)
	}
	if len(w.fake.Calls()) != 0 {
		t.Errorf("the application was called: %v", w.fake.Calls())
	}
}

func TestAnErrorOfTheAddStaysInTheDialog(t *testing.T) {
	fake := apptest.Sample()
	fake.Fail = map[string]error{"AddProfile": &errors.Error{Tag: "ProfileDNSInvalid", Message: `"dns.example" is not an IP address`}}
	w := open(t, fake, fake)
	openAddDialog(w)
	w.ts.EnterText(key(keyAddFile), "/x/lab.ovpn")
	w.ts.EnterText(key(keyAddDNS), "dns.example")
	w.tap(keyAddSubmit)
	w.until("the error", func() bool { return w.hasPart("Error:") })
	if !w.has("Add a profile") {
		t.Error("the dialog closed on an error")
	}
	if got := addDialog(w).dns.Text(); got != "dns.example" {
		t.Errorf("the DNS field has %q after the error", got)
	}
	// Cancel closes the dialog, and nothing was added: no message, the same selection.
	w.tap(keyAddCancel)
	w.until("the dialog to close", func() bool { return !w.has("Add a profile") })
	if w.hasPart("Added") || w.shell().selected != "id-home" {
		t.Error("something was added")
	}
}

func TestAProfileThatRunsScriptsIsAskedAbout(t *testing.T) {
	const question = "This profile runs scripts (up, down). Tube never runs them, and sets the DNS of the application itself. Add it without them?"
	tests := []struct {
		name   string
		answer string
		want   bool
	}{
		{"no", keyQuestionCancel, false},
		{"yes", keyQuestionYes, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := apptest.Sample()
			fake.Fail = map[string]error{"AddProfile": errors.New("ProfileRunsScripts", "the profile runs scripts", "options", "up, down")}
			w := open(t, fake, fake)
			openAddDialog(w)
			w.ts.EnterText(key(keyAddFile), "/x/lab.ovpn")
			w.ts.EnterText(key(keyAddDNS), "10.0.0.53")
			w.tap(keyAddSubmit)
			w.until("the question", func() bool { return w.has(question) })
			if w.hasPart("Error:") {
				t.Error("a profile that runs scripts is shown as an error")
			}
			// The second add works.
			fake.Change(func(f *apptest.Fake) { f.Fail = nil })
			w.tap(tt.answer)
			w.until("the question to close", func() bool { return !w.has(question) })
			const second = "AddProfile(/x/lab.ovpn, , 10.0.0.53, true)"
			if !tt.want {
				w.ts.Pump(50 * time.Millisecond)
				if w.called(second) {
					t.Error("the profile was added after no")
				}
				if !w.has("Add a profile") {
					t.Error("the dialog closed after no")
				}
				return
			}
			// The DNS servers were kept for the second add.
			w.until("the add without scripts", func() bool { return w.called(second) })
			w.until("the dialog to close", func() bool { return !w.has("Add a profile") })
		})
	}
}

func TestGoldenAdd(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(w *window)
	}{
		{"add", func(w *window) {
			w.ts.EnterText(key(keyAddFile), "/home/ada/Downloads/office.ovpn")
		}},
		{"add-error", func(w *window) {
			w.fake.Change(func(f *apptest.Fake) {
				f.Fail = map[string]error{"AddProfile": &errors.Error{Tag: "ProfileDNSInvalid", Message: `"dns.example" is not an IP address`}}
			})
			w.ts.EnterText(key(keyAddFile), "/home/ada/Downloads/office.ovpn")
			w.ts.EnterText(key(keyAddDNS), "dns.example")
			w.tap(keyAddSubmit)
			w.until("the error", func() bool { return w.hasPart("Error:") })
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sample(t)
			openAddDialog(w)
			tt.prepare(w)
			w.ts.PumpAndSettle()
			// The cursor of the field blinks: the picture is taken with it hidden or shown, as
			// the clock of the test has it, which is the same every time.
			w.ts.MatchesGolden(tt.name)
			if tt.name == "add" {
				w.proof("9.3-add")
			}
		})
	}
}
