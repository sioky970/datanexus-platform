import axios from 'axios';
import type { AxiosRequestConfig, AxiosResponse } from 'axios';
import { Message } from '@arco-design/web-vue';
import { useUserStore } from '@/store';
import {
  getToken,
  getRefreshToken,
  setToken,
  setRefreshToken,
  clearToken,
} from '@/utils/auth';
import router from '@/router';

export interface HttpResponse<T = unknown> {
  status: number;
  msg: string;
  code: number;
  data: T;
}

// 方案 A：与后端 apiErrorPayload 对齐的结构化错误详情
export interface ApiErrorDetails {
  field?: string;
  rule?: string;
  traceId?: string;
  detail?: Record<string, unknown>;
}

// 方案 A：统一的 API 错误对象，业务侧通过 error.code / error.field / error.traceId 读取
export class ApiError extends Error {
  code: number;

  field?: string;

  rule?: string;

  traceId?: string;

  detail?: Record<string, unknown>;

  constructor(params: {
    code: number;
    msg: string;
    field?: string;
    rule?: string;
    traceId?: string;
    detail?: Record<string, unknown>;
  }) {
    super(params.msg);
    this.name = 'ApiError';
    this.code = params.code;
    this.field = params.field;
    this.rule = params.rule;
    this.traceId = params.traceId;
    this.detail = params.detail;
  }
}

// 业务错误码 -> 前端可读文案（方案 A 最小集合，按需扩展）
const codeMessageMap: Record<number, string> = {
  40002: '请求参数不完整',
  40004: '请求方法不支持',
  40005: '请求方法不允许',
  40010: '必填字段缺失',
  40011: '字段长度超过限制',
  40012: '字段长度不足',
  40013: '字段格式不正确',
  40014: '字段取值不合法',
  40015: '密码强度不足（至少 6 位）',
  40016: '登录用户名为系统保留字',
  40301: '当前账号无权操作，请联系管理员',
  40404: '资源不存在',
  40901: '该登录用户名已被使用',
  40902: '商户编号已存在',
  40903: '该邮箱已被使用',
  40904: '该手机号已被使用',
  40905: '京东店铺 ID 已存在',
  42901: '操作过于频繁，请稍后再试',
  50001: '服务内部异常',
  50008: '登录状态已失效',
  50011: '数据库唯一键冲突',
  50012: '数据库约束冲突',
  50013: '数据库事务冲突，请稍后重试',
  50014: '数据库等待超时，请稍后重试',
  50020: '事务启动失败',
  50021: '事务提交失败',
  50030: '密码加密失败',
  50031: '资源 ID 生成失败',
  50041: '审计日志写入失败',
};

export function translateApiError(res: HttpResponse): ApiError {
  const data = (res?.data ?? {}) as Partial<ApiErrorDetails>;
  const baseMsg = res?.msg || 'Error';
  const codeMsg = codeMessageMap[res?.code];
  // 后端返回的 msg 已是准确中文文案（如"用户名或密码错误"），优先采用；
  // 仅当后端未给 msg 时才用 codeMessageMap 兜底，避免语义冲突（如 40011 在登录场景表"用户名或密码错误"，在校验场景表"字段长度超过限制"）
  let msg = baseMsg || codeMsg || 'Error';
  if (!baseMsg && codeMsg && data?.field) {
    msg = `${codeMsg}：${data.field}`;
  } else if (!baseMsg && codeMsg && res?.code >= 50000) {
    msg = `${codeMsg}（traceId: ${data?.traceId || '-'}）`;
  }
  return new ApiError({
    code: res?.code ?? 50000,
    msg,
    field: data?.field,
    rule: data?.rule,
    traceId: data?.traceId,
    detail: data?.detail,
  });
}

if (import.meta.env.VITE_API_BASE_URL) {
  axios.defaults.baseURL = import.meta.env.VITE_API_BASE_URL;
}

let handlingUnauthorized = false;

// 并发 401 时只执行一次 refresh，其余请求等待同一个 Promise
let refreshPromise: Promise<boolean> | null = null;

const isRefreshRequest = (url?: string) => url === '/api/admin/auth/refresh';

const getUnauthorizedMessage = (code?: number) => {
  if (code === 50012) {
    return '当前账号已在其他端登录，请重新登录';
  }
  if (code === 50008 || code === 50014) {
    return '登录状态已失效，请重新登录';
  }
  return '登录状态已失效，请重新登录';
};

const tryRefreshToken = (): Promise<boolean> => {
  const refreshToken = getRefreshToken();
  if (!refreshToken) return Promise.resolve(false);
  if (refreshPromise) return refreshPromise;
  refreshPromise = (async () => {
    try {
      const { data } = await axios.post('/api/admin/auth/refresh', {
        refreshToken,
      });
      if (data?.code === 20000 && data?.data?.token) {
        setToken(data.data.token);
        if (data.data.refreshToken) {
          setRefreshToken(data.data.refreshToken);
        }
        return true;
      }
      return false;
    } catch (error) {
      return false;
    } finally {
      refreshPromise = null;
    }
  })();
  return refreshPromise;
};

