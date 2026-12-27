KIND_CLUSTER := xscan-dev
PORT_FORWARD_PID := /tmp/xscan-port-forward.pid
PORT_FORWARD_LOG := /tmp/xscan-port-forward.log

.PHONY: fmt
fmt:
	@fmt_out="$$(gofmt -l .)"; \
	if [ -n "$$fmt_out" ]; then \
		echo "not gofmt'd:"; echo "$$fmt_out"; exit 1; \
	fi

.PHONY: vet
vet:
	go vet ./...
	go vet -tags=integration ./...

.PHONY: build
build:
	go build ./...

.PHONY: test
test:
	go test -count=1 ./...

# Deliberately NOT a go.mod `tool` dependency (same reasoning as gosec
# below) — golangci-lint bundles dozens of linters as transitive
# dependencies, which would bloat this project's own go.mod/go.sum just to
# get its checks. `go run pkg@version` builds it in its own isolated module
# context instead. Pin the version here (not @latest) for reproducibility.
GOLANGCI_LINT_VERSION := v2.16.0

.PHONY: lint-go
lint-go:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

.PHONY: lint-helm
lint-helm:
	helm lint charts/xscan-controller

.PHONY: lint
lint: lint-go lint-helm

.PHONY: vulncheck
vulncheck:
	go tool govulncheck ./...

# Deliberately NOT a go.mod `tool` dependency (unlike govulncheck/gotestsum
# above) — gosec's CLI pulls in an LLM-powered "autofix" feature at compile
# time (github.com/securego/gosec/v2/autofix imports the Anthropic, OpenAI,
# and Google GenAI SDKs, plus AWS SDK), which would otherwise bloat this
# project's own go.mod/go.sum with dozens of transitive dependencies we'd
# never call, just to get gosec's static-analysis checks. `go run pkg@version`
# builds it in its own isolated module context instead, so it never touches
# ours. Pin the version here (not @latest) so this is reproducible and
# doesn't silently change behavior between runs.
GOSEC_VERSION := v2.31.0

.PHONY: sast
sast:
	# -exclude-dir=.claude: Claude Code skill assets (example/template Go
	# files bundled with installed skills), not project code.
	go run github.com/securego/gosec/v2/cmd/gosec@$(GOSEC_VERSION) -exclude-dir=.claude ./...

# Dogfooding: xscan should pass its own rules. Renders the Helm chart with
# its default values and scans the result with the CLI itself — if this
# ever fails, it means a chart change introduced a real violation (or a new
# rule now correctly flags something the chart was already doing).
.PHONY: dogfood
dogfood:
	@tmp=$$(mktemp); \
	helm template charts/xscan-controller > "$$tmp" && \
	go run ./cmd/xscan files "$$tmp"; \
	status=$$?; rm -f "$$tmp"; exit $$status

.PHONY: check
check: fmt vet build test lint vulncheck sast dogfood

# Checks every provider rule against the providers' real CRDs (downloaded
# from their GitHub repos): the kinds exist, and the checked fields are in
# the storage version's schema. Needs network access, so it isn't part of
# check; run it after changing a provider rule.
.PHONY: check-crds
check-crds:
	go run ./hack/crdcheck

.PHONY: image-cli
image-cli:
	podman build -f build/xscan/Dockerfile -t xscan:dev .

.PHONY: image-controller
image-controller:
	podman build -f build/xscan-controller/Dockerfile -t xscan-controller:dev .

.PHONY: images
images: image-cli image-controller

.PHONY: kind-up
kind-up:
	kind get clusters | grep -qx $(KIND_CLUSTER) || kind create cluster --name $(KIND_CLUSTER)

.PHONY: kind-down
kind-down:
	kind delete cluster --name $(KIND_CLUSTER)

.PHONY: test-integration
test-integration: kind-up
	go test -tags=integration ./...

