import { defineConfig } from '@vben/vite-config';

import ElementPlus from 'unplugin-element-plus/vite';
import Components from 'unplugin-vue-components/vite';
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers';

export default defineConfig(async () => {
  return {
    application: {},
    vite: {
      plugins: [
        ElementPlus({
          format: 'esm',
        }),
        // 解析模板中的 el-* 组件为按需 import（样式由上方 unplugin-element-plus 统一注入）。
        // 没有它，el-* 在运行时走 _resolveComponent 查找——全局未注册时组件
        // 解析失败，业务页渲染崩溃白屏（2026-11-15 线上事故根因，见
        // docs/plans/2026-11-15-admin-blank-page-fix-plan.md）。
        Components({
          dts: 'src/components.d.ts',
          resolvers: [ElementPlusResolver({ importStyle: false })],
        }),
      ],
      server: {
        proxy: {
          // go-admin 后端：/api/v1/* 原样转发，不做路径重写
          '/api': {
            changeOrigin: true,
            target: 'http://localhost:8000',
            ws: true,
          },
        },
      },
    },
  };
});
