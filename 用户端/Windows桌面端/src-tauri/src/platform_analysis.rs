// ==================== 分析生成（客户端「分析生成」页） ====================
// 采集入库之后「继续生成分析内容」的链路，全部走平台商户通道（与用户 web 前端同一批接口）：
//   GET  /api/analysis/entries                     分析维度（business entry）清单
//   GET  /api/analysis/entries/latest-all?shopId=  各维度最近一次生成状态（报告缓存）
//   POST /api/analysis/entries/{code}/execute      触发生成单维度（成功即写 analysis_report_cache）
//   GET  /api/data-preparation/status              数据准备三阶段（行业数据/日报总结/总体分析）
//   POST /api/data-preparation/ensure              补齐缺失阶段（幂等）
//
// 口径约定：
//   - 触发单维度时发送**通用提示词**（与 Go 后端自身自动生成路径 data_preparation.go 的
//     runReportStage 同一文案），维度结构/字数由后端 system prompt（report.<code> + .suffix）决定，
//     故客户端无需复制 web 端各页面的逐维度长提示词。
//   - 数据准备三阶段的店铺由服务端按用户主店铺（user.PrimaryShopID）解析，无需传参。

use crate::platform_api;
use crate::AppState;
use serde_json::{json, Value};
use tauri::State;

/// 触发单维度生成时发送的通用提示词（与后端自动生成路径同源同文案）
const GENERIC_DIMENSION_PROMPT: &str = "请基于本店铺最新的经营采集数据自动完成本维度的分析报告";

/// 分析维度清单：GET /api/analysis/entries（返回 { rows: [...] }）
#[tauri::command]
pub async fn platform_analysis_entries(state: State<'_, AppState>) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::get_json(&base, &token, "/api/analysis/entries")
        .await
        .map_err(|e| format!("拉取分析维度清单失败: {}", e))
}

/// 各维度最近一次生成状态：GET /api/analysis/entries/latest-all?shopId=（返回 { <code>: { found, generatedAt, ... } }）
#[tauri::command]
pub async fn platform_analysis_latest_all(
    state: State<'_, AppState>,
    shop_id: String,
) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    let path = format!(
        "/api/analysis/entries/latest-all?shopId={}",
        encode_query_value(&shop_id)
    );
    platform_api::get_json(&base, &token, &path)
        .await
        .map_err(|e| format!("拉取分析生成状态失败: {}", e))
}

/// 触发单维度生成：POST /api/analysis/entries/{code}/execute（成功后平台写入报告缓存）
#[tauri::command]
pub async fn platform_analysis_execute(
    state: State<'_, AppState>,
    entry_code: String,
    shop_id: String,
) -> Result<Value, String> {
    let code = entry_code.trim().to_string();
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    let path = format!("/api/analysis/entries/{}/execute", code);
    platform_api::post_json(
        &base,
        &token,
        &path,
        json!({ "shopId": shop_id.trim(), "prompt": GENERIC_DIMENSION_PROMPT }),
    )
    .await
    .map_err(|e| format!("触发生成[{}]失败: {}", code, e))
}

/// 数据准备三阶段状态：GET /api/data-preparation/status
#[tauri::command]
pub async fn platform_prep_status(state: State<'_, AppState>) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::get_json(&base, &token, "/api/data-preparation/status")
        .await
        .map_err(|e| format!("拉取数据准备状态失败: {}", e))
}

/// 触发数据准备补齐：POST /api/data-preparation/ensure（幂等，返回与 status 同构快照）
#[tauri::command]
pub async fn platform_prep_ensure(state: State<'_, AppState>) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::post_json(&base, &token, "/api/data-preparation/ensure", json!({}))
        .await
        .map_err(|e| format!("触发数据准备补齐失败: {}", e))
}

/// 查询串取值的最小编码：shopId 通常为数字/字母，特殊字符按 UTF-8 逐字节转义（防注入）
fn encode_query_value(raw: &str) -> String {
    raw.trim()
        .chars()
        .map(|c| {
            if c.is_ascii_alphanumeric() || matches!(c, '-' | '_' | '.' | '~') {
                c.to_string()
            } else {
                let mut buf = [0u8; 4];
                c.encode_utf8(&mut buf)
                    .bytes()
                    .map(|b| format!("%{:02X}", b))
                    .collect::<String>()
            }
        })
        .collect()
}
