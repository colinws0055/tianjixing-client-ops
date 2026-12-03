import Taro from '@tarojs/taro'

// 服务端地址由环境变量注入（见 miniapp/.env 与各模式 .env.* 文件）。
// 生产构建必须显式设置 TARO_APP_API_BASE，留空时真机请求必然失败。
export const API_BASE = process.env.TARO_APP_API_BASE || ''

// 客户端 token 的本地存储键（R2 接口契约钉死的 key）。
const TOKEN_KEY = 'client_token'

// 后端统一响应体的最小形状：{code, msg?}，其余字段（token/list/items...）
// 由各调用方的业务类型自行扩展。
export interface ApiBody {
  code: number
  msg?: string
  [key: string]: any
}

export function getToken (): string {
  return (Taro.getStorageSync(TOKEN_KEY) as string) || ''
}

export function setToken (token: string): void {
  Taro.setStorageSync(TOKEN_KEY, token)
}

export function clearToken (): void {
  Taro.removeStorageSync(TOKEN_KEY)
}

// 401 处置中的标记：并发请求同时撞上 401 时只清一次 token、跳一次登录。
let handlingUnauthorized = false

// 401 统一处置（后端契约 {code:401, msg:"未登录或登录已过期"}）：
// 清 token → toast → reLaunch 登录页。未登录访问受保护页面时由此兜底跳转。
function handleUnauthorized (): void {
  if (handlingUnauthorized) return
  handlingUnauthorized = true
  clearToken()
  Taro.showToast({ title: '未登录或登录已过期', icon: 'none' })
  Taro.reLaunch({ url: '/pages/login/index' })
  // 短暂抑制重复触发（reLaunch 期间同批请求可能接连 401）。
  setTimeout(() => { handlingUnauthorized = false }, 2000)
}

// API base 未配置时给出可见提示并中断请求（与 R0 登录页的预警口径一致）。
function ensureApiBase (): void {
  if (!API_BASE) {
    Taro.showToast({ title: '未配置服务端地址（TARO_APP_API_BASE）', icon: 'none' })
    throw new Error('未配置服务端地址（TARO_APP_API_BASE）')
  }
}

// 带鉴权的公共请求头：Authorization: Bearer {token}（无 token 时省略该头）。
function authHeader (): Record<string, string> {
  const token = getToken()
  return token ? { Authorization: `Bearer ${token}` } : {}
}

export interface RequestOptions {
  url: string
  method?: 'GET' | 'POST' | 'PUT' | 'DELETE'
  data?: Record<string, unknown> | string
  /**
   * 原样返回业务响应体：不断言 code===200、不弹统一错误 toast，
   * 业务码分支（登录页的 2001/2002/2003）由调用方自行处理。
   * 网络失败与 401 仍在本层统一处理。
   */
  raw?: boolean
}

/**
 * 统一请求封装：token 注入、401 清 token 跳登录、统一错误 toast。
 *
 * - 网络失败：toast「网络请求失败，请稍后重试」并抛出。
 * - 401（HTTP 401 或业务码 401 双口径）：清 token 跳登录页并抛出。
 * - 非 raw：仅 HTTP 2xx 且 code===200 视为成功，返回完整响应体；
 *   其余 toast 后端 msg（缺失时回退 HTTP 状态）并抛出。
 * - raw：原样返回响应体，业务码由调用方分支。
 */
export async function request<T extends ApiBody = ApiBody>(opt: RequestOptions): Promise<T> {
  ensureApiBase()
  const res = await Taro.request({
    url: `${API_BASE}${opt.url}`,
    method: opt.method || 'GET',
    header: { 'content-type': 'application/json', ...authHeader() },
    data: opt.data
  }).catch((err: unknown) => {
    console.error('网络请求失败', err)
    Taro.showToast({ title: '网络请求失败，请稍后重试', icon: 'none' })
    throw err
  })
  const body = (res.data || {}) as T
  if (res.statusCode === 401 || body.code === 401) {
    handleUnauthorized()
    throw new Error('未登录或登录已过期')
  }
  if (opt.raw) {
    return body
  }
  if (res.statusCode >= 200 && res.statusCode < 300 && body.code === 200) {
    return body
  }
  const msg = body.msg || `请求失败（HTTP ${res.statusCode}）`
  Taro.showToast({ title: msg, icon: 'none' })
  throw new Error(msg)
}

/** GET 便捷方法（断言业务码 200） */
export function get<T extends ApiBody = ApiBody>(url: string): Promise<T> {
  return request<T>({ url })
}

/** PUT 便捷方法（断言业务码 200） */
export function put<T extends ApiBody = ApiBody>(url: string, data?: Record<string, unknown> | string): Promise<T> {
  return request<T>({ url, method: 'PUT', data })
}

/** POST 便捷方法（断言业务码 200） */
export function post<T extends ApiBody = ApiBody>(url: string, data?: Record<string, unknown> | string): Promise<T> {
  return request<T>({ url, method: 'POST', data })
}

/**
 * 文件上传封装（POST multipart，字段名 file）：
 * Taro.uploadFile 的 header 带 Authorization；回执 res.data 是 JSON 字符串，
 * 需 parse（statusCode 200 且 parse 后 code===200 才算成功）。
 * 401 与网络失败口径与 request 一致。
 */
export async function uploadFile<T extends ApiBody = ApiBody>(opt: { url: string; filePath: string }): Promise<T> {
  ensureApiBase()
  const res = await Taro.uploadFile({
    url: `${API_BASE}${opt.url}`,
    filePath: opt.filePath,
    name: 'file',
    header: authHeader()
  }).catch((err: unknown) => {
    console.error('上传请求失败', err)
    Taro.showToast({ title: '网络请求失败，请稍后重试', icon: 'none' })
    throw err
  })
  let body: ApiBody | null = null
  try {
    body = JSON.parse(res.data) as ApiBody
  } catch {
    body = null
  }
  if (res.statusCode === 401 || (body && body.code === 401)) {
    handleUnauthorized()
    throw new Error('未登录或登录已过期')
  }
  if (res.statusCode === 200 && body && body.code === 200) {
    return body as T
  }
  const msg = (body && body.msg) || `上传失败（HTTP ${res.statusCode}）`
  Taro.showToast({ title: msg, icon: 'none' })
  throw new Error(msg)
}
