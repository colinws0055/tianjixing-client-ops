# 客户全生命周期管理系统（tianjixing-client-ops）

小微外包公司自用的客户全生命周期管理系统（内部 ≤10 人、客户 ≤200）：售前线索 → 售中资料收集 → 云资源双价监控 → 企微提醒 → 售后工单，三端（内部后台 / 微信小程序 / 外发收集页）+ 单机部署。需求与迭代排期以 [`docs/PRD.md`](docs/PRD.md) 为唯一来源。

## 目录结构

| 目录 | 说明 |
|---|---|
| `server/` | Go 单体后端（go-admin v2.8.0 裁剪，module `tianjixing/client-ops`），监听 8000 |
| `admin-web/` | 内部后台前端（Vben Admin v5.7.0，pnpm workspace 单入口 apps/web-ele），dev 端口 5777 |
| `miniapp/` | 微信小程序（Taro 4.3.2 + Vue3 + TypeScript + Sass） |
| `deploy/` | 单机 Docker Compose 部署链路（Dockerfile / settings.docker.yml / docker-compose.yml / Caddyfile） |
| `docs/` | 需求文档（PRD.md）与开发计划（plans/） |
| `prototype/` | 高保真静态原型（已验收，只读保留；浏览器直接打开 `index.html` 走查） |

## 本地开发

启动顺序总则：**MySQL → server（首次或迁移变更时先 migrate）→ admin-web → miniapp**。

### 1. 后端（server/）

```powershell
# 前置：启动本地 MySQL（127.0.0.1:3306，root 空密码，业务库 client_ops）
D:\Users\Admin\localenvs\mysql\start-mysql.ps1

cd server
go run . migrate -c config/settings.yml   # 迁移 + 种子数据（首次或迁移变更时执行）
go run . server -c config/settings.yml    # 启动，监听 8000
```

管理员账号 `admin / 123456`；dev 模式登录接口需额外传 code/uuid（任意非空值）。

### 2. 前端（admin-web/）

需 Node 22（`admin-web/.node-version` 已声明，fnm 自动切换）。

```powershell
cd admin-web
pnpm install
pnpm dev          # 端口 5777，代理 /api → localhost:8000
```

适配层要点：API 路径不带 `/api` 前缀（集中在 `apps/web-ele/src/api/endpoints.ts`）；业务码 200 为成功，401/6401 表示认证失效。

### 3. 小程序（miniapp/）

```powershell
cd miniapp
npm install
npm run build:weapp   # 产物 dist/，用微信开发者工具导入预览
```

登录页调用 `POST /api/client/login`（R2-6 已接入真实微信登录：code2session + 手机号匹配自动绑定，签发客户 JWT；本地无真实凭据时按「微信登录失败」失败关闭）。

## 测试

```powershell
# 后端（在 server/）：已知 cmd/api/signal_test.go 7 个失败为 Windows 平台限制（上游固有），不算回归
go test ./...

# 前端（在 admin-web/）
pnpm run check:type

# 小程序（在 miniapp/）：当前验证方式即编译通过
npm run build:weapp
```

## Compose 部署（deploy/）

```powershell
# 1. 先构建前端产物（在 admin-web/）
pnpm run build:ele            # 产物 apps/web-ele/dist/

# 2. 部署（在 deploy/）
docker compose up -d --build  # caddy 映射 127.0.0.1:8080（内部 HTTP 网关）
```

说明：

- **正式服务器形态（前置网关终结 TLS）**：外部 `https://<域名>:<端口>` 由前置网关（openresty/nginx 等）终结 TLS 后反代到本 compose 的 caddy（默认 `127.0.0.1:8080`，`GATEWAY_PORT` 可覆盖）；caddy 为纯 HTTP 内部网关（`SITE_ADDRESS=http://`，默认即此形态），`/api/*` 与 `/collect/*` 反代 app、其余走前端静态资源。
- **本地直跑 HTTPS 验证**：裸跑 caddy 时 `SITE_ADDRESS` 不注入（或设为域名）走自动 HTTPS/本地 CA，详见 `deploy/Caddyfile` 头部注释。
- Caddyfile 两种形态均已过 `caddy validate`（v2.10.2）；compose 全链路已在正式服务器（openresty 前置 + 4438 端口域名）实测。

