import axios, { type InternalAxiosRequestConfig } from 'axios';
import { clearSession, refreshRemoteSession, TOKEN_KEY } from './authWorker';

const api = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || '/api',
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

api.interceptors.request.use((config) => {
  const token = localStorage.getItem(TOKEN_KEY);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

type RetriableConfig = InternalAxiosRequestConfig & { __wcRetried?: boolean };

api.interceptors.response.use(
  (response) => response,
  async (error) => {
    // 认证端点自身的 401（如登录失败、验证码错误）留给页面显示错误提示
    const isAuthRequest = error.config?.url?.includes('/auth/');
    const original = error.config as RetriableConfig | undefined;
    if (error.response?.status === 401 && !isAuthRequest && original && !original.__wcRetried) {
      original.__wcRetried = true;
      // 统一认证：access token 过期时先用 refresh token 续期一次，再重放原请求
      const session = await refreshRemoteSession();
      if (session) {
        try {
          if (typeof original.headers?.set === 'function') {
            original.headers.set('Authorization', `Bearer ${session.token}`);
          } else if (typeof original.headers === 'object' && original.headers) {
            Object.assign(original.headers, { Authorization: `Bearer ${session.token}` });
          }
          return api(original);
        } catch {
          /* 重放失败则走下方登出流程 */
        }
      }
      clearSession();
      try {
        const current = window.location.pathname || '/';
        const next = current !== '/' && current !== '/login' ? `?redirect=${encodeURIComponent(current)}` : '';
        window.location.replace(`/login${next}`);
      } catch {
        /* ignore non-browser environments */
      }
    }
    // 透传后端错误消息（后端错误响应体 { code, message, request_id }），
    // 避免上层拿到 axios 默认的 "Request failed with status code 400"
    const backendMessage = error.response?.data?.message;
    if (typeof backendMessage === 'string' && backendMessage) {
      error.message = backendMessage;
    }
    return Promise.reject(error);
  }
);

export default api;