# Base images pinned by digest. Modules are pinned by go.mod and checked against go.sum.
FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-mod=readonly
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
RUN go vet ./server/... ./templates && go build -trimpath -ldflags=-s -o /out/hivestash ./server/cmd/hivestash

FROM debian:trixie-slim@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN apt-get update \
 && apt-get install -y --no-install-recommends git gnupg git-remote-gcrypt openssh-client ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /state /run/hivestash && chown 1000:1000 /state /run/hivestash
COPY --from=build /out/hivestash /usr/local/bin/hivestash
USER 1000:1000
ENV HOME=/tmp
ENTRYPOINT ["hivestash"]
