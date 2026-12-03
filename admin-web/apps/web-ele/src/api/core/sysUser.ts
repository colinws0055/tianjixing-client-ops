import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

/**
 * 系统用户（GET/POST/PUT/DELETE /api/v1/sys-user）
 */
export interface SysUserItem {
  userId: number;
  username: string;
  nickName: string;
  phone: string;
  email: string;
  roleId: number;
  deptId: number;
  status: string;
  remark: string;
}

export interface SysUserPage {
  list: SysUserItem[];
  count: number;
  pageIndex: number;
  pageSize: number;
}

export interface SysUserForm {
  userId?: number;
  username: string;
  nickName: string;
  phone: string;
  email: string;
  roleId: number;
  deptId: number;
  status: string;
  remark: string;
  password?: string;
}

export function getSysUserPageApi(params: {
  pageIndex: number;
  pageSize: number;
  username?: string;
}) {
  return requestClient.get<SysUserPage>(ENDPOINTS.sysUser, { params });
}

export function createSysUserApi(data: SysUserForm) {
  return requestClient.post(ENDPOINTS.sysUser, data);
}

export function updateSysUserApi(data: SysUserForm) {
  return requestClient.put(ENDPOINTS.sysUser, data);
}

export function deleteSysUserApi(userId: number) {
  return requestClient.delete(ENDPOINTS.sysUser, { data: { ids: [userId] } });
}
