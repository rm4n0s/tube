// SPDX-License-Identifier: GPL-2.0-only

//go:build linux

package gui

import (
	"context"

	"github.com/rm4n0s/tube/internal/desk"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/svg"
)

// iconSize is the size of an icon in a list of the menu window, in logical pixels.
const iconSize = 36.0

// AppIconOpts are the optional parameters of NewAppIcon.
type AppIconOpts struct {
	Key m.Key
	// Size is the width and the height of the icon; the default is 36.
	Size float64
	// OnError is called, on the UI goroutine, when the picture could not be read or drawn.
	OnError func(err error)
}

// AppIcon draws a picture that the desk gives: an application's own icon, or the icon of a
// launcher (docs/SPEC.md §21.5). The desk is asked off the UI goroutine, and the picture, which
// is always an SVG, is drawn with Glutter's svg package. While the desk is asked, when there is
// no picture and when it cannot be drawn, it draws a plain sign.
type AppIcon struct {
	m.StatelessWidget
	load     func(ctx context.Context) (desk.Icon, error)
	identity string
	sign     m.IconData
	size     float64
	onError  func(err error)
}

// NewAppIcon creates the icon. load asks the desk; identity names what is asked, so that the
// desk is asked again only when it changes; sign is the plain sign.
func NewAppIcon(load func(ctx context.Context) (desk.Icon, error), identity string, sign m.IconData, opts ...AppIconOpts) *AppIcon {
	var o AppIconOpts
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.Size <= 0 {
		o.Size = iconSize
	}
	return &AppIcon{
		StatelessWidget: m.NewStatelessWidgetBase(m.WidgetOpts{Key: o.Key}),
		load:            load, identity: identity, sign: sign, size: o.Size, onError: o.OnError,
	}
}

// plainSign is the sign of an application or a launcher that has no picture to show.
func plainSign(sign m.IconData, size float64) m.Widget {
	return m.NewSizedBox(m.NewIcon(sign, m.IconOpts{Size: m.Some(size * 0.78)}),
		m.SizedBoxOpts{Width: m.Some(size), Height: m.Some(size)})
}

// picture draws a picture of the desk at a size, and the plain sign when it cannot be drawn.
func picture(icon desk.Icon, sign m.IconData, size float64, onError func(err error)) m.Widget {
	plain := plainSign(sign, size)
	if !icon.Found() {
		return plain
	}
	return svg.NewSvgPictureMemory(icon.SVG, svg.SvgPictureOpts{
		Width: m.Some(size), Height: m.Some(size), ExcludeFromSemantics: true,
		PlaceholderBuilder: func(m.BuildContext) m.Widget { return plain },
		ErrorBuilder: func(_ m.BuildContext, err error) m.Widget {
			if onError != nil {
				onError(err)
			}
			return plain
		},
	})
}

// Build builds the icon.
func (w *AppIcon) Build(m.BuildContext) m.Widget {
	sign, size, onError := w.sign, w.size, w.onError
	return m.NewFutureBuilder(w.load, func(_ m.BuildContext, snap m.AsyncSnapshot[desk.Icon]) m.Widget {
		if snap.HasError() {
			if onError != nil {
				onError(snap.Error())
			}
			return plainSign(sign, size)
		}
		if !snap.HasData() {
			return plainSign(sign, size)
		}
		return picture(snap.Data(), sign, size, onError)
	}, m.FutureBuilderOpts[desk.Icon]{Identity: w.identity})
}
