/**
 * 数据源绑定（绑定向导）API 辅助层
 *
 * 对接 Go 后端 /api/collect/binding/* 路由：读取绑定上下文、触发类目枚举、
 * 提交绑定确认。服务端浏览器采集已下线，本向导已降级为不依赖服务端浏览器的实现。
 * 使用 apiJSON 自动处理认证与响应格式。
 */

import { apiJSON } from "./api-fetch";

// ===== 账号类型与自营店铺 =====

/**
 * 自营（VC）账号名下的自营店铺（绑定上下文返回的实采清单项）。
 * POP 账号无此清单；VC 账号名下可能有多家自营店铺，绑定需由用户选择其中一家。
 */
export interface CollectShopItem {
  /** 店铺编号（京东数字店铺 ID，绑定提交用） */
  id: string;
  /** 店铺名称 */
  name: string;
  /** 主营类目 */
  category?: string;
  /** 店铺类型（京东自营旗舰店 / 京东自营专区…） */
  type?: string;
  /** 店铺状态 */
  status?: string;
}

// ===== 用户资料（绑定店铺信息） =====

/** 用户资料关键信息（GET /api/auth/me 返回的绑定店铺字段） */
export interface MerchantProfile {
  /** 平台绑定的店铺 ID（管理员设置；可能为内部店铺标识 shop- 前缀，不用于与登录身份比对） */
  primaryShopId?: string;
  /** 绑定店铺的京东数字商家 ID（shops.jd_shop_id，采集前与登录身份比对用） */
  jdShopId?: string;
  primaryShopName?: string;
  merchantName?: string;
}

/** 读取当前用户资料（含平台绑定店铺 ID，供采集前展示与核对） */
export async function fetchMerchantProfile(): Promise<MerchantProfile> {
  return apiJSON<MerchantProfile>("/api/auth/me");
}

// ===== 数据源绑定（两步确认 + 签署数据共享协议书） =====

/** 类目下拉选项（行业榜单页枚举所得，一级/二级/三级） */
export interface CollectCategoryOption {
  id: string;
  name: string;
  /** 所属上级类目名（level2 为所属一级类目名；level3 为所属二级类目名） */
  parentName?: string;
}

/** 类目枚举状态：none 未开始 / running 进行中 / done 完成 / failed 失败 */
export interface CollectCategoryState {
  state: string;
  /** 是否具备商智「行业数据」权限（未判定时为 null） */
  permission: boolean | null;
  level1: CollectCategoryOption[];
  level2: CollectCategoryOption[];
  /** 三级类目（parentName = 所属二级类目名；页面无三级菜单时为空数组） */
  level3: CollectCategoryOption[];
  /** 无权限 / 枚举失败原因 */
  reason: string;
  finishedAt: string;
  source: string;
}

/**
 * 店铺自身类目（店铺数据「行业大盘」页「类目/品类」控件默认值 = 店铺自身类目，
 * 无需用户输入即可读取）。平台约定（2026-09-24 起）：首段 = 行业、末段 = 细分行业。
 */
export interface CollectDetectedCategory {
  /** 是否已读到店铺自身类目 */
  available: boolean;
  /** 京东类目路径（如「电脑、办公 > 办公设备 > 塑封机/塑封膜」） */
  path?: string;
  /** 建议行业（路径首段，如「电脑办公」） */
  industryName?: string;
  /** 平台行业目录匹配到的行业编码（目录无同名行业时为空） */
  industryCode?: string;
  /** 建议细分行业（路径末段） */
  subIndustry?: string;
  /** 平台行业目录中是否存在同名行业（false 表示将按京东类目名直接录入） */
  matched?: boolean;
}

