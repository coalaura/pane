#!/bin/sh
set -eu

cd "$(dirname "$0")"
project=$PWD
case "${TMPDIR:-/tmp}" in
	/*) ;;
	*) export TMPDIR="$project/$TMPDIR" ;;
esac
work=$(mktemp -d "${TMPDIR:-/tmp}/pane.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

# Go records local replacements in the binary even with -trimpath. Stage
# Pane alongside Gio so the replacement path is always the same.
cp ./*.go go.mod "$work/"
cp go.mod "$work/pane.mod"
cp go.sum "$work/pane.sum"
cd "$work"
export GOWORK=off

go mod download -modfile=pane.mod gioui.org
gio=$(go list -modfile=pane.mod -mod=readonly -m -f '{{.Dir}}' gioui.org)
cp -R "$gio" gio
chmod -R u+w gio
if ! GIT_CEILING_DIRECTORIES="$PWD" git -C gio apply "$project/patches/gio-wayland-cursor.patch"; then
	echo "Cannot apply patches/gio-wayland-cursor.patch to ${gio##*/}; refresh the patch for the pinned Gio version." >&2
	exit 1
fi
go mod edit -modfile=pane.mod -replace=gioui.org=./gio

if [ "${1:-}" = test ]; then
	shift
	go test -modfile=pane.mod -mod=readonly "$@" gioui.org/app ./...
else
	output=${BINARY:-pane}
	case "$output" in
		/*) ;;
		*) output="$project/$output" ;;
	esac
	go build -modfile=pane.mod -mod=readonly -trimpath "$@" -o "$output" .
fi
