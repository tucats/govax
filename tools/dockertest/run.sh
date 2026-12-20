#!/bin/bash
#
# run.sh runs govax's tests on Linux (Debian) in a Docker container, from
# a Mac or any host with Docker. See tools/README.md, "dockertest".
#
#   tools/dockertest/run.sh [-c] [-s] [-l FILE] [GO-TEST-ARGUMENT ...]
#
#   -c       test the committed tree (HEAD), not the working tree
#   -s       start a shell in the container instead of running the tests
#   -l FILE  also write go test's output to FILE
#
# Any other arguments are go test's; with none it runs
# "go test -count=1 ./...". For example:
#
#   tools/dockertest/run.sh -count=1 -run TestLexicalHostFiles ./internal/dclshell
#
# The source is copied into the container, never mounted: a directory
# mounted from macOS keeps macOS's case-blind file system, and the tests
# then can't see a case-sensitive host's behavior. Only the files git
# knows of are sent (tracked files as they stand in the working tree, and
# untracked files that aren't ignored), so nothing .gitignore keeps out of
# the repository leaves this machine's own file system.

set -euo pipefail

image=govax-dockertest
committed=false
shell=false
log=

# The script's own options come first; the first argument that isn't one
# of them, and everything after it, is go test's ("--" ends them too).
while [ $# -gt 0 ]; do
    case $1 in
    -c) committed=true ;;
    -s) shell=true ;;
    -l)
        log=${2:?-l needs a file name}
        shift
        ;;
    -h | --help)
        sed -n '3,22p' "$0" | sed 's/^# \{0,1\}//'
        exit 0
        ;;
    --)
        shift
        break
        ;;
    *) break ;;
    esac
    shift
done

here=$(cd "$(dirname "$0")" && pwd)
root=$(git -C "$here" rev-parse --show-toplevel)

docker build --quiet --tag "$image" "$here" >/dev/null

# The module and build caches outlive the container, so a second run
# neither downloads nor compiles again what hasn't changed.
volumes=(
    --volume govax-dockertest-gomod:/go/pkg/mod
    --volume govax-dockertest-gobuild:/home/tester/.cache/go-build
)

if [ $# -eq 0 ]; then
    set -- -count=1 ./...
fi

inner='tar -xf - && exec go test "$@"'

# macOS's tar would add its own metadata, which Linux's tar complains of.
tarflags=()
if [ "$(uname)" = Darwin ]; then
    tarflags=(--no-mac-metadata --no-xattrs)
fi

# Sends the source as a tar stream on standard input.
send() {
    if $committed; then
        git -C "$root" archive HEAD
    else
        cd "$root"
        git ls-files -z --cached --others --exclude-standard |
            while IFS= read -r -d '' f; do
                # A tracked file deleted in the working tree isn't sent.
                [ -e "$f" ] && printf '%s\0' "$f"
            done |
            tar ${tarflags[@]+"${tarflags[@]}"} --null --files-from - --create --file -
    fi
}

run() {
    if $shell; then
        # An interactive shell needs the terminal as its input, so the
        # source goes in first, through a container left waiting.
        local id
        id=$(docker run --detach --rm "${volumes[@]}" "$image" sleep infinity)
        trap 'docker rm -f "$id" >/dev/null' EXIT
        send | docker exec -i "$id" tar -xf -
        docker exec -it "$id" bash
    else
        send | docker run --rm -i "${volumes[@]}" "$image" \
            bash -c "$inner" bash "$@"
    fi
}

if [ -n "$log" ]; then
    run "$@" 2>&1 | tee "$log"
    exit "${PIPESTATUS[0]}"
fi

run "$@"
