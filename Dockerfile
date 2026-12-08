# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.22-alpine AS build
WORKDIR /src
ARG TARGETOS
ARG TARGETARCH
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -ldflags="-s -w" -o /out/shopboard ./cmd/shopboard

FROM alpine:3.21
RUN apk add --no-cache ca-certificates su-exec tzdata \
    && mkdir -p /data/attachments
COPY entrypoint.sh /entrypoint.sh
COPY --from=build /out/shopboard /usr/local/bin/shopboard
RUN chmod +x /entrypoint.sh
VOLUME /data
EXPOSE 3001
ENV SHOPBOARD_DATA=/data \
    SHOPBOARD_ADDR=:3001 \
    PUID=568 \
    PGID=568
ENTRYPOINT ["/entrypoint.sh"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD ["/usr/local/bin/shopboard", "healthcheck"]
