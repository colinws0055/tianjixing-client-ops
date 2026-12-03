# AGENTS.md

## 项目现状

客户全生命周期管理系统（小微外包公司自用，内部 ≤10 人、客户 ≤200）。R0 底座真实代码已落地，当前仓库：

- `docs/PRD.md` — 唯一需求来源（v1.0，状态待评审）。功能编号 F1–F30 分 P0/P1/P2，含数据实体、关键流程、架构、迭代排期（R0–R4）与附录。做任何功能前先读 PRD 对应条目，以其为准。
- `docs/plans/` — 开发计划（R0–R4 任务分解与进度勾选），迭代执行以其为输入。
- `prototype/` — 高保真静态原型（纯 HTML/CSS/JS，无构建、无依赖、无框架）。已验收，只读保留、不再改动；浏览器直接打开 `prototype/index.html` 即可走查。
- `server/` — Go 单体后端（go-admin v2.8.0 裁剪，module `tianjixing/client-ops`）：系统核心（用户/角色/菜单/API 管理、Casbin、JWT 登录、操作日志、定时任务）+ 客户端路由组 `/api/client/*`（内部/客户双 token 隔离，微信登录已接入）+ 外发收集组 `/api/collect/*`（凭码 + IP 限速）。监听 8000。
- `admin-web/` — 内部后台前端（Vben Admin v5.7.0，pnpm workspace 单入口 apps/web-ele，Node 22）：已适配 go-admin 登录与动态菜单。
- `miniapp/` — 微信小程序（Taro 4.3.2 + Vue3 + TypeScript + Sass）：登录绑定、项目清单、费用三组页面。
- `deploy/` — 单机 Docker Compose 部署链路（Dockerfile / settings.docker.yml / docker-compose.yml / Caddyfile），Caddyfile 已过 `caddy validate`；环境变量清单与 /collect 路由说明见 README。

后续迭代按 PRD §9 排期推进（R1 售前 → R2 售中+云 → R3 提醒+售后 → R4 上线），每迭代启动时以计划对应节为输入编写步骤级执行计划再执行。

**R1 已完成（2026-11-13）**：R1-0 至 R1-9 及前端、菜单全部交付，端到端联调通过（两项验收达成）。后端新增 `server/app/lead|customer|contract|project|checklist` 五业务模块（迁移 1786700013000–1786700020000），前端新增 `admin-web/.../views/{lead,customer,contract,project}` 四页面。

