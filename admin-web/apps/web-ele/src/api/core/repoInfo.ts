import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 项目仓库（/api/v1/repo-info）
 */
export interface RepoInfoItem {
  repoId: number;
  projectId: number;
  repoUrl: string;
  branch: string;
  remark: string;
}

export interface RepoInfoForm {
  repoId?: number;
  projectId: number;
  repoUrl: string;
  branch: string;
  remark: string;
}

export function getRepoInfoPageApi(projectId: number) {
  return requestClient.get<PageResult<RepoInfoItem>>(ENDPOINTS.repoInfo, {
    params: { pageIndex: 1, pageSize: 100, projectId },
  });
}

export function createRepoInfoApi(data: RepoInfoForm) {
  return requestClient.post(ENDPOINTS.repoInfo, data);
}

export function updateRepoInfoApi(data: RepoInfoForm) {
  return requestClient.put(ENDPOINTS.repoInfo, data);
}

export function deleteRepoInfoApi(repoId: number) {
  return requestClient.delete(ENDPOINTS.repoInfo, {
    data: { ids: [repoId] },
  });
}
