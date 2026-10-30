ARG GO_VERSION=1.27.0
FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o qurafy-app ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o qurafy-migrator ./cmd/migrate
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o qurafy-seeder ./cmd/seed_quran
# Worker Content Sync dijalankan sebagai service terpisah di UAT, supaya
# menyalakan ulang API tidak menghentikan sync yang sedang berjalan.
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o qurafy-quran-sync ./cmd/quran_sync

FROM alpine:3.21.7 AS final

RUN apk --no-cache add ca-certificates tzdata

RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /app/qurafy-app .
COPY --from=builder /app/qurafy-migrator .
COPY --from=builder /app/qurafy-seeder .
COPY --from=builder /app/qurafy-quran-sync .
COPY --from=builder /app/migrations ./migrations

RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 5000

CMD ["./qurafy-app"]
