FROM --platform=$BUILDPLATFORM node:22-alpine AS client
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY internal/web ./internal/web
COPY internal/core/themes.json ./internal/core/
COPY vite.config.js ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=client /src/internal/web/app ./internal/web/app
ARG TARGETOS TARGETARCH VERSION
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/campfire .

FROM alpine:3.24
RUN adduser -D -u 10001 campfire && mkdir -p /data && chown campfire /data
COPY --from=build /out/campfire /usr/local/bin/campfire
USER campfire
VOLUME /data
ENV XDG_DATA_HOME=/data
ENV CAMPFIRE_CONTAINER=1
EXPOSE 8080

RUN printf '%s\n' \
    '{' \
    '  "addr": "0.0.0.0:8080",' \
    '  "database": "/data/campfire/campfire.db",' \
    '  "snapshots": {' \
    '    "enabled": true,' \
    '    "dir": "/data/campfire/snapshots",' \
    '    "interval": "6h",' \
    '    "keep": 14,' \
    '    "replica": ""' \
    '  },' \
    '  "mcp": { "enabled": false }' \
    '}' > /home/campfire/campfire.json

HEALTHCHECK --interval=30s --timeout=3s \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/api/instance || exit 1

ENTRYPOINT ["campfire", "-config", "/home/campfire/campfire.json"]
