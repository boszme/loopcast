FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
ARG BUILD_VERSION=development
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$BUILD_VERSION" -o /loopcast ./cmd/loopcast

FROM alpine:3.25
# The upgrade picks up security fixes that are newer than the base image. The
# version, set by the release build, makes it run again instead of using the cache.
ARG BUILD_VERSION
RUN apk upgrade --no-cache && apk add --no-cache ffmpeg
COPY --from=build /loopcast /usr/local/bin/loopcast
EXPOSE 8098 8099
VOLUME /data
ENTRYPOINT ["loopcast"]
