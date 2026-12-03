# server 后端镜像的多阶段构建。
# 构建上下文：docker-compose.yml 的 build context 指向 ../server（仓库 server/ 目录）。
# 阶段一 golang:1.27-alpine 完成 go build；阶段二 alpine:3.20 仅携带二进制与配置模板。
# 全部基础镜像为官方镜像，不修改、不分发，按计划 §8 口径作运行依赖。

# ---------- 阶段一：编译 ----------
# 与 server/go.mod 声明的 go 1.27.1 匹配的官方构建镜像。
FROM golang:1.27-alpine AS builder

# go.sum 校验与依赖拉取需要 CA 证书。
RUN apk add --no-cache ca-certificates

WORKDIR /src

# 先拷依赖清单再拷源码：清单未变时命中构建缓存，跳过 go mod download。
COPY go.mod go.sum ./

# GOPROXY：国内服务器直连 proxy.golang.org 不稳定，统一走国内模块代理（全球可达，无副作用）。
ENV GOPROXY=https://goproxy.cn,direct

RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# 再拷全部源码（含 cmd/、app/、common/、config/、template/ 等）。
COPY . .

# CGO_ENABLED=0：纯静态链接，运行阶段无需 glibc/musl 兼容层。
# -trimpath：去除本机路径信息，便于复现构建。
# 迁移与启动命令为 cobra 子命令：migrate（建表+种子）→ server（监听 8000）。
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/client-ops .

# ---------- 阶段二：运行 ----------
# 精简运行镜像；ca-certificates 供出网 HTTPS 调用，tzdata 供 Asia/Shanghai 时区。
# libc6-compat 兜底万一链接了 musl 之外动态库的场景（半兆体积，保留成本极低）。
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata libc6-compat

# 统一时区，与 PRD 部署口径一致。
ENV TZ=Asia/Shanghai

WORKDIR /app

# 编译产物与迁移模板。
# template/ 随镜像携带：migrate 启动链本身不读模板，`migrate --generate`
# 生成迁移文件与代码生成时才需要它。
COPY --from=builder /out/client-ops ./client-ops
COPY --from=builder /src/template ./template

# 配置模板不打包进镜像：settings.docker.yml 由 compose 以绑定挂载方式挂到 /app/config/，
# 避免改配置需要重建镜像；部署前按需替换其中的密钥（见文件内注释）。
# EXPOSE 仅作端口声明，供人与工具阅读。
EXPOSE 8000

# 首次启动先迁移（建表+种子，幂等），成功后启动服务；migrate 失败则容器退出，便于编排层感知。
# 配置文件路径与 compose 挂载点一致。
CMD ["sh", "-c", "./client-ops migrate -c /app/config/settings.docker.yml && exec ./client-ops server -c /app/config/settings.docker.yml"]
