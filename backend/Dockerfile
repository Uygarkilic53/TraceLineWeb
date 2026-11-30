# ==============================================================================
# Traceline Backend Dockerfile (Multi-stage Go build)
# ==============================================================================

# Stage 1: Build the static Go binaries
FROM golang:1.27-alpine AS builder

RUN apk add --no-cache ca-certificates git

WORKDIR /app

# Leverage Docker layer caching for dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy backend source code (including docs/ and migrations/)
COPY . .

# Compile optimized static binaries for API server and idempotent seed CLI
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/traceline-api ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/traceline-seed ./cmd/seed

# Stage 2: Minimal, secure runtime container
FROM alpine:3.20 AS runner

# Install runtime dependencies: ca-certificates for TLS, tzdata for timezones, wget for healthcheck
RUN apk --no-cache add ca-certificates tzdata wget

WORKDIR /app

# Run as non-root user
RUN addgroup -S traceline && adduser -S traceline -G traceline

COPY --from=builder /app/traceline-api /app/traceline-api
COPY --from=builder /app/traceline-seed /app/traceline-seed
COPY --from=builder /app/migrations /app/migrations
RUN chown -R traceline:traceline /app

USER traceline

EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=5s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/readyz || exit 1

CMD ["/app/traceline-api"]
