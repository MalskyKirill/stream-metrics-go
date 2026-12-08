FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./

RUN go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" \
    -o /app/stream-metrics-go .

FROM alpine:3.23

WORKDIR /app

COPY --from=builder /app/stream-metrics-go .

USER 10001:10001

EXPOSE 8080

ENTRYPOINT ["/app/stream-metrics-go"]