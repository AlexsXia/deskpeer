# syntax=docker/dockerfile:1.7

FROM golang:1.27.3-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/deskpeer-server ./cmd/deskpeer-server
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-$(go env GOARCH)}" \
    go build -trimpath -ldflags="-s -w" -o /out/deskpeer-server ./cmd/deskpeer-server

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -g 10001 -S deskpeer \
 && adduser -u 10001 -S -G deskpeer -H -s /sbin/nologin deskpeer \
 && mkdir -p /var/lib/deskpeer /etc/deskpeer \
 && chown -R deskpeer:deskpeer /var/lib/deskpeer /etc/deskpeer

COPY --from=builder /out/deskpeer-server /usr/local/bin/deskpeer-server

ENV DESKPEER_LISTEN=0.0.0.0:8080 \
    DESKPEER_DB=/var/lib/deskpeer/deskpeer.db

VOLUME ["/var/lib/deskpeer"]
EXPOSE 8080 8443 3478/tcp 3479/udp

LABEL org.opencontainers.image.title="DeskPeer Server" \
      org.opencontainers.image.description="Self-hosted signaling control plane and stateless alternate STUN server for DeskPeer" \
      org.opencontainers.image.source="https://github.com/Syngnat/deskpeer" \
      org.opencontainers.image.licenses="MIT"

USER deskpeer:deskpeer
WORKDIR /var/lib/deskpeer

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD sh -c 'if tr "\0" " " < /proc/1/cmdline 2>/dev/null | grep -qw relay; then rport="${DESKPEER_TCP_RELAY_LISTEN##*:}"; netstat -lnt | grep -Eq ":${rport:-3478}[[:space:]]"; else port="${DESKPEER_LISTEN##*:}"; if [ -n "${DESKPEER_TLS_CERT:-}" ]; then wget -qO- --no-check-certificate "https://127.0.0.1:${port}/healthz" >/dev/null; else wget -qO- "http://127.0.0.1:${port}/healthz" >/dev/null; fi; fi'

ENTRYPOINT ["/usr/local/bin/deskpeer-server"]
CMD ["serve"]
