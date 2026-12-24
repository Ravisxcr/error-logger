# syntax=docker/dockerfile:1

# ---- Dashboard: static export ------------------------------------------------
FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS ui
ENV NEXT_TELEMETRY_DISABLED=1
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run build

# ---- Server: one executable with the dashboard embedded ----------------------
FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS server
ARG TARGETOS
ARG TARGETARCH
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY --from=ui /app/out ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /error-logger ./cmd/server
RUN mkdir /data

# ---- Run ---------------------------------------------------------------------
FROM alpine:3 AS runner
ENV PORT=9000 \
    DATA_DIR=/app/data
WORKDIR /app
COPY --from=server /error-logger ./
COPY --from=server --chown=1000:1000 /data /app/data

USER 1000:1000
EXPOSE 9000
VOLUME ["/app/data"]
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
  CMD wget -qO /dev/null "http://127.0.0.1:$PORT/api/v1/meta" || exit 1
CMD ["./error-logger"]