### 环境变量清单（deploy/.env）

| 变量 | 用途 | 缺省行为 |
|---|---|---|
| `MYSQL_ROOT_PASSWORD` | compose 内 MySQL root 密码（与 `deploy/settings.docker.yml` 的 DSN 密码一致，两处同步改） | 部署专用随机默认值 |
| `MYSQL_DATABASE` | 业务库名（与 DSN 一致） | `client_ops` |
| `SITE_ADDRESS` | caddy 站点地址（直跑 HTTPS 时设域名） | `http://`（前置网关形态） |
| `GATEWAY_PORT` | caddy 内部网关监听端口 | `8080` |
| `AK_MASTER_KEY` | **云账号 AK/SK 落库加密主密钥**（R2，PRD §5/§7）。16/24/32 字节随机串 | 缺失时 AK 管理接口明确报错、云同步跳过该账号（不崩溃）；**一旦设定不可更换**（更换后历史密文无法解密），换钥需离线重加密迁移 |
| `WECHAT_APPID` / `WECHAT_SECRET` | 微信小程序登录凭据（PRD F11）。**已接线**（R4-1 经环境变量覆盖通道） | 非空时覆盖 `deploy/settings.docker.yml` 的 `extend.wechat` 段；留空回落配置文件值。凭据缺失时小程序登录按「微信登录失败」失败关闭，不影响内部后台 |
| `JWT_SECRET` | 内部后台 JWT 密钥（`jwt.secret`），生产部署前必改项（R4-1 接线） | 非空时覆盖配置文件值；留空回落配置文件 |
| `JWT_CLIENT_SIGNINGKEY` | 小程序客户端 token 签名密钥（`extend.jwt-client.signingKey`），须与 `JWT_SECRET` 取不同值（双 token 体系隔离；R4-1 接线） | 非空时覆盖配置文件值；留空回落配置文件 |
| `DATABASE_SOURCE` | 数据库 DSN（`database.source`；R4-1 接线） | 非空时覆盖配置文件值，**须与 `MYSQL_ROOT_PASSWORD` / `MYSQL_DATABASE` 保持一致**（密码同 `deploy/settings.docker.yml` 的 DSN，改 `.env` 时两处同步改），且主机名用 `mysql`（compose 服务名）而非 `127.0.0.1`；留空回落配置文件 |

说明：

- 企业微信提醒 webhook **不是环境变量**：在后台「提醒规则」页配置（存库）。
- `WECHAT_APPID` / `WECHAT_SECRET` / `JWT_SECRET` / `JWT_CLIENT_SIGNINGKEY` / `DATABASE_SOURCE` 五个变量经 `server/config` 的环境变量覆盖助手（`server/config/envoverride.go`，R4-1）在启动期一次性写进配置全局：值为空（未设置或空串）即跳过、不打日志；非空覆盖并打一条 INFO 日志（只报变量名与配置项名，不打印值）。注意诊断命令 `go run . config -c config/settings.yml`（`server/cmd/config`）转储的是配置文件装载值，**不经覆盖通道**——部署形态下实际生效值可能是环境变量覆盖后的值，转储结果与运行实态可能不一致。

### 备份与恢复（R4-2）

`deploy/` 下提供两个行为对齐的一键备份脚本，备份 MySQL 业务库与上传资料目录两类数据：

