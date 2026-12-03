import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 云资源内部接口（/api/v1/cloud-resource）。
 *
 * 红线（PRD §5）：行含成本/售价/差价，只允许出现在内部接口；
 * 客户侧接口用独立 DTO，永不含成本字段。
 */
export interface CloudResourceItem {
  id: number;
  accountId: number;
  provider: string;
  type: string;
  instanceId: string;
  name: string;
  region: string;
  spec: string;
  expireAt: null | string;
  costPrice: number;
  salePrice: number;
  /** 差价 = 售价 - 成本，后端计算 */
  margin: number;
  /** 控制台跳转链接（字典可配置，缺失回落内置默认映射，可能为空串） */
  deepLink: string;
}

export interface CloudResourceSearchParams {
  pageIndex: number;
  pageSize: number;
  type?: string;
  customerId?: number;
}

export function getCloudResourcePageApi(params: CloudResourceSearchParams) {
  return requestClient.get<PageResult<CloudResourceItem>>(
    ENDPOINTS.cloudResource,
    { params },
  );
}

/** 设置售价（≥ 0），回执为更新后的资源行（差价按新售价算） */
export function setCloudResourcePriceApi(resourceId: number, salePrice: number) {
  return requestClient.put<CloudResourceItem>(ENDPOINTS.cloudResourcePrice, {
    resourceId,
    salePrice,
  });
}
