# syntax=docker/dockerfile:1.7

FROM golang:1.26.7-alpine3.24 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY cmd ./cmd
COPY internal ./internal

ARG TARGETOS=linux
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/runsom ./cmd/runsom
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/runsom-migrate ./cmd/runsom-migrate

FROM golang:1.26.7-alpine3.24 AS goose-builder

ARG GOOSE_VERSION=v3.27.3
RUN --mount=type=cache,target=/go/pkg/mod \
    GOBIN=/out go install github.com/pressly/goose/v3/cmd/goose@${GOOSE_VERSION}

FROM alpine:3.24.1 AS app

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 runsom \
    && adduser -S -D -H -u 10001 -G runsom runsom

COPY --from=builder /out/runsom /usr/local/bin/runsom

USER 10001:10001
EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/ready || exit 1

ENTRYPOINT ["/usr/local/bin/runsom"]

FROM alpine:3.24.1 AS migrations

RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 runsom \
    && adduser -S -D -H -u 10001 -G runsom runsom

COPY --from=builder /out/runsom-migrate /usr/local/bin/runsom-migrate
COPY --from=goose-builder /out/goose /usr/local/bin/goose
COPY migrations /migrations

USER 10001:10001
ENTRYPOINT ["/usr/local/bin/runsom-migrate"]
CMD ["up"]
