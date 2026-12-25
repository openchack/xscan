FROM golang:1.26-alpine AS build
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
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/xscan-controller ./cmd/xscan-controller

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/xscan-controller /xscan-controller
USER 65532:65532
ENTRYPOINT ["/xscan-controller"]
