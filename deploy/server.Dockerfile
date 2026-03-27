# Frontend build stage
FROM node:20-alpine AS web-builder
WORKDIR /web
COPY web/package.json web/pnpm-lock.yaml* ./
# Install pnpm and dependencies
RUN npx pnpm install
COPY web/ ./
RUN npx pnpm build

# Go build stage
FROM golang:1.25-alpine AS builder
RUN apk add --no-cache git
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /out/bridgeplane-server ./cmd/server

# Final stage
FROM alpine:latest
WORKDIR /app
COPY --from=builder /out/bridgeplane-server /app/bridgeplane-server
COPY --from=web-builder /web/dist /app/web/dist
ENV BRIDGEPLANE_SERVER_ADDR=:8080
ENV BRIDGEPLANE_WEB_DIR=/app/web/dist
EXPOSE 8080
ENTRYPOINT ["/app/bridgeplane-server"]
