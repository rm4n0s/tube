# Fixtures of the proofs

`three-profiles/` is a configuration folder of Tube with three profiles, `Home`, `Work` (which asks for a user name and a password) and `Lab`, for the proofs of the TUI (`scripts/tui-proof.sh --config scripts/testdata/three-profiles`). It was written by `go run make-three-profiles.go three-profiles` (in this folder, with `TZ=UTC`).

The keys and certificates in these profiles were generated for the proofs, are used nowhere else, and protect nothing. The servers they name do not exist.

`clipboard/wl-paste` is the clipboard of the proofs of the menu of a field: a script that prints the file that `TUBE_PROOF_CLIPBOARD` names. A proof puts `clipboard/` first in the program's `PATH` (`scripts/tui-proof.sh --env PATH=...`), so that no proof reads the clipboard of the machine. `clipboard/wl-copy` is its other half, for the proofs of selecting and copying: it writes what Tube copies to that same file, and no proof writes the clipboard of the machine.

`vm/answer-from.py` is the HTTP server of the test against a real OpenVPN server on macOS (`scripts/mac-root.sh --vm`): it runs in the Linux VM of UTM and answers every request with the address that the request came from, so that the test sees whether the application reached the VM through the tunnel.

`desktop/` is the desktop of the proofs and the display tests of gtube's menu window (`scripts/gui-proof.sh --desktop scripts/testdata/desktop`, `cmd/gtube/menu_display_test.go`): two applications of the menu, `Globe` (an SVG icon) and `Notes` (a PNG icon), the icon theme that holds their icons, and `bin/`, the `PATH` of that desktop, with the programs that the two entries run and a third one, `fetch`, that has no entry. The programs do nothing. Nothing here is an application or an icon of a real machine: the files were written for the proofs.
