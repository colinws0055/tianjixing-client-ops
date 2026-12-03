import { ENDPOINTS } from '#/api/endpoints';

import { requestClient } from '#/api/request';

import type { PageResult } from './page';

/**
 * 工单（/api/v1/ticket，PRD F19）。状态为中文常量：待处理/处理中/已关闭，
 * 只能相邻前进流转；指派 assignee 为内部用户 ID，0 表示未指派。
 */
export interface TicketItem {
  id: number;
  customerId: number;
  /** 关联项目 ID，0 为不关联 */
  projectId: number;
  title: string;
  content: string;
  /** 来源通道：miniapp 客户小程序提交 / internal 内部代建 */
  channel: string;
  status: string;
  assignee: number;
  createdAt: string;
}

/** 工单时间线评论；authorId 的含义由 authorType 解释（内部用户 ID 或客户联系人 ID） */
export interface TicketCommentItem {
  id: number;
  ticketId: number;
  /** internal 内部用户 / customer 客户联系人 */
  authorType: string;
  authorId: number;
  content: string;
  createdAt: string;
}

/** 工单详情：工单字段 + 按创建时间升序的时间线 */
export interface TicketDetail extends TicketItem {
  comments: TicketCommentItem[];
}

/** 内部代建请求；projectId 可选（0 为不关联） */
export interface TicketCreateForm {
  customerId: number;
  title: string;
  content: string;
  projectId?: number;
}

/** 内部编辑请求：仅标题与问题描述 */
export interface TicketEditForm {
  id: number;
  title: string;
  content: string;
}

export interface TicketSearchParams {
  pageIndex: number;
  pageSize: number;
  status?: string;
  customerId?: number;
}

export function getTicketPageApi(params: TicketSearchParams) {
  return requestClient.get<PageResult<TicketItem>>(ENDPOINTS.ticket, {
    params,
  });
}

export function getTicketApi(id: number) {
  return requestClient.get<TicketDetail>(`${ENDPOINTS.ticket}/${id}`);
}

/** 内部代建，回执为裸整数（新工单 ID） */
export function createTicketApi(data: TicketCreateForm) {
  return requestClient.post<number>(ENDPOINTS.ticket, data);
}

export function updateTicketApi(data: TicketEditForm) {
  return requestClient.put(ENDPOINTS.ticket, data);
}

export function changeTicketStatusApi(id: number, status: string) {
  return requestClient.put(ENDPOINTS.ticketStatus, { id, status });
}

/** 指派给内部用户；assignee=0 表示取消指派 */
export function assignTicketApi(id: number, assignee: number) {
  return requestClient.put(ENDPOINTS.ticketAssign, { id, assignee });
}

/** 内部备注（I5）：时间线追加 internal 作者评论，回执为裸整数（评论 ID） */
export function commentTicketApi(id: number, content: string) {
  return requestClient.post<number>(
    `${ENDPOINTS.ticket}/${id}/comment`,
    { content },
  );
}