# Three independently-developable components: the CLI, the Controller
# (deployed to kind), and the web report viewer (which the
# controller also serves itself — dev-up-web is for iterating on the
# frontend alone, without touching kind at all). `dev-up-all`/`dev-up`
# brings up the CLI + controller (not the standalone web server, since
# that would block the terminal in the foreground and is redundant with
# the controller's own copy) — `make dev-up all` also works, since `all`
# and `dev-up` both resolve to the same phony target and a phony target's
# recipe runs at most once per invocation.

.PHONY: dev-up-cli
dev-up-cli:
	go build -o bin/xscan ./cmd/xscan
	@echo ""
	@echo "xscan CLI built at ./bin/xscan. Try:"
	@echo "  ./bin/xscan rules"
	@echo "  ./bin/xscan files path/to/manifests/"

# Builds xscan-controller, loads it into the kind cluster (creating one if
# needed), and helm-installs it — the exact manual sequence used throughout
# development. `upgrade --install` so re-running after a code change just
# updates the existing release instead of erroring. Note: if only the image
# *content* changed but the tag (:dev) didn't, the running pod won't
# restart on its own — `kubectl rollout restart deployment/xscan-xscan-controller`
# if you don't see your change take effect. Finishes by (re)starting the
# background port-forward, so the session is immediately usable with no
# further steps.
.PHONY: dev-up-controller
dev-up-controller: kind-up image-controller
	podman save xscan-controller:dev -o /tmp/xscan-controller-image.tar
	kind load image-archive /tmp/xscan-controller-image.tar --name $(KIND_CLUSTER)
	rm -f /tmp/xscan-controller-image.tar
	helm upgrade --install xscan charts/xscan-controller \
		--set image.repository=localhost/xscan-controller --set image.tag=dev
	kubectl rollout status deployment/xscan-xscan-controller --timeout=90s
	@$(MAKE) port-forward-bg

# Standalone frontend-only dev server — serves web/ on its own, on a
# different origin than the controller, so the page needs the controller's
# URL entered manually (see web/README.md). Blocks the terminal; run it in
# its own terminal, separate from dev-up-all/dev-up-controller.
.PHONY: dev-up-web
dev-up-web:
	cd web && python3 -m http.server 8000

.PHONY: dev-up-all
dev-up-all: dev-up-cli dev-up-controller
	@echo ""
	@echo "All components ready:"
	@echo "  CLI:        ./bin/xscan"
	@echo "  Controller: http://localhost:8082/ (web UI included, port-forward already running)"
	@echo "  Standalone web (optional, frontend-only dev): make dev-up-web"

.PHONY: all
all: dev-up-all

.PHONY: dev-up
dev-up: dev-up-all

.PHONY: dev-down
dev-down: port-forward-stop
	helm uninstall xscan || true

# Foreground port-forward — blocks the terminal, for when you want to watch
# its output directly (e.g. debugging connection issues).
.PHONY: port-forward
port-forward:
	kubectl port-forward svc/xscan-xscan-controller 8082:8082

# Background port-forward that survives after `make` exits — this is what
# "keeps the session" for dev-up-controller/dev-up-all. Kills any previous
# one first (same pidfile, or a stray process on the same kubectl command)
# so re-running is idempotent instead of failing with "address in use".
.PHONY: port-forward-bg
port-forward-bg:
	@-if [ -f $(PORT_FORWARD_PID) ]; then kill "$$(cat $(PORT_FORWARD_PID))" 2>/dev/null; fi
	@-pkill -f "port-forward svc/xscan-xscan-controller 8082:8082" 2>/dev/null; true
	@sleep 1
	@nohup kubectl port-forward svc/xscan-xscan-controller 8082:8082 > $(PORT_FORWARD_LOG) 2>&1 & echo $$! > $(PORT_FORWARD_PID)
	@sleep 1
	@echo ""
	@echo "Port-forward running in the background (PID $$(cat $(PORT_FORWARD_PID))): http://localhost:8082/"
	@echo "Logs: $(PORT_FORWARD_LOG)   Stop: make port-forward-stop"

