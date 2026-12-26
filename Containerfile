# Build stage
FROM docker.io/library/golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

WORKDIR /build

# Install build dependencies
RUN apk add --no-cache git ca-certificates

# Copy go mod files first for better caching
COPY go.mod go.sum ./
RUN go mod download

# Copy only the server's source and embedded assets into the build stage.
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
COPY web ./web

# Build version arg (injected by CI from git tag, e.g. "0.1.1")
ARG BUILD_VERSION=dev

# Build the application
RUN CGO_ENABLED=0 GOOS=linux GOCACHE=/tmp/go-build go build \
    -ldflags="-w -s -X 'github.com/HammerMeetNail/nabu/internal/version.Version=${BUILD_VERSION}'" \
    -o nabu ./cmd/server \
    && rm -rf /tmp/go-build

# Runtime stage
FROM docker.io/library/alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

WORKDIR /app

# Install runtime dependencies (apk upgrade pulls in security fixes for
# base-image packages, e.g. OpenSSL CVE-2026-14456)
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata

# Create non-root user
RUN adduser -D -g '' appuser

# Copy binary from builder
COPY --from=builder /build/nabu .

# Set ownership
RUN chown -R appuser:appuser /app

# Switch to non-root user
USER appuser

# Expose port
EXPOSE 8080

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8080/ready || exit 1

# Run the application
CMD ["./nabu"]
