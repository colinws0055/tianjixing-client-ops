# R4 上线后管理后台「点击任意菜单空白」修复计划

> 2026-11-15 排查定案。根因已实验验证，本计划为修复与防回归方案。

## 一、根因（已锁定并验证）

**Element Plus 组件库从未注册进 Vue 应用，业务页面模板里的 `<el-table>` / `<el-dialog>` 等组件在运行时解析失败。**

证据链：

1. **用户症状**：登录成功（首页 404 兜底页 + 布局正常显示），点击任意菜单进入业务页面后整页空白/纯黑。
2. **本地 dev 复现**（pnpm dev + 本地 server，admin/123456）：进入 `#/crm/lead`、`#/crm/customer`、`#/admin/sys-user` 等业务页全部白屏，控制台刷屏：
   - `[Vue warn]: Failed to resolve component: el-input / el-option / el-select / el-button / el-table-column …`
   - `TypeError: Cannot destructure property 'row' of 'undefined'`（`<template #default="{ row }">` 作用域插槽因父组件是未解析的字符串标签，被当普通子节点函数直接调用）
   - `TypeError: Cannot read properties of null (reading 'parentNode')`（渲染树崩溃后 RouterView 更新连锁失败，之后整站任何路由都渲染空）
3. **决定性实验**：在 `bootstrap.ts` 临时加 `app.use(ElementPlus)` 后同一页面完整渲染（侧栏/顶栏/表格/数据行全部正常），移除后恢复白屏。假设证伪路径已闭合。
4. **静态确认**：
   - `apps/web-ele/src/bootstrap.ts` 只注册了 `v-loading` 指令（第 38 行），无 `app.use(ElementPlus)`；
   - `apps/web-ele/vite.config.ts` 的 `unplugin-element-plus` **只注入样式，不做组件解析**（它不是 unplugin-vue-components）；
   - `adapter/component/index.ts` 注册的组件仅供 Vben Form schema 驱动使用（ElButton/ElInput 等以 `globalShareState.setComponents` 注册），**不进 Vue 全局组件表**；
   - dev server 编译产物里 el-* 全部走 `_resolveComponent()` 运行时查找（已抓取 `/src/views/lead/index.vue` 编译输出确认）；
   - `pnpm-lock.yaml` 中无 unplugin-vue-components；git 历史（5a8fff3 落地时）确认 vite 插件链从来没有组件解析器。

**为什么 R1–R4 联调全绿没发现**：历轮联调验证以「接口 200 ✓」为主线，浏览器 UI 走查只走到登录页/首页兜底页（这两个页面用的是 Vben 自身组件 + 登录表单经 Vben Form schema 驱动，恰好都绕开了 el-* 全局注册），业务列表页从未在浏览器真实打开过。线上构建产物与本地源码一致（183 个静态文件全量核对 200、主包哈希一致），排除部署产物差异。

**连带问题（同源，一并修）**：14 个菜单项的 component 指向不存在的页面（系统管理类 sys-api/sys-role/sys-menu/sys-dept/sys-post/dict/sys-config/日志/定时任务/监控/开发工具等），点击会落到 404 兜底页而非业务页。这是底座裁剪时页面被删、菜单种子未同步清理的残留。

## 二、修复方案

### 修复 1（核心）：注册 Element Plus 组件解析

在 `apps/web-ele/vite.config.ts` 增加 unplugin-vue-components 按需自动解析（推荐，体积最优）：

```ts
import { defineConfig } from '@vben/vite-config';
import ElementPlus from 'unplugin-element-plus/vite';
+import Components from 'unplugin-vue-components/vite';
+import { ElementPlusResolver } from 'unplugin-vue-components/resolvers';

 export default defineConfig(async () => {
   return {
     application: {},
     vite: {
       plugins: [
         ElementPlus({ format: 'esm' }),
+        // 解析模板中的 el-* 组件为按需 import（样式由上方 unplugin-element-plus 注入）。
+        // 没有它，el-* 在运行时走 _resolveComponent 查找，全局未注册即渲染失败白屏。
+        Components({
+          resolvers: [ElementPlusResolver({ importStyle: false })],
+          dts: 'src/components.d.ts',
+        }),
       ],
       // …proxy 保持不变
     },
   };
 });
```

