FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /out/bridgeplane-agent ./cmd/agent

FROM alpine:latest
WORKDIR /app
COPY --from=builder /out/bridgeplane-agent /app/bridgeplane-agent
ENTRYPOINT ["/app/bridgeplane-agent"]
