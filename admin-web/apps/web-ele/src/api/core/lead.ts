import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

/**
 * 线索（GET/POST/PUT/DELETE /api/v1/lead）
 */
export interface LeadItem {
  leadId: number;
  companyName: string;
  contact: string;
  phone: string;
  source: string;
  intention: string;
  status: string;
  createdAt: string;
}

export interface LeadPage {
  list: LeadItem[];
  count: number;
  pageIndex: number;
  pageSize: number;
}

export interface LeadForm {
  leadId?: number;
  companyName: string;
  contact: string;
  phone: string;
  source: string;
  intention: string;
  status: string;
}

export interface LeadSearchParams {
  pageIndex: number;
  pageSize: number;
  companyName?: string;
  source?: string;
  intention?: string;
  status?: string;
}

export function getLeadPageApi(params: LeadSearchParams) {
  return requestClient.get<LeadPage>(ENDPOINTS.lead, { params });
}

export function createLeadApi(data: LeadForm) {
  return requestClient.post(ENDPOINTS.lead, data);
}

export function updateLeadApi(data: LeadForm) {
  return requestClient.put(ENDPOINTS.lead, data);
}

export function deleteLeadApi(leadId: number) {
  return requestClient.delete(ENDPOINTS.lead, { data: { ids: [leadId] } });
}

/**
 * 跟进记录（只追加：仅 POST，没有修改、删除接口）
 */
export function addLeadFollowUpApi(leadId: number, content: string) {
  return requestClient.post(ENDPOINTS.leadFollowUp, { leadId, content });
}

/**
 * 线索跟进记录（只读，按创建时间升序）
 */
export interface LeadFollowUpItem {
  followUpId: number;
  leadId: number;
  content: string;
  createdAt: string;
}

export function getLeadFollowUpsApi(leadId: number) {
  return requestClient.get<LeadFollowUpItem[]>(ENDPOINTS.leadFollowUp, {
    params: { leadId },
  });
}

/**
 * 查重命中的既有线索
 */
export interface LeadDuplicate {
  leadId: number;
  companyName: string;
  phone: string;
  reason: string;
}

/**
 * 新建线索回执：线索已落库，duplicates 为命中项（不阻断入库）
 */
export interface CreateLeadResult {
  leadId: number;
  duplicates: LeadDuplicate[];
}

export function createLeadWithDupApi(data: LeadForm) {
  return requestClient.post<CreateLeadResult>(ENDPOINTS.lead, data);
}

/**
 * 导入回执
 */
export interface ImportRowError {
  row: number;
  reason: string;
}

export interface ImportDuplicate extends LeadDuplicate {
  row: number;
  dupLeadId: number;
}

export interface ImportResult {
  total: number;
  success: number;
  failed: number;
  errors: ImportRowError[];
  duplicates: ImportDuplicate[];
}

export function importLeadApi(file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post<ImportResult>(ENDPOINTS.leadImport, formData);
}

/**
 * 下载导入模板：经 requestClient 带 token 拉取 blob，再触发浏览器下载
 */
export async function downloadLeadImportTemplateApi() {
  const blob = await requestClient.get<Blob>(ENDPOINTS.leadImportTemplate, {
    responseReturn: 'body',
    responseType: 'blob',
  });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = '线索导入模板.xlsx';
  document.body.append(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

/**
 * 合并线索：dupId 并入 mainId
 */
export function mergeLeadApi(mainId: number, dupId: number) {
  return requestClient.post(ENDPOINTS.leadMerge, { mainId, dupId });
}

/**
 * 转化统计行
 */
export interface LeadStatItem {
  source: string;
  total: number;
  converted: number;
  rate: number;
}

export function getLeadStatsApi(params: {
  startDate?: string;
  endDate?: string;
}) {
  return requestClient.get<LeadStatItem[]>(ENDPOINTS.leadStats, { params });
}
