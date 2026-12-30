# Stage 1: Build React SPA
FROM node:22-alpine AS frontend-build
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm install
COPY frontend/ ./
RUN npm run build

# Stage 2: Build static Go binary (no CGO required)
FROM golang:1.26-alpine AS backend-build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# Stage 3: Official Caddy binary (small static binary for LAN domain + compression + SSE proxy)
FROM caddy:2-alpine AS caddy-bin

# Stage 4: Single minimal runtime image (Caddy + Go + React dist)
FROM alpine:3.21
RUN adduser -D -H -u 10001 appuser \
    && mkdir -p /data /tmp/caddy/data /tmp/caddy/config \
    && chown -R appuser:appuser /data /tmp/caddy

WORKDIR /app
COPY --from=backend-build /out/server /app/server
COPY --from=frontend-build /src/frontend/dist /app/dist
COPY --from=caddy-bin /usr/bin/caddy /usr/bin/caddy
COPY Caddyfile /app/Caddyfile
COPY docker/entrypoint.sh /app/entrypoint.sh
RUN sed -i 's/\r$//' /app/entrypoint.sh /app/Caddyfile \
    && chmod +x /app/entrypoint.sh

USER appuser
ENV BIND_ADDR=127.0.0.1 \
    PORT=3000 \
    PROXY_PORT=8080 \
    HTTPS_PROXY_PORT=8443 \
    APP_DOMAIN=farmacia.local \
    DB_PATH=/data/farmacia.db \
    STATIC_DIR=/app/dist \
    COOKIE_SECURE=false \
    XDG_DATA_HOME=/data/caddy/data \
    XDG_CONFIG_HOME=/data/caddy/config

VOLUME ["/data"]
EXPOSE 8080 8443

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/health || exit 1

ENTRYPOINT ["/app/entrypoint.sh"]
