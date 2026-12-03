import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 合同（/api/v1/contract）。日期为 YYYY-MM-DD 字符串，空串视为未填。
 */
export interface ContractItem {
  contractId: number;
  contractName: string;
  customerId: number;
  amount: number;
  signDate: string | null;
  serviceStart: string | null;
  serviceEnd: string | null;
  annualFee: number;
  annualFeeDue: string | null;
}

export interface ContractForm {
  contractId?: number;
  contractName: string;
  customerId: number;
  amount: number;
  signDate: string | null;
  serviceStart: string | null;
  serviceEnd: string | null;
  annualFee: number;
  annualFeeDue: string | null;
}

export interface ContractSearchParams {
  pageIndex: number;
  pageSize: number;
  customerId?: number;
}

export function getContractPageApi(params: ContractSearchParams) {
  return requestClient.get<PageResult<ContractItem>>(ENDPOINTS.contract, {
    params,
  });
}

export function createContractApi(data: ContractForm) {
  return requestClient.post(ENDPOINTS.contract, data);
}

export function updateContractApi(data: ContractForm) {
  return requestClient.put(ENDPOINTS.contract, data);
}

export function deleteContractApi(contractId: number) {
  return requestClient.delete(ENDPOINTS.contract, {
    data: { ids: [contractId] },
  });
}
