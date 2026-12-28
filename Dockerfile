# The image that the Helm chart (helm/) runs: git-board with its web app, and
# git, which it moves refs with. A release has one ready
# (.github/workflows/image.yml); make image builds it here.
FROM node:24-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json web/
RUN cd web && npm ci --ignore-scripts
COPY . .
RUN cd web && npm run build

FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist web/dist
# the folder is not a git one here, so the version is told
ARG VERSION=
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/guilbep/git-board/surface/cli.built=$VERSION" -o /git-board ./cmd/git-board

FROM alpine:3.25
RUN apk add --no-cache git ca-certificates && adduser -D -u 10001 board
COPY --from=build /git-board /usr/local/bin/git-board
USER 10001
ENTRYPOINT ["git-board"]
