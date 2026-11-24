import { withApiPrefix } from "./build-env";
/**
 * 邀请注册 API 封装
 *
 * 公开接口（免鉴权）：
 *   GET  /api/invite/agreements      拉取已发布的法律文件（注册协议 / 免责声明）
 *   GET  /api/invite/<token>         校验邀请链接是否有效
 *   POST /api/invite/register        提交注册（事务内占用链接 + 建用户/商户/店铺）
 *
 * Go 后端统一响应：{ code, msg, data }，code===20000 视为成功。
 */

export interface LegalDocument {
  code: string;
  title: string;
  content: string;
}

export interface InviteInfo {
  valid: boolean;
  status: string; // active | used | revoked | expired | invalid | error
  message: string;
}

export interface RegisterPayload {
  token: string;
  username: string;
  password: string;
  email: string;
  phone: string;
  agreeAgreement: boolean;
  agreeDisclaimer: boolean;
}

async function parse(response: Response): Promise<any> {
  const text = await response.text();
  let data: any = null;
  try {
    data = JSON.parse(text);
  } catch {
    if (!response.ok) throw new Error(text || `HTTP ${response.status}`);
    return {};
  }
  if (!response.ok) {
    throw new Error(data?.msg || data?.message || `HTTP ${response.status}`);
  }
  if (data && typeof data === "object" && "code" in data) {
    if (data.code !== 20000) {
      throw new Error(data.msg || data.message || `业务错误 ${data.code}`);
    }
    return data.data;
  }
  return data;
}

/** 拉取已发布的法律文件 */
export async function getInviteAgreements(): Promise<LegalDocument[]> {
  const res = await fetch(withApiPrefix("/api/invite/agreements"), {
    headers: { "Content-Type": "application/json" },
  });
  const data = await parse(res);
  return Array.isArray(data.documents) ? data.documents : [];
}

/** 校验邀请链接有效性 */
export async function getInviteInfo(token: string): Promise<InviteInfo> {
  const res = await fetch(withApiPrefix(`/api/invite/${encodeURIComponent(token)}`), {
    headers: { "Content-Type": "application/json" },
  });
  return await parse(res);
}

/** 提交注册 */
export async function submitInviteRegister(
  payload: RegisterPayload
): Promise<{ success: boolean; user: string }> {
  const res = await fetch(withApiPrefix("/api/invite/register"), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  return await parse(res);
}