const retryRequest = (config: AxiosRequestConfig) => {
  return axios({
    ...config,
    headers: {
      ...(config.headers || {}),
      Authorization: `Bearer ${getToken()}`,
    },
  });
};

const handleSessionExpired = async (message?: string) => {
  if (handlingUnauthorized) {
    return;
  }
  handlingUnauthorized = true;
  try {
    clearToken();
    const userStore = useUserStore();
    await userStore.logout(false);
    const redirect = router.currentRoute.value.fullPath || '/';
    if (router.currentRoute.value.name !== 'login') {
      Message.warning({
        content: message || '登录状态已失效，请重新登录',
        duration: 3 * 1000,
      });
      await router.replace({
        name: 'login',
        query: {
          redirect,
          authReason: 'session_expired',
        },
      });
    }
  } finally {
    window.setTimeout(() => {
      handlingUnauthorized = false;
    }, 1000);
  }
};

// access token 失效：尝试用 refresh token 续期并重放原请求；续期失败则登出跳转
const handleSessionRecovery = async (error: unknown) => {
  const refreshOk = await tryRefreshToken();
  const config = (error as { config?: AxiosRequestConfig })?.config;
  if (refreshOk && config) {
    return retryRequest(config);
  }
  handleSessionExpired('登录状态已失效，请重新登录').catch(() => undefined);
  return Promise.reject(error);
};

axios.interceptors.request.use(
  (config: AxiosRequestConfig) => {
    // let each request carry token
    // this example using the JWT token
    // Authorization is a custom headers key
    // please modify it according to the actual situation
    const token = getToken();
    if (token) {
      if (!config.headers) {
        config.headers = {};
      }
      config.headers.Authorization = `Bearer ${token}`;
    }
    return config;
  },
  (error) => {
    // do something
    return Promise.reject(error);
  }
);
// add response interceptors
axios.interceptors.response.use(
  async (response: AxiosResponse<HttpResponse>) => {
    const res = response.data;
    // if the custom code is not 20000, it is judged as an error.
    if (res.code !== 20000) {
      // 50008：token 过期/无效 → 尝试 refresh 续期并重放
      if (res.code === 50008) {
        const refreshOk = await tryRefreshToken();
        if (refreshOk && response?.config) {
          return retryRequest(response.config);
        }
        handleSessionExpired(getUnauthorizedMessage(res.code)).catch(
          () => undefined
        );
        return Promise.reject(new Error(getUnauthorizedMessage(res.code)));
      }
      // 50012 / 50014：账号在其他端登录或会话冲突，直接登出
      if (res.code === 50012 || res.code === 50014) {
        const message = getUnauthorizedMessage(res.code);
        handleSessionExpired(message).catch(() => undefined);
        return Promise.reject(new Error(message));
      }
      if (res.code === 403 || res.code === 50013) {
        Message.error({
          content: '当前账号无权访问该资源，请联系管理员开通权限',
          duration: 4 * 1000,
        });
        return Promise.reject(
          new Error('当前账号无权访问该资源，请联系管理员开通权限')
        );
      }
      Message.error({
        content: res.msg || 'Error',
        duration: 5 * 1000,
      });
      return Promise.reject(translateApiError(res));
    }
    return res;
  },
  (error) => {
    const status = error?.response?.status;
    const url = error?.config?.url || error?.response?.config?.url;
    // 后端结构化错误响应：{ code, msg, data: { field, rule, traceId, detail } }
    const resData = error?.response?.data as HttpResponse | undefined;
    if (resData && typeof resData.code === 'number' && resData.code !== 20000) {
      if (resData.code === 50008) {
        return handleSessionRecovery(error);
      }
      if (resData.code === 50012 || resData.code === 50014) {
        const message = getUnauthorizedMessage(resData.code);
        handleSessionExpired(message).catch(() => undefined);
        return Promise.reject(new Error(message));
      }
      if (resData.code === 403 || resData.code === 50013) {
        Message.error({
          content: '当前账号无权访问该资源，请联系管理员开通权限',
          duration: 4 * 1000,
        });
        return Promise.reject(
          new Error('当前账号无权访问该资源，请联系管理员开通权限')
        );
      }
      // 409 Conflict 等业务错误，转换为 ApiError 供调用方处理
      return Promise.reject(translateApiError(resData));
    }
    if (status === 401) {
      // refresh 接口自身 401（refresh token 失效）→ 直接登出，避免死循环
      if (isRefreshRequest(url)) {
        handleSessionExpired('登录状态已失效，请重新登录').catch(
          () => undefined
        );
        return Promise.reject(error);
      }
      return handleSessionRecovery(error);
    }
    if (status === 403) {
      Message.error({
        content: '当前账号无权访问该资源，请联系管理员开通权限',
        duration: 4 * 1000,
      });
      return Promise.reject(
        new Error('当前账号无权访问该资源，请联系管理员开通权限')
      );
    }
    Message.error({
      content: error.msg || 'Request Error',
      duration: 5 * 1000,
    });
    return Promise.reject(error);
  }
);
