# ---- Builder Stage ----
FROM golang:1.27-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

# Cache: 先 COPY go.mod/go.sum 让 docker 层命中 cache，依赖变动才重新 download
COPY go.mod go.sum ./
RUN go mod download

# 再 COPY 源码
COPY . .

ARG BUILD_VERSION=dev

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-s -w -X 'github.com/youyun/go-service-kit/cmd/service.BuildVersion=${BUILD_VERSION}'" \
    -o /go-service-kit ./cmd/service

# ---- Runtime Stage ----
FROM gcr.io/distroless/static:nonroot AS runtime

WORKDIR /

# 二进制 + CA certs + timezone data（用于 Zap time / OTel stdout timezone）
COPY --from=builder /go-service-kit /go-service-kit
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

USER nonroot:nonroot

EXPOSE 8080

ENTRYPOINT ["/go-service-kit"]
CMD ["serve"]
