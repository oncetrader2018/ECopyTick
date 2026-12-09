# 多阶段构建 ECopyAPI（前端在镜像内自动构建，docker compose up --build 即可，无需本地先 build web）

# 1) 前端构建：在镜像内 npm install + npm run build，产物输出到 internal/ui/dist（被 Go 以 //go:embed 内嵌）
FROM node:20-alpine AS web
WORKDIR /web
# 国内网络：使用 npmmirror 镜像加速依赖安装
RUN npm config set registry https://registry.npmmirror.com
COPY web/package.json web/package-lock.json* ./
RUN npm install
COPY web/ ./
RUN npm run build

# 2) 后端构建
FROM golang:1.23-alpine AS build
WORKDIR /src
# 国内网络：使用 goproxy.cn 镜像拉取依赖（默认 proxy.golang.org 不可达）
ENV GOPROXY=https://goproxy.cn,direct
ENV GOSUMDB=off
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# 用镜像内刚构建好的前端覆盖（确保嵌入的是最新 UI）
COPY --from=web /web/dist ./internal/ui/dist
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/ecopytick ./cmd/server

# 3) 运行镜像
FROM alpine:3.20
# 安装根证书：PG 使用 sslmode=require 建立 TLS 连接时需要
RUN apk --no-cache add ca-certificates
WORKDIR /app
COPY --from=build /out/ecopytick /app/ecopytick
COPY config.yaml.example /app/config.yaml
# 实际监听端口由 ECOPY_HTTP_ADDR 控制（docker-compose 默认 :8080），此处标注文档端口
EXPOSE 8080 8443
ENTRYPOINT ["/app/ecopytick", "-config", "/app/config.yaml"]
