/**
 * 分页响应结构（requestClient 已剥掉外层 data）
 */
export interface PageResult<T> {
  list: T[];
  count: number;
  pageIndex: number;
  pageSize: number;
}