**R2 已完成（2026-11-14）**：R2-0 至 R2-12 及前端（R2-F1/F2）、菜单（R2-M）、端到端联调收尾（R2-Z）全部交付，13 步联调全绿。后端新增 `server/app/{checklist 增强,collect,upload,cloud|client 增强}` 模块（迁移 1786700021000–1786700028000）：清单模板库驱动、三态状态机与缺失校验、内部代录与外发凭码收集（embed 页 + IP 限速）、云账号 AK AES-GCM 加密管理、阿里云资源同步 cron、费用双价与深链、微信登录绑定与小程序客户端接口。部署侧：compose 补 AK_MASTER_KEY/微信凭据注入通道，Caddyfile 补 /collect/* 反代（openresty 侧需同步，见 README），SetTrustedProxies 加固落地。R3 移交项清单见 `docs/plans/2026-11-14-r2-step-plan.md` 末节。R3 启动前建议：真实阿里云 AK 联调同步（R2 验收遗留人类项）、微信开发者工具真机走查登录链路。

**R3 已完成（2026-11-15）**：R3-0 至 R3-6 及前端（R3-F1）、小程序工单页（R3-F2）、菜单种子（R3-M）、端到端联调收尾（R3-Z）全部交付，9 步联调全绿。后端新增 `server/app/{alert,ticket,audit,ledger}` 四模块（迁移 1786700029000–1786700060000）：提醒规则四类事件配置与档位校验、提醒引擎（四类扫描器 + `{type}:{objectId}:{days}` 幂等键 + 企微 webhook markdown，webhook 空时只落 pending）、认领静默、简单工单三态闭环（内部六接口 + 小程序四接口双入口）、操作审计（登录/AK 增删改/售价/清单确认四类埋点，AK 审计 JSON 键集白名单无密文）、客户/合同/云资源台账 Excel 三模板导入（失败行回执）。前端新增 `admin-web/.../views/{alert,ticket,ledger}` 五页面，小程序新增工单列表/详情两页。联调结论：幂等（同场景重扫零新增零重发）、认领静默（认领后重扫零生成）、工单全流程（提交→指派→处理中→已关闭，已关闭评论 422）均达成；R3 无新增环境变量（webhook 在后台界面配置）。R4 移交项清单见 `docs/plans/2026-11-15-r3-step-plan.md` 末节。

**R4 已完成（2026-11-15）**：R4-0 至 R4-3 及主线串测（R4-Z）、文档收尾全部交付，PRD §6.1 主线十步串测 + 三端全量回归全绿，联调零产品缺陷。R4-0 清理 R3 移交三处（规则启停白名单校验、工单 create_by 按通道收敛、alert-record webhook `json:"-"`）并收敛 client 工单窄 DTO；R4-1 新增 `server/config/envoverride.go` 白名单 env 覆盖通道（`JWT_SECRET`/`JWT_CLIENT_SIGNINGKEY`/`WECHAT_APPID`/`WECHAT_SECRET`/`DATABASE_SOURCE`，启动期一次性补丁，接入 server 与 migrate 装配点）；R4-2 修复上传目录未持久化（`{{SECRET_qwscmjwc}}` 显式 `upload.path: /app/data/uploads` + compose `app-data` 卷，防容器重建丢资料）并新增 `deploy/backup.ps1|backup.sh` 一键备份（mysqldump + uploads tar、DryRun、默认保留 14 份、失败中止）；R4-3 完善 README 部署文档（环境变量表、备份恢复、已有部署升级注记、小程序提审核对）。串测要点：线索 Excel 导入查重合并（跟进记录保留）、转化防重、待交付缺失拦截与补齐放行、提醒三轮扫描（生成/幂等/认领静默，临时 Go 测试直调 ScanAll 后即删）、工单闭环（已关闭评论业务码 422）、审计四类事件落库、AK 密文落库无明文。上线前人类项与 P1 移交清单见 `docs/plans/2026-11-15-r4-step-plan.md` 末节。

## 硬性红线

- **依赖许可证（B 档口径，PRD §2）**：业务与框架代码仅允许 MIT 协议；Apache-2.0 库只可作不修改、不分发、保留版权声明的编译依赖；禁用 AGPL/GPL/SSPL 及「核心开源 + 企业版闭源」项目。注意 gin-vue-admin 实为 Apache-2.0，不可作底座；底座已定为 go-admin。引入任何新依赖前先核许可证。
- **成本保密**：`CloudResource.cost_price` 与差价只允许出现在内部接口；客户接口（`/api/client/*`）的 DTO 不得包含任何成本字段（PRD §5 明确的代码评审红线）。
- **密钥安全**：客户阿里云 AK/SK 必须 AES-GCM 加密落库（主密钥来自环境变量 `AK_MASTER_KEY`），后台展示仅末 4 位。
- **范围控制**：PRD §1「非目标」明确不做的事（独立网页门户、应收台账、多租户、Excel 导出、提醒升级链等）不要顺手实现。

## 原型（prototype/）约定

- 三端入口：`index.html`（导航页）→ `admin/`（PC 后台 13 页）、`miniapp/`（手机壳内小程序模拟）、`collect/`（外发凭码收集页）。
- 共享资源在 `assets/`：`base.css`（设计变量与基础样式）、`mock.js`（Mock 数据层）、`shell.js`（后台外壳）。
- `mock.js` 的种子数据存于浏览器 localStorage（固定 key，跨页面共享）：小程序端/收集页的操作会实时反映到后台页面（同一浏览器）；`DB.seed()` 可重灌，入口页有「重置演示数据」。
- `admin/` 下新增或修改页面必须遵循 `shell.js` 头部注释约定的页面骨架：`<body class="app">` + `<aside id="js-sidebar">` + `<header id="js-topbar">` + `<main class="content">`，侧栏与角色视角切换由 shell.js 渲染。
- **缓存版本号约定**：所有页面以 `?v=YYYYMMDD` 查询参数引用共享静态资源（当前为 `v=20261112`）。改动 `assets/` 下任何文件后，必须同步更新全部引用处的版本号，否则浏览器缓存会掩盖改动。

## 构建 / 测试 / 验证命令

启动顺序总则：**MySQL → server（首次或迁移变更时先 migrate）→ admin-web（dev）或 compose（部署）→ miniapp（构建预览）**。

### 后端（server/）

- 前置：启动本地 MySQL（`D:\Users\Admin\localenvs\mysql\start-mysql.ps1`；127.0.0.1:3306，root 空密码，业务库 `client_ops`）。
- 迁移 + 种子：`go run . migrate -c config/settings.yml`（首次或迁移变更时执行）。
- 启动：`go run . server -c config/settings.yml`（监听 8000）。
- 登录验证：管理员 `admin / 123456`；dev 模式登录接口需传 code/uuid 任意非空值。
- 测试：`go test ./...`。**已知例外**：`cmd/api/signal_test.go` 7 个失败为 Windows 平台限制（上游固有），不计回归；另有 `app/other/apis/tools` 两个 symlink 权限用例与 `cmd/migrate` 的 `TestGenFileWritesTheMigration`/`TestGenFileReportsAFileItCannotWrite`（共 4 个）在无符号链接特权的 Windows 会话失败，同为环境性既有失败（基线复跑确认），不计回归。

### 前端（admin-web/）

- Node 22（`admin-web/.node-version` 已声明，fnm 自动切换）。
- 安装：`pnpm install`；启动：`pnpm dev`（端口 5777，代理 `/api` → localhost:8000）。
- 验证：`pnpm run check:type`；构建：`pnpm run build:ele`（产物 `apps/web-ele/dist/`）。
- 适配层要点：API 路径不带 `/api` 前缀（集中在 `apps/web-ele/src/api/endpoints.ts`）；业务码 200 成功、401/6401 认证失效。

### 小程序（miniapp/）

- 安装：`npm install`；构建：`npm run build:weapp`（产物 `dist/`，微信开发者工具导入预览）。
- 登录页调用 `POST /api/client/login`（当前 501 桩，R2 接入真实微信登录）。

### Compose 部署（deploy/）

1. 先在 `admin-web/` 执行 `pnpm run build:ele` 产出前端静态文件。
2. 在 `deploy/` 执行 `docker compose up -d --build`（caddy 映射 127.0.0.1:8080 内部 HTTP 网关；正式形态 TLS 由前置网关终结，本地直跑 HTTPS 验证见 `deploy/Caddyfile` 头注释）。
3. 前置网关把目标域名反代到 `http://127.0.0.1:8080`（`GATEWAY_PORT` 可覆盖）。

现状：部署链路已在正式服务器实测（openresty 于 4438 终结 TLS → caddy 内部网关 8080 → app/mysql），外网 `https://openai-api.tianjixing.com.cn:4438` 全通；本地直跑 HTTPS 验证见 `deploy/Caddyfile` 头注释。

## 提交信息标准

提交信息必须全部使用简体中文，包含两部分必选内容——概述、新增或修改文件及对应路径：

```
<概述：一句话说明本次提交目的，命令式动词开头（添加/修复/调整/移除…）>

新增或修改文件：
- 新增 <仓库相对路径>
- 修改 <仓库相对路径>
- 删除 <仓库相对路径>
```

- 文件路径一律用仓库根目录的相对路径，每行一条；文件较多时按目录归类。
- 需要说明的细节（背景、影响范围、注意事项）放在文件清单之后，可省略。
- 提交前用 `git status` 核对文件清单与实际改动一致。

示例：

```
新增 AGENTS.md：仓库协作约定与提交标准

新增或修改文件：
- 新增 AGENTS.md
```

## 其他约定

- 文档、代码注释、页面文案、提交信息一律使用简体中文。
- `.openchamber/`（会话产物）已由 `.gitignore` 排除；`.codegraph/` 为本地代码索引，不要提交。
- 构建、测试、验证命令与启动顺序见「构建 / 测试 / 验证命令」一节（含已知例外）。