要点：
- `importStyle: false`：样式继续由既有 `unplugin-element-plus` 负责，避免双份样式。
- 依赖 `unplugin-vue-components` 需加入 `apps/web-ele/package.json` devDependencies（MIT 许可，符合 B 档口径）。
- **备选**：若不想引新依赖，在 `bootstrap.ts` 加 `app.use(ElementPlus)`（全量注册，包体约 +300KB gzip，内部 ≤10 人系统可接受）。二选一，推荐前者。

### 修复 2（连带）：清理幽灵菜单

14 个 component 无对应页面的菜单（接口管理/角色管理/菜单管理/部门管理/岗位管理/字典管理/参数管理+参数设置/日志管理/定时任务 Schedule/服务监控/表单构建/系统接口/代码生成）：
- 写一个数据迁移（参照既有 1786700020000 形态）：按 component 路径清单删除对应 `sys_menu` 记录及其 `sys_menu_api_rule` 绑定与 Casbin 策略残留；
- 保留「用户管理」「线索管理」等有页面的菜单；
- 迁移幂等（NOT EXISTS/按 path 匹配）。

### 修复 3（防回归）：联调清单补浏览器 UI 走查

`docs/plans/` 后续迭代联调步骤中，明确「每个新增菜单页在浏览器打开并截图存证」，接口 200 ≠ 页面可用。本次事故的直接教训。

**具体口径（后续迭代联调步骤模板追加两步）：**

1. **菜单页浏览器走查**：每轮联调收尾，以真实登录态在浏览器逐一点击侧栏全部菜单（含新增菜单），确认内容区渲染出表格/表单/数据，控制台无 `Failed to resolve component`、无 `TypeError`。截图或快照存 `.openchamber/screenshots/` 留证。
2. **构建产物组件断言**（本次修复随附的可重复验证）：dev server 起后跑
   `node admin-web/scripts/check-el-resolution.mjs http://127.0.0.1:5777`
   ——断言业务页 el-table 为静态导入而非运行时 `_resolveComponent`。新增业务页面时把路径加进脚本清单。

**为何接口全绿仍翻车**：历轮联调的验证主线是「接口 200 ✓ + curl 响应体正确」，浏览器只走到登录页（Vben Form schema 驱动，恰好绕开 el-* 全局注册）与 404 兜底页；业务列表页从未在浏览器真实打开过。el-* 组件运行时解析失败不报 HTTP 错、不进后端日志，只有浏览器控制台能看到——UI 走查不可替代。

## 三、验证步骤（修复 1 完成后）

1. `pnpm install`（新增依赖）→ `pnpm dev`。
2. 浏览器登录 → 逐一点击全部有页面的菜单：线索/客户/合同/项目/清单模板/云账号/云资源/提醒规则/提醒记录/工单/台账导入/用户管理，全部渲染出表格与数据，控制台零 `Failed to resolve component`。
3. `pnpm run check:type` 通过。
4. `pnpm run build:ele` 构建成功。
5. 修复 2 迁移后：`go run . migrate -c config/settings.yml`，重新登录侧栏无幽灵菜单，点击无 404 兜底。
6. 部署：构建产物上传服务器 → `docker compose up -d --build`（或仅同步 dist 卷）→ 外网复测第 2 步。

## 四、风险与回退

- unplugin-vue-components 生成的 `components.d.ts` 需提交（类型声明，避免 CI 类型检查漂移）。
- 全量注册备选方案会把 element-plus 打进主包，首屏加载体积增大，但功能等价。
- 回退：revert 修复 1 的 vite.config 变更即可，无数据变更风险；修复 2 迁移附带在新版本记录里，回退镜像 + 恢复备份可撤销。
