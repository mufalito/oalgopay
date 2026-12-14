# syntax=docker/dockerfile:1
# OalgoPay — one image, two roles (docker-compose.yml picks the entrypoint):
#   gateway: /app/gateway
#   core:    /app/bin/blocknet-core-amd64-linux --api 0.0.0.0:18512 --data /app/data/blocknet

# ---- stage 1: fetch + verify the Blocknet core release ---------------------
FROM debian:bookworm-slim AS core
ARG CORE_VERSION=0.22.0
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates unzip && rm -rf /var/lib/apt/lists/*
WORKDIR /tmp
RUN curl -sLO "https://github.com/blocknetprivacy/core/releases/download/v${CORE_VERSION}/blocknet-core-amd64-linux-${CORE_VERSION}.zip" \
 && curl -sLO "https://github.com/blocknetprivacy/core/releases/download/v${CORE_VERSION}/SHA256SUMS.txt" \
 && grep " blocknet-core-amd64-linux-${CORE_VERSION}.zip\$" SHA256SUMS.txt | sha256sum -c - \
 && unzip -o "blocknet-core-amd64-linux-${CORE_VERSION}.zip" \
 && chmod +x blocknet-core-amd64-linux

# ---- stage 2: build static Go gateway binary -------------------------------
FROM golang:alpine AS builder
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/gateway ./cmd/gateway

# ---- stage 3: minimal runtime image ----------------------------------------
FROM debian:trixie-slim
ARG OALGOPAY_VERSION=1.0.0
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates tzdata libstdc++6 && rm -rf /var/lib/apt/lists/*
WORKDIR /app

COPY --from=builder /out/gateway /app/gateway
COPY --from=core /tmp/blocknet-core-amd64-linux /app/bin/blocknet-core-amd64-linux
COPY frontend/ /app/frontend/
COPY config.example.json /app/config.example.json

ENV OALGOPAY_API_BASE=http://core:18512 \
    OALGOPAY_DATADIR=/app/data/blocknet \
    OALGOPAY_DATA_DIR=/app/data \
    OALGOPAY_FRONTEND_DIR=/app/frontend \
    OALGOPAY_VERSION=${OALGOPAY_VERSION}

EXPOSE 8096
ENTRYPOINT ["/app/gateway"]
