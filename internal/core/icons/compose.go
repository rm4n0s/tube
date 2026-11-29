// SPDX-License-Identifier: GPL-2.0-only

package icons

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/tube/internal/core/storage"
)

// The Tags of the errors of Compose.
const (
	// TagIconComposeCancelled is the Tag of a Compose whose context has ended.
	TagIconComposeCancelled = "IconComposeCancelled"
	// TagIconNameInvalid is the Tag of a launcher name that cannot be written into an icon.
	TagIconNameInvalid = "IconNameInvalid"
	// TagIconBadgeUnusable is the Tag of a badge that is not an SVG that can be drawn.
	TagIconBadgeUnusable = "IconBadgeUnusable"
)

// The limits of a source icon (docs/SPEC.md §21.5): a larger file or image is not used.
const (
	maxSourceBytes = 4 << 20
	maxPNGSide     = 4096
)

// The canvas of a launcher's icon and where the badge is on it (docs/SPEC.md §21.5): the badge is
// 45% of the canvas wide and touches its lower right corner.
const (
	canvasSize = "128"
	badgeSize  = "57.6"
	badgeAt    = "70.4"
)

// MarkPrefix starts the comment that is the first child of the root of every icon that Compose
// writes; the launcher's name follows it (docs/SPEC.md §21.4). gtube knows its own icons by it.
const MarkPrefix = "tube-launcher: "

// letterPrefix starts the ids of the letter icon. The ids of a source start with "s" and eight
// hexadecimal digits, and those of the badge with "tube-badge-", so no id of the three can be
// another's.
const letterPrefix = "tube-letter-"

// launcherName is a launcher name (docs/SPEC.md §21.1).
var launcherName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Compose writes the icon of a launcher (docs/SPEC.md §21.5): a canvas of 128 by 128 with the
// application's icon over all of it, or a letter when it has none that can be used, and the badge
// over the lower right corner, 45% of the canvas wide. name is the launcher's name, written into
// the comment that marks the icon as gtube's (MarkPrefix); letter is the text whose first
// character the letter icon shows, the name of the launcher in the menu. The result is drawn by
// librsvg and by Qt SVG, is the same for the same input, and ends with a new line.
//
// An SVG source (as Lookup found it) is read with encoding/xml, cleaned and put in as a nested
// <svg>; parseSVG says what is removed. The rules of its <style> are applied only when they are
// the color-scheme form of KDE's icons (parseStyleRules); any other <style> is lost, so an icon
// that depends on one may look different. A PNG source is put in as a data: URI of an <image>.
//
// A source that cannot be used (none, an XPM or another format, an SVG that is not well-formed,
// has no size or declares entities, a PNG that cannot be read, a file that is too large) is not
// a failure: the icon is the letter icon, and note says why, in a sentence for the user. With a
// source that is used, note is empty. The errors are a context that has ended, a name that is
// not a launcher name or has two hyphens in a row (it could not be in a comment), and a badge
// that cannot be drawn.
func Compose(ctx context.Context, source Source, badge []byte, name, letter string) (svg []byte, note string, err error) {
	if !launcherName.MatchString(name) || strings.Contains(name, "--") {
		return nil, "", errors.New(TagIconNameInvalid, "the launcher's name cannot be written into an icon", "name", name)
	}
	badgeSVG, reason := parseSVG(badge, "")
	if badgeSVG == nil {
		return nil, "", errors.New(TagIconBadgeUnusable, "the badge is not an SVG that can be drawn", "reason", reason)
	}
	content, reason := sourceNode(ctx, source)
	if err := ctx.Err(); err != nil {
		return nil, "", errors.NewErr(TagIconComposeCancelled, err)
	}
	switch {
	case content != nil:
	case reason == "":
		content, note = letterNode(name, letter), "The application has no icon, so the launcher's icon is a letter."
	default:
		content, note = letterNode(name, letter), "The application's icon cannot be used (it "+reason+"), so the launcher's icon is a letter."
	}

	root := element("svg",
		"xmlns", nsSVG, "xmlns:xlink", nsXLink,
		"width", canvasSize, "height", canvasSize, "viewBox", "0 0 "+canvasSize+" "+canvasSize)
	root.add(&node{comment: MarkPrefix + name}, content, badgeSVG.nested(badgeAt, badgeAt, badgeSize, badgeSize))
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	root.write(&b, 0, false)
	return []byte(b.String()), note, nil
}