| 脚本 | 运行环境 | DryRun | 保留策略 |
|---|---|---|---|
| `deploy/backup.sh` | Linux 服务器（bash） | `./backup.sh --dry-run` | `KEEP=7 ./backup.sh`（默认 14，经环境变量传入） |
| `deploy/backup.ps1` | **仅 pwsh（PowerShell 7+）**，Windows PowerShell 5.1 下因编码问题解析失败 | `pwsh -NoProfile -File backup.ps1 -DryRun` | `pwsh -NoProfile -File backup.ps1 -Keep 7`（默认 14） |

用法（在 `deploy/` 目录执行，或任意目录执行——脚本自动切到自身所在目录）。

Linux 服务器（正式部署形态）：

```bash
./backup.sh                 # 正常备份
./backup.sh --dry-run       # 只打印将执行的命令序列与产物路径，不执行任何命令
KEEP=7 ./backup.sh          # mysql-*/uploads-* 两类别各保留最近 7 份，超出删最旧
```

Windows（仅 pwsh 7+）：

```powershell
pwsh -NoProfile -File backup.ps1 -DryRun
pwsh -NoProfile -File backup.ps1 -Keep 7
```

要点：

- 产物落 `deploy/backups/`（目录不存在自动创建）：`mysql-YYYYMMDD-HHmmss.sql.gz`（业务库逻辑备份，`--single-transaction --triggers --routines` 不锁表）与 `uploads-YYYYMMDD-HHmmss.tar.gz`（上传资料目录 `client-ops-app:/app/data/uploads`，包内顶层为 `uploads/` 目录）。
- root 密码与库名都在 mysql 容器内读环境变量（compose 已注入，`deploy/.env` 覆盖值同样生效），脚本不在宿主机保存、拼接或回显密码。`deploy/.env` 自定义 `MYSQL_ROOT_PASSWORD` 时须与部署配置文件 DSN 的密码保持一致（见上表同步要求）。
- 失败语义：mysqldump 失败立即中止（删除半截产物、不继续打包 uploads）；app 容器不可达同样中止（已生成的 MySQL 备份保留）；`/app/data/uploads` 尚不存在（部署后还没有任何上传）时跳过 uploads 打包并提示。

**恢复命令**（灾难恢复或演练时，在 `deploy/` 下执行）：

```bash
# ① MySQL 业务库：与备份脚本同源，密码在容器内读环境变量（mysql 客户端的 -p 引号形态照此写；
#    自定义过 MYSQL_DATABASE 的部署把结尾 client_ops 换成实际库名）
gunzip < backups/mysql-YYYYMMDD-HHmmss.sql.gz | docker exec -i client-ops-mysql sh -c 'exec mysql -uroot -p"$MYSQL_ROOT_PASSWORD" client_ops'

# ② 上传资料：解包后 docker cp 回容器内落盘目录
tar -xzf backups/uploads-YYYYMMDD-HHmmss.tar.gz
docker cp ./uploads/. client-ops-app:/app/data/uploads
```

**强烈建议上线后做一次恢复演练**（备份产物导入临时库核对行数、uploads 解包核对文件数）——脚本跑成功不等于产物可恢复，这一步留在「上线前核对」清单内。

### 已有部署升级（旧上传目录迁移，一次性）

R4-2 起上传目录改落 `app-data` 卷（容器内 `/app/data/uploads`，与 `deploy/settings.docker.yml` 的 `extend.upload.path` 段配对）。旧版本上传落在容器可写层 `/app/uploads`（未持久化，重建即丢），升级前若旧容器内已有文件，按以下顺序迁移（与备份脚本头注记同源）：

```bash
cd deploy
# 1. .env 增补 R4-1 新变量（已有部署必读，见上方环境变量清单）：
#    JWT_SECRET / JWT_CLIENT_SIGNINGKEY（部署专用随机值）/ WECHAT_APPID / WECHAT_SECRET
#    按需 DATABASE_SOURCE（留空回落配置文件，不动即沿用旧 DSN）
# 2. 旧容器还在时抢救旧上传
docker cp client-ops-app:/app/uploads ./old-uploads
# 3. 重建（先在 admin-web/ 执行 pnpm run build:ele 产出新前端，再执行）
docker compose up -d --build
# 4. 旧上传迁入新落盘目录，迁移完成确认后 old-uploads/ 可删除
docker cp ./old-uploads/. client-ops-app:/app/data/uploads
```

