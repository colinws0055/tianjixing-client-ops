import type { RouteRecordRaw } from 'vue-router';

import { $t } from '#/locales';

/**
 * 本地静态路由：仅保留框架必需页面（个人中心）
 * 业务菜单全部来自 go-admin 后端动态路由（menurole 接口）
 *
 * 注意：accessMode='backend' 时本文件的静态路由不会注册进路由表
 * （generateAccessible 只用后端菜单生成路由）。后端菜单覆盖不到的
 * 辅助页面（如工单详情 /ticket/detail/:id）改在 router/access.ts 的
 * AUXILIARY_MENU_ROUTES 里并入 fetchMenuListAsync 的返回值。
 */
const routes: RouteRecordRaw[] = [
  {
    name: 'Profile',
    path: '/profile',
    component: () => import('#/views/_core/profile/index.vue'),
    meta: {
      icon: 'lucide:user',
      hideInMenu: true,
      title: $t('page.auth.profile'),
    },
  },
];

export default routes;
