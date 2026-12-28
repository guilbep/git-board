# The image that the Helm chart (helm/) runs: git-board with its web app, and
# git, which it moves refs with. A release has one ready
# (.github/workflows/image.yml); make image builds it here.
#
# Each step copies what it reads, and keeps its tools' caches (--mount): after
# a change, only what it touches is built again. Both build on this computer's
# processor, for the image's: Go compiles for another one by itself.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --ignore-scripts --prefer-offline
COPY docs/guide ../docs/guide
COPY web ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
COPY --from=web /src/web/dist web/dist
# the folder is not a git one here, so the version is told
ARG VERSION=
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X github.com/guilbep/git-board/surface/cli.built=$VERSION" -o /git-board ./cmd/git-board

FROM alpine:3.25
RUN apk add --no-cache git ca-certificates && adduser -D -u 10001 board
COPY --from=build /git-board /usr/local/bin/git-board
USER 10001
ENTRYPOINT ["git-board"]
