import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 客户（/api/v1/customer）
 */
export interface CustomerItem {
  customerId: number;
  companyName: string;
  industry: string;
  fromLeadId: number;
  remark: string;
  createdAt: string;
}

export interface CustomerForm {
  customerId?: number;
  companyName: string;
  industry: string;
  remark: string;
}

export interface CustomerSearchParams {
  pageIndex: number;
  pageSize: number;
  companyName?: string;
  industry?: string;
}

export function getCustomerPageApi(params: CustomerSearchParams) {
  return requestClient.get<PageResult<CustomerItem>>(ENDPOINTS.customer, {
    params,
  });
}

export function getCustomerApi(customerId: number) {
  return requestClient.get<CustomerForm>(`${ENDPOINTS.customer}/${customerId}`);
}

export function createCustomerApi(data: CustomerForm) {
  return requestClient.post(ENDPOINTS.customer, data);
}

export function updateCustomerApi(data: CustomerForm) {
  return requestClient.put(ENDPOINTS.customer, data);
}

export function deleteCustomerApi(customerId: number) {
  return requestClient.delete(ENDPOINTS.customer, {
    data: { ids: [customerId] },
  });
}

/**
 * 线索转化为客户，后端 data 为裸整数，即新客户 ID
 */
export function convertLeadApi(leadId: number) {
  return requestClient.post<number>(
    ENDPOINTS.customerConvert,
    { leadId },
  );
}

/**
 * 联系人（/api/v1/customer-contact）
 */
export interface ContactItem {
  contactId: number;
  customerId: number;
  contactName: string;
  phone: string;
}

export interface ContactForm {
  contactId?: number;
  customerId: number;
  contactName: string;
  phone: string;
}

export function getContactPageApi(customerId: number) {
  return requestClient.get<PageResult<ContactItem>>(ENDPOINTS.customerContact, {
    params: { pageIndex: 1, pageSize: 100, customerId },
  });
}

export function createContactApi(data: ContactForm) {
  return requestClient.post(ENDPOINTS.customerContact, data);
}

export function updateContactApi(data: ContactForm) {
  return requestClient.put(ENDPOINTS.customerContact, data);
}

export function deleteContactApi(contactId: number) {
  return requestClient.delete(ENDPOINTS.customerContact, {
    data: { ids: [contactId] },
  });
}

/**
 * 时间线（只读，/api/v1/customer-timeline）
 */
export interface TimelineItem {
  id: number;
  customerId: number;
  event: string;
  createdAt: string;
}

export function getTimelinePageApi(customerId: number) {
  return requestClient.get<PageResult<TimelineItem>>(ENDPOINTS.customerTimeline, {
    params: { pageIndex: 1, pageSize: 100, customerId },
  });
}
