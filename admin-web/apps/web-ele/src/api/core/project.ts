import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 项目（/api/v1/project）。forms 为逗号串，取值 web/miniapp/cloud。
 * 状态只能经 changeProjectStatusApi 流转。
 */
export interface ProjectItem {
  projectId: number;
  projectName: string;
  customerId: number;
  contractId: number;
  forms: string;
  status: string;
  owner: number;
  createdAt: string;
}

export interface ChecklistRow {
  id: number;
  projectId: number;
  itemName: string;
  form: string;
  sort: number;
  /** 收集状态三态：未收集 / 已收集 / 已确认（R2 起 checklist_item 带 status 列） */
  status: string;
}

export interface ProjectDetail extends ProjectItem {
  checklist: ChecklistRow[];
}

export interface ProjectForm {
  projectId?: number;
  projectName: string;
  customerId: number;
  contractId: number;
  forms: string;
  owner: number;
}

export interface ProjectSearchParams {
  pageIndex: number;
  pageSize: number;
  projectName?: string;
  status?: string;
  customerId?: number;
}

export function getProjectPageApi(params: ProjectSearchParams) {
  return requestClient.get<PageResult<ProjectItem>>(ENDPOINTS.project, {
    params,
  });
}

export function getProjectApi(projectId: number) {
  return requestClient.get<ProjectDetail>(`${ENDPOINTS.project}/${projectId}`);
}

export function createProjectApi(data: ProjectForm) {
  return requestClient.post(ENDPOINTS.project, data);
}

export function updateProjectApi(data: ProjectForm) {
  return requestClient.put(ENDPOINTS.project, data);
}

export function deleteProjectApi(projectId: number) {
  return requestClient.delete(ENDPOINTS.project, {
    data: { ids: [projectId] },
  });
}

export function changeProjectStatusApi(projectId: number, status: string) {
  return requestClient.put(ENDPOINTS.projectStatus, { projectId, status });
}
