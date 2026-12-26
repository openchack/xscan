# Build on the runner's own architecture and cross-compile for the target
# one (Go needs no emulation for that), so a multi-arch `buildx --platform
# linux/amd64,linux/arm64` release stays fast. TARGETOS/TARGETARCH are set
# by BuildKit/podman per target platform; empty means the host's own.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
ARG TARGETOS
ARG TARGETARCH
# The golang:1.26-alpine tag's shipped Go lags the latest 1.26.x patch
# releases; go.mod's "go 1.26.7" directive can be newer than what the image
# ships. The base image sets GOTOOLCHAIN=local (deterministic, no network)
# by default — override to auto so Go fetches the exact toolchain go.mod
# asks for instead of refusing to build.
ENV GOTOOLCHAIN=auto
RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/xscan-controller ./cmd/xscan-controller

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/xscan-controller /xscan-controller
USER 65532:65532
ENTRYPOINT ["/xscan-controller"]
