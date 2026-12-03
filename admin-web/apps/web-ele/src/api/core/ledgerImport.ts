import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

/**
 * 台账一次性导入（/api/v1/ledger-import/*，PRD F21）：客户/合同/云资源
 * 三模板。导入即新建、不查重；回执含失败行行号与原因。
 */
export interface LedgerImportRowError {
  row: number;
  reason: string;
}

export interface LedgerImportResult {
  total: number;
  success: number;
  failed: number;
  errors: LedgerImportRowError[];
}

/** 台账类别：与后端三组路由一一对应 */
export type LedgerImportKind = 'customer' | 'contract' | 'resource';

const IMPORT_ENDPOINTS: Record<LedgerImportKind, string> = {
  contract: ENDPOINTS.ledgerImportContract,
  customer: ENDPOINTS.ledgerImportCustomer,
  resource: ENDPOINTS.ledgerImportResource,
};

const TEMPLATE_ENDPOINTS: Record<LedgerImportKind, string> = {
  contract: ENDPOINTS.ledgerImportContractTemplate,
  customer: ENDPOINTS.ledgerImportCustomerTemplate,
  resource: ENDPOINTS.ledgerImportResourceTemplate,
};

/** 模板下载文件的展示名 */
export const LEDGER_TEMPLATE_FILENAMES: Record<LedgerImportKind, string> = {
  contract: '合同台账导入模板.xlsx',
  customer: '客户台账导入模板.xlsx',
  resource: '云资源台账导入模板.xlsx',
};

export function importLedgerApi(kind: LedgerImportKind, file: File) {
  const formData = new FormData();
  formData.append('file', file);
  return requestClient.post<LedgerImportResult>(
    IMPORT_ENDPOINTS[kind],
    formData,
  );
}

/**
 * 下载台账模板：经 requestClient 带 token 拉取 blob，再触发浏览器下载
 * （写法与线索导入模板 downloadLeadImportTemplateApi 一致）
 */
export async function downloadLedgerTemplateApi(kind: LedgerImportKind) {
  const blob = await requestClient.get<Blob>(TEMPLATE_ENDPOINTS[kind], {
    responseReturn: 'body',
    responseType: 'blob',
  });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = LEDGER_TEMPLATE_FILENAMES[kind];
  document.body.append(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}
