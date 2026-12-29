# WeaveClip Web 镜像（工单 WO11-02）：构建静态资源后由 nginx 托管并反代 API/WS。
# 构建上下文 = 仓库根目录：docker build -f deploy/web.Dockerfile .
FROM node:20-alpine AS build
WORKDIR /app

# 前端构建期环境变量（官网统一认证 / 网页演示版）：
#   VITE_AUTH_API_BASE  Cloudflare Worker 认证微服务地址
#   VITE_WEB_DEMO       true 时启用登录后的网页演示版（基础演示 + 轻量 WebM 导出）
ARG VITE_API_MODE=real
ARG VITE_API_BASE_URL=/api
ARG VITE_AUTH_API_BASE=
ARG VITE_WEB_DEMO=false
ENV VITE_API_MODE=$VITE_API_MODE \
    VITE_API_BASE_URL=$VITE_API_BASE_URL \
    VITE_AUTH_API_BASE=$VITE_AUTH_API_BASE \
    VITE_WEB_DEMO=$VITE_WEB_DEMO
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ .
RUN pnpm build

FROM nginx:1.27-alpine
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
