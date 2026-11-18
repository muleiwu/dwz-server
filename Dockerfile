FROM --platform=$BUILDPLATFORM node:22.23.2-slim AS builder-web
WORKDIR /app
ENV TZ=Asia/Shanghai
RUN npm install -g pnpm@10.34.5
COPY admin-webui/ ./
RUN pnpm install --frozen-lockfile && pnpm run build:antd

FROM --platform=$BUILDPLATFORM golang:1.26.8-alpine AS builder-go
WORKDIR /app
ENV GOWORK=off CGO_ENABLED=0
RUN apk add --no-cache ca-certificates git tzdata && \
    mkdir -p /runtime/app/logs /runtime/app/config /runtime/etc && \
    cp /usr/share/zoneinfo/Asia/Shanghai /runtime/etc/localtime && \
    echo Asia/Shanghai > /runtime/etc/timezone
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=builder-web /app/apps/web-antd/dist/ ./static/admin/

ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
ARG APP_VERSION=unknown
ARG BUILD_TIME=unknown
ARG GIT_COMMIT=unknown
# Each Go build uses the native cores; serialize targets to bound compiler memory.
RUN --mount=type=cache,target=/root/.cache/go-build,sharing=locked \
    case "$TARGETARCH" in \
        amd64) export GOAMD64=${TARGETVARIANT:-v1} ;; \
        arm) export GOARM=${TARGETVARIANT#v} ;; \
    esac && \
    GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath \
        -ldflags="-s -w -X 'main.Version=$APP_VERSION' -X 'main.BuildTime=$BUILD_TIME' -X 'main.GitCommit=$GIT_COMMIT'" \
        -o /runtime/app/dwz .

FROM ghcr.io/loong64/alpine:3.24.3
LABEL org.opencontainers.image.licenses="MIT"
WORKDIR /app
COPY --from=builder-go /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder-go /usr/share/zoneinfo/ /usr/share/zoneinfo/
COPY --from=builder-go /runtime/ /
COPY LICENSE ./
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8080/health/simple"]
CMD ["./dwz", "start"]
