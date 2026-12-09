#!/bin/bash
#
# Simple build script for govax. It reads the version from
# cmd/govax/tools/buildver.txt (form MAJOR.MINOR-BUILD) and injects it, plus
# a UTC build timestamp, into the binary with -ldflags, so that
# "govax --version" and the VMS version string report the build.
#
# The binary is stripped (-ldflags "-s -w": no symbol table, no DWARF) and
# built with -trimpath, which makes it about a quarter smaller. Panics'
# tracebacks and --cpu-profile still name functions and lines: they use
# Go's own pclntab, which stays. Pass -g to keep the symbols and DWARF,
# for a debugger such as dlv or lldb.
#
# Usage: cmd/govax/build.sh [-i] [-g] [-o OUTPUT]
#   -i         increment the build number in buildver.txt first
#   -g         keep the symbol table and debug information (don't strip)
#   -o OUTPUT  name of the binary to write (default: ./govax in the repo root)
#
# It may be run from any directory; it always builds the repository it lives in.

set -e

# Find the repository root from this script's own location (cmd/govax/..).
SCRIPTDIR="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$SCRIPTDIR/../.." && pwd)"
VERFILE="$SCRIPTDIR/tools/buildver.txt"
OUTPUT="$ROOT/govax"
INCREMENT=""
DEBUG=""

while [ $# -gt 0 ]; do
    case "$1" in
    -i|--increment) INCREMENT=1 ;;
    -g|--debug)     DEBUG=1 ;;
    -o|--output)    shift; OUTPUT="$1" ;;
    -h|--help)
        sed -n '2,19p' "$0" | sed 's/^# \{0,1\}//'
        exit 0
        ;;
    *)  echo "Unknown option: $1" >&2; exit 1 ;;
    esac
    shift
done

[ -f "$VERFILE" ] || { echo "Missing $VERFILE" >&2; exit 1; }
VERSION="$(tr -d '[:space:]' < "$VERFILE")"

if [ -n "$INCREMENT" ]; then
    VERSION="${VERSION%-*}-$(( ${VERSION##*-} + 1 ))"
    echo "$VERSION" > "$VERFILE"
fi

BUILDTIME="$(date -u +%Y%m%d%H%M%S)"

LDFLAGS="-X main.BuildVersion=$VERSION -X main.BuildTime=$BUILDTIME"
BUILDFLAGS=""
if [ -z "$DEBUG" ]; then
    # -s drops the symbol table and -w the DWARF (on darwin -s drops both,
    # but not everywhere); -trimpath keeps this machine's paths out.
    LDFLAGS="-s -w $LDFLAGS"
    BUILDFLAGS="-trimpath"
fi

echo "Building govax $VERSION -> $OUTPUT"
cd "$ROOT"
go build $BUILDFLAGS -ldflags "$LDFLAGS" -o "$OUTPUT" ./cmd/govax
