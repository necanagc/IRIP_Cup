FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 1000 -S app && adduser -u 1000 -S app -G app

WORKDIR /app

COPY --from=builder /out/server /app/server
COPY configs /app/configs

RUN mkdir -p /app/data/uploads && chown -R app:app /app

USER app

EXPOSE 8080

CMD ["/app/server"]
