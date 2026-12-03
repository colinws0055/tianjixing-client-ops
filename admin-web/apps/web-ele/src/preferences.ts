import { defineOverridesPreferences } from '@vben/preferences';

/**
 * @description 项目配置文件
 * 只需要覆盖项目中的一部分配置，不需要的配置不用覆盖，会自动使用默认配置
 * !!! 更改配置后请清空缓存，否则可能不生效
 */
export const overridesPreferences = defineOverridesPreferences({
  // overrides
  app: {
    // 动态路由来自 go-admin 后端菜单树
    accessMode: 'backend',
    // 默认首页：工作台（登录后直达业务概览）
    defaultHomePath: '/dashboard',
    // 内部后台固定简体中文
    locale: 'zh-CN',
    name: import.meta.env.VITE_APP_TITLE,
  },
  theme: {
    // 默认日间主题（对齐已验收原型的浅色内容区；用户手动切换暗色仍生效）
    mode: 'light',
  },
});
