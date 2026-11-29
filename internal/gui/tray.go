// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/tube/internal/app"

	"github.com/rm4n0s/glutter/desktop"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/offscreen"
	"github.com/rm4n0s/glutter/svg"
	"github.com/rm4n0s/glutter/ui"
)

// keyTray is the key of the tray icon in the tree, for the tests.
const keyTray = "tray"

// The texts of the window that is hidden or minimized (docs/SPEC.md §20.5, §20.6).
const (
	trayShow        = "Show Tube"
	trayDisconnect  = "Disconnect"
	notifyShow      = "Show Tube"
	notifyAction    = "default"
	stopYes         = "Stop"
	logNotifyFailed = "a notification of the desktop failed; the next failures of this run are not logged"
	logTrayUnknown  = "the desktop did not say whether it shows tray icons; the window is minimized instead of hidden"
	logTrayIcon     = "the icon of the tray cannot be made; the window is minimized instead of hidden"
	logTrayLauncher = "the icon of the launcher cannot be drawn for the tray; the tray shows Tube's logo"
)

// trayPixels is the size in pixels at which the icon of a launcher is drawn for the tray: twice
// the largest picture of the tray, which Glutter scales down to each size.
const trayPixels = 96

// trayIconOf makes the icon of the tray from a square PNG image. An image that is not square is
// Glutter's error.
func trayIconOf(data []byte) (ui.WindowIcon, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return ui.WindowIcon{}, errors.NewErr("TrayIconDecodeFailed", err).SetMetadata("bytes", len(data))
	}
	b := img.Bounds()
	// The tray takes pixels that are not premultiplied, the rows from the top.
	pix := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(pix, pix.Bounds(), img, b.Min, draw.Src)
	return desktop.TrayIconFromRGBA(b.Dx(), pix.Pix)
}

// trayIconOfSVG makes the icon of the tray from an SVG picture: the icon of the launcher of the
// application, which the desk read and cleaned (docs/SPEC.md §20.5). The picture is drawn on the
// CPU in the middle of a square of trayPixels, with its proportions kept.
func trayIconOfSVG(data []byte) (ui.WindowIcon, error) {
	doc, err := svg.Parse(data)
	if err != nil {
		return ui.WindowIcon{}, err
	}
	size := doc.Size()
	side := max(size.Width, size.Height)
	// A picture without a size has nothing to scale; the test is written so that NaN fails it.
	if !(size.Width > 0 && size.Height > 0 && side < 1e9) {
		return ui.WindowIcon{}, errors.New("TrayIconEmpty", "the picture of the tray has no size", "width", size.Width, "height", size.Height)
	}
	scale := trayPixels / side
	rec := ui.NewPictureRecorder()
	c := ui.NewCanvas(rec)
	c.Translate((trayPixels-size.Width*scale)/2, (trayPixels-size.Height*scale)/2)
	c.ScaleUniform(scale)
	c.DrawPicture(doc.PictureAt(scale))
	img, err := rec.EndRecording().ToImage(trayPixels, trayPixels, ui.ToImageOpts{Rasterizer: offscreen.NewRasterizer()})
	if err != nil {
		return ui.WindowIcon{}, err
	}
	defer img.Dispose()
	pix, err := img.ToByteData(ui.ImageByteFormatRawStraightRGBA)
	if err != nil {
		return ui.WindowIcon{}, err
	}
	return desktop.TrayIconFromRGBA(trayPixels, pix)
}

// trayWord is the state of the VPN in the texts of the tray: the word of the first line of the
// run screen, without the time, which a hidden window cannot count.
func trayWord(st app.RunState) string {
	switch st.State {
	case "connected":
		return "connected"
	case "reconnecting":
		return "connecting again…"
	case "refused":
		return "login refused"
	}
	return "disconnected"
}

// trayLine says what runs through which VPN and in which state: the line of the tray's menu
// that cannot be clicked, and, after "Tube: ", the tooltip of the icon (docs/SPEC.md §20.5).
func trayLine(st app.RunState) string {
	line := st.AppName
	if st.ProfileName != "" {
		line += " through " + st.ProfileName
	}
	return line + ", " + trayWord(st)
}

// stopLabel is the item of the tray's menu that stops the application.
func stopLabel(st app.RunState) string { return "Stop " + st.AppName + " and quit" }

// stateNotice is what a notification says about a change of the VPN's state while the window
// is away, or "" for a change that gets none (docs/SPEC.md §20.5).
func stateNotice(st app.RunState) string {
	switch st.State {
	case "reconnecting":
		return st.AppName + " has no network: the VPN ended. Tube is connecting again."
	case "connected":
		return st.AppName + " is connected again through " + st.ProfileName + "."
	case "refused":
		return st.AppName + " has no network: the VPN refused the login. Open Tube to log in again."
	}
	return ""
}

