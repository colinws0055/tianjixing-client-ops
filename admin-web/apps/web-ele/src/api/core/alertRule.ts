import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 提醒规则（/api/v1/alert-rule，PRD F16）。
 *
 * 每类事件一行（type 唯一，固定四类集合、无删除接口）；days 为严格递增
 * 整数的 JSON 数组字符串，如 "[1,7,30]"——编辑时以逗号串 "1,7,30" 交互，
 * 提交时转回 JSON 数组字符串。
 */
export interface AlertRuleItem {
  id: number;
  /** 事件类型四选一：resource_expire/usage_threshold/ak_expire/annual_fee_expire */
  type: string;
  /** 提前量 JSON 数组字符串，严格递增，元素 0–365 */
  days: string;
  /** 月成本阈值（元），仅 usage_threshold 类有效，其余恒 0 */
  usageThreshold: number;
  /** 目标群 Webhook，空串表示未配置；非空须 http(s):// 前缀 */
  webhook: string;
  /** 1 启用 2 停用 */
  status: number;
}

export interface AlertRuleForm {
  id?: number;
  type: string;
  days: string;
  usageThreshold: number;
  webhook: string;
  status: number;
}

export interface AlertRuleSearchParams {
  pageIndex: number;
  pageSize: number;
  type?: string;
  status?: number;
}

export function getAlertRulePageApi(params: AlertRuleSearchParams) {
  return requestClient.get<PageResult<AlertRuleItem>>(ENDPOINTS.alertRule, {
    params,
  });
}

export function createAlertRuleApi(data: AlertRuleForm) {
  return requestClient.post(ENDPOINTS.alertRule, data);
}

export function updateAlertRuleApi(data: AlertRuleForm) {
  return requestClient.put(ENDPOINTS.alertRule, data);
}
