# Hot-reload dev loop for xscan-controller against the local kind cluster.
# `make tilt-up` / `make tilt-down` wrap this. See CONTRIBUTING.md for when
# to reach for this vs. `make dev-up-controller` (the full build/deploy path
# closer to how it's actually released).
#
# How it works: the Go binary is cross-compiled on the HOST (not inside the
# container — see the local_resource below), then live_update syncs just
# that binary into the already-running pod and restarts the process, via
# Tilt's restart_process extension. That's what makes this fast (~1-2s) and
# what makes restart possible at all in a shell-less `scratch` image.
#
# Rules (rules/*.yaml) are go:embed'd into the binary at compile time (see
# embed.go) rather than read from a live path, so they ride the same loop:
# a rule edit triggers the same recompile (re-embedding the new YAML) +
# sync + restart as a Go source edit.

load('ext://restart_process', 'docker_build_with_restart')

# localhost/ prefix: podman tags local builds this way (not docker.io/library/
# like Docker CLI would), and kind's image loader needs the reference to
# match exactly — same reason values.yaml's default image.repository has it.
IMAGE = 'localhost/xscan-controller-tilt'
RELEASE = 'xscan-tilt'
BINARY = 'build/tilt-xscan-controller'

local_resource(
    'xscan-controller-compile',
    'CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o %s ./cmd/xscan-controller' % BINARY,
    deps=['.', 'cmd/xscan-controller', 'rules'],
    # Critically must ignore `build` (its own output) — without this the
    # compile step watches its own binary as a "changed" input and
    # retriggers itself in a loop. `rules` is deliberately NOT ignored (see
    # note above) so rule edits hot-reload too. The rest just keeps the
    # watch set to things that actually affect the embedded binary.
    ignore=['build', 'bin', '.git', 'web', 'charts', 'features', '*_test.go'],
)

docker_build_with_restart(
    IMAGE,
    '.',
    dockerfile='build/xscan-controller/Dockerfile.dev',
    entrypoint=['/app/xscan-controller'],
    only=[BINARY],
    live_update=[
        sync(BINARY, '/app/xscan-controller'),
    ],
)

k8s_yaml(helm(
    'charts/xscan-controller',
    name=RELEASE,
    set=[
        'image.repository=' + IMAGE,
        'image.tag=tilt',
        # live_update writes the rebuilt binary directly into the running
        # container's filesystem — needs this off. Production/normal-install
        # default (values.yaml) stays readOnlyRootFilesystem: true; this
        # override is local to the Tilt-managed release only.
        'readOnlyRootFilesystem=false',
    ],
))

k8s_resource(
    '%s-xscan-controller' % RELEASE,
    resource_deps=['xscan-controller-compile'],
    port_forwards=['8082:8082'],
)
