FROM golang:1.23 AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/dbgw-server ./cmd/server

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=builder /out/dbgw-server /app/dbgw-server
COPY web/dist /app/web/dist
ENV DBGW_SERVER_ADDR=:8080
ENV DBGW_WEB_DIR=/app/web/dist
EXPOSE 8080
ENTRYPOINT ["/app/dbgw-server"]
