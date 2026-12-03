/**
 * go-admin 后端 API 端点路径（相对 axios baseURL 的路径）
 *
 * 注意：`api/request.ts` 的 baseURL 已是 `/api`（dev 经 Vite 代理、生产经
 * Caddy 同域反代到 app:8000），这些路径不得再带 `/api` 前缀——否则 axios
 * combineURLs 会拼出 `/api/api/v1/...` 双前缀导致 404。
 */
export const ENDPOINTS = {
  /** GET 登录验证码（返回 base64 图片与 captcha id，免鉴权） */
  captcha: '/v1/captcha',
  /** GET 当前用户信息（含 roles/permissions/buttons） */
  getinfo: '/v1/getinfo',
  /** POST 登录（token 在响应顶层） */
  login: '/v1/login',
  /** POST 退出登录 */
  logout: '/v1/logout',
  /** GET 当前角色可见菜单树 */
  menurole: '/v1/menurole',
  /** PUT 修改当前用户密码（旧密码 + 新密码） */
  userPwdSet: '/v1/user/pwd/set',
  /** 系统用户 CRUD（GET/POST/PUT/DELETE） */
  sysUser: '/v1/sys-user',
  /** 系统角色（GET 分页，sys-user 页角色下拉用） */
  sysRole: '/v1/role',
  /** 线索 CRUD（GET/POST/PUT/DELETE） */
  lead: '/v1/lead',
  /** 跟进记录（只追加：仅 POST） */
  leadFollowUp: '/v1/lead-follow-up',
  /** 线索导入（multipart POST） */
  leadImport: '/v1/lead/import',
  /** 线索导入模板（GET，xlsx 下载） */
  leadImportTemplate: '/v1/lead/import/template',
  /** 线索合并（POST {mainId, dupId}） */
  leadMerge: '/v1/lead/merge',
  /** 线索转化统计（GET ?startDate&endDate） */
  leadStats: '/v1/lead/stats',
  /** 客户 CRUD（GET/POST/PUT/DELETE） */
  customer: '/v1/customer',
  /** 线索转化为客户（POST {leadId}） */
  customerConvert: '/v1/customer/convert',
  /** 客户联系人 CRUD（GET 需 customerId） */
  customerContact: '/v1/customer-contact',
  /** 客户时间线（只读 GET 需 customerId） */
  customerTimeline: '/v1/customer-timeline',
  /** 合同 CRUD（GET/POST/PUT/DELETE） */
  contract: '/v1/contract',
  /** 项目 CRUD（GET 列表/详情，POST/PUT/DELETE） */
  project: '/v1/project',
  /** 项目状态流转（PUT {projectId, status}） */
  projectStatus: '/v1/project/status',
  /** 仓库 CRUD（GET 需 projectId） */
  repoInfo: '/v1/repo-info',
  /** 交付清单项（GET 需 projectId；POST/PUT/DELETE 增删改，body 见 checklist.ts） */
  checklistItem: '/v1/checklist-item',
  /** 清单项确认（PUT body {id}，仅「已收集」→「已确认」） */
  checklistItemConfirm: '/v1/checklist-item/confirm',
  /** 清单项内部代录上传（POST /{id}/file，multipart 字段 file，实际路径拼 /{id}/file） */
  checklistItemFile: '/v1/checklist-item',
  /** 清单模板项 CRUD（GET 支持 form 过滤；POST/PUT body {id?,form,itemName,sort}；DELETE body {ids}） */
  checklistTemplate: '/v1/checklist-template',
  /** 收集链接（GET 需 projectId；POST body {projectId, days?}） */
  collectLink: '/v1/collect-link',
  /** 收集链接撤销（PUT body {id}，仅启用中可撤销） */
  collectLinkRevoke: '/v1/collect-link/revoke',
  /** 云账号 AK 管理（GET/POST/PUT/DELETE；响应脱敏仅 akTail，POST/PUT body 含明文 AK/SK） */
  cloudAccount: '/v1/cloud-account',
  /** 云资源内部列表（GET 支持 type/customerId 过滤；行含成本/售价/差价，仅内部接口） */
  cloudResource: '/v1/cloud-resource',
  /** 云资源售价设置（PUT body {resourceId, salePrice}，salePrice ≥ 0） */
  cloudResourcePrice: '/v1/cloud-resource/price',
  /** 提醒规则（GET/POST/PUT；无 DELETE——四类固定集合，停用走启停开关；days 为 JSON 数组字符串如 "[1,7,30]"） */
  alertRule: '/v1/alert-rule',
  /** 提醒记录（GET 只读列表，status/type 过滤 + 分页） */
  alertRecord: '/v1/alert-record',
  /** 提醒记录认领（PUT body {id}，仅 pending/sent 可认领） */
  alertRecordClaim: '/v1/alert-record/claim',
  /** 工单（GET 分页 status/customerId 过滤；POST 代建；PUT 编辑标题与描述；
   *  内部备注走 POST /ticket/{id}/comment，由 commentTicketApi 拼路径） */
  ticket: '/v1/ticket',
  /** 工单状态流转（PUT body {id, status}，只前进：待处理→处理中→已关闭） */
  ticketStatus: '/v1/ticket/status',
  /** 工单指派（PUT body {id, assignee}，assignee=0 取消指派） */
  ticketAssign: '/v1/ticket/assign',
  /** 台账导入-客户（POST multipart file；回执 {total,success,failed,errors}） */
  ledgerImportCustomer: '/v1/ledger-import/customer',
  /** 台账导入-合同（POST multipart file） */
  ledgerImportContract: '/v1/ledger-import/contract',
  /** 台账导入-云资源（POST multipart file） */
  ledgerImportResource: '/v1/ledger-import/resource',
  /** 台账导入-客户模板（GET xlsx 下载） */
  ledgerImportCustomerTemplate: '/v1/ledger-import/customer/template',
  /** 台账导入-合同模板（GET xlsx 下载） */
  ledgerImportContractTemplate: '/v1/ledger-import/contract/template',
  /** 台账导入-云资源模板（GET xlsx 下载） */
  ledgerImportResourceTemplate: '/v1/ledger-import/resource/template',
} as const;
