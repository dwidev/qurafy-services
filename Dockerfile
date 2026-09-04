ARG GO_VERSION=1.27.0
FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o qurafy-app ./cmd/api

FROM alpine:3.21.7 AS final

RUN apk --no-cache add ca-certificates tzdata

RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /app/qurafy-app .

RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 5000

CMD ["./qurafy-app"]
