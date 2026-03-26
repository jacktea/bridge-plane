FROM golang:1.23 AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/bridgeplane-agent ./cmd/agent

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=builder /out/bridgeplane-agent /app/bridgeplane-agent
ENTRYPOINT ["/app/bridgeplane-agent"]
