# assets

The files that are built into the programs (`embed`). Package `assets` imports nothing of Tube.

| File | What | Made with |
| --- | --- | --- |
| `tray.png` | Tube's logo, 64 by 64 pixels: the icon of gtube in the tray of the desktop (docs/SPEC.md §20.5) | `rsvg-convert -w 64 -h 64 docs/logo.svg -o assets/tray.png` |

Make a file again with its command when `docs/logo.svg` changes, and look at the result.
`rsvg-convert` is of librsvg (`sudo dnf install librsvg2-tools`); it is needed only to make the
files again, never to build or to test Tube.
