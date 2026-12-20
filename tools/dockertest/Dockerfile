# govax's tests on Linux (Debian), in a container: see tools/README.md and
# run.sh, which builds this image and copies the source in. The image holds
# only the tools; the source is never baked into it.

FROM node:22-bookworm-slim AS node

FROM golang:1.26-bookworm

# node 22 runs the web terminal's JavaScript tests (webline's
# TestVT100Core); without it they are skipped.
COPY --from=node /usr/local/bin/node /usr/local/bin/node

# The tests run as an ordinary user, as a developer runs them: root passes
# every host permission check, which some tests count on being refused.
# The module and build caches are volumes run.sh mounts here, owned by
# that user so that a new volume starts out writable.
RUN useradd --create-home --uid 1000 tester \
 && mkdir -p /go/pkg/mod /home/tester/.cache/go-build /home/tester/govax \
 && chown -R tester:tester /go/pkg/mod /home/tester/.cache /home/tester/govax

USER tester
WORKDIR /home/tester/govax

# No go.work in the container: the sibling modules (ods2, gopackages) are
# the tagged releases go.mod names. GOTOOLCHAIN=auto fetches the release
# go.mod's toolchain line names into the module cache when the image's Go
# is older.
ENV GOWORK=off GOTOOLCHAIN=auto GOVAX_BROWSER=none
