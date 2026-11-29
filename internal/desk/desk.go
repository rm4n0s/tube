// SPDX-License-Identifier: GPL-2.0-only

package desk

import (
	"context"
	"os"
	"sync"

	"github.com/rm4n0s/tube/internal/core/clock"
	"github.com/rm4n0s/tube/internal/core/deskapps"
	"github.com/rm4n0s/tube/internal/core/icons"
	"github.com/rm4n0s/tube/internal/core/launchers"
	"github.com/rm4n0s/tube/internal/core/storage"
)

// maxIconCache is the most bytes of pictures that the desk keeps between two scans.
const maxIconCache = 32 << 20

// Options say how the desk is opened.
type Options struct {
	// Env looks up the environment; nil is os.LookupEnv. It is read once, by Open.
	Env storage.Env
	// Clock is nil for the system's. It gives the time of a launcher's record.
	Clock clock.Clock
	// Gtube is the absolute path of the running program, which the launchers run.
	Gtube string
}

// Desk is gtube behind its menu window: the folders of the desktop, the applications that the
// last scan found, and the launchers. It is safe for several goroutines.
type Desk struct {
	opts   Options
	dirs   deskapps.Dirs
	locale string
	home   string
	store  *launchers.Store

	// writes holds one Scan, Install or Remove at a time, so that the state that one of them
	// makes is built on the state that the one before it left.
	writes sync.Mutex

	mu sync.Mutex
	// st is replaced, never changed.
	st *state
	// pictures are the applications' own icons that were asked for since the last scan, by
	// application; pictureBytes is their size.
	pictures     map[string]Icon
	pictureBytes int

	subsMu  sync.Mutex
	subs    map[int]func()
	nextSub int
}

// Open opens the desk: it reads the environment and the launchers, and looks for no application
// yet (Scan does). It creates nothing.
func Open(ctx context.Context, opts Options) (*Desk, error) {
	if opts.Env == nil {
		opts.Env = os.LookupEnv
	}
	if opts.Clock == nil {
		opts.Clock = clock.System()
	}
	dirs, err := deskapps.Resolve(opts.Env)
	if err != nil {
		return nil, err
	}
	own, err := storage.Resolve(opts.Env)
	if err != nil {
		return nil, err
	}
	d := &Desk{
		opts: opts, dirs: dirs, locale: deskapps.Locale(opts.Env), store: launchers.Open(own.Config),
		st: &state{}, pictures: map[string]Icon{}, subs: map[int]func(){},
	}
	d.home, _ = opts.Env("HOME")
	d.store.Now = opts.Clock.Now
	records, err := d.store.List(ctx)
	if err != nil {
		return nil, err
	}
	d.st = &state{records: records, marks: d.marksOf(records, nil, false)}
	return d, nil
}

// current is the state of this moment.
func (d *Desk) current() *state {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.st
}

// replace puts a new state in the place of the old one, and tells the subscribers.
func (d *Desk) replace(st *state, newScan bool) {
	d.mu.Lock()
	d.st = st
	if newScan {
		d.pictures, d.pictureBytes = map[string]Icon{}, 0
	}
	d.mu.Unlock()
	d.emit()
}

// marksOf looks at the files that the records name: whether the program of the application and
// the gtube of the launcher are still there. The program of a Flatpak application is flatpak,
// which stays when the application is removed: after a scan (scanned), such an application is
// gone when the scan did not find its entry.
func (d *Desk) marksOf(records []launchers.Record, apps []deskapps.App, scanned bool) map[string]marks {
	found := map[appKey]bool{}
	for _, a := range apps {
		found[keyOf(a)] = true
	}
	out := map[string]marks{}
	for _, r := range records {
		if r.Broken != "" {
			continue
		}
		var m marks
		if _, err := os.Stat(r.App.Program); err != nil {
			m.appMissing = true
		}
		if r.App.Flatpak != "" && scanned && !found[keyOfRecord(r)] {
			m.appMissing = true
		}
		if _, err := os.Stat(r.Gtube); err != nil || r.Gtube != d.opts.Gtube {
			m.otherGtube = true
		}
		out[r.Name] = m
	}
	return out
}

// Scan looks for the applications of the desktop and for the user's icon theme, and reads the
// launchers again (docs/SPEC.md §21.2). The list that it finds replaces the one before; when it
// fails, the one before stays. It reads many files: the caller runs it off the UI goroutine.
func (d *Desk) Scan(ctx context.Context) error {
	d.writes.Lock()
	defer d.writes.Unlock()
	apps, err := deskapps.Scan(ctx, d.dirs, d.locale)
	if err != nil {
		return err
	}
	theme := icons.CurrentTheme(ctx, d.dirs)
	records, err := d.store.List(ctx)
	if err != nil {
		return err
	}
	d.replace(&state{scanned: true, apps: apps, theme: theme, records: records, marks: d.marksOf(records, apps, true)}, true)
	return nil
}

// reload reads the launchers again after one was installed or removed. The caller holds writes.
func (d *Desk) reload(ctx context.Context) error {
	records, err := d.store.List(ctx)
	if err != nil {
		return err
	}
	old := d.current()
	d.replace(&state{scanned: old.scanned, apps: old.apps, theme: old.theme, records: records, marks: d.marksOf(records, old.apps, old.scanned)}, false)
	return nil
}

// Subscribe calls f after every change of the applications or of the launchers, on the goroutine
// that made the change. cancel ends it.
func (d *Desk) Subscribe(f func()) (cancel func()) {
	d.subsMu.Lock()
	defer d.subsMu.Unlock()
	d.nextSub++
	id := d.nextSub
	d.subs[id] = f
	return func() {
		d.subsMu.Lock()
		defer d.subsMu.Unlock()
		delete(d.subs, id)
	}
}

// emit calls the subscribers.
func (d *Desk) emit() {
	d.subsMu.Lock()
	subs := make([]func(), 0, len(d.subs))
	for _, f := range d.subs {
		subs = append(subs, f)
	}
	d.subsMu.Unlock()
	for _, f := range subs {
		f()
	}
}
