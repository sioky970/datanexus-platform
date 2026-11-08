// =====================================================================
// report.js 采集上报（平台后端）
// ---------------------------------------------------------------------
// 采集流程登记 start/page/finish、单页归类 ocr-analyze、总体汇总入库
// ocr-summary、拉取已发布流程组 flow/active、补采台账 retry-pending /
// daily-pages、行业绑定 industry-binding。
//
// 全部经 platform_api.channelRequest 走「当前上报通道」：
//   merchant（Windows 客户端，默认）→ 商户 token 通道，归属由服务端从 token 解析，
//            通道层会剔除请求体里的 merchantId，避免客户端伪造归属
//   uploads（上传密钥通道）→ X-Upload-Key 归属锁定
//
// ⚠️ 通道差异（路径 / 鉴权头 / 请求体归属）全部收敛在 platform_api.js；
// 本文件只使用逻辑接口名，不得出现任何具体路径字符串。
// =====================================================================

import { channelRequest } from './platform_api.js';

// 拉取已发布流程组（code 为空返回清单，非空返回单个详情）
export function fetchActiveFlow(code = '') {
  const query = code ? `?code=${encodeURIComponent(code)}` : '';
  return channelRequest('flowActive', { method: 'GET', args: { query } });
}

// 登记一次流程执行记录（返回 runId）
// trigger: daily/manual/first_login/retry（补采），Go 端落 collect_flow_runs.trigger_type
export async function startRun({
  merchantId,
  shopId,
  flowId,
  flowCode,
  flowVersion,
  factDate,
  trigger,
}) {
  const data = await channelRequest('runStart', {
    method: 'POST',
    body: { flowId, flowCode, flowVersion, shopId, factDate, trigger },
    scope: { merchantId, shopId },
  });
  if (!data || !data.runId) throw new Error('启动流程执行失败：后端未返回 runId');
  return data.runId;
}

// 上报单页结果（成功 / 失败 / 跳过）。归属由 runId 决定，无需 merchantId。
export function reportPage(runId, payload) {
  return channelRequest('runPage', { method: 'POST', body: payload, args: { runId } });
}

// 上报流程执行完成（成功 / 失败）
export function finishRun(runId, payload) {
  return channelRequest('runFinish', { method: 'POST', body: payload, args: { runId } });
}

// 上报单页失败证据（2026-11-04）：失败页截图（base64 JPEG）+ 页面标题/正文摘录/DOM 摘录，
// 供平台定位页面结构变化或登录/权限问题。证据属可选项，失败不影响采集主流程。
export function reportFailure(runId, payload) {
  return channelRequest('runFailure', {
    method: 'POST',
    body: payload,
    args: { runId },
    timeoutMs: 60000,
  });
}

// 单页归类：文本快速链路（domXml）。body 内的 merchantId 在商户通道会被自动剔除。
export function ocrAnalyze(body) {
  return channelRequest('ocrAnalyze', { method: 'POST', body, timeoutMs: 300000 });
}

// 总体汇总并入库存档（sourceType=flow_daily，factDate=昨日，归属目标用户）
export function ocrSummary(body) {
  return channelRequest('ocrSummary', { method: 'POST', body, timeoutMs: 300000 });
}

// 拉取目标用户的行业绑定（细分行业 subIndustry 供热搜词页填表用；未绑定返回空串字段）
export function fetchIndustryBinding(merchantId) {
  return channelRequest('industryBinding', { method: 'GET', args: { merchantId } });
}

// 拉取补采待办清单（页级台账中「失败且未达重试上限」的页面，按商户+数据日分组）。
// 返回 { list: [{account,userId,merchantId,shopId,factDate,flowCode,pageTotal,pageSuccess,pages:[...]}] }
export function fetchRetryPending(days = 3, maxAttempts = 3) {
  return channelRequest('retryPending', { method: 'GET', args: { days, maxAttempts } });
}

// 拉取某商户某数据日的页面采集现状（期望页面 + 已成功页 + 失败页），供补采
// 定向重采与既有页合并。返回 { merchantId,shopId,factDate,flowCode,pages,succeededPages,failedPages }
export function fetchDailyPages(merchantId, date) {
  return channelRequest('dailyPages', { method: 'GET', args: { merchantId, date } });
}

// 店铺身份探测上报（M1-2/M1-3）：采集预检阶段把实采店铺身份
// {shopId,merchantId,shopName,companyName,accountType,shops} 上报平台，
// 服务端从 token/归属解析目标用户做强比对（绑定不一致返回 403 SHOP_MISMATCH，
// 由调用方决定阻断或告警）。身份放在 body.identity 嵌套字段：商户通道的
// scopeBody 会剔除顶层 merchantId（平台归属语义），不得与京东商家ID混淆。
export function probeShopIdentity(identity) {
  return channelRequest('shopIdentityProbe', {
    method: 'POST',
    body: { identity },
    retries: 1,
  });
}
