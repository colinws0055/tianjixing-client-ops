/**
 * go-admin 后端请求客户端适配层
 *
 * go-admin 契约（实测）：
 * - 成功响应：{"code":200,"data":...,"msg":"..."}，非 200 即失败
 * - 认证失败：HTTP 200 + body {"code":401|6401,"msg":"..."}（Unauthorized
 *   钩子统一以 200 状态返回业务码），JWT 无 refresh token 机制（v2.8.0 已
 *   移除 refresh_token 路由），token 失效即重新登录
 */
import type { RequestClientOptions } from '@vben/request';

import { LOGIN_PATH } from '@vben/constants';
import { useAppConfig } from '@vben/hooks';
import { preferences } from '@vben/preferences';
import {
  authenticateResponseInterceptor,
  defaultResponseInterceptor,
  errorMessageResponseInterceptor,
  RequestClient,
} from '@vben/request';
import { resetAllStores, useAccessStore } from '@vben/stores';

import { ElMessage } from 'element-plus';

import { router } from '#/router';

const { apiURL } = useAppConfig(import.meta.env, import.meta.env.PROD);

function createRequestClient(baseURL: string, options?: RequestClientOptions) {
  const client = new RequestClient({
    ...options,
    baseURL,
  });

  /**
   * 重新认证逻辑：token 失效/过期时清除凭证并回到登录页
   *
   * 注意：此处不能调用会请求后端 /v1/logout 的完整登出——token 已失效时该
   * 请求必然 401，会再次触发本函数形成无限递归。直接清空本地凭证与全部
   * store 并跳转登录页；用户主动退出（authStore.logout，token 有效）才走
   * 后端 logout。
   */
  async function doReAuthenticate() {
    console.warn('访问凭证无效或已过期。');
    const accessStore = useAccessStore();
    // 记录修复前的登录态，用于决定页面级登出还是弹窗级过期提示
    const accessChecked = accessStore.isAccessChecked;
    accessStore.setAccessToken(null);
    resetAllStores();
    accessStore.setLoginExpired(false);
    if (preferences.app.loginExpiredMode === 'modal' && accessChecked) {
      accessStore.setLoginExpired(true);
    } else {
      await router.replace({ path: LOGIN_PATH });
    }
  }

  function formatToken(token: null | string) {
    return token ? `Bearer ${token}` : null;
  }

  // 请求头处理
  client.addRequestInterceptor({
    fulfilled: async (config) => {
      const accessStore = useAccessStore();

      config.headers.Authorization = formatToken(accessStore.accessToken);
      config.headers['Accept-Language'] = preferences.app.locale;
      return config;
    },
  });

  // 处理返回的响应数据格式：go-admin 的成功码是 200
  client.addResponseInterceptor(
    defaultResponseInterceptor({
      codeField: 'code',
      dataField: 'data',
      successCode: 200,
    }),
  );

  // 认证失败的统一处理：go-admin 的 token 失效返回 HTTP 200 + body
  // {"code":401|6401,"msg":"..."}（Unauthorized 钩子统一 c.JSON(http.StatusOK)，
  // HTTP 状态码层不会出现 401）。defaultResponseInterceptor 对 code!=200 抛出
  // 带 response 的错误，这里识别业务 code 的 401/6401 触发重新认证后原样抛出；
  // 真正的 HTTP 401（如有）由下方 authenticateResponseInterceptor 兜底。
  // 两处都调用 doReAuthenticate（幂等：清凭证 + resetAllStores + 跳登录页），
  // 不会请求后端 logout，无递归风险。
  client.addResponseInterceptor({
    rejected: async (error) => {
      const bizCode = error?.response?.data?.code;
      if (bizCode === 401 || bizCode === 6401) {
        await doReAuthenticate();
      }
      throw error;
    },
  });

  // HTTP 401 的兜底处理（go-admin 无 refresh token，直接走重新认证）
  client.addResponseInterceptor(
    authenticateResponseInterceptor({
      client,
      doReAuthenticate,
      doRefreshToken: async () => {
        // go-admin v2.8.0 已移除 refresh_token 路由，无法续期：
        // 清凭证回到登录页，并返回空串以满足类型签名（enableRefreshToken
        // 为 false 时该分支不会被触发）
        await doReAuthenticate();
        return '';
      },
      enableRefreshToken: false,
      formatToken,
    }),
  );

  // 通用的错误处理,如果没有进入上面的错误处理逻辑，就会进入这里
  client.addResponseInterceptor(
    errorMessageResponseInterceptor((msg: string, error) => {
      // go-admin 错误响应的业务信息在 msg 字段：{"code":<int>,"msg":"..."}
      const responseData = error?.response?.data ?? {};
      const errorMessage = responseData?.msg ?? '';
      // 如果没有错误信息，则会根据状态码进行提示
      ElMessage.error(errorMessage || msg);
    }),
  );

  return client;
}

export const requestClient = createRequestClient(apiURL, {
  responseReturn: 'data',
});

export const baseRequestClient = new RequestClient({ baseURL: apiURL });
