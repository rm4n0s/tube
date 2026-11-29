#!/usr/bin/env bash
# build-release.sh builds the files of a release: for linux/amd64, linux/arm64, darwin/arm64 and
# darwin/amd64, an archive tube-<version>-<os>-<arch>.tar.gz with tube, LICENSE, NOTICE and
# README.md, and SHA256SUMS, in <dist>/<version>/. The Linux archives also have gtube, which is
# for Linux only. It uploads nothing and makes no tag. It runs on Linux (GNU
# tar, sha256sum) and on macOS (its bsdtar, shasum -a 256): the files in the archives have the
# time 0 and the owner 0 either way, so the same version builds the same archives.
#
#   scripts/build-release.sh [--version <v>] [--dist <dir>]
#
#   --version <v>   the version; devVersion of internal/app/version.go without "-dev" by default
#   --dist <dir>    the folder of the releases; "dist" by default
#
# Exit status 64 for a mistake in these arguments.
set -euo pipefail

usage() {
	echo "usage: scripts/build-release.sh [--version <v>] [--dist <dir>]" >&2
	exit 64
}

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
version=""
dist="dist"
while [[ $# -gt 0 ]]; do
	case "$1" in
	--version | --dist)
		[[ $# -ge 2 && -n "$2" ]] || usage
		case "$1" in
		--version) version="$2" ;;
		--dist) dist="$2" ;;
		esac
		shift 2
		;;
	*) usage ;;
	esac
done

if [[ -z "$version" ]]; then
	version="$(sed -n 's/^const devVersion = "\(.*\)"$/\1/p' "$root/internal/app/version.go")"
	version="${version%-dev}"
fi
# A version is digits, letters, dots, hyphens and plus signs: it becomes part of file names.
[[ "$version" =~ ^[0-9A-Za-z][0-9A-Za-z.+-]*$ ]] || {
	echo "build-release.sh: the version '$version' is not valid" >&2
	exit 64
}

for tool in go tar gzip touch; do
	if ! command -v "$tool" >/dev/null 2>&1; then
		echo "build-release.sh: $tool is not installed" >&2
		exit 1
	fi
done
# sum writes the SHA-256 sums of its files in the format of sha256sum, which shasum -a 256 (macOS)
# writes too.
if command -v sha256sum >/dev/null 2>&1; then
	sum() { sha256sum "$@"; }
elif command -v shasum >/dev/null 2>&1; then
	sum() { shasum -a 256 "$@"; }
else
	echo "build-release.sh: neither sha256sum nor shasum is installed" >&2
	exit 1
fi
# The flags of tar that give the files a fixed time, owner and order: GNU tar's, or those of
# bsdtar (macOS), which has no --mtime (the files are given the time 0 with touch) and must not
# add the extended attributes of macOS.
if tar --version 2>/dev/null | grep -q 'GNU tar'; then
	tarflags=(--sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner)
else
	tarflags=(--format ustar --uid 0 --gid 0 --numeric-owner --no-xattrs --no-acls --no-fflags)
fi

mkdir -p "$dist"
out="$(cd "$dist" && pwd)/$version"
mkdir -p "$out"
work="$(mktemp -d "${TMPDIR:-/tmp}/tube-release.XXXXXX")"
trap 'rm -rf "$work"' EXIT

for target in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64; do
	os="${target%/*}"
	arch="${target#*/}"
	dir="$work/$os-$arch"
	mkdir -p "$dir"
	(cd "$root" && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
		-ldflags "-s -w -X github.com/rm4n0s/tube/internal/app.buildVersion=$version" \
		-o "$dir/tube" ./cmd/tube)
	files=(LICENSE NOTICE README.md)
	programs=(tube)
	if [[ "$os" == linux ]]; then
		(cd "$root" && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
			-ldflags "-s -w -X github.com/rm4n0s/tube/internal/app.buildVersion=$version" \
			-o "$dir/gtube" ./cmd/gtube)
		programs=(gtube tube)
	fi
	cp "$root/LICENSE" "$root/NOTICE" "$root/README.md" "$dir/"
	(cd "$dir" && chmod 0755 "${programs[@]}" && chmod 0644 "${files[@]}" &&
		TZ=UTC touch -t 197001010000.00 "${files[@]}" "${programs[@]}")
	archive="$out/tube-$version-$os-$arch.tar.gz"
	COPYFILE_DISABLE=1 tar "${tarflags[@]}" -C "$dir" -cf - "${files[@]}" "${programs[@]}" |
		gzip -n -9 >"$archive"
	echo "built $archive"
done

(cd "$out" && sum tube-"$version"-linux-*.tar.gz tube-"$version"-darwin-*.tar.gz >SHA256SUMS)
echo "wrote $out/SHA256SUMS"