// logWarn writes a line to the log of the shell, when it has one.
func (s *shellState) logWarn(text string, err error) {
	if l := s.Widget().logger; l != nil {
		l.Warn(text, "err", err)
	}
}

// drawLauncherIcon draws the icon of the application's launcher for the tray, off the UI
// goroutine, and puts it in the place of Tube's logo. An icon that cannot be drawn leaves the
// logo, and goes to the log.
func (s *shellState) drawLauncherIcon() {
	data := s.Widget().trayIcon
	if len(data) == 0 {
		return
	}
	var icon ui.WindowIcon
	s.GoErr(func(context.Context) error {
		var err error
		icon, err = trayIconOfSVG(data)
		return err
	}, func(err error) {
		if err != nil {
			s.logWarn(logTrayLauncher, err)
			return
		}
		s.SetState(func() { s.trayIcon, s.hasIcon = icon, true })
	})
}

// askTray asks the desktop whether it shows tray icons, when the run screen opens: the icon is
// placed only where it is shown (docs/SPEC.md §20.5).
func (s *shellState) askTray() {
	bc := s.Context()
	shown := false
	s.GoErr(func(ctx context.Context) error {
		var err error
		shown, err = desktop.TrayAvailable(ctx, bc)
		return err
	}, func(err error) {
		if err != nil {
			s.logWarn(logTrayUnknown, err)
		}
		s.SetState(func() { s.hasTray, s.trayAsked = shown && err == nil, true })
	})
}

// trayPlaced says whether the tray icon is in the tree: the application runs, the desktop
// shows tray icons, and Tube has its icon.
func (s *shellState) trayPlaced() bool {
	return s.result.Started && !ended(s.run) && s.hasTray && s.hasIcon
}

// trayItem is a line of the tray's menu; a line without do cannot be clicked.
type trayItem struct {
	label string
	do    func()
}

// trayItems are the lines of the tray's menu for the run state: Show Tube, the line that says
// the state, Disconnect unless the application is disconnected already, and the stop
// (docs/SPEC.md §20.5).
func (s *shellState) trayItems() []trayItem {
	st := s.run
	items := []trayItem{{trayShow, s.showWindow}, {trayLine(st), nil}}
	if st.State != "disconnected" {
		items = append(items, trayItem{trayDisconnect, s.disconnectNow})
	}
	return append(items, trayItem{stopLabel(st), func() { s.SetState(s.stop) }})
}

// tray is the tray icon of the run: the icon of the application's launcher, else Tube's logo, with what runs as its tooltip and its menu
// (docs/SPEC.md §20.5). It draws nothing in the window.
func (s *shellState) tray() m.Widget {
	var menu []desktop.TrayMenuEntry
	for _, it := range s.trayItems() {
		menu = append(menu, desktop.NewTrayMenuItem(it.label, it.do, desktop.TrayMenuItemOpts{Disabled: it.do == nil}))
	}
	return desktop.NewSystemTray(s.trayIcon, nil, desktop.SystemTrayOpts{
		Key:        m.NewValueKey(keyTray),
		Title:      title,
		Tooltip:    title + ": " + trayLine(s.run),
		OnActivate: s.showWindow,
		Menu:       menu,
	})
}

// window is the controller of gtube's window, or nil where the platform has none.
func (s *shellState) window() *m.RegularWindowController {
	c, _ := s.binding.WindowingOwner().ImplicitWindowController()
	return c
}

// away says whether the window is hidden or minimized: what changes meanwhile is told by a
// notification of the desktop. A minimized window is back when it got the focus again.
func (s *shellState) away() bool {
	c := s.window()
	return c != nil && (c.IsHidden() || c.IsMinimized())
}

// showWindow brings the window back as it was, and asks for the focus.
func (s *shellState) showWindow() {
	if c := s.window(); c != nil {
		c.SetHidden(false)
		c.Activate()
	}
}

// exitRequested is the close button of the window. Before the application runs, and once it
// is being stopped or has ended, the window closes and gtube ends. While the application runs,
// closing does not stop it: the window leaves the screen, and the application and the VPN go
// on (docs/SPEC.md §20.5, D45).
func (s *shellState) exitRequested() ui.AppExitResponse {
	if !s.result.Started || s.ending || s.stopping || ended(s.run) {
		return ui.AppExitResponseExit
	}
	// The end of the desktop's session is not the close button: gtube ends, and stops the
	// application as a signal does (docs/SPEC.md §20.6).
	if s.binding.PlatformDispatcher().ExitRequestReason() == ui.AppExitReasonSessionEnd {
		return ui.AppExitResponseExit
	}
	s.leaveTheScreen()
	return ui.AppExitResponseCancel
}

