/**
 * URL 组合回归测试：钉死「适配层 API 路径与 baseURL 双写 /api」的回归
 *
 * 背景：api/request.ts 的 axios baseURL 已是 `/api`（dev 经 Vite 代理转发到
 * go-admin :8000，生产经 Caddy 同域反代）。适配层若再写 `/api/v1/...`，
 * axios combineURLs(baseURL, url) 会拼出 `/api/api/v1/...`，所有请求 404。
 *
 * 本测试用与 request.ts 相同的 axios 配置（baseURL=/api），断言每个适配层
 * 端点经 getUri() 组合后的真实请求路径。
 */
import { describe, expect, it } from 'vitest';

import axios from 'axios';

import { ENDPOINTS } from './endpoints';

/** 与 api/request.ts 完全一致的 baseURL 取值（apps/web-ele/.env 的 VITE_GLOB_API_URL） */
const BASE_URL = '/api';

/** 适配层实际使用的全部端点（endpoints.ts 的全部键） */
const ALL_ENDPOINTS: [keyof typeof ENDPOINTS, string][] = [
  ['login', ENDPOINTS.login],
  ['logout', ENDPOINTS.logout],
  ['getinfo', ENDPOINTS.getinfo],
  ['menurole', ENDPOINTS.menurole],
];

describe('API 端点与 baseURL 组合（防 /api 双写回归）', () => {
  const client = axios.create({ baseURL: BASE_URL });

  it.each(ALL_ENDPOINTS)(
    '%s 路径 %s 组合后应为 /api/v1/... 形式',
    (_name, path) => {
      const uri = client.getUri({ url: path });
      // 必须恰好落在 go-admin 的 /api/v1 路由组上
      expect(uri).toMatch(/^\/api\/v1\//);
      // 钉死双写：不允许出现 /api/api
      expect(uri).not.toContain('/api/api');
    },
  );

  it('登录端点组合后应为 /api/v1/login', () => {
    expect(client.getUri({ url: ENDPOINTS.login })).toBe('/api/v1/login');
  });

  it('退出端点组合后应为 /api/v1/logout', () => {
    expect(client.getUri({ url: ENDPOINTS.logout })).toBe('/api/v1/logout');
  });

  it('用户信息端点组合后应为 /api/v1/getinfo', () => {
    expect(client.getUri({ url: ENDPOINTS.getinfo })).toBe(
      '/api/v1/getinfo',
    );
  });

  it('菜单树端点组合后应为 /api/v1/menurole', () => {
    expect(client.getUri({ url: ENDPOINTS.menurole })).toBe(
      '/api/v1/menurole',
    );
  });

  it('历史 bug 形态（路径自带 /api 前缀）应产生双写 /api/api', () => {
    // 反向断言：一旦有人把适配层路径改回 /api/v1/...，此测试会同时给出
    // 「这就是当年 404 的组合」的证据
    expect(client.getUri({ url: '/api/v1/login' })).toBe('/api/api/v1/login');
  });
});
