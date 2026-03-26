FROM golang:1.23 AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/dbgw-agent ./cmd/agent

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=builder /out/dbgw-agent /app/dbgw-agent
ENTRYPOINT ["/app/dbgw-agent"]
