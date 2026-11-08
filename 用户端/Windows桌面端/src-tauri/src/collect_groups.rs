// ==================== 平台采集组管理（商户通道） ====================
// 「采集流程编辑器」与平台采集组业务（collect_flow_groups）打通：
//   GET  /api/collect-flow/groups          组列表（全状态，含 pageCount）
//   GET  /api/collect-flow/groups/detail   组详情（含 pages，即组内 URL 清单）
//   POST /api/collect-flow/groups/create   新建草稿组
//   POST /api/collect-flow/groups/update   保存组（改名/改备注/改 URL 统一入口，保存后回草稿）
//   POST /api/collect-flow/groups/copy     复制组 → 新草稿组
//   POST /api/collect-flow/groups/delete   删除组
// pages 元素结构（与平台 flowPage 对齐）：{ seq, url, pageType, sourceType, collectMode? }

use crate::platform_api;
use crate::AppState;
use serde_json::{json, Value};
use tauri::State;

#[tauri::command]
pub async fn platform_group_list(state: State<'_, AppState>) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::get_json(&base, &token, "/api/collect-flow/groups")
        .await
        .map_err(|e| format!("拉取采集组列表失败: {}", e))
}

#[tauri::command]
pub async fn platform_group_get(state: State<'_, AppState>, id: String) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::get_json(&base, &token, &format!("/api/collect-flow/groups/detail?id={}", id))
        .await
        .map_err(|e| format!("拉取采集组详情失败: {}", e))
}

#[tauri::command]
pub async fn platform_group_create(
    state: State<'_, AppState>,
    flow_name: String,
    description: String,
    pages: Value,
) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::post_json(
        &base,
        &token,
        "/api/collect-flow/groups/create",
        json!({ "flowName": flow_name, "description": description, "pages": pages }),
    )
    .await
    .map_err(|e| format!("新建采集组失败: {}", e))
}

#[tauri::command]
pub async fn platform_group_update(
    state: State<'_, AppState>,
    id: String,
    flow_name: String,
    description: String,
    pages: Value,
) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::post_json(
        &base,
        &token,
        "/api/collect-flow/groups/update",
        json!({ "id": id, "flowName": flow_name, "description": description, "pages": pages }),
    )
    .await
    .map_err(|e| format!("保存采集组失败: {}", e))
}

#[tauri::command]
pub async fn platform_group_copy(
    state: State<'_, AppState>,
    id: String,
    flow_name: Option<String>,
) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::post_json(
        &base,
        &token,
        "/api/collect-flow/groups/copy",
        json!({ "id": id, "flowName": flow_name }),
    )
    .await
    .map_err(|e| format!("复制采集组失败: {}", e))
}

#[tauri::command]
pub async fn platform_group_delete(state: State<'_, AppState>, id: String) -> Result<Value, String> {
    let (token, base) = crate::ensure_datanexus_token_arc(&state.db).await?;
    platform_api::post_json(&base, &token, "/api/collect-flow/groups/delete", json!({ "id": id }))
        .await
        .map_err(|e| format!("删除采集组失败: {}", e))
}
