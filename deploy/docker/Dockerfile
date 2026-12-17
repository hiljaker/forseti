# syntax=docker/dockerfile:1

# Multi-target build for api, worker, and migrate. The last stage is api, so
# it is also the default target when the build does not pass --target.

FROM golang:1.26.12-alpine AS build

# Default to one compile job so a small Docker VM (for example 2 GB) does not
# get OOM-killed. CI can raise this with --build-arg GO_BUILD_PARALLEL=4.
ARG GO_BUILD_PARALLEL=1

# nomsgpack drops Gin's unused MsgPack binding, which pulls in the very
# memory-hungry github.com/ugorji/go/codec package.

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN mkdir -p /out \
    && CGO_ENABLED=0 GOOS=linux go build -tags nomsgpack -p "${GO_BUILD_PARALLEL}" \
        -buildvcs=false -trimpath -ldflags="-s -w" \
        -o /out/ ./cmd/api ./cmd/worker ./cmd/migrate

FROM alpine:3.21 AS runtime

RUN apk add --no-cache ca-certificates \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

USER app

FROM runtime AS worker

COPY --from=build --chown=app:app /out/worker /app/worker

ENTRYPOINT ["/app/worker"]

FROM runtime AS migrate

COPY --from=build --chown=app:app /out/migrate /app/migrate

ENTRYPOINT ["/app/migrate"]
CMD ["up"]

FROM runtime AS api

COPY --from=build --chown=app:app /out/api /app/api
# migrate dipakai Render preDeployCommand; worker dipakai paid profile jika
# worker dipisah ke service sendiri dengan image yang sama.
COPY --from=build --chown=app:app /out/migrate /app/migrate
COPY --from=build --chown=app:app /out/worker /app/worker

EXPOSE 8080

ENTRYPOINT ["/app/api"]
