# SPDX-License-Identifier: AGPL-3.0-or-later
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev COMMIT=unknown
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -buildvcs=false \
      -ldflags "-buildid= -s -w -X main.buildVersion=${VERSION} -X main.commit=${COMMIT}" \
      -o /out/neptide ./cmd/neptide
RUN apk add --no-cache ca-certificates

# Nothing but the binary and CA certificates.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/neptide /neptide
# Unprivileged. Socket access comes from the docker group: run with
# user: "65532:<docker gid>" (see compose.yaml).
USER 65532:65532
# Where mounted docker-credential-* helpers are found.
ENV PATH=/usr/local/bin
LABEL neptide.self=true
ENTRYPOINT ["/neptide"]
