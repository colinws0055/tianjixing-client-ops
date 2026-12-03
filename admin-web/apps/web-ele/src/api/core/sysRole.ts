import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

/**
 * 系统角色（GET /api/v1/role，分页）
 * 目前只读：sys-user 页的角色下拉与表格角色名映射。
 */
export interface SysRoleItem {
  roleId: number;
  roleName: string;
  status: string;
  roleKey: string;
  remark: string;
}

export interface SysRolePage {
  list: SysRoleItem[];
  count: number;
  pageIndex: number;
  pageSize: number;
}

export function getSysRolePageApi(params: {
  pageIndex: number;
  pageSize: number;
  roleName?: string;
}) {
  return requestClient.get<SysRolePage>(ENDPOINTS.sysRole, { params });
}
