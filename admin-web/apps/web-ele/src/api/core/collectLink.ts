import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 外发凭码收集链接（/api/v1/collect-link，内部管理侧）。
 *
 * 凭码服务端生成；days 缺省 14、范围 1–90；撤销只改状态不删行。
 * 收集页地址为 `{前端可访问源}/collect/{code}`。
 */
export interface CollectLinkItem {
  id: number;
  projectId: number;
  code: string;
  expireAt: string;
  /** 1 启用 2 已撤销 */
  status: number;
  createdAt: string;
}

export function getCollectLinkPageApi(projectId: number) {
  return requestClient.get<PageResult<CollectLinkItem>>(ENDPOINTS.collectLink, {
    params: { pageIndex: 1, pageSize: 100, projectId },
  });
}

/** 创建链接，回执为完整链接行（含 code 与 expireAt） */
export function createCollectLinkApi(projectId: number, days?: number) {
  return requestClient.post<CollectLinkItem>(ENDPOINTS.collectLink, {
    projectId,
    days,
  });
}

export function revokeCollectLinkApi(id: number) {
  return requestClient.put(ENDPOINTS.collectLinkRevoke, { id });
}
