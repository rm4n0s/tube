# Fixtures of `icons`

Made for the tests, taken from Jailcat's tests with the package (`NOTICE`) and changed for Tube's badge.
Nothing here is an icon or a theme of a real machine, and nothing else uses these files.

- `fake/` is a small desktop that is only read: icon themes (`Test` inherits from `Parent`, which
  inherits from `hicolor`; themes that are broken on purpose), icons without a theme, pixmaps, and the
  settings files that name the icon theme.
- `compose/src/` are source icons: ordinary ones, one with ids and references, a hostile one (a script,
  event attributes, references that leave the file, a foreign object), ones that cannot be used.
- `compose/*.svg` are the golden icons that `Compose` writes for them, as text. Make them again with
  `go test ./internal/core/icons -run Golden -update-goldens`, read every changed file, and render it
  (`rsvg-convert -w 128 -o /tmp/x.png <file>`) to look at it.
