import type {
  ComponentRecordType,
  GenerateMenuAndRoutesOptions,
} from '@vben/types';

import { generateAccessible } from '@vben/access';
import { preferences } from '@vben/preferences';

import { ElNotification } from 'element-plus';

import { getAllMenusApi } from '#/api';
import { BasicLayout, IFrameView } from '#/layouts';

const forbiddenComponent = () => import('#/views/_core/fallback/forbidden.vue');

async function generateAccess(options: GenerateMenuAndRoutesOptions) {
  const pageMap: ComponentRecordType = import.meta.glob('../views/**/*.vue');

  const layoutMap: ComponentRecordType = {
    BasicLayout,
    IFrameView,
  };

  return await generateAccessible(preferences.app.accessMode, {
    ...options,
    fetchMenuListAsync: async () => {
      // 从 go-admin 菜单树（Casbin 授权结果）生成 Vben 后端路由模型。
      // 详情类页面（工单/客户/项目详情）均为列表页内抽屉，不再需要本地辅助路由。
      try {
        return await getAllMenusApi();
      } catch (error) {
        // 菜单拉取失败必须给用户可见反馈（请求层拦截器同时会弹一次错误消息），
        // 并中断本次导航，避免带着空菜单进入布局
        const msg =
          (error as { response?: { data?: { msg?: string } } })?.response?.data
            ?.msg ?? '';
        ElNotification({
          message: msg || '菜单加载失败，请稍后重试',
          title: '菜单加载失败',
          type: 'error',
        });
        throw error;
      }
    },
    // 可以指定没有权限跳转403页面
    forbiddenComponent,
    // 如果 route.meta.menuVisibleWithForbidden = true
    layoutMap,
    pageMap,
  });
}

export { generateAccess };
