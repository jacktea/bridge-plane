FROM golang:1.23 AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/bridgeplane-server ./cmd/server

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=builder /out/bridgeplane-server /app/bridgeplane-server
COPY web/dist /app/web/dist
ENV BRIDGEPLANE_SERVER_ADDR=:8080
ENV BRIDGEPLANE_WEB_DIR=/app/web/dist
EXPOSE 8080
ENTRYPOINT ["/app/bridgeplane-server"]
