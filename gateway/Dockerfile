# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder

WORKDIR /src/gateway
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG MAIN=.
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/service "$MAIN"

FROM alpine:3.23 AS runner

RUN addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=builder /out/service ./service
USER app

EXPOSE 8080
CMD ["./service"]
