# admin-web — 客户全生命周期管理系统 内部后台

基于 [vue-vben-admin](https://github.com/vbenjs/vue-vben-admin) v5.7.0（MIT）裁剪的单应用后台前端，
对接 `server/`（go-admin v2.8.0）的登录、用户信息与动态菜单接口。

## 目录说明

- `apps/web-ele/` — 唯一应用入口（Element Plus 版），登录页/布局/路由守卫/适配层都在这里
- `packages/`、`internal/`、`scripts/` — Vben monorepo 内部包，未改动

## 与上游的差异（裁剪记录）

- 删除其余演示应用：`apps/web-antd`、`web-antdv-next`、`web-naive`、`web-tdesign`、`playground/`、`docs/`
- 删除演示页面 `views/dashboard`、`views/demos` 与对应路由模块、语言包
- 登录页去掉 mock 账号下拉与滑块验证码，改为用户名/密码表单
- 接口适配层对接 go-admin 契约（见 `apps/web-ele/src/api/`）：
  - 登录 `POST /api/v1/login`（token 在响应顶层），用户信息 `GET /api/v1/getinfo`，
    动态菜单 `GET /api/v1/menurole`（go-admin 菜单树 → Vben 后端路由模型的转换在 `src/api/core/menu.ts`）
- Vite 代理：`/api → http://localhost:8000`（`apps/web-ele/vite.config.ts`）
- 移除 lefthook / commitlint / changeset 等仓库工程链（避免 git hooks 落到上层主仓库）

## 本地开发

```bash
# 需要 Node 22.18+/24（仓库 .node-version=22.22.0，fnm 自动切换）与 pnpm >= 10
pnpm install
pnpm dev        # 等价于 pnpm -F @vben/web-ele run dev，默认 http://localhost:5777
```

需先启动后端（在 `server/`）：`go run . server -c config/settings.yml`。
登录账号见 R0 计划（管理员 admin）。

## 构建与检查

```bash
pnpm build:ele   # 产出 apps/web-ele/dist/
pnpm run check:type   # 仅 web-ele 的 vue-tsc 类型检查
```
