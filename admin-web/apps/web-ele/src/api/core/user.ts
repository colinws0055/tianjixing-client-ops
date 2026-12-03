import type { UserInfo } from '@vben/types';

import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

/**
 * go-admin 用户信息接口返回结构（GET /api/v1/getinfo 实测）
 */
export interface GoAdminUserInfo {
  avatar: string;
  buttons: string[];
  deptId: number;
  introduction: string;
  name: string;
  permissions: string[];
  roles: string[];
  userId: number;
  userName: string;
}

/**
 * 修改当前用户密码（PUT /api/v1/user/pwd/set）
 */
export function updatePasswordApi(oldPassword: string, newPassword: string) {
  return requestClient.put(ENDPOINTS.userPwdSet, { oldPassword, newPassword });
}

/**
 * 获取用户信息（go-admin GET /api/v1/getinfo）
 */
export async function getUserInfoApi() {
  const data = await requestClient.get<GoAdminUserInfo>(ENDPOINTS.getinfo);
  // 转换为 Vben 的 UserInfo 模型（userId 为 string 类型）
  const userInfo: UserInfo = {
    avatar: data.avatar,
    desc: data.introduction ?? '',
    homePath: '',
    realName: data.name,
    roles: data.roles,
    token: '',
    userId: String(data.userId),
    username: data.userName,
  };
  return userInfo;
}
