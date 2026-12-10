#syntax=docker/dockerfile:1

FROM golang:1.26.3-alpine AS builder

WORKDIR /src

RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build \
        -ldflags="-s -w" \
        -o /out/ticketsystem-api \
        ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot AS runtime

WORKDIR /app

COPY --from=builder /out/ticketsystem-api /app/ticketsystem-api

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/app/ticketsystem-api"]
