# syntax=docker/dockerfile:1
ARG GO_VERSION=1.26
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mock ./cmd/mock

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 mock
USER mock
WORKDIR /app
COPY --from=build /out/mock /mock
EXPOSE 8081
ENTRYPOINT ["/mock"]