// leaveTheScreen hides the window when the desktop shows Tube's tray icon, and minimizes it
// when it does not, so that the task bar can bring it back. The desktop is asked again, because
// a panel can end while the application runs: a hidden window without an icon could not be
// brought back.
func (s *shellState) leaveTheScreen() {
	if s.leaving {
		return
	}
	s.leaving = true
	bc := s.Context()
	// Without the icon in the tree there is nothing to ask: the window is minimized.
	placed, shown := s.trayPlaced(), false
	s.GoErr(func(ctx context.Context) error {
		if !placed {
			return nil
		}
		var err error
		shown, err = desktop.TrayAvailable(ctx, bc)
		return err
	}, func(err error) {
		s.leaving = false
		if err != nil {
			s.logWarn(logTrayUnknown, err)
		}
		c := s.window()
		// The application may have ended, or the window may have been asked to stop it, meanwhile.
		if c == nil || s.ending || s.stopping || ended(s.run) {
			return
		}
		name := s.run.AppName
		if shown && err == nil && s.trayPlaced() {
			c.SetHidden(true)
			if !s.toldHidden {
				s.toldHidden = true
				s.notify("Tube keeps " + name + " running. Its icon is in the tray.")
			}
			return
		}
		c.SetMinimized(true)
		if !s.toldMinimized {
			s.toldMinimized = true
			s.SetState(func() {
				s.setMessage("This desktop shows no tray icons: Tube stays minimized while " + name + " runs.")
			})
		}
	})
}

// notify shows a notification of the desktop; a click on it shows the window. The text has
// only what the core made safe to draw, and never a secret. The notifications are shown one
// after the other, in the order of what happened: the last one says what is true now.
func (s *shellState) notify(text string) {
	s.notes = append(s.notes, text)
	if !s.notifying {
		s.notifyNext()
	}
}

// notifyNext shows the oldest notification that waits. A desktop without notifications gets
// none: the first failure is logged, the next ones are not (docs/SPEC.md §20.5).
func (s *shellState) notifyNext() {
	if len(s.notes) == 0 {
		s.notifying = false
		return
	}
	text := s.notes[0]
	s.notes, s.notifying = s.notes[1:], true
	bc := s.Context()
	s.GoErr(func(ctx context.Context) error {
		_, err := desktop.ShowNotification(ctx, bc, title, desktop.NotificationOpts{
			Body:     text,
			Actions:  []desktop.NotificationAction{{ID: notifyAction, Label: notifyShow}},
			OnAction: func(string) { s.showWindow() },
		})
		return err
	}, func(err error) {
		if err != nil && !s.notifyFailed {
			s.notifyFailed = true
			s.logWarn(logNotifyFailed, err)
		}
		s.notifyNext()
	})
}

// stateChanged is a change of the VPN's state: while the window is away, a notification says
// what the application has now.
func (s *shellState) stateChanged() {
	if !s.away() {
		return
	}
	if text := stateNotice(s.run); text != "" {
		s.notify(text)
	}
}

// disconnectNow is Disconnect of the tray's menu: it takes the network away from the
// application without the question of the Network tab, which a hidden window cannot ask.
func (s *shellState) disconnectNow() {
	a := s.Widget().app
	if st := a.RunState(); ended(st) || st.State == "disconnected" {
		return
	}
	s.Go(func(context.Context) {
		a.Disconnect()
		s.SetState(s.readRun)
	})
}

// askStop is Stop of the run screen: a question, then the application is stopped
// (docs/SPEC.md §20.6).
func (s *shellState) askStop() {
	st := s.run
	if ended(st) || s.stopping {
		return
	}
	s.act(func() {})
	answer := ask(s.Context(), st.AppName+" is still running. Stop it and quit?", stopYes)
	s.Go(func(ctx context.Context) {
		select {
		case yes := <-answer:
			if yes {
				s.SetState(s.stop)
			}
		case <-ctx.Done():
		}
	})
}

// stop stops the application: SIGTERM, and SIGKILL five seconds later (docs/SPEC.md §12.4). The
// window ends when the application has ended. It runs inside SetState: after the question of
// the run screen, and for the item of the tray's menu, which asks nothing.
func (s *shellState) stop() {
	a := s.Widget().app
	if st := a.RunState(); s.stopping || ended(st) {
		return
	}
	s.stopping = true
	s.setMessage("Stopping " + s.run.AppName + "…")
	s.Go(func(context.Context) { a.Stop() })
}