// Picture writes an application's own icon, or an icon that gtube installed, as an SVG that a
// window draws (docs/SPEC.md §21.5, §21.6): the source over the canvas of a launcher's icon,
// read and cleaned as Compose does it, without a badge and without the mark of a launcher. ok is
// false, and the picture nil, when there is no source, when it cannot be used, and when ctx has
// ended: the window then draws a sign of its own. The result is the same for the same file.
func Picture(ctx context.Context, source Source) (svg []byte, ok bool) {
	content, _ := sourceNode(ctx, source)
	if content == nil || ctx.Err() != nil {
		return nil, false
	}
	root := element("svg",
		"xmlns", nsSVG, "xmlns:xlink", nsXLink,
		"width", canvasSize, "height", canvasSize, "viewBox", "0 0 "+canvasSize+" "+canvasSize)
	root.add(content)
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	root.write(&b, 0, false)
	return []byte(b.String()), true
}

// sourceNode makes the nested <svg> of a source over the whole canvas. For a source that cannot
// be used the node is nil and reason says why, in words that end the sentence "the application's
// icon cannot be used: it ..."; for no source at all both are empty.
func sourceNode(ctx context.Context, source Source) (content *node, reason string) {
	if !source.Found() {
		return nil, ""
	}
	if source.Format != FormatSVG && source.Format != FormatPNG {
		return nil, "is in a format that gtube cannot draw"
	}
	data, err := storage.ReadFile(ctx, source.Path, maxSourceBytes)
	if err != nil {
		if appErr, ok := errors.FromError(err); ok && appErr.Tag == storage.TagFileTooLarge {
			return nil, "is larger than 4 MiB"
		}
		return nil, "cannot be read"
	}
	if source.Format == FormatSVG {
		sum := sha256.Sum256(data)
		parsed, reason := parseSVG(data, "s"+hex.EncodeToString(sum[:4])+"-")
		if parsed == nil {
			return nil, reason
		}
		return parsed.nested("0", "0", canvasSize, canvasSize), ""
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "is not a PNG image"
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPNGSide || cfg.Height > maxPNGSide {
		return nil, "is wider or higher than 4096 pixels"
	}
	w, h := strconv.Itoa(cfg.Width), strconv.Itoa(cfg.Height)
	return element("svg", "x", "0", "y", "0", "width", canvasSize, "height", canvasSize, "viewBox", "0 0 "+w+" "+h).add(
		element("image", "width", w, "height", h,
			"xlink:href", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(data))), ""
}

// palette is the pairs of colors of a letter icon's gradient (upper left, lower right). Every
// color has a contrast of at least 4.5 with the white letter (WCAG AA).
var palette = [8][2]string{
	{"#2563eb", "#1e3a8a"}, // blue
	{"#7c3aed", "#4c1d95"}, // violet
	{"#a21caf", "#701a75"}, // magenta
	{"#dc2626", "#991b1b"}, // red
	{"#c2410c", "#7c2d12"}, // orange
	{"#15803d", "#14532d"}, // green
	{"#0f766e", "#134e4a"}, // teal
	{"#0e7490", "#164e63"}, // cyan
}

// letterNode draws the icon of a launcher whose application has no icon that can be used
// (docs/SPEC.md §21.5): a rounded square in a color of the palette that follows from the
// launcher's name alone, with the first character of letter in white. The same name and letter
// give the same icon.
func letterNode(name, letter string) *node {
	sum := sha256.Sum256([]byte(name))
	colors := palette[int(sum[0])%len(palette)]
	gradient := element("linearGradient", "id", letterPrefix+"background", "x1", "0", "y1", "0", "x2", "1", "y2", "1").add(
		element("stop", "offset", "0", "stop-color", colors[0]),
		element("stop", "offset", "1", "stop-color", colors[1]),
	)
	return element("g").add(
		element("defs").add(gradient),
		element("rect", "x", "6", "y", "6", "width", "116", "height", "116", "rx", "28", "fill", "url(#"+letterPrefix+"background)"),
		element("text", "x", "62", "y", "76", "text-anchor", "middle",
			"font-family", "sans-serif", "font-size", "64", "font-weight", "bold", "fill", "#ffffff").
			add(&node{text: initial(letter)}),
	)
}

// initial returns the first character of text, without the spaces before it, in upper case; "?"
// for a text that is empty or does not begin with a character that can be printed.
func initial(text string) string {
	r, size := utf8.DecodeRuneInString(strings.TrimSpace(text))
	if size == 0 || r == utf8.RuneError || !unicode.IsPrint(r) {
		return "?"
	}
	return string(unicode.ToUpper(r))
}