### 上线前核对（人类项，部署者视角）

与 `docs/plans/2026-11-15-r4-step-plan.md` 验收节的清单互补，README 面向部署者执行：

1. **服务器重建 + 旧 uploads 迁移**：正式服务器 `docker compose up -d --build` 重建（含上传卷修复）；旧容器 `/app/uploads` 非空时按上节迁移。
2. **`.env` 填齐 + 真机登录**：补 `JWT_SECRET` / `JWT_CLIENT_SIGNINGKEY`（部署专用随机值，与配置文件值不同亦可，两密钥互不相同）、`WECHAT_APPID` / `WECHAT_SECRET`，重启后小程序真机登录验证。
3. **backup.sh 首跑 + 恢复演练**：服务器首跑 `./backup.sh`（可先 `--dry-run` 核对命令序列），再做一次恢复演练（备份产物导入临时库核对行数、uploads 解包核对文件数）。
4. **真实凭据联调**：真实阿里云 AK 联调同步（R2 验收遗留）、真实企微群 webhook 复验（R3 验收遗留）、小程序真机走查工单页与提审材料（见下节）。
5. **试运行数据导入**：用 R3-6 台账模板导入真实客户/合同/云资源；线索 Excel 导入（真实数据在用户手里）。

### 小程序提审核对（PRD 附录 C 逐条映射）

PRD 附录 C「上线前用户需准备」四项对应到本仓的配置位置/脚本：

| 附录 C 条目 | 本仓落点 |
|---|---|
| 1. 企微群机器人 webhook 地址（提醒目标群） | 后台「提醒规则」页配置（存库），**非环境变量**；配好后跑一次提醒扫描复验发送 |
| 2. 微信小程序 AppID + Secret（完成主体认证；手机号快捷授权需企业认证） | `deploy/.env` 的 `WECHAT_APPID` / `WECHAT_SECRET`（环境变量覆盖通道生效），或 `deploy/settings.docker.yml` 的 `extend.wechat` 段 |
| 3. 一台云服务器（≥2C4G）+ 已备案域名 | 本仓 compose 部署形态：前置网关（openresty 等）终结 TLS 反代 `127.0.0.1:8080`（`GATEWAY_PORT` 可覆盖）——该形态已在正式服务器实测；前置网关侧记得同步 `/collect` 反代（见下节） |
| 4. MySQL 手动备份的执行习惯（系统提供一键脚本） | `deploy/backup.sh`（服务器）/ `deploy/backup.ps1`（仅 pwsh 7+）；建议上线后完成一次恢复演练（见上节） |

### /collect 路由说明（R2 外发凭码收集页）

外发收集页是后端 embed 的服务端路由：客户访问 `{对外地址}/collect/{凭码}`，由 app 直接返回单文件 HTML（`server/app/collect/web/`），**不走前端静态资源**。因此：

- 本仓 `deploy/Caddyfile` 已含 `handle /collect/*` 反代到 `app:8000`；
- 正式服务器的前置网关（openresty/1Panel）侧需**同步**把 `/collect` location 反代到 caddy（127.0.0.1:8080）——当前 openresty 只转发 `/api` 与前端流量，不加这条收集页会 404。这是服务器侧手工操作，改完 `caddy validate`/`nginx -t` 同口径验证。



## 安全说明

- `server/config/settings.yml`、`deploy/settings.docker.yml` 里的 JWT 密钥是占位符，部署前必须换成自己生成的随机值。
- `deploy/.env` 里设置 `MYSQL_ROOT_PASSWORD`，不要把真实密码提交进仓库。
- 默认管理员账号仅供本地开发，生产部署前必须改密码。
