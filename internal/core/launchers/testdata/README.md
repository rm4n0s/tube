# Golden files of `launchers`

What `Script` and `Entry` write for four applications that the tests make in Go (`helpers_test.go`),
compared with the text of docs/SPEC.md §21.4. Nothing here is a launcher of a real machine, and
nothing else uses these files. The home in them, `/home/ada`, is a name of the tests.

- `firefox.sh.golden`, `firefox.desktop.golden`: an application of the menu with a field code and
  three actions
- `code.sh.golden`, `code.desktop.golden`: an entry whose `Exec` has arguments of its own, and
  actions that run it with other arguments
- `curl.sh.golden`, `curl.desktop.golden`: a program of `PATH`, which has no desktop entry
- `flatpak-firefox.sh.golden`, `flatpak-firefox.desktop.golden`: a Flatpak application, whose
  program is `flatpak` and whose fixed arguments are `run`, the options and the application

Made again with `go test ./internal/core/launchers -update-goldens`; read every changed file.
