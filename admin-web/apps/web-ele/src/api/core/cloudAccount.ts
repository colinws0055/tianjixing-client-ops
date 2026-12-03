import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 云账号 AK 管理（/api/v1/cloud-account）。
 *
 * 红线（PRD §5/§7）：AK/SK 明文仅在创建/更新请求体内出现一次，落库即
 * AES-GCM 加密；响应一律脱敏（仅 akTail 末 4 位），任何位置不回显密钥。
 */
export interface CloudAccountItem {
  id: number;
  customerId: number;
  provider: string;
  /** AccessKeyId 末 4 位（后端已脱敏，前端不期待完整值） */
  akTail: string;
  purpose: string;
  expireAt: null | string;
  /** 1 启用 2 停用 */
  status: number;
}

/** 创建请求（POST）：accessKey/secretKey 明文仅本次请求生命周期内使用 */
export interface CloudAccountCreateForm {
  customerId: number;
  provider: string;
  accessKey: string;
  secretKey: string;
  purpose: string;
  expireAt: null | string;
  status: number;
}

/**
 * 编辑请求（PUT）：purpose/expireAt/status 总是按 body 写入；
 * accessKey/secretKey 同时为空表示不重置，同时非空表示重置 AK/SK。
 */
export interface CloudAccountUpdateForm {
  id: number;
  purpose: string;
  expireAt: null | string;
  status: number;
  accessKey: string;
  secretKey: string;
}

export interface CloudAccountSearchParams {
  pageIndex: number;
  pageSize: number;
  customerId?: number;
}

export function getCloudAccountPageApi(params: CloudAccountSearchParams) {
  return requestClient.get<PageResult<CloudAccountItem>>(
    ENDPOINTS.cloudAccount,
    { params },
  );
}

export function getCloudAccountApi(id: number) {
  return requestClient.get<CloudAccountItem>(`${ENDPOINTS.cloudAccount}/${id}`);
}

export function createCloudAccountApi(data: CloudAccountCreateForm) {
  return requestClient.post(ENDPOINTS.cloudAccount, data);
}

export function updateCloudAccountApi(data: CloudAccountUpdateForm) {
  return requestClient.put(ENDPOINTS.cloudAccount, data);
}

export function deleteCloudAccountApi(id: number) {
  return requestClient.delete(ENDPOINTS.cloudAccount, {
    data: { id },
  });
}