.PHONY: port-forward-stop
port-forward-stop:
	@if [ -f $(PORT_FORWARD_PID) ]; then \
		kill "$$(cat $(PORT_FORWARD_PID))" 2>/dev/null && echo "stopped port-forward (PID $$(cat $(PORT_FORWARD_PID)))"; \
		rm -f $(PORT_FORWARD_PID); \
	else \
		echo "no port-forward pidfile — nothing to stop"; \
	fi

# Backward-compatible alias (docs referenced `make web` before dev-up-web existed).
.PHONY: web
web: dev-up-web

# Hot-reload dev loop for xscan-controller via Tilt (see Tiltfile) — a much
# faster inner loop than dev-up-controller for active iteration (edit, see
# it take effect in the running pod in ~1-2s, no image rebuild/kind
# load/helm upgrade per change). dev-up-controller stays the closer-to-real
# deploy path; reach for tilt-up when actively iterating on controller code.
# Runs in the foreground with Tilt's own live-updating terminal UI (also
# browsable at http://localhost:10350), same as running `tilt up` directly.
# The env vars bridge Tilt (which assumes Docker) to podman: DOCKER_HOST
# points it at the podman machine's API socket, PATH prepends a shim so
# kind's podman provider finds a binary literally named "docker" (see
# hack/podman-shim/docker), and DOCKER_BUILDKIT=0 works around podman's
# BuildKit gRPC/h2c incompatibility. `=`, not `:=`, so podman is only asked
# when a Tilt target runs: with `:=` every make invocation ran `podman machine
# inspect`, logging "VM does not exist" on CI, where there's no podman machine.
PODMAN_SOCKET = unix://$(shell podman machine inspect podman-machine-default --format '{{.ConnectionInfo.PodmanSocket.Path}}')

.PHONY: tilt-up
tilt-up: kind-up
	PATH="$(CURDIR)/hack/podman-shim:$$PATH" DOCKER_HOST="$(PODMAN_SOCKET)" DOCKER_BUILDKIT=0 tilt up

.PHONY: tilt-down
tilt-down:
	PATH="$(CURDIR)/hack/podman-shim:$$PATH" DOCKER_HOST="$(PODMAN_SOCKET)" DOCKER_BUILDKIT=0 tilt down

# Docs site (site/, Hugo + the Book theme) — built FROM docs/*.md and the
# root README.md/CONTRIBUTING.md via hack/gendocs, not hand-maintained
# separately. site/content/ and site/static/ are regenerated (wiped and
# rebuilt) on every run, never edited directly.
.PHONY: docs-build
docs-build:
	go run ./hack/gendocs
	cd site && hugo build --cleanDestinationDir

# Re-render the animated demos (docs/images/demo-*.svg) from the
# recordings in hack/demos; see hack/demos/README.md to record them again.
.PHONY: docs-demos
docs-demos:
	go run ./hack/demos

# Re-render the social preview card (og:image) after editing its SVG.
# Uses headless Chrome, which fetches Inter (the brand font) for the text;
# the virtual time budget lets the font load before the screenshot.
CHROME ?= /Applications/Google Chrome.app/Contents/MacOS/Google Chrome
.PHONY: docs-social-card
docs-social-card:
	"$(CHROME)" --headless --disable-gpu --hide-scrollbars --window-size=1200,630 --virtual-time-budget=5000 \
		--screenshot=docs/images/xscan-social-card.png "file://$(CURDIR)/docs/images/xscan-social-card.svg"

# Square avatar for GitHub (organization or app avatar), 512x512.
.PHONY: docs-avatar
docs-avatar:
	"$(CHROME)" --headless --disable-gpu --hide-scrollbars --window-size=512,512 \
		--screenshot=docs/images/xscan-avatar.png "file://$(CURDIR)/docs/images/xscan-avatar.svg"

.PHONY: docs-serve
docs-serve:
	go run ./hack/gendocs
	cd site && hugo server
