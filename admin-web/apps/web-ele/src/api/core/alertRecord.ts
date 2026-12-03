import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 提醒记录（/api/v1/alert-record，PRD F17/F18）：扫描器落档的事件行，
 * 只读列表 + 认领；认领后扫描器对同对象同类型保持静默。
 */
export interface AlertRecordItem {
  id: number;
  ruleId: number;
  type: string;
  objectId: number;
  objectName: string;
  /** 幂等键 {type}:{objectId}:{days} */
  idemKey: string;
  /** 命中档位 */
  days: number;
  /** pending 待发送或发送失败 / sent 已发送 / claimed 已认领 / muted 已静默 */
  status: string;
  claimedBy: number;
  claimedAt: null | string;
  createdAt: string;
}

export interface AlertRecordSearchParams {
  pageIndex: number;
  pageSize: number;
  status?: string;
  type?: string;
}

export function getAlertRecordPageApi(params: AlertRecordSearchParams) {
  return requestClient.get<PageResult<AlertRecordItem>>(ENDPOINTS.alertRecord, {
    params,
  });
}

/** 认领提醒记录（PUT body {id}）：仅 pending/sent 可认领，成功后刷新列表 */
export function claimAlertRecordApi(id: number) {
  return requestClient.put(ENDPOINTS.alertRecordClaim, { id });
}
