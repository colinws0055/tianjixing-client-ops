import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';
import type { ChecklistRow } from './project';

/**
 * 交付清单项（/api/v1/checklist-item）。
 *
 * GET 只读列表（projectId 必填）；POST 手工补项（初始「未收集」）；
 * PUT 仅改项名与排序（状态一律走确认接口）；DELETE 物理删除（连带清理素材）；
 * PUT /confirm 确认（仅「已收集」→「已确认」）；
 * POST /{id}/file 内部代录上传（multipart 字段 file，归档后置「已收集」）。
 */

/** 手工补项请求（POST） */
export interface ChecklistItemCreateForm {
  projectId: number;
  itemName: string;
  form: string;
  sort: number;
}

/** 编辑清单项请求（PUT，仅项名与排序） */
export interface ChecklistItemEditForm {
  id: number;
  itemName: string;
  sort: number;
}

export function getChecklistItemPageApi(projectId: number) {
  return requestClient.get<PageResult<ChecklistRow>>(ENDPOINTS.checklistItem, {
    params: { pageIndex: 1, pageSize: 100, projectId },
  });
}

export function createChecklistItemApi(data: ChecklistItemCreateForm) {
  return requestClient.post(ENDPOINTS.checklistItem, data);
}

export function updateChecklistItemApi(data: ChecklistItemEditForm) {
  return requestClient.put(ENDPOINTS.checklistItem, data);
}

export function deleteChecklistItemApi(id: number) {
  return requestClient.delete(ENDPOINTS.checklistItem, {
    data: { id },
  });
}

export function confirmChecklistItemApi(id: number) {
  return requestClient.put(ENDPOINTS.checklistItemConfirm, { id });
}

/** 内部代录：把资料文件归档到清单项（multipart 字段名 file） */
export function uploadChecklistItemFileApi(id: number, file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post(
    `${ENDPOINTS.checklistItemFile}/${id}/file`,
    formData,
  );
}
