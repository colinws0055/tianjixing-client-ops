import { ENDPOINTS } from '#/api/endpoints';
import { baseRequestClient, requestClient } from '#/api/request';

export namespace AuthApi {
  /** go-admin 登录接口参数（四字段均必填；prod/test 模式 code/uuid 必须来自真实验证码） */
  export interface LoginParams {
    code: string;
    password: string;
    uuid: string;
    username: string;
  }

  /**
   * go-admin 登录接口返回值
   * 实测响应：{"code":200,"token":"...","expire":"...","currentAuthority":"..."}
   * token 位于顶层（不在 data 内）
   */
  export interface LoginResult {
    token: string;
  }
}

/** 验证码接口返回值（GET /api/v1/captcha 实测形态） */
export interface CaptchaResult {
  /** base64 图片（data:image/png;base64,...），直接作 <img src> */
  data: string;
  /** captcha id，登录时作为 uuid 原样回传 */
  id: string;
}

/**
 * 获取登录验证码（go-admin GET /api/v1/captcha）
 *
 * 响应形如 {"code":200,"data":"data:image/png;base64,...","id":"...","msg":"success"}：
 * 图片在 data、captcha id 在顶层。requestClient 默认 responseReturn:'data' 只取
 * data 节点会丢掉 id，因此此处按请求覆盖为 'body' 自行解包。
 */
export async function getCaptchaApi() {
  const response = await requestClient.get<Record<string, any>>(
    ENDPOINTS.captcha,
    { responseReturn: 'body' },
  );
  if (response.code !== 200 || !response.data || !response.id) {
    throw new Error(response.msg || '验证码获取失败');
  }
  return {
    data: response.data,
    id: response.id,
  } as CaptchaResult;
}

/**
 * 登录（go-admin POST /api/v1/login）
 */
export async function loginApi(data: AuthApi.LoginParams) {
  // go-admin 登录响应的 token 在顶层而非 data 字段，因此用 baseRequestClient
  // 直接拿原始响应体解析
  const response = await baseRequestClient.post(ENDPOINTS.login, data);
  const { code, data: body, msg, token } = response.data as {
    code: number;
    data?: Record<string, any>;
    msg?: string;
    token?: string;
  };
  if (code !== 200) {
    // 业务失败：透传后端 msg（如「用户名或password不正确」）
    throw new Error(msg || '登录失败');
  }
  // 兼容两种形态：token 在顶层，或包裹在 data 内
  return { token: token ?? body?.token ?? '' } as AuthApi.LoginResult;
}

/**
 * 退出登录（go-admin POST /api/v1/logout）
 */
export async function logoutApi() {
  await requestClient.post(ENDPOINTS.logout);
}

/**
 * 获取用户按钮/接口权限码（go-admin GET /api/v1/getinfo 的 permissions 字段）
 * 与用户信息一并由 getUserInfoApi 获取，这里单独提供以满足 Vben 的接口形态
 */
export async function getAccessCodesApi() {
  const data = await requestClient.get<{
    buttons?: string[];
    permissions?: string[];
  }>(ENDPOINTS.getinfo);
  // 优先取 buttons（按钮级权限），fallback 到 permissions
  return data.buttons ?? data.permissions ?? [];
}
