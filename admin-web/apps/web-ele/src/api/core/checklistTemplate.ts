import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 清单模板项（/api/v1/checklist-template）。
 *
 * 模板是建项目时清单生成的数据来源：修改模板只影响之后新生成的项目，
 * 已生成项目的清单项不变。GET 支持 form（web/miniapp/cloud）精确过滤。
 */
export interface ChecklistTemplateItem {
  id: number;
  form: string;
  itemName: string;
  sort: number;
  createdAt: string;
}

export interface ChecklistTemplateForm {
  id?: number;
  form: string;
  itemName: string;
  sort: number;
}

export interface ChecklistTemplateSearchParams {
  pageIndex: number;
  pageSize: number;
  form?: string;
}

export function getChecklistTemplatePageApi(
  params: ChecklistTemplateSearchParams,
) {
  return requestClient.get<PageResult<ChecklistTemplateItem>>(
    ENDPOINTS.checklistTemplate,
    { params },
  );
}

export function createChecklistTemplateApi(data: ChecklistTemplateForm) {
  return requestClient.post(ENDPOINTS.checklistTemplate, data);
}

export function updateChecklistTemplateApi(data: ChecklistTemplateForm) {
  return requestClient.put(ENDPOINTS.checklistTemplate, data);
}

export function deleteChecklistTemplateApi(id: number) {
  return requestClient.delete(ENDPOINTS.checklistTemplate, {
    data: { ids: [id] },
  });
}
