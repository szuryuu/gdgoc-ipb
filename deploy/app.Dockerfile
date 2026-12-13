# syntax=docker/dockerfile:1
ARG GO_VERSION=1.26
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/app

FROM alpine:3.22
# ffmpeg untuk ekstraksi frame video packing.
RUN apk add --no-cache ffmpeg ca-certificates \
 && adduser -D -u 10001 app \
 && mkdir -p /app/var/media && chown -R app /app
WORKDIR /app
USER app
COPY --from=build /out/app /app/app
EXPOSE 8080
ENTRYPOINT ["/app/app"]
