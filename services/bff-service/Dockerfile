FROM golang:1.27.2-alpine AS builder

WORKDIR /app

COPY packages/platform ./packages/platform
COPY packages/secretcrypto ./packages/secretcrypto
COPY services/bff-service/go.mod services/bff-service/go.sum ./services/bff-service/

WORKDIR /app/services/bff-service

RUN go mod download

COPY services/bff-service ./

RUN CGO_ENABLED=0 go build -o /app/bin/bff-service ./cmd/server

# Runtime Stage
FROM alpine:3.22

WORKDIR /app

RUN apk add --no-cache ca-certificates

COPY --from=builder /app/bin/bff-service /app/bff-service

EXPOSE 8095

CMD ["/app/bff-service"]
