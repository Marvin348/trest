FROM golang:1.27.2-alpine AS builder

WORKDIR /app

COPY services/mcp-server/go.mod services/mcp-server/go.sum ./

RUN go mod download

COPY services/mcp-server ./

RUN CGO_ENABLED=0 go build -o /trest-mcp ./cmd/mcp

# Runtime Stage
FROM alpine:3.22

COPY --from=builder /trest-mcp /usr/local/bin/trest-mcp

ENTRYPOINT ["/usr/local/bin/trest-mcp"]