/** 绑定向导上下文（GET /api/collect/binding/context） */
export interface CollectBindingContext {
  /** 当前用户的实采登录身份（登录态 / 店铺身份 / 账号类型） */
  login: {
    account: string;
    loggedIn: boolean;
    state: string;
    loginAt?: string;
    shopId?: string;
    merchantId?: string;
    shopName?: string;
    companyName?: string;
    /** 账号类型：vc=自营供应商 / pop=POP 商家（空=尚未判别） */
    accountType?: string;
    /** 自营（VC）账号名下的自营店铺清单（POP 账号为空/缺失）；bindShopId 即从此清单选择 */
    shops?: CollectShopItem[];
    /** 账号类型判别失败原因 */
    accountTypeError?: string;
    /** 原始品类路径（商智「行业大盘」页「类目/品类」控件默认值，如「电脑、办公 > 办公设备 > 塑封机/塑封膜」） */
    shopCategoryPath?: string;
  };
  /** 平台侧当前绑定店铺 */
  binding: {
    bound: boolean;
    shopId: string;
    jdShopId: string;
    shopName: string;
    shopStatus: string;
    bindStatus: string;
    /** 绑定店铺与当前登录店铺是否一致 */
    sameAsMerchant: boolean;
  };
  /** 数据共享协议书 */
  agreement: {
    code: string;
    title: string;
    content: string;
    version: string;
    /** 协议是否已发布（未发布时不可绑定） */
    available: boolean;
    /** 当前用户是否已签署当前版本 */
    signed: boolean;
    signedAt: string;
  };
  categories: CollectCategoryState;
  industry: {
    bound: boolean;
    industryCode?: string;
    industryName?: string;
    subIndustry?: string;
  };
  /** 已读取到的店铺自身类目（可用于在平台尚未设置行业时经用户同意直接录入） */
  detectedCategory: CollectDetectedCategory;
  /** 是否需要弹窗确认（未绑定 / 未签署当前版本协议） */
  needConfirm: boolean;
  /** 是否阻断（登录店铺与绑定店铺不一致，或无行业数据权限） */
  blocked: boolean;
  blockReason: string;
}

/** 读取绑定向导上下文 */
export async function fetchCollectBindingContext(docCode?: string): Promise<CollectBindingContext> {
  const q = docCode ? `?docCode=${encodeURIComponent(docCode)}` : "";
  return apiJSON<CollectBindingContext>(`/api/collect/binding/context${q}`);
}

/** 触发行业榜单类目枚举（异步受理，随后轮询 context 的 categories 字段） */
export async function postCollectBindingEnrich(force = false): Promise<unknown> {
  return apiJSON<unknown>("/api/collect/binding/enrich", {
    method: "POST",
    body: JSON.stringify({ force }),
  });
}

/** 绑定确认请求体 */
export interface CollectBindingConfirmPayload {
  /**
   * 用户选中的店铺编号（京东数字店铺 ID）：
   * VC（自营供应商）账号须为其实采自营店铺清单内的店铺编号；POP 账号要求等于实采 merchantId。
   */
  merchantId: string;
  /** 实采店铺ID（仅留痕） */
  shopId?: string;
  docCode?: string;
  /** 京东一级类目（级联首段；平台行业取此段） */
  categoryLevel1?: string;
  /** 京东二级类目（级联中段） */
  categoryLevel2?: string;
  /**
   * 京东三级类目（级联末段，可选）：留空不生效。
   * 服务端统一折叠：行业 = 一级类目；细分行业 = 最深选中段（选三级取三级名，留空回退二级名）。
   */
  categoryLevel3?: string;
  /**
   * 「按京东类目名直接录入」开关：置 true 时，即使平台行业目录无同名行业，
   * 服务端也按京东类目名直接写入行业绑定（行业名=京东类目名）。
   * 适用范围：① 店铺自身类目（品类）实采值 + 用户同意；② 用户在类目下拉中级联
   * 显式选择后提交（选择即同意）——均避免用户「选了却因目录无同名项保存不了」。
   */
  fromShopCategory?: boolean;
}

/** 绑定确认结果 */
export interface CollectBindingConfirmResult {
  binding: { shopId: string; jdShopId: string; shopName: string };
  signed: boolean;
  signedNow: boolean;
  docCode: string;
  docVersion: string;
  signedAt: string;
  industry: {
    mapped: boolean;
    bound: boolean;
    industryCode?: string;
    industryName?: string;
    subIndustry?: string;
    message?: string;
  };
}

/** 提交绑定确认（两步确认后的最终提交：协议留证 + 店铺绑定 + 类目落库） */
export async function postCollectBindingConfirm(
  payload: CollectBindingConfirmPayload,
): Promise<CollectBindingConfirmResult> {
  return apiJSON<CollectBindingConfirmResult>("/api/collect/binding/confirm", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}