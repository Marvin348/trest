FROM golang:1.27.2-alpine AS builder

WORKDIR /app

COPY packages/platform ./packages/platform
COPY services/auth-service/go.mod services/auth-service/go.sum ./services/auth-service/

WORKDIR /app/services/auth-service

RUN go mod download

COPY services/auth-service ./

RUN CGO_ENABLED=0 go build -o /app/bin/auth-service ./cmd/server

# Runtime Stage
FROM alpine:3.22

WORKDIR /app

RUN apk add --no-cache ca-certificates

COPY --from=builder /app/bin/auth-service /app/auth-service

EXPOSE 8085

CMD ["/app/auth-service"]
