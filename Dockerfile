# syntax=docker/dockerfile:1

# ---- Build: Next.js + Go route handlers --------------------------------------
# next build compiles every route.go into one executable for the build
# platform, so building inside Linux yields a Linux binary.
FROM node:24-bookworm-slim AS builder
COPY --from=golang:1.26-bookworm /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}" \
    CGO_ENABLED=0 \
    NEXT_TELEMETRY_DISABLED=1 \
    NEXT_OUTPUT=standalone
WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

# Go routes build offline: dependencies must already be in the module cache.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN npm run build

# ---- Run ---------------------------------------------------------------------
FROM node:24-bookworm-slim AS runner
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    HOSTNAME=0.0.0.0 \
    PORT=9000 \
    DATA_DIR=/app/data
WORKDIR /app

# The standalone output includes the compiled Go executable (no Go toolchain needed).
COPY --from=builder --chown=node:node /app/.next/standalone ./
COPY --from=builder --chown=node:node /app/.next/static ./.next/static
COPY --from=builder --chown=node:node /app/public ./public
RUN mkdir -p /app/data && chown node:node /app/data

USER node
EXPOSE 9000
VOLUME ["/app/data"]
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
  CMD node -e "fetch('http://127.0.0.1:'+process.env.PORT+'/api/v1/meta').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"
CMD ["node", "server.js"]
