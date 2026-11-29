# assets

The files that are built into the programs (`embed`). Package `assets` imports nothing of Tube.

| File | What | Made with |
| --- | --- | --- |
| `tray.png` | Tube's logo, 64 by 64 pixels: the icon of gtube in the tray of the desktop, for an application without a launcher in the menu (docs/SPEC.md §20.5) | `rsvg-convert -w 64 -h 64 docs/logo.svg -o assets/tray.png` |
| `badge.svg` | Tube's logo for the corner of a launcher's icon, 64 by 64 (docs/SPEC.md §21.5): the drawing of the logo in a circle with a white rim | by hand, from `docs/logo.svg`: a circle of radius 30 around 32,32, filled with the logo's gradient `sky`, with a white stroke of 4; in it the logo's drawing (the group with `translate(0,-20)`) in `translate(4.352,4.352) scale(0.108)`; each `<use href="#wad">` written out as a group with the two paths of the wad (SVG 1.1 has no `href` without `xlink`); the ids `sky` and `pipe` renamed `tube-badge-sky` and `tube-badge-pipe`; no comment inside |

Make a file again, with its command or by its description, when `docs/logo.svg` changes, and look at the result (`rsvg-convert -w 256 assets/badge.svg -o /tmp/badge.png`).
`rsvg-convert` is of librsvg (`sudo dnf install librsvg2-tools`); it is needed only to make the
files again, never to build or to test Tube.
