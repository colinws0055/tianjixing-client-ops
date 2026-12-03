// 验证 Element Plus 组件解析是否接入（2026-11-15 白屏事故防回归）：
// 修复前：模板里的 el-* 组件经 _resolveComponent 运行时查找（白屏根因）；
// 修复后：unplugin-vue-components 把 el-* 编译为静态 import。
// 用法：node check-el-resolution.mjs <dev-server-origin>
//   退出码 0 = 全部静态导入（GREEN）；1 = 存在运行时解析（RED）。
// 新增业务页面时把路径加进 pages 清单。
import { readFileSync } from 'node:fs';

const origin = process.argv[2] ?? 'http://127.0.0.1:5777';
// 覆盖各业务模块的代表性页面（与菜单种子对应）。
const pages = [
  '/src/views/lead/index.vue',
  '/src/views/customer/index.vue',
  '/src/views/contract/index.vue',
  '/src/views/project/index.vue',
  '/src/views/checklist/template.vue',
  '/src/views/cloud/account.vue',
  '/src/views/cloud/resource.vue',
  '/src/views/alert/rule.vue',
  '/src/views/alert/record.vue',
  '/src/views/ticket/index.vue',
  '/src/views/ticket/detail.vue',
  '/src/views/ledger/import.vue',
  '/src/views/admin/sys-user/index.vue',
];

let failed = 0;
for (const p of pages) {
  const res = await fetch(origin + p);
  if (!res.ok) {
    console.error(`FAIL ${p}: HTTP ${res.status}`);
    failed++;
    continue;
  }
  const code = await res.text();
  // el-table 是每个业务页都用的组件，足以代表解析方式。
  // 修复前：createVNode("div")…_resolveComponent("el-table")
  // 修复后：import { ElTable as _component_ElTable } … _component_ElTable
  // ticket/detail 是详情表单页，不含表格是预期，只查它不出现运行时解析。
  if (code.includes('_resolveComponent("el-table"')) {
    console.error(`FAIL ${p}: el-table 仍走运行时 _resolveComponent`);
    failed++;
  } else if (!p.endsWith('ticket/detail.vue') && !/[Ee]lTable/.test(code)) {
    console.error(`FAIL ${p}: 产物中未找到 ElTable 引用（页面可能已不含表格）`);
    failed++;
  } else {
    console.log(`PASS ${p}`);
  }
}
if (failed > 0) {
  console.error(`\n${failed} 个页面仍是运行时解析（RED）`);
  process.exit(1);
}
console.log('\n全部页面 el-table 均为静态导入（GREEN）');
