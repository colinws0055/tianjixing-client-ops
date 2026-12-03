import type { RouteRecordStringComponent } from '@vben/types';

import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

/**
 * go-admin 菜单节点结构（GET /api/v1/menurole 实测）
 */
export interface GoAdminMenu {
  /** 菜单名称（用作 Vben 路由 name，如 "SysApiManage"） */
  menuName: string;
  /** 组件路径："Layout" 表示目录（用布局容器），页面为 "/admin/sys-api/index" */
  component: string;
  /** 图标（go-admin 图标名，非 iconify，暂不映射） */
  icon: string;
  isFrame: string;
  menuId: number;
  /** 菜单类型：M 目录、C 菜单（页面）、F 按钮 */
  menuType: string;
  noCache: boolean;
  parentId: number;
  /** 权限标识（按钮权限点，如 admin:sysUser:list） */
  permission: string;
  /** 前端路由路径 */
  path: string;
  sort: number;
  title: string;
  /** 是否可见："0" 显示 */
  visible: string;
  children?: GoAdminMenu[];
}

/** Vben 后端路由模型的 meta */
interface VbenRouteMeta {
  hideChildrenInMenu?: boolean;
  hideInMenu?: boolean;
  icon?: string;
  keepAlive?: boolean;
  order?: number;
  title: string;
}

/** Vben 后端路由模型（component 为字符串，由 Vben 负责映射为真实组件） */
interface VbenBackendRoute {
  component?: string;
  meta: VbenRouteMeta;
  name: string;
  path: string;
  redirect?: string;
  children?: VbenBackendRoute[];
}

/**
 * go-admin 组件路径 → Vben views 目录路径
 * go-admin: "/admin/sys-api/index"，Vben pageMap 键同样为 "/admin/sys-api/index"
 * （pageMap 键来自 import.meta.glob 对 views 目录的扫描）
 */
function mapComponent(component: string): string | undefined {
  if (!component || component === 'Layout' || component === 'ParentView') {
    return undefined;
  }
  return component;
}

/**
 * 递归转换 go-admin 菜单树 → Vben 后端路由树
 */
function convertMenus(menus: GoAdminMenu[]): VbenBackendRoute[] {
  const routes: VbenBackendRoute[] = [];
  for (const menu of menus) {
    // 按钮类型（F）不生成路由，按钮权限经 getinfo 的 permissions/buttons 下发
    if (menu.menuType === 'F') {
      continue;
    }
    // 不可见菜单不生成
    if (menu.visible === '1') {
      continue;
    }
    const name = menu.menuName || `Menu${menu.menuId}`;
    const route: VbenBackendRoute = {
      component: mapComponent(menu.component),
      meta: {
        icon: undefined,
        keepAlive: !menu.noCache,
        order: menu.sort,
        title: menu.title,
      },
      name,
      path: menu.path,
    };
    const children = menu.children ? convertMenus(menu.children) : [];
    if (children.length > 0) {
      route.children = children;
      // 目录节点自动重定向到第一个可用子路由
      const firstChild = children.find((child) => child.path);
      if (firstChild) {
        route.redirect = firstChild.path;
      }
    } else if (!route.component) {
      // 既无组件也无子节点的目录，跳过避免空壳路由
      continue;
    }
    routes.push(route);
  }
  return routes;
}

/**
 * 获取当前角色可见菜单（go-admin GET /api/v1/menurole）
 * 并转换为 Vben 后端动态路由模型
 */
export async function getAllMenusApi() {
  const menus = await requestClient.get<GoAdminMenu[]>(ENDPOINTS.menurole);
  return convertMenus(menus) as unknown as RouteRecordStringComponent[];
}
