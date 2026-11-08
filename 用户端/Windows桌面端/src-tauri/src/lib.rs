mod db;
mod ai_report;
mod platform_api;
mod logging;
mod log_sync;
mod sidecar_manager;
mod flow_editor;
mod collect_groups;
mod platform_analysis;
// 浏览器开发模式桥（仅 debug 构建：浏览器中运行 UI 时复用 Tauri 命令分发）
#[cfg(debug_assertions)]
mod dev_bridge;

// 采集流程编辑器命令（定义在 flow_editor.rs，供 generate_handler 引用）
use flow_editor::{
    flow_ai_config, flow_stage_datefilter, flow_stage_extract, flow_stage_filter,
    flow_stage_summarize, flow_stage_upload, flow_stage_visit,
};
// 平台采集组管理命令（定义在 collect_groups.rs）
use collect_groups::{
    platform_group_copy, platform_group_create, platform_group_delete, platform_group_get,
    platform_group_list, platform_group_update,
};
// 分析生成命令（定义在 platform_analysis.rs）：维度清单 / 生成状态 / 触发生成 / 数据准备三阶段
use platform_analysis::{
    platform_analysis_entries, platform_analysis_execute, platform_analysis_latest_all,
    platform_prep_ensure, platform_prep_status,
};

use db::SnapshotRow;
use tauri::Emitter;
use tauri::Manager;
use std::sync::Arc;
#[cfg(windows)]
use std::os::windows::process::CommandExt as _;
use tokio::sync::Mutex as TokioMutex;

/// Windows 上让子进程不弹出控制台窗口（CREATE_NO_WINDOW）。
#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x08000000;

// 全局应用状态
struct AppState {
    db: Arc<TokioMutex<rusqlite::Connection>>,
    /// 定时任务句柄（用于1小时增量更新商品）
    scheduler_handle: TokioMutex<Option<tokio::task::JoinHandle<()>>>,
    /// 会话保活任务句柄（程序运行期间每 30 分钟校验并刷新 token，保证 token 永不过期）。
    /// 注意：该任务用 tauri::async_runtime::spawn 启动（setup 为同步上下文），句柄类型是 tauri 的 JoinHandle，
    /// 与 scheduler_handle 的 tokio::task::JoinHandle 不同。
    keepalive_handle: TokioMutex<Option<tauri::async_runtime::JoinHandle<()>>>,
    /// 采集 sidecar（Node + Playwright）生命周期管理器。
    /// 见 AGENTS.md「采集引擎统一约定（2026-09-27）」：浏览器与采集动作全部在 sidecar 内完成。
    sidecar: sidecar_manager::SidecarManager,
    /// 定时自动采集的「客户端内确认」通道：调度器发出提醒后等待用户确认/取消。
    /// 超时（10 秒倒计时结束）视为确认；用户取消则本轮不采集。
    auto_collect_gate: TokioMutex<Option<tokio::sync::oneshot::Sender<bool>>>,
    /// 定时自动采集状态（2026-11-05）：{ pending, running, targetDate, lastOk, message }。
    /// 调度器只负责「判定与提醒」，实际采集由前端走与手动采集同一套流程（collect-auto-start 事件）；
    /// UI 据此禁用「一键采集」按钮，避免自动/手动双重启动。
    auto_collect_state: TokioMutex<serde_json::Value>,
}

// 会话刷新互斥锁：串行化所有「校验 token + 刷新」路径（前端 platform_session、后台会话保活任务等）。
// 若不串行，accessToken 过期后并发刷新会同时消费同一个 refreshToken，
// 当服务端 refreshToken 为一次性/轮换语义时，先到者成功、后到者拿旧 refreshToken 失败而误判登出，
// 表现为「程序运行约 30 分钟登录失效」。锁住 me 校验 + refresh 全段，后到者等锁后读到已刷新的新 token，直接复用，不再并发刷新。
static SESSION_REFRESH_LOCK: std::sync::OnceLock<TokioMutex<()>> = std::sync::OnceLock::new();
fn session_refresh_lock() -> &'static TokioMutex<()> {
    // tokio::sync::Mutex::new 非 const，无法直接初始化 static，故用 OnceLock 惰性初始化
    SESSION_REFRESH_LOCK.get_or_init(|| TokioMutex::new(()))
}

/// 北京时间昨日（YYYY-MM-DD）。原 collect_flow 模块，拆除后上移，定时采集仍用。
fn yesterday_cst() -> String {
    let today = chrono::Local::now().date_naive();
    let y = today.pred_opt().unwrap_or(today);
    y.format("%Y-%m-%d").to_string()
}

// Learn more about Tauri commands at https://tauri.app/develop/calling-rust/
#[tauri::command]
fn greet(name: &str) -> String {
    format!("Hello, {}! You've been greeted from Rust!", name)
}

/// 获取商品分析数据
#[tauri::command]
async fn get_product_analytics(state: tauri::State<'_, AppState>, product_code: Option<String>, compare_type: Option<String>, limit_days: Option<i32>) -> Result<String, String> {
    let db = state.db.lock().await;
    let days = limit_days.unwrap_or(30);
    let code = product_code.as_deref();
    let ct = compare_type.as_deref();
    let data = db::get_product_analytics(&*db, code, ct, days)?;
    serde_json::to_string(&data).map_err(|e| format!("序列化失败: {}", e))
}

/// 获取商品列表（从数据库读取）
#[tauri::command]
async fn get_products(state: tauri::State<'_, AppState>) -> Result<String, String> {
    let db = state.db.lock().await;
    let products = db::get_all_products(&*db)
        .map_err(|e| format!("读取商品失败: {}", e))?;
    serde_json::to_string(&products).map_err(|e| format!("序列化失败: {}", e))
}

/// 导出商品列表到 Excel
#[tauri::command]
async fn export_products_excel(state: tauri::State<'_, AppState>, path: String) -> Result<String, String> {
    let db = state.db.lock().await;
    let count = db::export_products_to_excel(&*db, &path)?;
    log::info!("[Excel] 导出 {} 条商品到: {}", count, path);
    Ok(serde_json::json!({ "count": count, "path": path }).to_string())
}

/// 导出每日经营数据到 Excel
#[tauri::command]
async fn export_daily_data_excel(state: tauri::State<'_, AppState>, path: String) -> Result<String, String> {
    let db = state.db.lock().await;
    let count = db::export_daily_data_to_excel(&*db, &path)?;
    log::info!("[Excel] 导出 {} 天经营数据到: {}", count, path);
    Ok(serde_json::json!({ "count": count, "path": path }).to_string())
}

/// 从 Excel 导入商品列表
#[tauri::command]
async fn import_products_excel(state: tauri::State<'_, AppState>, path: String) -> Result<String, String> {
    let db = state.db.lock().await;
    let count = db::import_products_from_excel(&*db, &path)?;
    log::info!("[Excel] 从 {} 导入 {} 条商品", path, count);
    Ok(serde_json::json!({ "count": count, "path": path }).to_string())
}

/// 获取店铺信息（从数据库读取）
#[tauri::command]
async fn get_shop_info_api(state: tauri::State<'_, AppState>) -> Result<String, String> {
    let db = state.db.lock().await;
    let info = db::get_shop_info(&*db)
        .map_err(|e| format!("读取店铺信息失败: {}", e))?;
    serde_json::to_string(&info).map_err(|e| format!("序列化失败: {}", e))
}

/// 获取店铺档案（shop_info + 最新每日经营数据 + 商品总数）
#[tauri::command]
async fn get_shop_profile(state: tauri::State<'_, AppState>) -> Result<String, String> {
    let db = state.db.lock().await;
    let shop_info = db::get_shop_info(&*db)
        .map_err(|e| format!("读取店铺信息失败: {}", e))?;
    let daily_data = db::get_latest_daily_data(&*db)
        .map_err(|e| format!("读取每日数据失败: {}", e))?;
    let product_count = db::get_product_count(&*db)
        .map_err(|e| format!("读取商品总数失败: {}", e))?;
    Ok(serde_json::json!({
        "shop_info": shop_info,
        "daily_data": daily_data,
        "product_count": product_count
    }).to_string())
}

// ── ONNX Runtime EP 链接 stub ──────────────────────────────────────────────
// ppocr-rs 硬性开启 ort 的 directml/coreml 特性，本机打包的是 CPU 版 onnxruntime.dll，
// 缺少这两个 EP 符号导致 LNK2019。这里提供 no-op stub 仅用于满足链接；运行时只用 CPU EP，
// 从不注册 DML/CoreML，这两个函数实际不会被调用。
#[no_mangle]
pub extern "C" fn OrtSessionOptionsAppendExecutionProvider_DML(
    _options: *mut std::ffi::c_void,
    _device_id: std::os::raw::c_int,
) -> *mut std::ffi::c_void {
    std::ptr::null_mut()
}

#[no_mangle]
pub extern "C" fn OrtSessionOptionsAppendExecutionProvider_CoreML(
    _options: *mut std::ffi::c_void,
    _flags: u32,
) -> *mut std::ffi::c_void {
    std::ptr::null_mut()
}

// ==================== 数据库命令 ====================

/// 获取最近 N 条采集快照列表
#[tauri::command]
async fn db_get_snapshots(limit: u32, state: tauri::State<'_, AppState>) -> Result<Vec<SnapshotRow>, String> {
    let db = state.db.lock().await;
    db::get_snapshots(&*db, limit).map_err(|e| format!("DB 查询失败: {}", e))
}

/// 获取最近 N 条每日经营数据
#[tauri::command]
async fn db_get_daily_data(limit: u32, state: tauri::State<'_, AppState>) -> Result<String, String> {
    let db = state.db.lock().await;
    let data = db::get_daily_data(&*db, limit).map_err(|e| format!("DB 查询失败: {}", e))?;
    serde_json::to_string(&data).map_err(|e| format!("序列化失败: {}", e))
}

/// 获取最新一条完整快照（含 raw_json）
#[tauri::command]
async fn db_get_latest_snapshot(state: tauri::State<'_, AppState>) -> Result<Option<SnapshotRow>, String> {
    let db = state.db.lock().await;
    db::get_latest_snapshot(&*db).map_err(|e| format!("DB 查询失败: {}", e))
}

/// 写入一条程序配置
#[tauri::command]
async fn db_set_config(key: String, value: String, state: tauri::State<'_, AppState>) -> Result<(), String> {
    let db = state.db.lock().await;
    db::set_config(&*db, &key, &value).map_err(|e| format!("DB 写入失败: {}", e))
}

/// 读取一条程序配置
#[tauri::command]
async fn db_get_config(key: String, state: tauri::State<'_, AppState>) -> Result<Option<String>, String> {
    let db = state.db.lock().await;
    db::get_config(&*db, &key).map_err(|e| format!("DB 查询失败: {}", e))
}

// ==================== 开发模式（内置浏览器地址栏） ====================

/// 当前是否为调试构建（tauri dev / debug exe）。
/// 调试版保留完整客户端 UI（采集/分析/流程编辑器/设置）；
/// 发布版登录后仅保留「一键采集」极简界面。
#[tauri::command]
fn app_is_debug_build() -> bool {
    cfg!(debug_assertions)
}

/// 读取开发模式开关（持久化：db config `dev_mode`，值 "1"/"0"）
#[tauri::command]
async fn get_dev_mode(state: tauri::State<'_, AppState>) -> Result<bool, String> {
    let db = state.db.lock().await;
    let v = db::get_config(&*db, "dev_mode").map_err(|e| format!("DB 查询失败: {}", e))?;
    Ok(v.as_deref() == Some("1"))
}

/// 设置开发模式：开启后内置浏览器页面顶部显示地址栏并实时显示当前 URL
#[tauri::command]
async fn set_dev_mode(enabled: bool, state: tauri::State<'_, AppState>) -> Result<String, String> {
    let db = state.db.lock().await;
    db::set_config(&*db, "dev_mode", if enabled { "1" } else { "0" })
        .map_err(|e| format!("保存设置失败: {}", e))?;
    Ok(if enabled {
        "已开启开发模式：内置浏览器将显示地址栏".to_string()
    } else {
        "已关闭开发模式".to_string()
    })
}

// ==================== AI 报表分析命令 ====================

/// 读取管理端服务器地址（db config：admin_server_url，默认为 hardcode）
async fn read_admin_base(state: &tauri::State<'_, AppState>) -> String {
    let db = state.db.lock().await;
    db::get_config(&*db, "admin_server_url")
        .ok()
        .flatten()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| ai_report::DEFAULT_ADMIN_SERVER_URL.to_string())
}

/// 读取商家登录令牌 + uid
async fn read_admin_session(state: &tauri::State<'_, AppState>) -> (Option<String>, Option<u64>) {
    let db = state.db.lock().await;
    let token = db::get_config(&*db, "admin_token").ok().flatten();
    let uid = db::get_config(&*db, "admin_user_id")
        .ok()
        .flatten()
        .and_then(|s| s.parse::<u64>().ok());
    (token, uid)
}

/// 商家登录管理端
#[tauri::command]
async fn admin_login(
    username: String,
    password: String,
    state: tauri::State<'_, AppState>,
) -> Result<ai_report::LoginResp, String> {
    let base = read_admin_base(&state).await;
    let resp = ai_report::admin_login(&base, &username, &password).await?;
    // 持久化 token + uid + username
    {
        let db = state.db.lock().await;
        db::set_config(&*db, "admin_token", &resp.token)
            .map_err(|e| format!("保存 token 失败: {}", e))?;
        db::set_config(&*db, "admin_user_id", &resp.user.id.to_string())
            .map_err(|e| format!("保存 uid 失败: {}", e))?;
        db::set_config(&*db, "admin_username", &resp.user.username)
            .map_err(|e| format!("保存 username 失败: {}", e))?;
        if !resp.user.display_name.is_empty() {
            let _ = db::set_config(&*db, "admin_display_name", &resp.user.display_name);
        }
    }
    Ok(resp)
}

/// 退出登录：清除令牌
#[tauri::command]
async fn admin_logout(state: tauri::State<'_, AppState>) -> Result<(), String> {
    let db = state.db.lock().await;
    let _ = db::set_config(&*db, "admin_token", "");
    let _ = db::set_config(&*db, "admin_user_id", "");
    Ok(())
}

/// 查询当前管理端会话状态
#[tauri::command]
async fn admin_session(state: tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    let db = state.db.lock().await;
    let token = db::get_config(&*db, "admin_token").ok().flatten().unwrap_or_default();
    let username = db::get_config(&*db, "admin_username").ok().flatten().unwrap_or_default();
    let display_name = db::get_config(&*db, "admin_display_name").ok().flatten().unwrap_or_default();
    let uid = db::get_config(&*db, "admin_user_id").ok().flatten().unwrap_or_default();
    let base = db::get_config(&*db, "admin_server_url")
        .ok()
        .flatten()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| ai_report::DEFAULT_ADMIN_SERVER_URL.to_string());
    Ok(serde_json::json!({
        "logged_in": !token.is_empty() && !uid.is_empty(),
        "username": username,
        "display_name": display_name,
        "user_id": uid,
        "server_url": base,
    }))
}

/// 查询余额（商家自查，走 /api/auth/me/balance）
#[tauri::command]
async fn admin_balance(state: tauri::State<'_, AppState>) -> Result<f64, String> {
    let base = read_admin_base(&state).await;
    let (token, _uid) = read_admin_session(&state).await;
    let token = token.filter(|s| !s.is_empty()).ok_or_else(|| "未登录".to_string())?;
    let r = ai_report::admin_get_balance(&base, &token).await?;
    Ok(r.balance)
}

// ==================== 平台后端（Go 平台后端）真实登录 / 会话 / 上传（2026-08-23 重构） ====================

/// 读取平台后端服务器地址（db config "datanexus_server_url"，默认 https://www.datanexus-agent.com）
pub(crate) async fn read_datanexus_base_arc(db: &Arc<TokioMutex<rusqlite::Connection>>) -> String {
    let db = db.lock().await;
    db::get_config(&*db, "datanexus_server_url")
        .ok()
        .flatten()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| platform_api::DEFAULT_DATANEXUS_SERVER_URL.to_string())
}

async fn read_datanexus_base(state: &tauri::State<'_, AppState>) -> String {
    read_datanexus_base_arc(&state.db).await
}

/// 读取持久化的平台会话（token / refreshToken / user JSON）
async fn read_datanexus_session_arc(
    db: &Arc<TokioMutex<rusqlite::Connection>>,
) -> (String, String, Option<serde_json::Value>) {
    let db = db.lock().await;
    let token = db::get_config(&*db, "datanexus_token").ok().flatten().unwrap_or_default();
    let refresh = db::get_config(&*db, "datanexus_refresh_token").ok().flatten().unwrap_or_default();
    let user = db::get_config(&*db, "datanexus_user")
        .ok()
        .flatten()
        .and_then(|s| serde_json::from_str::<serde_json::Value>(&s).ok());
    (token, refresh, user)
}

async fn read_datanexus_session(
    state: &tauri::State<'_, AppState>,
) -> (String, String, Option<serde_json::Value>) {
    read_datanexus_session_arc(&state.db).await
}

/// 判断本地 access token 是否将在 within 分钟内过期。
/// 到期时刻优先读专用键 datanexus_access_expires_at（登录/刷新响应顶层 expiresAt，
/// UTC "2006-01-02 15:04:05"，由 persist_access_expires_at 写入）；
/// 兼容旧数据回退读 datanexus_user 内嵌 expiresAt。
/// 注意：datanexus_user 会被 /api/auth/me 的扁平用户对象覆盖（不含 expiresAt），
/// 只依赖它会让临期判断永远返回 false、主动轮换永不触发（2026-10-03 修复）。
/// 缺失或解析失败一律返回 false（保持惰性刷新行为，不影响主流程）。
async fn merchant_token_expiring_soon(
    db: &Arc<TokioMutex<rusqlite::Connection>>,
    within_minutes: i64,
) -> bool {
    let conn = db.lock().await;
    let dedicated = db::get_config(&*conn, "datanexus_access_expires_at")
        .ok()
        .flatten()
        .unwrap_or_default();
    let exp = if dedicated.trim().is_empty() {
        // 旧数据兜底：datanexus_user JSON 的 expiresAt
        db::get_config(&*conn, "datanexus_user")
            .ok()
            .flatten()
            .and_then(|s| serde_json::from_str::<serde_json::Value>(&s).ok())
            .and_then(|v| v.get("expiresAt").and_then(|x| x.as_str()).map(|s| s.to_string()))
            .unwrap_or_default()
    } else {
        dedicated
    };
    drop(conn);
    if exp.trim().is_empty() {
        return false;
    }
    match chrono::NaiveDateTime::parse_from_str(exp.trim(), "%Y-%m-%d %H:%M:%S") {
        Ok(t) => {
            let remaining = t - chrono::Utc::now().naive_utc();
            remaining < chrono::Duration::minutes(within_minutes)
        }
        Err(_) => false,
    }
}

/// 持久化 access token 到期时刻（登录/刷新响应顶层 expiresAt）。
/// 必须独立存键：datanexus_user 会被 /api/auth/me 的扁平用户对象覆盖而丢失 expiresAt。
fn persist_access_expires_at(db: &rusqlite::Connection, data: &serde_json::Value) {
    if let Some(exp) = data.get("expiresAt").and_then(|v| v.as_str()) {
        if !exp.trim().is_empty() {
            let _ = db::set_config(db, "datanexus_access_expires_at", exp.trim());
        }
    }
}

/// 校验并刷新平台会话，返回有效 token 与 base。
/// token 有效（me 成功）时直接复用当前 token；仅当 me 失败时才用 refreshToken 刷新，
/// 刷新成功则回写本地登录态；无法恢复则返回错误。
/// 会话保活增强（0.1.8）：me 成功但 access token 临期（剩余 < 30 分钟）时也主动轮换，
/// 保证心跳与采集任何时刻拿到的 token 都远离过期线，长期运行不掉线。
pub(crate) async fn ensure_datanexus_token_arc(
    db: &Arc<TokioMutex<rusqlite::Connection>>,
) -> Result<(String, String), String> {
    // 与前端 platform_session 等刷新路径串行，避免并发消费同一个 refreshToken
    let _guard = session_refresh_lock().lock().await;
    let base = read_datanexus_base_arc(db).await;
    let (token, refresh_token, _user) = read_datanexus_session_arc(db).await;
    if token.is_empty() {
        return Err("未登录平台，请先登录".to_string());
    }
    // me 成功即会话有效；token 余量充足（> 30 分钟）直接复用（me 响应不含新 token 字段）
    if platform_api::me(&base, &token).await.is_ok() && !merchant_token_expiring_soon(db, 30).await {
        return Ok((token, base));
    }
    // token 已失效或临期：用 refreshToken 轮换新会话
    if refresh_token.is_empty() {
        return Err("平台会话已失效，请重新登录".to_string());
    }
    // 若刷新失败，先重读本地会话再重试（最多 2 次）：安装版与开发版共用同一 app.db 时，
    // 两个进程可能同时用同一 refreshToken 轮换，后端轮换制会让后到者拿到 401，
    // 此时读到的往往是对方刚写入的新 refreshToken，重试即可成功（2026-10-03 修复）。
    let mut data = match platform_api::refresh(&base, &refresh_token).await {
        Ok(d) => d,
        Err(first_err) => {
            let mut attempt_data = None;
            for attempt in 1..=2u32 {
                tokio::time::sleep(std::time::Duration::from_millis(400 * attempt as u64)).await;
                let (_, latest_rt, _) = read_datanexus_session_arc(db).await;
                if latest_rt.is_empty() || latest_rt == refresh_token {
                    continue;
                }
                match platform_api::refresh(&base, &latest_rt).await {
                    Ok(d) => {
                        log::info!("[会话刷新] 并发轮换兜底重试成功（第 {} 次）", attempt);
                        attempt_data = Some(d);
                        break;
                    }
                    Err(e2) => log::warn!("[会话刷新] 兜底重试仍未成功（第 {} 次）: {}", attempt, e2),
                }
            }
            match attempt_data {
                Some(d) => d,
                None => {
                    return Err(format!("平台会话已失效，请重新登录: {}", first_err));
                }
            }
        }
    };
    let new_token = data.get("token").and_then(|v| v.as_str()).unwrap_or("").to_string();
    if new_token.is_empty() {
        return Err("平台会话刷新失败，请重新登录".to_string());
    }
    // refresh 响应若未携带 refreshToken（服务端未轮换）则保留本地原值，
    // 避免把仍有效的 refreshToken 覆盖为空
    if data.get("refreshToken").and_then(|v| v.as_str()).unwrap_or("").is_empty() {
        if let Some(obj) = data.as_object_mut() {
            obj.insert("refreshToken".to_string(), serde_json::Value::String(refresh_token.clone()));
        }
    }
    let db = db.lock().await;
    let _ = db::set_config(&*db, "datanexus_token", &new_token);
    if let Some(rt) = data.get("refreshToken").and_then(|v| v.as_str()) {
        if !rt.is_empty() {
            let _ = db::set_config(&*db, "datanexus_refresh_token", rt);
        }
    }
    persist_access_expires_at(&*db, &data);
    let _ = db::set_config(&*db, "datanexus_user", &data.to_string());
    Ok((new_token, base))
}

async fn ensure_datanexus_token(
    state: &tauri::State<'_, AppState>,
) -> Result<(String, String), String> {
    ensure_datanexus_token_arc(&state.db).await
}

/// 登录成功后持久化会话（token / refreshToken / user JSON）
fn persist_login_data(
    db: &rusqlite::Connection,
    data: &serde_json::Value,
    token: &str,
    refresh: &str,
) -> Result<(), String> {
    db::set_config(db, "datanexus_token", token)
        .map_err(|e| format!("保存登录态失败: {}", e))?;
    let _ = db::set_config(db, "datanexus_refresh_token", refresh);
    persist_access_expires_at(db, data);
    let _ = db::set_config(db, "datanexus_user", &data.to_string());
    Ok(())
}

/// 商户登录平台后端（Go 平台后端 /api/auth/login）
#[tauri::command]
async fn platform_login(
    username: String,
    password: String,
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let base = read_datanexus_base(&state).await;
    let data = platform_api::login(&base, &username, &password).await?;
    let token = data.get("token").and_then(|v| v.as_str()).unwrap_or("").to_string();
    if token.is_empty() {
        return Err("登录响应缺少 token".to_string());
    }
    let refresh = data.get("refreshToken").and_then(|v| v.as_str()).unwrap_or("").to_string();
    {
        let db = state.db.lock().await;
        persist_login_data(&*db, &data, &token, &refresh)?;
    }
    log::info!("[platform] 商户登录成功 base={}", base);
    // 上报心跳，让 web 前端可识别「该账号已登录过 Windows 客户端」并展示最新客户端版本
    spawn_client_heartbeat(&state);
    Ok(data)
}

/// 上报一次客户端心跳（登录成功后调用，fire-and-forget）。
/// 服务端记录 client_last_seen_at / client_version，供 web 前端识别客户端登录状态。
fn spawn_client_heartbeat(state: &tauri::State<'_, AppState>) {
    let db = state.db.clone();
    tauri::async_runtime::spawn(async move {
        let (token, base) = match crate::ensure_datanexus_token_arc(&db).await {
            Ok(v) => v,
            Err(_) => {
                log::debug!("[心跳] 未登录平台，跳过心跳上报");
                return;
            }
        };
        // 客户端当前版本：以本地持久化的客户端版本配置为准（无则留空）
        let client_version = {
            let c = db.lock().await;
            db::get_config(&*c, "datanexus_client_version")
                .ok()
                .flatten()
                .unwrap_or_default()
        };
        let body = serde_json::json!({ "clientVersion": client_version, "platform": "windows" });
        match crate::platform_api::post_json(&base, &token, "/api/client/heartbeat", body).await {
            Ok(_) => log::debug!("[心跳] 客户端心跳上报成功"),
            Err(e) => log::debug!("[心跳] 上报失败: {}", e),
        }
    });
}

/// 自动登录：读取本地保存的凭据（「记住密码 / 打开程序自动登录」开启时），启动时自动登录
#[tauri::command]
async fn platform_auto_login(state: tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    let base = read_datanexus_base(&state).await;
    let (auto, username, password) = {
        let db = state.db.lock().await;
        let auto = db::get_config(&*db, "auto_login").ok().flatten().unwrap_or_default() == "1";
        let username = db::get_config(&*db, "datanexus_saved_username").ok().flatten().unwrap_or_default();
        let password = db::get_config(&*db, "datanexus_saved_password").ok().flatten().unwrap_or_default();
        (auto, username, password)
    };
    if !auto || username.is_empty() || password.is_empty() {
        return Ok(serde_json::json!({ "attempted": false }));
    }
    let data = platform_api::login(&base, &username, &password)
        .await
        .map_err(|e| format!("自动登录失败: {}", e))?;
    let token = data.get("token").and_then(|v| v.as_str()).unwrap_or("").to_string();
    if token.is_empty() {
        return Err("自动登录响应缺少 token".to_string());
    }
    let refresh = data.get("refreshToken").and_then(|v| v.as_str()).unwrap_or("").to_string();
    {
        let db = state.db.lock().await;
        persist_login_data(&*db, &data, &token, &refresh)?;
    }
    log::info!("[platform] 自动登录成功 base={}", base);
    spawn_client_heartbeat(&state);
    Ok(serde_json::json!({ "attempted": true, "logged_in": true, "data": data }))
}

/// 设置「记住密码 / 打开程序自动登录」（remember=false 时清除已保存的凭据）
#[tauri::command]
async fn platform_set_auto_login(
    remember: bool,
    username: String,
    password: String,
    state: tauri::State<'_, AppState>,
) -> Result<(), String> {
    let db = state.db.lock().await;
    if remember {
        db::set_config(&*db, "auto_login", "1")
            .map_err(|e| format!("保存自动登录设置失败: {}", e))?;
        let _ = db::set_config(&*db, "datanexus_saved_username", &username);
        let _ = db::set_config(&*db, "datanexus_saved_password", &password);
    } else {
        let _ = db::set_config(&*db, "auto_login", "0");
        let _ = db::set_config(&*db, "datanexus_saved_username", "");
        let _ = db::set_config(&*db, "datanexus_saved_password", "");
    }
    log::info!("[platform] 自动登录设置已更新 remember={}", remember);
    Ok(())
}

/// 查询平台会话状态：校验 token（失败自动用 refreshToken 刷新）
#[tauri::command]
async fn platform_session(state: tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    let base = read_datanexus_base(&state).await;
    // 与会话保活任务等刷新路径串行，避免并发 refresh 导致误判登出
    let _guard = session_refresh_lock().lock().await;
    let (token, refresh_token, _user) = read_datanexus_session(&state).await;
    if token.is_empty() {
        return Ok(serde_json::json!({ "logged_in": false, "server_url": base }));
    }

    // 校验 token，失败则尝试刷新；刷新失败时重读本地会话再试一次，
    // 覆盖「另一进程并发轮换导致本次 refreshToken 已被消费」的场景（2026-10-03 修复）
    let mut session = platform_api::me(&base, &token).await;
    if session.is_err() {
        let mut rt = refresh_token.clone();
        if !rt.is_empty() {
            if let Ok(d) = platform_api::refresh(&base, &rt).await {
                session = Ok(d);
            } else {
                for attempt in 1..=2u32 {
                    tokio::time::sleep(std::time::Duration::from_millis(400 * attempt as u64)).await;
                    let (_, latest_rt, _) = read_datanexus_session(&state).await;
                    if latest_rt.is_empty() || latest_rt == rt {
                        continue;
                    }
                    rt = latest_rt;
                    if let Ok(d) = platform_api::refresh(&base, &rt).await {
                        log::info!("[会话刷新] platform_session 并发兜底重试成功（第 {} 次）", attempt);
                        session = Ok(d);
                        break;
                    }
                }
            }
        }
    }

    match session {
        Ok(data) => {
            let new_token = data.get("token").and_then(|v| v.as_str()).unwrap_or("").to_string();
            let new_refresh = data.get("refreshToken").and_then(|v| v.as_str()).unwrap_or("").to_string();
            {
                let db = state.db.lock().await;
                if !new_token.is_empty() {
                    let _ = db::set_config(&*db, "datanexus_token", &new_token);
                }
                if !new_refresh.is_empty() {
                    let _ = db::set_config(&*db, "datanexus_refresh_token", &new_refresh);
                }
                // 刷新成功时同步更新到期时刻（me 响应不含 expiresAt，仅刷新响应含）
                persist_access_expires_at(&*db, &data);
                // 每次校验成功都持久化最新用户信息（me 返回的扁平用户对象），供本地读取
                let _ = db::set_config(&*db, "datanexus_user", &data.to_string());
            }
            // me 接口返回的是扁平用户对象（merchantId / merchantName / displayName / ...），
            // 直接作为 user 返回给前端；兼容未来若返回嵌套 user 子对象的情况
            let user = data
                .get("user")
                .cloned()
                .filter(|v| !v.is_null())
                .unwrap_or_else(|| data.clone());
            Ok(serde_json::json!({
                "logged_in": true,
                "user": user,
                "pageIds": data.get("pageIds").cloned().unwrap_or_else(|| serde_json::json!([])),
                "permissions": data.get("permissions").cloned().unwrap_or_else(|| serde_json::json!([])),
                "server_url": base,
            }))
        }
        Err(e) => {
            // 仅在「服务端明确拒绝」时清理本地登录态；网络/解析等瞬时故障保留登录态，
            // 否则断网或超时一次就会把用户登出（表现为莫名其妙的掉线）
            let transient = e.starts_with("连接平台后端失败") || e.starts_with("解析");
            if transient {
                log::warn!("[platform_session] 校验失败（瞬时故障，保留本地登录态）: {}", e);
            } else {
                let db = state.db.lock().await;
                let _ = db::set_config(&*db, "datanexus_token", "");
                let _ = db::set_config(&*db, "datanexus_refresh_token", "");
                let _ = db::set_config(&*db, "datanexus_access_expires_at", "");
                let _ = db::set_config(&*db, "datanexus_user", "");
            }
            Ok(serde_json::json!({ "logged_in": false, "error": e, "server_url": base }))
        }
    }
}

/// 退出登录（通知平台后端 + 清理本地登录态）
#[tauri::command]
async fn platform_logout(state: tauri::State<'_, AppState>) -> Result<(), String> {
    let base = read_datanexus_base(&state).await;
    let (token, _refresh, _user) = read_datanexus_session(&state).await;
    if !token.is_empty() {
        let _ = platform_api::logout(&base, &token).await;
    }
    let db = state.db.lock().await;
    let _ = db::set_config(&*db, "datanexus_token", "");
    let _ = db::set_config(&*db, "datanexus_refresh_token", "");
    let _ = db::set_config(&*db, "datanexus_access_expires_at", "");
    let _ = db::set_config(&*db, "datanexus_user", "");
    // 退出登录视为「不再自动登录」：同时清除记住的凭据与自动登录标记
    let _ = db::set_config(&*db, "auto_login", "0");
    let _ = db::set_config(&*db, "datanexus_saved_username", "");
    let _ = db::set_config(&*db, "datanexus_saved_password", "");
    Ok(())
}

/// 获取平台后端服务器地址
#[tauri::command]
async fn platform_get_server_url(state: tauri::State<'_, AppState>) -> Result<String, String> {
    Ok(read_datanexus_base(&state).await)
}

/// 设置平台后端服务器地址
#[tauri::command]
async fn platform_set_server_url(url: String, state: tauri::State<'_, AppState>) -> Result<(), String> {
    let url = url.trim().trim_end_matches('/').to_string();
    if !(url.starts_with("http://") || url.starts_with("https://")) {
        return Err("服务器地址必须以 http:// 或 https:// 开头".to_string());
    }
    let db = state.db.lock().await;
    db::set_config(&*db, "datanexus_server_url", &url)
        .map_err(|e| format!("保存服务器地址失败: {}", e))
}

/// 读取本地上传记录
#[tauri::command]
async fn platform_upload_records(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let db = state.db.lock().await;
    let rows = db::list_upload_records(&*db, 100).map_err(|e| format!("读取上传记录失败: {}", e))?;
    Ok(serde_json::json!({ "rows": rows }))
}

/// 获取平台后端版本号（GET /api/health，免鉴权）
#[tauri::command]
async fn platform_backend_version(state: tauri::State<'_, AppState>) -> Result<String, String> {
    let base = read_datanexus_base(&state).await;
    platform_api::backend_version(&base).await
}

/// 检查平台最新客户端版本（GET /api/app/client-version，免鉴权）
/// 返回 { version, downloadUrl, notes }
#[tauri::command]
async fn platform_check_update(state: tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    let base = read_datanexus_base(&state).await;
    platform_api::check_client_update(&base).await
}

/// 校验开发模式密码（POST /api/auth/dev-mode/verify，商户登录态，所有用户通用）。
/// 返回 { ok: bool, message?: string }；ok=false 表示密码错误/为空。
#[tauri::command]
async fn dev_mode_verify(
    password: String,
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token(&state).await?;
    platform_api::verify_dev_mode_password(&base, &token, &password).await
}

/// 用系统默认浏览器打开外部链接（用于跳转客户端下载页）
#[tauri::command]
async fn platform_open_external(url: String) -> Result<(), String> {
    tauri_plugin_opener::open_url(&url, None::<&str>).map_err(|e| format!("打开链接失败: {}", e))
}

/// 更新完成后重启当前应用（tauri-plugin-updater 安装成功后调用，替代 JS 侧 process 插件）
#[tauri::command]
fn app_restart(app_handle: tauri::AppHandle) -> Result<(), String> {
    tauri::process::restart(&app_handle.env());
    Ok(())
}

/// 在线热更新：流式下载 NSIS 安装包 → 静默安装 → 安装完成后自动启动新版本（2026-08-23）
///
/// 流程：
/// 1. 从 download_url 流式下载安装包到 %TEMP%\datanexus-update\，
///    通过 `update_progress` 事件广播 {downloaded, total, percent, stage} 进度；
/// 2. 下载完成后广播 stage=installing，并用 detached cmd 执行
///    `start /wait <setup> /S && start <当前exe>` —— 等待静默安装器退出后自动拉起新版本；
/// 3. 短暂停留后退出当前进程（释放 exe 占用，让安装器完成覆盖）。
#[tauri::command]
async fn platform_start_update(
    app_handle: tauri::AppHandle,
    download_url: String,
) -> Result<serde_json::Value, String> {
    use futures::StreamExt;
    use tokio::io::AsyncWriteExt;

    let update_dir = std::env::temp_dir().join("datanexus-update");
    std::fs::create_dir_all(&update_dir).map_err(|e| format!("创建更新目录失败: {}", e))?;
    let setup_path = update_dir.join("datanexus-client-setup.exe");

    // 下载安装包（大文件，放宽超时）
    let client = reqwest::Client::builder()
        .timeout(std::time::Duration::from_secs(1800))
        .build()
        .map_err(|e| format!("构建下载客户端失败: {}", e))?;
    let resp = client
        .get(&download_url)
        .send()
        .await
        .map_err(|e| format!("连接下载地址失败: {}", e))?;
    let status = resp.status();
    if !status.is_success() {
        return Err(format!("下载失败 HTTP {}", status));
    }
    let total = resp.content_length().unwrap_or(0);

    let mut stream = resp.bytes_stream();
    let mut file = tokio::fs::File::create(&setup_path)
        .await
        .map_err(|e| format!("创建安装包文件失败: {}", e))?;
    let mut downloaded: u64 = 0;
    while let Some(chunk) = stream.next().await {
        let chunk = chunk.map_err(|e| format!("下载数据失败: {}", e))?;
        file.write_all(&chunk)
            .await
            .map_err(|e| format!("写入安装包失败: {}", e))?;
        downloaded += chunk.len() as u64;
        let percent = if total > 0 {
            ((downloaded as f64 / total as f64) * 100.0).min(99.0) as u32
        } else {
            0
        };
        let _ = app_handle.emit(
            "update_progress",
            serde_json::json!({
                "downloaded": downloaded,
                "total": total,
                "percent": percent,
                "stage": "downloading",
            }),
        );
    }
    file.flush().await.map_err(|e| format!("写入安装包失败: {}", e))?;
    drop(file);

    // 校验下载完整性
    if total > 0 && downloaded != total {
        return Err(format!("下载不完整：{}/{} 字节", downloaded, total));
    }
    let size = std::fs::metadata(&setup_path).map(|m| m.len()).unwrap_or(0);
    if size == 0 {
        return Err("下载文件为空".to_string());
    }

    // 下载完成 → 进入安装阶段（前端据此显示「正在安装并重启」）
    let _ = app_handle.emit(
        "update_progress",
        serde_json::json!({
            "downloaded": size,
            "total": total.max(size),
            "percent": 100,
            "stage": "installing",
        }),
    );

    let current_exe = std::env::current_exe().map_err(|e| format!("获取当前程序路径失败: {}", e))?;

    #[cfg(windows)]
    {
        // detached cmd 等待静默安装器退出后自动启动新版本：
        //   start "" /wait "setup.exe" /S && start "" "app.exe"
        let cmd_line = format!(
            "start \"\" /wait \"{}\" /S && start \"\" \"{}\"",
            setup_path.display(),
            current_exe.display()
        );
        std::process::Command::new("cmd.exe")
            .arg("/S")
            .arg("/C")
            .arg(&cmd_line)
            .creation_flags(CREATE_NO_WINDOW)
            .spawn()
            .map_err(|e| format!("启动安装程序失败: {}", e))?;
    }
    #[cfg(not(windows))]
    {
        std::process::Command::new(&setup_path)
            .arg("/S")
            .spawn()
            .map_err(|e| format!("启动安装程序失败: {}", e))?;
    }

    // 稍作停留确保安装器已启动，随后退出当前进程（释放 exe 占用，供安装器覆盖）
    tokio::time::sleep(std::time::Duration::from_millis(2000)).await;
    std::process::exit(0);
}


/// 上传本次采集数据到平台后端（经营日报 / 广告 / 运营数据 / 成本）
#[tauri::command]
async fn platform_upload(
    state: tauri::State<'_, AppState>,
    app_handle: tauri::AppHandle,
) -> Result<serde_json::Value, String> {
    let base = read_datanexus_base(&state).await;
    let (token, _refresh, user) = read_datanexus_session(&state).await;
    if token.is_empty() {
        return Err("未登录平台，请先登录".to_string());
    }

    // 店铺 ID：优先登录用户的 primaryShopId，其次本地 shop_info.shop_id
    let mut shop_id: String = user
        .as_ref()
        .and_then(|u| u.get("user").and_then(|x| x.get("primaryShopId")))
        .and_then(|v| v.as_str())
        .map(|s| s.to_string())
        .unwrap_or_default();
    if shop_id.is_empty() {
        let db = state.db.lock().await;
        if let Ok(Some(info)) = db::get_shop_info(&*db) {
            if let Some(sid) = info.get("shop_id").and_then(|v| v.as_str()) {
                if !sid.is_empty() {
                    shop_id = sid.to_string();
                }
            }
        }
    }

    let (daily, products) = {
        let db = state.db.lock().await;
        let daily = db::get_daily_data(&*db, 90).map_err(|e| format!("读取每日经营数据失败: {}", e))?;
        let products = db::get_all_products(&*db).map_err(|e| format!("读取商品数据失败: {}", e))?;
        (daily, products)
    };
    if daily.is_empty() && products.is_empty() {
        return Err("本地暂无采集数据，请先执行采集".to_string());
    }

    let emit = |step: &str, msg: &str| {
        let _ = app_handle.emit("upload_progress", serde_json::json!({ "step": step, "message": msg }));
    };
    let record = |db_conn: &rusqlite::Connection, kind: &str, file_name: &str, status: &str, message: &str| {
        let _ = db::save_upload_record(db_conn, kind, file_name, status, message);
    };

    let ts = chrono::Local::now().format("%Y%m%d_%H%M%S").to_string();
    let mut result = serde_json::Map::new();

    // 1. 经营日报 → /api/analysis/report/upload
    if !daily.is_empty() {
        emit("report", "正在生成经营日报并上传...");
        let fname = format!("经营日报_{}.xlsx", ts);
        let xlsx = platform_api::build_report_excel(&daily)?;
        let mut fields = vec![("title", "京策云图客户端采集经营日报".to_string())];
        if !shop_id.is_empty() {
            fields.push(("shopId", shop_id.clone()));
        }
        let r = platform_api::upload_multipart(&base, &token, "/api/analysis/report/upload", "file", &fname, xlsx, &fields).await;
        let db = state.db.lock().await;
        match r {
            Ok(v) => {
                record(&*db, "report", &fname, "ok", &v.to_string());
                result.insert("report".to_string(), serde_json::json!({ "ok": true, "message": "经营日报上传成功", "detail": v }));
            }
            Err(e) => {
                record(&*db, "report", &fname, "error", &e);
                result.insert("report".to_string(), serde_json::json!({ "ok": false, "message": e }));
            }
        }
    } else {
        result.insert("report".to_string(), serde_json::json!({ "ok": false, "message": "无每日经营数据，跳过" }));
    }

    // 2. 广告数据 → /api/analysis/ad/upload
    if !daily.is_empty() {
        emit("ad", "正在生成广告数据并上传...");
        let fname = format!("广告数据_{}.xlsx", ts);
        let xlsx = platform_api::build_ad_excel(&daily)?;
        let mut fields = vec![("title", "京策云图客户端采集广告数据".to_string())];
        if !shop_id.is_empty() {
            fields.push(("shopId", shop_id.clone()));
        }
        let r = platform_api::upload_multipart(&base, &token, "/api/analysis/ad/upload", "file", &fname, xlsx, &fields).await;
        let db = state.db.lock().await;
        match r {
            Ok(v) => {
                record(&*db, "ad", &fname, "ok", &v.to_string());
                result.insert("ad".to_string(), serde_json::json!({ "ok": true, "message": "广告数据上传成功", "detail": v }));
            }
            Err(e) => {
                record(&*db, "ad", &fname, "error", &e);
                result.insert("ad".to_string(), serde_json::json!({ "ok": false, "message": e }));
            }
        }
    } else {
        result.insert("ad".to_string(), serde_json::json!({ "ok": false, "message": "无每日经营数据，跳过" }));
    }

    // 3. 运营数据 → POST /api/operation-data/facts
    if !daily.is_empty() {
        emit("operation", "正在上传运营数据...");
        let mut rows_txn: Vec<serde_json::Value> = Vec::new();
        let mut rows_traffic: Vec<serde_json::Value> = Vec::new();
        for d in &daily {
            let date = d.get("date").and_then(|v| v.as_str()).unwrap_or("").to_string();
            if date.is_empty() {
                continue;
            }
            let s = |k: &str| d.get(k).and_then(|v| v.as_str()).unwrap_or("").to_string();
            rows_txn.push(serde_json::json!({
                "日期": date,
                "成交金额": s("sales_amount"),
                "订单量": s("order_count"),
                "客户数": s("customer_count"),
                "商品件数": s("item_sold_count"),
            }));
            rows_traffic.push(serde_json::json!({
                "日期": date,
                "访客数": s("visitor_count"),
                "浏览量": s("page_view_count"),
            }));
        }
        let items = serde_json::json!([
            {
                "fileName": format!("交易日报_{}.csv", ts),
                "dataType": "transaction_daily",
                "headers": ["日期", "成交金额", "订单量", "客户数", "商品件数"],
                "rows": rows_txn,
            },
            {
                "fileName": format!("流量数据_{}.csv", ts),
                "dataType": "traffic_core_daily",
                "headers": ["日期", "访客数", "浏览量"],
                "rows": rows_traffic,
            },
        ]);
        let body = serde_json::json!({ "shopId": shop_id.clone(), "items": items });
        let r = platform_api::post_json(&base, &token, "/api/operation-data/facts", body).await;
        let db = state.db.lock().await;
        match r {
            Ok(v) => {
                record(&*db, "operation", &format!("运营数据_{}.json", ts), "ok", &v.to_string());
                result.insert("operation".to_string(), serde_json::json!({ "ok": true, "message": "运营数据上传成功", "detail": v }));
            }
            Err(e) => {
                record(&*db, "operation", &format!("运营数据_{}.json", ts), "error", &e);
                result.insert("operation".to_string(), serde_json::json!({ "ok": false, "message": e }));
            }
        }
    } else {
        result.insert("operation".to_string(), serde_json::json!({ "ok": false, "message": "无每日经营数据，跳过" }));
    }

    // 4. 成本数据 → POST /api/costs/upload-json
    if !daily.is_empty() {
        emit("costs", "正在上传成本数据...");
        let mut cost_rows: Vec<serde_json::Value> = Vec::new();
        for d in &daily {
            let date = d.get("date").and_then(|v| v.as_str()).unwrap_or("").to_string();
            if date.is_empty() {
                continue;
            }
            let cost = d.get("ad_cost").and_then(|v| v.as_str()).unwrap_or("").to_string();
            cost_rows.push(serde_json::json!({ "日期": date, "花费": cost }));
        }
        let body = serde_json::json!({
            "fileName": format!("广告成本_{}.json", ts),
            "headers": ["日期", "花费"],
            "rows": cost_rows,
        });
        let r = platform_api::post_json(&base, &token, "/api/costs/upload-json", body).await;
        let db = state.db.lock().await;
        match r {
            Ok(v) => {
                record(&*db, "costs", &format!("广告成本_{}.json", ts), "ok", &v.to_string());
                result.insert("costs".to_string(), serde_json::json!({ "ok": true, "message": "成本数据上传成功", "detail": v }));
            }
            Err(e) => {
                record(&*db, "costs", &format!("广告成本_{}.json", ts), "error", &e);
                result.insert("costs".to_string(), serde_json::json!({ "ok": false, "message": e }));
            }
        }
    } else {
        result.insert("costs".to_string(), serde_json::json!({ "ok": false, "message": "无每日经营数据，跳过" }));
    }

    emit("done", "上传完成");
    Ok(serde_json::Value::Object(result))
}

/// 将本地每日数据整包原样上传到平台（/api/operation-data/daily-raw，按日 UPSERT）
async fn upload_daily_raw_helper(
    base: &str,
    token: &str,
    shop_id: &str,
    db_arc: &Arc<TokioMutex<rusqlite::Connection>>,
    app: &tauri::AppHandle,
) -> Result<serde_json::Value, String> {
    let daily = {
        let db = db_arc.lock().await;
        db::get_daily_data_raw(&*db, 90).map_err(|e| format!("读取每日数据失败: {}", e))?
    };
    let mut uploaded = 0usize;
    let mut results: Vec<serde_json::Value> = Vec::new();
    for d in &daily {
        let date = d.get("date").and_then(|v| v.as_str()).unwrap_or("").to_string();
        let raw = d.get("raw_json").and_then(|v| v.as_str()).unwrap_or("");
        if date.is_empty() || raw.trim().is_empty() || raw.trim() == "null" {
            continue;
        }
        let raw_value: serde_json::Value = match serde_json::from_str(raw) {
            Ok(v) => v,
            Err(_) => serde_json::json!({ "raw": raw }),
        };
        let _ = app.emit("upload_progress", serde_json::json!({
            "step": "daily_raw", "message": format!("正在上传 {} 的原始数据...", date)
        }));
        let body = serde_json::json!({
            "date": date,
            "sourceType": "daily",
            "rawData": raw_value,
            "sourceRef": "desktop-scheduled-collect",
            "shopId": shop_id,
        });
        match platform_api::post_json(base, token, "/api/operation-data/daily-raw", body).await {
            Ok(v) => {
                uploaded += 1;
                results.push(serde_json::json!({ "date": date, "ok": true, "detail": v }));
                let db = db_arc.lock().await;
                let _ = db::save_upload_record(&*db, "daily_raw", &format!("daily_{}.json", date), "ok", &v.to_string());
            }
            Err(e) => {
                results.push(serde_json::json!({ "date": date, "ok": false, "message": e }));
                let db = db_arc.lock().await;
                let _ = db::save_upload_record(&*db, "daily_raw", &format!("daily_{}.json", date), "error", &e);
            }
        }
    }
    let _ = app.emit("upload_progress", serde_json::json!({ "step": "done", "message": "原始数据上传完成" }));
    Ok(serde_json::json!({ "uploaded": uploaded, "results": results }))
}

/// 一键上传本地每日数据整包到平台（按日 UPSERT，最后一次为准）
#[tauri::command]
async fn platform_upload_daily_raw(
    state: tauri::State<'_, AppState>,
    app_handle: tauri::AppHandle,
) -> Result<serde_json::Value, String> {
    let base = read_datanexus_base(&state).await;
    let (token, _refresh, user) = read_datanexus_session(&state).await;
    if token.is_empty() {
        return Err("未登录平台，请先登录".to_string());
    }
    let mut shop_id: String = user
        .as_ref()
        .and_then(|u| u.get("user").and_then(|x| x.get("primaryShopId")))
        .and_then(|v| v.as_str())
        .map(|s| s.to_string())
        .unwrap_or_default();
    if shop_id.is_empty() {
        let db = state.db.lock().await;
        if let Ok(Some(info)) = db::get_shop_info(&*db) {
            if let Some(sid) = info.get("shop_id").and_then(|v| v.as_str()) {
                if !sid.is_empty() {
                    shop_id = sid.to_string();
                }
            }
        }
    }
    let db_arc = state.db.clone();
    upload_daily_raw_helper(&base, &token, &shop_id, &db_arc, &app_handle).await
}

/// 解析下载的 Excel（xlsx/xls）为通用「表头+行」JSON。
/// 取第一个有数据的 Sheet，第一行非空行为表头，之后每行转为 {表头: 单元格值} 对象。
/// 返回 (headers, rows, totalRowCount)，行数封顶 max_rows（客户端 200，与后端一致）。
fn parse_excel_to_json(
    path: &std::path::Path,
    max_rows: usize,
) -> Result<(Vec<String>, Vec<serde_json::Value>, usize), String> {
    use calamine::{open_workbook_auto, Reader, Data};

    let mut workbook = open_workbook_auto(path)
        .map_err(|e| format!("打开 Excel 失败: {}", e))?;
    let sheet_names = workbook.sheet_names().to_vec();
    if sheet_names.is_empty() {
        return Err("Excel 中没有工作表".to_string());
    }

    let cell_to_value = |c: &Data| -> serde_json::Value {
        match c {
            Data::Empty => serde_json::Value::Null,
            Data::String(s) => serde_json::Value::String(s.clone()),
            Data::Float(f) => serde_json::json!(f),
            Data::Int(i) => serde_json::json!(i),
            Data::Bool(b) => serde_json::json!(b),
            _ => serde_json::Value::String(format!("{}", c)),
        }
    };

    for sheet in &sheet_names {
        let range = match workbook.worksheet_range(sheet) {
            Ok(r) => r,
            Err(_) => continue,
        };
        let grid: Vec<Vec<serde_json::Value>> = range
            .rows()
            .map(|r| r.iter().map(&cell_to_value).collect())
            .collect();
        if grid.is_empty() {
            continue;
        }
        // 找第一行非空表头
        let header_idx = match grid.iter().position(|r| r.iter().any(|v| !v.is_null())) {
            Some(i) => i,
            None => continue,
        };
        let header_cells = &grid[header_idx];

        // 表头：空列补「列N」，重复表头加序号后缀避免对象键冲突
        let mut seen: std::collections::HashMap<String, usize> = std::collections::HashMap::new();
        let headers: Vec<String> = header_cells
            .iter()
            .enumerate()
            .map(|(ci, v)| {
                let base = v
                    .as_str()
                    .map(|s| s.trim().to_string())
                    .filter(|s| !s.is_empty())
                    .unwrap_or_else(|| format!("列{}", ci + 1));
                let cnt = seen.entry(base.clone()).or_insert(0);
                *cnt += 1;
                if *cnt > 1 {
                    format!("{}_{}", base, *cnt)
                } else {
                    base
                }
            })
            .collect();

        // 数据行：表头之后、非空行 → {表头: 值}
        let data_rows = &grid[header_idx + 1..];
        let total_rows = data_rows.len();
        let mut out_rows: Vec<serde_json::Value> = Vec::new();
        for r in data_rows {
            if out_rows.len() >= max_rows {
                break;
            }
            if r.iter().all(|v| v.is_null()) {
                continue;
            }
            let mut obj = serde_json::Map::new();
            for (ci, cell) in r.iter().enumerate() {
                if ci < headers.len() {
                    obj.insert(headers[ci].clone(), cell.clone());
                }
            }
            out_rows.push(serde_json::Value::Object(obj));
        }
        if out_rows.is_empty() {
            continue;
        }
        return Ok((headers, out_rows, total_rows));
    }
    Err("Excel 中没有可解析的数据行".to_string())
}

/// 在本地下载目录（app_data_dir/temp_sz_download）中查找最新的 Excel 文件（xlsx/xls）。
fn find_newest_downloaded_excel(app_handle: &tauri::AppHandle) -> Result<std::path::PathBuf, String> {
    let download_dir = app_handle
        .path()
        .app_data_dir()
        .map_err(|e| format!("无法获取 app_data_dir: {}", e))?
        .join("temp_sz_download");
    if !download_dir.exists() {
        return Err("未找到下载目录，请先在「自动化下载」中下载 Excel".to_string());
    }
    let mut newest: Option<(std::path::PathBuf, std::time::SystemTime)> = None;
    let entries = std::fs::read_dir(&download_dir).map_err(|e| format!("读取下载目录失败: {}", e))?;
    for entry in entries.flatten() {
        let path = entry.path();
        if !path.is_file() {
            continue;
        }
        let ext = path.extension().and_then(|e| e.to_str()).unwrap_or("").to_lowercase();
        if ext != "xlsx" && ext != "xls" {
            continue;
        }
        // 排除仍在下载中的临时文件
        if path.with_extension("crdownload").exists() {
            continue;
        }
        if let Ok(meta) = std::fs::metadata(&path) {
            if meta.len() == 0 {
                continue;
            }
            let mtime = meta.modified().unwrap_or(std::time::SystemTime::UNIX_EPOCH);
            if newest.as_ref().map(|(_, t)| mtime > *t).unwrap_or(true) {
                newest = Some((path, mtime));
            }
        }
    }
    newest
        .map(|(p, _)| p)
        .ok_or_else(|| "下载目录中没有 Excel 文件，请先执行自动化下载".to_string())
}

/// 解析最新下载的 Excel 为 JSON 并上传平台，由平台 DeepSeek 汇总总结后存为本日数据。
/// 链路：本地下载 Excel → calamine 解析为「表头+行」JSON → POST /api/operation-data/excel-summary
/// → 后台异步 AI 汇总 → 轮询 status → 返回汇总结果。
#[tauri::command]
async fn platform_excel_summary_upload(
    state: tauri::State<'_, AppState>,
    app_handle: tauri::AppHandle,
) -> Result<serde_json::Value, String> {
    let base = read_datanexus_base(&state).await;
    let (token, _refresh, user) = read_datanexus_session(&state).await;
    if token.is_empty() {
        return Err("未登录平台，请先登录".to_string());
    }
    let mut shop_id: String = user
        .as_ref()
        .and_then(|u| u.get("user").and_then(|x| x.get("primaryShopId")))
        .and_then(|v| v.as_str())
        .map(|s| s.to_string())
        .unwrap_or_default();
    if shop_id.is_empty() {
        let db = state.db.lock().await;
        if let Ok(Some(info)) = db::get_shop_info(&*db) {
            if let Some(sid) = info.get("shop_id").and_then(|v| v.as_str()) {
                if !sid.is_empty() {
                    shop_id = sid.to_string();
                }
            }
        }
    }

    // 1. 定位最新下载的 Excel
    let file_path = find_newest_downloaded_excel(&app_handle)?;
    let file_name = file_path
        .file_name()
        .map(|s| s.to_string_lossy().to_string())
        .unwrap_or_default();
    let _ = app_handle.emit("upload_progress", serde_json::json!({
        "step": "parse", "message": format!("正在解析 Excel：{}", file_name)
    }));

    // 2. 解析为「表头+行」JSON
    let (headers, rows, total_row_count) = parse_excel_to_json(&file_path, 200)?;
    let truncated = total_row_count > rows.len();
    let _ = app_handle.emit("upload_progress", serde_json::json!({
        "step": "parsed",
        "message": format!("解析完成：{} 列表头，{} 行数据{}", headers.len(), total_row_count,
            if truncated { "（超过上限已截断）" } else { "" })
    }));

    // 3. 上传平台，触发 AI 汇总
    let body = serde_json::json!({
        "date": "",
        "sourceType": "excel_analysis",
        "fileName": file_name,
        "headers": headers,
        "rows": rows,
        "truncated": truncated,
        "totalRowCount": total_row_count,
        "shopId": shop_id,
        "sourceRef": format!("desktop-excel-summary:{}", file_name),
    });
    let _ = app_handle.emit("upload_progress", serde_json::json!({
        "step": "upload", "message": "正在上传到平台并触发 AI 汇总..."
    }));
    let created = platform_api::post_json(&base, &token, "/api/operation-data/excel-summary", body).await?;
    let task_id = created.get("taskId").and_then(|v| v.as_str()).unwrap_or("").to_string();
    if task_id.is_empty() {
        return Err("平台未返回任务 ID".to_string());
    }
    let _ = app_handle.emit("upload_progress", serde_json::json!({
        "step": "summarizing", "message": "平台正在用 DeepSeek 汇总总结，请稍候..."
    }));

    // 4. 轮询汇总任务状态（最多 180 秒）
    let status_path = format!("/api/operation-data/excel-summary/status?taskId={}", task_id);
    let max_wait = std::time::Duration::from_secs(180);
    let start = std::time::Instant::now();
    loop {
        if start.elapsed() >= max_wait {
            return Err("AI 汇总等待超时，请稍后在平台查看结果".to_string());
        }
        tokio::time::sleep(tokio::time::Duration::from_secs(2)).await;
        let status = platform_api::get_json(&base, &token, &status_path).await?;
        let st = status.get("status").and_then(|v| v.as_str()).unwrap_or("").to_string();
        match st.as_str() {
            "completed" => {
                let result = status.get("result").cloned().unwrap_or_else(|| serde_json::json!({}));
                let summary = result.get("summary").and_then(|v| v.as_str()).unwrap_or("").to_string();
                let _ = app_handle.emit("upload_progress", serde_json::json!({
                    "step": "done", "message": "AI 汇总完成，结果已存为本日数据"
                }));
                return Ok(serde_json::json!({
                    "ok": true,
                    "taskId": task_id,
                    "fileName": file_name,
                    "summary": summary,
                    "result": result,
                }));
            }
            "failed" => {
                let err = status.get("error").and_then(|v| v.as_str()).unwrap_or("AI 汇总失败").to_string();
                return Err(err);
            }
            _ => { /* running，继续轮询 */ }
        }
    }
}

/// 平台采集排期（2026-11-06）：开始时刻（当日分钟数）+ 展示用 HH:MM。
struct CollectSchedule {
    start_min: u32,
    time: String,
}

/// 读取平台采集排期（2026-11-04）：GET /api/collect-schedule。
/// 时刻由平台按用户配置（管理后台「自动采集时间」）；读取失败由调用方兜底 10:00。
/// ⚠️ 平台的 allowed（每日采集次数）**不参与**客户端判定：定时采集到点即采，
/// 不受当日手动采集影响（2026-11-06）。
async fn fetch_collect_schedule(base: &str, token: &str) -> Result<CollectSchedule, String> {
    let data = platform_api::get_json(base, token, "/api/collect-schedule")
        .await
        .map_err(|e| format!("查询平台采集排期失败: {}", e))?;
    let hour = data.get("hour").and_then(|v| v.as_u64()).unwrap_or(10).min(23) as u32;
    let minute = data.get("minute").and_then(|v| v.as_u64()).unwrap_or(0).min(59) as u32;
    let time = data
        .get("time")
        .and_then(|v| v.as_str())
        .map(|s| s.trim().to_string())
        .filter(|s| !s.is_empty())
        .unwrap_or_else(|| format!("{:02}:{:02}", hour, minute));
    Ok(CollectSchedule {
        start_min: hour * 60 + minute,
        time,
    })
}

/// 平台侧「用户后台设置的店铺绑定信息」（2026-11-05）。
/// 优先取 /api/auth/me 的最新值（用户在用户后台改过名称/绑定后立即生效），
/// 网络异常时回退本地持久化的登录用户信息；取不到返回空值。
struct PlatformShopBinding {
    shop_name: String,
    jd_shop_id: String,
}

async fn platform_shop_binding(state: &tauri::State<'_, AppState>) -> PlatformShopBinding {
    if let Ok((token, base)) = ensure_datanexus_token_arc(&state.db).await {
        if let Ok(me) = platform_api::me(&base, &token).await {
            let name = me
                .get("primaryShopName")
                .and_then(|v| v.as_str())
                .unwrap_or("")
                .trim()
                .to_string();
            let jd_shop_id = me
                .get("jdShopId")
                .and_then(|v| v.as_str())
                .unwrap_or("")
                .trim()
                .to_string();
            if !name.is_empty() || !jd_shop_id.is_empty() {
                return PlatformShopBinding {
                    shop_name: name,
                    jd_shop_id,
                };
            }
        }
    }
    let (_, _, user) = read_datanexus_session(state).await;
    let name = user
        .as_ref()
        .and_then(|u| {
            u.get("user")
                .and_then(|x| x.get("primaryShopName"))
                .or_else(|| u.get("primaryShopName"))
        })
        .and_then(|v| v.as_str())
        .unwrap_or("")
        .trim()
        .to_string();
    let jd_shop_id = user
        .as_ref()
        .and_then(|u| {
            u.get("user")
                .and_then(|x| x.get("jdShopId"))
                .or_else(|| u.get("jdShopId"))
        })
        .and_then(|v| v.as_str())
        .unwrap_or("")
        .trim()
        .to_string();
    PlatformShopBinding {
        shop_name: name,
        jd_shop_id,
    }
}

/// 纯数字京东店铺ID（用于判断绑定值是否可与实采店铺ID比对）。
fn is_numeric_shop_id(s: &str) -> bool {
    !s.is_empty() && s.chars().all(|c| c.is_ascii_digit())
}

/// 采集前店铺身份校验（2026-11-05）：京东必须已登录且能取到店铺名称与店铺ID，
/// 并且店铺名称与平台「用户后台设置的店铺名称」完全一致；
/// 平台绑定有京东数字店铺ID时，采集浏览器当前店铺ID（shopId / merchantId）必须与之一致。
/// 手动采集与定时自动采集都经过同一入口，自动采集不再有旁路。
async fn verify_jd_shop_binding(state: &tauri::State<'_, AppState>) -> Result<(), String> {
    // refresh=1：身份字段缺失时由 sidecar 主动唤醒浏览器补提取（可能拉起浏览器，放宽超时）
    let st = state
        .sidecar
        .request_with_timeout("GET", "/jd/status?refresh=1", None, 180)
        .await
        .map_err(|e| format!("读取京东登录状态失败: {}", e))?;
    let login_state = st.get("loginState").and_then(|v| v.as_str()).unwrap_or("");
    let shop_name = st.get("shopName").and_then(|v| v.as_str()).unwrap_or("").trim().to_string();
    let shop_id = st.get("shopId").and_then(|v| v.as_str()).unwrap_or("").trim().to_string();
    let merchant_id = st.get("merchantId").and_then(|v| v.as_str()).unwrap_or("").trim().to_string();
    let logged_in = login_state == "logged_in"
        || !shop_name.is_empty()
        || !shop_id.is_empty()
        || !merchant_id.is_empty();
    if !logged_in {
        return Err("NOT_LOGGED_IN:京东商家后台未登录，请先扫码登录后再采集".to_string());
    }
    // 店铺ID口径：京麦「商家ID」优先（POP/供应商均只有一个唯一值），商智「店铺ID」兜底。
    // 部分账号商智基本资料页不渲染店铺ID（实测只取到商家ID），不能因此判为「未取到店铺ID」。
    let effective_id = if !merchant_id.is_empty() { &merchant_id } else { &shop_id };
    if shop_name.is_empty() || effective_id.is_empty() {
        return Err(format!(
            "未能获取京东店铺名称或店铺ID（店铺名称：{}，店铺ID/商家ID：{}），已停止采集",
            if shop_name.is_empty() { "空" } else { &shop_name },
            if effective_id.is_empty() { "空" } else { effective_id }
        ));
    }
    let binding = platform_shop_binding(state).await;
    if binding.shop_name.is_empty() {
        return Err("平台未设置店铺名称：请先在用户后台「设置 → 账户信息 → 店铺名称」填写与京东一致的店铺名称后再采集".to_string());
    }
    if shop_name != binding.shop_name {
        return Err(format!(
            "店铺名称不一致：京东当前登录店铺为「{}」，平台设置为「{}」，已停止采集",
            shop_name, binding.shop_name
        ));
    }
    // 绑定店铺有京东数字ID时强校验采集浏览器实际店铺身份，避免「名称相同但换店采集」
    if is_numeric_shop_id(&binding.jd_shop_id) {
        let active_match = (!shop_id.is_empty() && shop_id == binding.jd_shop_id)
            || (!merchant_id.is_empty() && merchant_id == binding.jd_shop_id);
        if !active_match {
            return Err(format!(
                "店铺身份不一致：采集浏览器当前店铺为「{}」（店铺ID：{}，商家ID：{}），平台绑定店铺ID为「{}」，已终止采集。请确认采集浏览器登录的是已绑定店铺，或联系客服核对绑定。",
                shop_name, shop_id, if merchant_id.is_empty() { "-" } else { &merchant_id }, binding.jd_shop_id
            ));
        }
    }
    Ok(())
}

/// 查询当前商户套餐状态（GET /api/plans/current）。
/// 采集前先校验：未设置套餐 / 已到期时直接给出可读提示，避免跑完整个采集后才在 AI 分析阶段报错。
async fn fetch_plan_status(state: &tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token_arc(&state.db).await?;
    let data = platform_api::get_json(&base, &token, "/api/plans/current")
        .await
        .map_err(|e| format!("查询套餐状态失败: {}", e))?;
    let plan = data.get("plan").cloned().unwrap_or(serde_json::Value::Null);
    let latest = data.get("latestPlan").cloned().unwrap_or(serde_json::Value::Null);
    let active = !plan.is_null();
    let message = if active {
        String::new()
    } else if latest.is_null() {
        "当前账号未设置套餐，请联系客服开通后再采集".to_string()
    } else {
        let expired = latest
            .get("expiredAt")
            .and_then(|v| v.as_str())
            .unwrap_or("")
            .trim()
            .to_string();
        if expired.is_empty() {
            "您的套餐已到期，请联系客服续费后再采集".to_string()
        } else {
            format!("您的套餐已于 {} 到期，请联系客服续费后再采集", expired)
        }
    };
    Ok(serde_json::json!({
        "active": active,
        "message": message,
        "plan": plan,
        "latestPlan": latest,
    }))
}

/// 查询套餐状态（前端采集入口先调用；未设置/已到期直接提示用户联系客服）。
#[tauri::command]
async fn platform_plan_status(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    fetch_plan_status(&state).await
}

/// 查询定时自动采集状态（前端据此禁用「一键采集」按钮并展示提示）。
#[tauri::command]
async fn platform_auto_collect_state(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    Ok(state.auto_collect_state.lock().await.clone())
}

/// 前端完成一次「自动采集」后回报结果（成功/失败/取消），调度器据此决定成功日期或退避。
#[tauri::command]
async fn platform_auto_collect_report(
    ok: bool,
    message: Option<String>,
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let mut s = state.auto_collect_state.lock().await;
    let target = s.get("targetDate").and_then(|v| v.as_str()).unwrap_or("").to_string();
    s["running"] = serde_json::json!(false);
    s["pending"] = serde_json::json!(false);
    s["lastOk"] = serde_json::json!(ok);
    s["message"] = serde_json::json!(message.clone().unwrap_or_default());
    drop(s);
    if ok && !target.is_empty() {
        let db = state.db.lock().await;
        let _ = db::set_config(&*db, "auto_collect_last_success_date", &target);
    }
    log::info!(
        "[定时获取] 前端回报结果 ok={} target={} msg={}",
        ok,
        target,
        message.unwrap_or_default()
    );
    Ok(serde_json::json!({ "ok": true }))
}

/// 读取定时获取数据配置（默认开启；仅 enabled 一个开关）
#[tauri::command]
async fn platform_get_collect_schedule(state: tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    let db = state.db.lock().await;
    let raw = db::get_config(&*db, "collect_schedule").ok().flatten().unwrap_or_default();
    match serde_json::from_str::<serde_json::Value>(&raw) {
        Ok(v) if v.get("enabled").is_some() => Ok(v),
        _ => Ok(serde_json::json!({ "enabled": true })),
    }
}

/// 保存定时获取配置 { enabled: bool }
#[tauri::command]
async fn platform_set_collect_schedule(schedule: serde_json::Value, state: tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    let s = schedule.to_string();
    let db = state.db.lock().await;
    db::set_config(&*db, "collect_schedule", &s).map_err(|e| format!("保存配置失败: {}", e))?;
    Ok(schedule)
}

/// 定时采集排期信息（2026-11-06）：供发布版 UI 展示「自动采集时间」。
/// 时间取平台 `/api/collect-schedule`（管理后台按用户配置），读取失败兜底 10:00。
#[tauri::command]
async fn platform_collect_schedule_info(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let enabled = {
        let db = state.db.lock().await;
        let raw = db::get_config(&*db, "collect_schedule").ok().flatten().unwrap_or_default();
        serde_json::from_str::<serde_json::Value>(&raw)
            .ok()
            .and_then(|v| v.get("enabled").and_then(|x| x.as_bool()))
            .unwrap_or(true)
    };
    let mut time = "10:00".to_string();
    let mut fallback = true;
    if let Ok((token, base)) = ensure_datanexus_token_arc(&state.db).await {
        if let Ok(s) = fetch_collect_schedule(&base, &token).await {
            time = s.time;
            fallback = false;
        }
    }
    Ok(serde_json::json!({
        "enabled": enabled,
        "time": time,
        "fallback": fallback,
    }))
}

/// 定时自动采集前的客户端内确认（2026-11-01）：
/// 向前端发 `collect-schedule-prompt` 事件并显示主窗口，等待 `seconds` 秒倒计时。
/// 返回 true=开始采集（用户点了「立即采集」或倒计时结束未取消）；false=用户取消本轮。
async fn prompt_auto_collect(app: &tauri::AppHandle, seconds: u64) -> bool {
    let (tx, rx) = tokio::sync::oneshot::channel::<bool>();
    {
        let st = app.state::<AppState>();
        let mut gate = st.auto_collect_gate.lock().await;
        *gate = Some(tx);
    }
    let _ = app.emit(
        "collect-schedule-prompt",
        serde_json::json!({ "seconds": seconds }),
    );
    if let Some(win) = app.get_webview_window("main") {
        let _ = win.show();
        let _ = win.unminimize();
        let _ = win.set_focus();
    }
    let approved = match tokio::time::timeout(std::time::Duration::from_secs(seconds), rx).await {
        Ok(Ok(v)) => v,
        Ok(Err(_)) => true,
        Err(_) => true,
    };
    let st = app.state::<AppState>();
    *st.auto_collect_gate.lock().await = None;
    approved
}

/// 前端响应「定时采集提醒」：approve=true 立即采集，false 取消本轮自动开始。
#[tauri::command]
async fn platform_collect_schedule_respond(
    approve: bool,
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let sender = state.auto_collect_gate.lock().await.take();
    match sender {
        Some(tx) => {
            let _ = tx.send(approve);
            Ok(serde_json::json!({ "ok": true, "approved": approve }))
        }
        None => Ok(serde_json::json!({ "ok": false, "message": "当前没有待确认的自动采集" })),
    }
}

/// 启动/停止/查询定时获取数据任务。
/// 逻辑：启用后常驻轮询（首轮立即检查，即客户端启动时）——
///   1. 每日 01:00 起查询后端昨日 flow_daily 数据是否已入库；
///   2. 未入库（今日尚未提交）→ 立即自动执行完整流程（打开内置浏览器 → CDP 连接 →
///      店铺身份核对 → 流程组采集 → 汇总入库）；
///   3. 已入库 → 低频轮询等待，次日 01:00 后可再次自动获取；
///   4. 执行失败 → 30 分钟退避后重试；手动执行中 → 跳过本轮避免撞车。
#[tauri::command]
async fn platform_collect_schedule_toggle(
    action: String,
    state: tauri::State<'_, AppState>,
    app_handle: tauri::AppHandle,
) -> Result<String, String> {
    match action.as_str() {
        "start" => {
            let mut handle = state.scheduler_handle.lock().await;
            if handle.is_some() {
                return Ok("定时获取已在运行".to_string());
            }
            let db_arc = state.db.clone();
            let app = app_handle.clone();

            let task = tokio::spawn(async move {
                // 失败退避截止时刻（执行失败后 30 分钟内不再触发）
                let mut backoff_until: Option<tokio::time::Instant> = None;
                loop {
                    let sleep_secs: u64 = 60;

                    // 读取定时获取开关（未配置时默认开启）
                    let enabled = {
                        let db = db_arc.lock().await;
                        let raw = db::get_config(&*db, "collect_schedule").ok().flatten().unwrap_or_default();
                        serde_json::from_str::<serde_json::Value>(&raw)
                            .ok()
                            .and_then(|v| v.get("enabled").and_then(|x| x.as_bool()))
                            .unwrap_or(true)
                    };
                    if enabled {
                        use chrono::Timelike;
                        let now = chrono::Local::now();
                        let backed_off = backoff_until
                            .map(|t| tokio::time::Instant::now() < t)
                            .unwrap_or(false);
                        // 待获取的昨日数据今日已成功获取过 → 等待次日。
                        // 成功日期持久化在 auto_collect_last_success_date（前端回报成功时写入），跨重启有效。
                        let already_fetched = {
                            let db = db_arc.lock().await;
                            db::get_config(&*db, "auto_collect_last_success_date")
                                .ok()
                                .flatten()
                                .unwrap_or_default()
                                == yesterday_cst()
                        };
                        // sidecar 采集任务正在执行 → 本轮跳过，避免撞车
                        let busy = {
                            let st = app.state::<AppState>();
                            match st.sidecar.request("GET", "/run/status", None).await {
                                Ok(v) => v.get("busy").and_then(|b| b.as_bool()).unwrap_or(false),
                                Err(_) => false,
                            }
                        };
                        if !backed_off && !already_fetched && !busy {
                            match ensure_datanexus_token_arc(&db_arc).await {
                                Ok((token, base)) => {
                                    // 采集排期从平台读取（2026-11-04）：开始时刻由平台按用户配置；
                                    // 读取失败按默认 10:00 兜底，不阻断定时任务
                                    let start_min = match fetch_collect_schedule(&base, &token).await {
                                        Ok(v) => v.start_min,
                                        Err(e) => {
                                            log::warn!("[定时获取] {}，按默认 10:00 兜底", e);
                                            10 * 60
                                        }
                                    };
                                    let now_min = now.hour() * 60 + now.minute();
                                    if now_min < start_min {
                                        // 未到平台排期开始时刻 → 等待下一轮
                                    } else {
                                        // 2026-11-06：到点即采集——不再因「今日数据已入库」或「每日次数已用」
                                        // 而跳过。当日手动采集过也照常执行；是否已完成由
                                        // auto_collect_last_success_date（仅定时采集成功时写入）判定。
                                        {
                                                let target_date = yesterday_cst();
                                                // 进入「待自动采集」：期间前端禁用「一键采集」按钮，避免双重启动
                                                {
                                                    let st = app.state::<AppState>();
                                                    let mut s = st.auto_collect_state.lock().await;
                                                    *s = serde_json::json!({
                                                        "pending": true,
                                                        "running": false,
                                                        "targetDate": target_date,
                                                        "lastOk": null,
                                                        "message": "自动采集即将开始",
                                                    });
                                                }
                                                // 客户端内提醒 + 10 秒倒计时确认；用户取消则本轮不采集（30 分钟后再次提醒）
                                                let approved = prompt_auto_collect(&app, 10).await;
                                                if !approved {
                                                    {
                                                        let st = app.state::<AppState>();
                                                        let mut s = st.auto_collect_state.lock().await;
                                                        s["pending"] = serde_json::json!(false);
                                                        s["message"] = serde_json::json!("用户已取消本次自动采集");
                                                    }
                                                    backoff_until = Some(
                                                        tokio::time::Instant::now() + std::time::Duration::from_secs(30 * 60),
                                                    );
                                                    log::info!("[定时获取] 用户取消本次自动采集，30 分钟后再次提醒");
                                                    let _ = app.emit("task_status", serde_json::json!({
                                                        "task": "scheduled_collect", "status": "cancelled",
                                                        "message": "定时获取：用户已取消本次自动采集"
                                                    }));
                                                } else {
                                                    // 进入「自动采集中」：只发事件，由前端调用与手动采集同一套流程
                                                    // （登录校验 → 店铺名称比对 → 类目设置 → 采集 → 进度展示）
                                                    {
                                                        let st = app.state::<AppState>();
                                                        let mut s = st.auto_collect_state.lock().await;
                                                        *s = serde_json::json!({
                                                            "pending": false,
                                                            "running": true,
                                                            "targetDate": target_date,
                                                            "lastOk": null,
                                                            "message": "自动采集执行中",
                                                        });
                                                    }
                                                    let _ = app.emit("collect-auto-start", serde_json::json!({ "targetDate": target_date }));
                                                    let _ = app.emit("task_status", serde_json::json!({
                                                        "task": "scheduled_collect", "status": "running",
                                                        "message": "定时获取：今日数据未提交，自动开始执行流程"
                                                    }));
                                                    // 等待前端回报（platform_auto_collect_report），最长 35 分钟
                                                    let deadline = tokio::time::Instant::now() + std::time::Duration::from_secs(35 * 60);
                                                    let mut ok = false;
                                                    let mut msg = String::new();
                                                    loop {
                                                        {
                                                            let st = app.state::<AppState>();
                                                            let s = st.auto_collect_state.lock().await;
                                                            if !s.get("running").and_then(|v| v.as_bool()).unwrap_or(false) {
                                                                ok = s.get("lastOk").and_then(|v| v.as_bool()).unwrap_or(false);
                                                                msg = s.get("message").and_then(|v| v.as_str()).unwrap_or("").to_string();
                                                                break;
                                                            }
                                                        }
                                                        if tokio::time::Instant::now() >= deadline {
                                                            let st = app.state::<AppState>();
                                                            let mut s = st.auto_collect_state.lock().await;
                                                            s["running"] = serde_json::json!(false);
                                                            msg = "自动采集超时未返回结果".to_string();
                                                            break;
                                                        }
                                                        tokio::time::sleep(std::time::Duration::from_secs(5)).await;
                                                    }
                                                    if ok {
                                                        log::info!("[定时获取] 数据获取完成（{}）", target_date);
                                                        let _ = app.emit("task_status", serde_json::json!({
                                                            "task": "scheduled_collect", "status": "done",
                                                            "message": format!("定时获取：{} 数据获取完成", target_date)
                                                        }));
                                                    } else {
                                                        backoff_until = Some(
                                                            tokio::time::Instant::now() + std::time::Duration::from_secs(30 * 60),
                                                        );
                                                        log::error!("[定时获取] 执行失败: {}", msg);
                                                        let _ = app.emit("task_status", serde_json::json!({
                                                            "task": "scheduled_collect", "status": "error",
                                                            "message": format!("定时获取失败：{}", msg)
                                                        }));
                                                    }
                                                }
                                        }
                                    }
                                }
                                Err(_) => { /* 平台未登录，等待登录 */ }
                            }
                        }
                    }

                    tokio::time::sleep(std::time::Duration::from_secs(sleep_secs)).await;
                }
            });

            *handle = Some(task);
            log::info!("[定时获取] 已启动");
            Ok("定时获取已启动".to_string())
        }
        "stop" => {
            let mut handle = state.scheduler_handle.lock().await;
            if let Some(h) = handle.take() {
                h.abort();
                log::info!("[定时采集] 已停止");
                Ok("定时采集已停止".to_string())
            } else {
                Ok("定时采集未在运行".to_string())
            }
        }
        "status" => {
            let handle = state.scheduler_handle.lock().await;
            Ok(if handle.is_some() { "running" } else { "stopped" }.to_string())
        }
        _ => Err(format!("未知操作: {}", action)),
    }
}

/// 列出全部已发布的采集流程组（客户端下拉选择用）
#[tauri::command]
async fn platform_collect_flow_list(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token(&state).await?;
    let data = platform_api::get_json(&base, &token, "/api/collect-flow/active")
        .await
        .map_err(|e| format!("拉取采集流程组列表失败: {}", e))?;
    Ok(data)
}

/// 多页归类数据汇总：把客户端累计的多页 OCR 归类结果（pages 数组）提交平台，
/// 由平台调用 DeepSeek 做总体分析，并把「多页归类 + 总体分析」写入 merchant_daily_data，
/// 作为本日店铺数据留存（source_type=ocr_summary）。带 token 过期自动刷新重试。
#[tauri::command]
async fn platform_ocr_summarize(
    pages: serde_json::Value,
    state: tauri::State<'_, AppState>,
    app_handle: tauri::AppHandle,
) -> Result<serde_json::Value, String> {
    // 先校验登录态（快速失败），避免未登录时白跑
    let _ = ensure_datanexus_token(&state).await?;

    let pages_arr = pages.as_array().cloned().unwrap_or_default();
    if pages_arr.is_empty() {
        return Err("没有可汇总的页面数据，请先采集归类至少一个页面".to_string());
    }

    let _ = app_handle.emit("collect_log", serde_json::json!({
        "task": "ocr", "step": "info",
        "message": format!("开始多页汇总总体分析：共 {} 页，提交平台 DeepSeek 分析并入库...", pages_arr.len())
    }));

    // 重新校验 token：采集耗时较长，启动时的 token 可能已过期
    let (token, base) = ensure_datanexus_token(&state).await?;
    let body = serde_json::json!({
        "pages": &pages_arr,
    });
    let result = match platform_api::post_json(&base, &token, "/api/analysis/ocr-summary", body.clone()).await {
        Ok(r) => r,
        Err(e) if e.contains("token") || e.contains("登录") || e.contains("过期") || e.contains("会话") => {
            // token 类错误：刷新会话后重试一次
            log::warn!("[ocr-summary] token 校验失败，刷新后重试: {}", e);
            let (token2, _) = ensure_datanexus_token(&state).await?;
            platform_api::post_json(&base, &token2, "/api/analysis/ocr-summary", body)
                .await
                .map_err(|e2| format!("多页汇总分析失败: {}", e2))?
        }
        Err(e) => return Err(format!("多页汇总分析失败: {}", e)),
    };

    // 汇总摘要 + 入库状态输出到日志
    let summary = result.get("structured")
        .and_then(|s| s.get("summary"))
        .and_then(|v| v.as_str())
        .unwrap_or("")
        .to_string();
    let model_used = result.get("modelUsed").and_then(|v| v.as_str()).unwrap_or("").to_string();
    let stored = result.get("stored").cloned().unwrap_or(serde_json::Value::Null);
    let stored_str = match &stored {
        serde_json::Value::Object(m) => {
            let d = m.get("date").and_then(|v| v.as_str()).unwrap_or("").to_string();
            if d.is_empty() { "已入库".to_string() } else { format!("日期 {} 已入库留存", d) }
        }
        _ => "已入库".to_string(),
    };
    let _ = app_handle.emit("collect_log", serde_json::json!({
        "task": "ocr", "step": "done",
        "message": format!("总体分析完成（模型 {}）: {}", if model_used.is_empty() { "未知" } else { &model_used }, summary)
    }));
    let _ = app_handle.emit("collect_log", serde_json::json!({
        "task": "ocr", "step": "done",
        "message": format!("汇总结果：{}", stored_str)
    }));

    Ok(serde_json::json!({
        "analysis": result.get("analysis").cloned().unwrap_or(serde_json::Value::Null),
        "structured": result.get("structured").cloned().unwrap_or(serde_json::Value::Null),
        "modelUsed": result.get("modelUsed").cloned().unwrap_or(serde_json::Value::Null),
        "stored": stored,
    }))
}

/// AI 分析报表文件夹：优先走云端代理，未登录则允许本地直连（调试）
#[tauri::command]
async fn ai_analyze_reports(
    folder_path: String,
    template_id: String,
    state: tauri::State<'_, AppState>,
) -> Result<String, String> {
    let file_contents = ai_report::read_folder_files(&folder_path)?;

    // 优先：云端代理模式
    let (token, _uid) = read_admin_session(&state).await;
    if let Some(tk) = token.filter(|s| !s.is_empty()) {
        let base = read_admin_base(&state).await;
        let r = ai_report::call_admin_ai(&base, &tk, &template_id, &file_contents).await?;
        // 记录本次调用费用到顶栏（后续可用 emit）
        let _ = (r.tokens_total, r.cost, r.balance_after);
        return Ok(r.content);
    }

    // 回退：本地直连 DeepSeek（使用内置默认 Key）
    let api_key = ai_report::DEFAULT_API_KEY.to_string();
    ai_report::call_deepseek_api(&api_key, &template_id, &file_contents).await
}

/// 验证 DeepSeek API Key
#[tauri::command]
async fn ai_validate_key(api_key: String) -> Result<String, String> {
    ai_report::validate_api_key(&api_key).await
}

/// 扫描文件夹（扩展版：支持6种格式，返回分组信息）
#[tauri::command]
async fn ai_scan_folder_v2(folder_path: String) -> Result<String, String> {
    let scanned = ai_report::scan_folder_extended(&folder_path)?;
    serde_json::to_string(&scanned).map_err(|e| format!("序列化失败: {}", e))
}

/// 分组分析文档目录（带进度事件推送）
#[tauri::command]
async fn ai_analyze_documents(
    folder_path: String,
    template_id: String,
    state: tauri::State<'_, AppState>,
    app_handle: tauri::AppHandle,
) -> Result<String, String> {
    let file_groups = ai_report::read_folder_files_grouped(&folder_path)?;

    // 构造 AI 调用闭包：优先云端代理，回退本地直连（内置默认 Key）
    let (token, _uid) = read_admin_session(&state).await;
    let base = read_admin_base(&state).await;
    let api_key = ai_report::DEFAULT_API_KEY.to_string();

    let call_ai = |template: &str, files: &[ai_report::FileContent]| {
        let template = template.to_string();
        let files = files.to_vec();
        let token = token.clone();
        let base = base.clone();
        let api_key = api_key.clone();
        async move {
            // 优先云端代理
            if let Some(tk) = token.filter(|s| !s.is_empty()) {
                let r = ai_report::call_admin_ai(&base, &tk, &template, &files).await?;
                return Ok(r.content);
            }
            // 回退本地直连
            if api_key.is_empty() {
                return Err("未登录且未配置本地 API Key\n请在登录页输入商家账号".to_string());
            }
            ai_report::call_deepseek_api(&api_key, &template, &files).await
        }
    };

    // 构造进度推送闭包
    let app = app_handle.clone();
    let emit_progress = |progress: ai_report::AnalysisProgress| {
        let _ = app.emit("analysis_progress", &progress);
    };

    let result = ai_report::analyze_documents_grouped(
        &file_groups,
        call_ai,
        emit_progress,
        &template_id,
    ).await?;

    serde_json::to_string(&result).map_err(|e| format!("序列化结果失败: {}", e))
}

/// 导出分析报告为 Markdown 文件
#[tauri::command]
async fn ai_export_report(content: String, output_path: String) -> Result<String, String> {
    ai_report::export_as_markdown(&content, &output_path)
}

/// 扫描文件夹，返回支持的文件列表
#[tauri::command]
async fn ai_scan_folder(folder_path: String) -> Result<String, String> {
    let path = std::path::Path::new(&folder_path);
    if !path.is_dir() {
        return Err("无效的文件夹路径".to_string());
    }
    let entries = std::fs::read_dir(path)
        .map_err(|e| format!("读取目录失败: {}", e))?;
    let mut files: Vec<serde_json::Value> = Vec::new();
    for entry in entries {
        if let Ok(entry) = entry {
            let file_path = entry.path();
            if !file_path.is_file() { continue; }
            let ext = file_path.extension()
                .and_then(|e| e.to_str())
                .unwrap_or("")
                .to_lowercase();
            if matches!(ext.as_str(), "xlsx" | "xls" | "csv" | "txt") {
                let name = file_path.file_name()
                    .and_then(|n| n.to_str())
                    .unwrap_or("")
                    .to_string();
                let size = std::fs::metadata(&file_path)
                    .map(|m| m.len())
                    .unwrap_or(0);
                files.push(serde_json::json!({
                    "name": name,
                    "size": size,
                    "ext": ext
                }));
            }
        }
    }
    serde_json::to_string(&files).map_err(|e| format!("序列化失败: {}", e))
}

// ==================== 采集 sidecar 生命周期命令 ====================
// 见 AGENTS.md「采集引擎统一约定（2026-09-27）」：客户端采集引擎为 Node + Playwright sidecar，
// Rust 侧负责生命周期管理、运行环境注入与本地接口代理，不驱动浏览器。

/// 构造注入 sidecar 的运行环境：平台地址 + 商户 token + 京东账号标识。
/// 京东账号标识取 u_<平台用户ID>，保证同一机器上不同平台账号的京东登录态 profile 物理隔离。
pub(crate) async fn build_sidecar_env(db: &Arc<TokioMutex<rusqlite::Connection>>) -> Vec<(String, String)> {
    let mut env = vec![(
        "PLATFORM_BASE_URL".to_string(),
        read_datanexus_base_arc(db).await,
    )];
    // 优先取校验/刷新后的 token（access token 过期自动用 refreshToken 换新）；
    // 刷新失败（refreshToken 也失效）回退本地旧 token，不阻塞 sidecar 启动——
    // token 后续仍可经推送接口补发，真正失效时由引擎请求报 token expired 暴露
    let (token, user) = match ensure_datanexus_token_arc(db).await {
        Ok((t, _base)) => {
            let (_t, _r, u) = read_datanexus_session_arc(db).await;
            (t, u)
        }
        Err(_) => {
            let (t, _r, u) = read_datanexus_session_arc(db).await;
            (t, u)
        }
    };
    if !token.trim().is_empty() {
        env.push(("PLATFORM_TOKEN".to_string(), token));
    }
    if let Some(u) = user {
        let uid = u
            .get("id").and_then(|v| v.as_str())
            .or_else(|| u.get("userId").and_then(|v| v.as_str()))
            .unwrap_or("");
        if !uid.is_empty() {
            env.push(("SIDECAR_ACCOUNT".to_string(), format!("u_{}", uid)));
        }
    }
    env
}

/// 向 sidecar 推送最新平台商户 token：先校验/刷新平台会话再推送。
/// 本地 access token 可能已过期（电脑休眠恢复、长时间挂机），不刷新会把过期 token
/// 推给 sidecar，导致引擎内 /api/collect-flow/active 等请求报 token expired。
/// 返回 Err 表示会话无法恢复（需重新登录），调用方决定是否中断流程。
async fn push_fresh_token_to_sidecar(
    state: &tauri::State<'_, AppState>,
) -> Result<(), String> {
    let (token, _base) = ensure_datanexus_token_arc(&state.db).await?;
    if !token.trim().is_empty() {
        let _ = state
            .sidecar
            .request("POST", "/token", Some(serde_json::json!({ "token": token })))
            .await;
    }
    Ok(())
}

/// 启动采集 sidecar（幂等：已在运行时直接返回当前状态）
#[tauri::command]
async fn sidecar_start(
    app: tauri::AppHandle,
    state: tauri::State<'_, AppState>,
) -> Result<sidecar_manager::SidecarStatus, String> {
    let env = build_sidecar_env(&state.db).await;
    let status = state.sidecar.start(&app, env).await?;
    // 启动后同步一次商户 token（先校验/刷新），使刷新过的凭据立即生效（尽力而为）
    let _ = push_fresh_token_to_sidecar(&state).await;
    Ok(status)
}

/// 停止采集 sidecar（优雅关闭，超时兜底强杀）
#[tauri::command]
async fn sidecar_stop(state: tauri::State<'_, AppState>) -> Result<sidecar_manager::SidecarStatus, String> {
    state.sidecar.stop().await;
    Ok(state.sidecar.status().await)
}

/// 查询采集 sidecar 状态
#[tauri::command]
async fn sidecar_status(state: tauri::State<'_, AppState>) -> Result<sidecar_manager::SidecarStatus, String> {
    Ok(state.sidecar.status().await)
}

/// 读取 sidecar 最近日志（tail 为条数，0/省略取全部，上限 500 条）
#[tauri::command]
async fn sidecar_logs(
    state: tauri::State<'_, AppState>,
    tail: Option<usize>,
) -> Result<Vec<String>, String> {
    Ok(state.sidecar.logs(tail.unwrap_or(200)).await)
}

/// 触发一次采集（异步执行；前端轮询 sidecar_run_status 获取进度与结果）。
/// 采集前先校验/刷新平台会话并推送最新商户 token：本地 access token 可能已过期
/// （休眠恢复/长时间挂机），不刷新会导致引擎内请求报 token expired。
/// 2026-11-05：新增采集前店铺身份校验（京东店铺名称必须与平台设置完全一致）；
/// `source="auto"` 表示定时自动采集（与手动走同一流程），手动点击在自动采集待开始/进行中时拒绝。
#[tauri::command]
async fn sidecar_run(
    app: tauri::AppHandle,
    state: tauri::State<'_, AppState>,
    flow_code: Option<String>,
    source: Option<String>,
) -> Result<serde_json::Value, String> {
    let is_auto = source.as_deref() == Some("auto");
    // 自动采集即将开始/正在执行时，拒绝手动点击，避免双重启动
    if !is_auto {
        let pending = {
            let s = state.auto_collect_state.lock().await;
            s.get("pending").and_then(|v| v.as_bool()).unwrap_or(false)
        };
        let running = {
            let s = state.auto_collect_state.lock().await;
            s.get("running").and_then(|v| v.as_bool()).unwrap_or(false)
        };
        if pending || running {
            return Err("自动采集即将开始或正在进行，已阻止重复启动".to_string());
        }
    }
    // 套餐校验：未设置套餐 / 已到期时在采集前直接停止并提示，避免采集跑完才报 AI 分析错误
    let plan = fetch_plan_status(&state).await?;
    if !plan.get("active").and_then(|v| v.as_bool()).unwrap_or(false) {
        return Err(plan
            .get("message")
            .and_then(|v| v.as_str())
            .unwrap_or("当前账号未设置套餐，请联系客服开通后再采集")
            .to_string());
    }
    // 自拉起：判断口径与 sidecar.request 完全对齐（未运行或未握手出端口都视为不可用），
    // 随采集流程自动启动，用户无需手动「先启动引擎」
    {
        let st = state.sidecar.status().await;
        if !st.running || st.port.is_none() {
            log::info!(
                "[sidecar_run] 采集前自拉起（running={} port={:?}）",
                st.running,
                st.port
            );
            let env = build_sidecar_env(&state.db).await;
            state
                .sidecar
                .start(&app, env)
                .await
                .map_err(|e| format!("采集引擎自动启动失败: {}", e))?;
        }
    }
    // 店铺身份校验：京东已登录 + 能取到店铺名称/ID + 与平台设置的店铺名称完全一致
    verify_jd_shop_binding(&state).await?;
    // 会话无法恢复（refreshToken 失效）时直接报错，提示重新登录，不白跑采集
    push_fresh_token_to_sidecar(&state).await?;
    state
        .sidecar
        .request(
            "POST",
            "/run",
            Some(serde_json::json!({
                "flowCode": flow_code.unwrap_or_default(),
                // 触发方式（2026-11-06）：定时自动采集透传 daily，平台据此豁免每日采集次数上限
                "trigger": if is_auto { "daily" } else { "manual" },
            })),
        )
        .await
}

/// 查询采集运行状态（busy / 引擎内进度 / 最近一次结果）
#[tauri::command]
async fn sidecar_run_status(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    state.sidecar.request("GET", "/run/status", None).await
}

/// 发起京东扫码登录（POST /jd/login）。
/// ⚠️ 登录发生在 **sidecar 自己的 Playwright Chromium** 里（真窗口），
/// 与旧路径的 Tauri WebView2（`webview2-profile`）**登录态物理隔离**——
/// 在 WebView2 窗口里扫码对采集无效。
/// 首次登录需要拉起 Chromium 持久化环境、打开登录页并取码，耗时可能超过 30s，
/// 因此单独放宽超时到 180s，避免发布版「一键采集」在此步骤误报 sidecar 请求失败。
#[tauri::command]
async fn sidecar_jd_login(state: tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    state
        .sidecar
        .request_with_timeout("POST", "/jd/login", None, 180)
        .await
}

/// 查询京东会话/登录态（账号、是否已启动、登录状态、店铺信息）
#[tauri::command]
async fn sidecar_jd_status(state: tauri::State<'_, AppState>) -> Result<serde_json::Value, String> {
    state.sidecar.request("GET", "/jd/status", None).await
}

/// 导出京东登录状态到指定文件（跨设备迁移登录态，免重复扫码）。
/// 从 sidecar 取 storageState（cookies + origins localStorage），带版本标记写盘。
#[tauri::command]
async fn sidecar_jd_export(
    state: tauri::State<'_, AppState>,
    file_path: String,
) -> Result<serde_json::Value, String> {
    let data = state
        .sidecar
        .request("GET", "/jd/session/export", None)
        .await?;
    let pretty = serde_json::to_string_pretty(&data).map_err(|e| format!("序列化失败: {}", e))?;
    std::fs::write(&file_path, pretty).map_err(|e| format!("写入文件失败: {}", e))?;
    Ok(serde_json::json!({ "ok": true, "file": file_path }))
}

/// 从文件导入京东登录状态（另一台设备客户端导出的登录态文件）。
/// 文件内容整体 POST 给 sidecar，由引擎注入持久化 context 并做页面级校验。
#[tauri::command]
async fn sidecar_jd_import(
    state: tauri::State<'_, AppState>,
    file_path: String,
) -> Result<serde_json::Value, String> {
    let content =
        std::fs::read_to_string(&file_path).map_err(|e| format!("读取文件失败: {}", e))?;
    let payload: serde_json::Value =
        serde_json::from_str(&content).map_err(|_| "文件不是有效的 JSON".to_string())?;
    state
        .sidecar
        .request("POST", "/jd/session/import", Some(payload))
        .await
}

/// 触发商智类目（品类）枚举：供客户端「细分行业选择」用。
/// 复用采集引擎 category_probe.js（与服务端无头方案同一份真源），遍历商智「行业大盘」页
/// 的类目级联取一级/二级/三级类目。异步受理，前端轮询 sidecar_category_status。
#[tauri::command]
async fn sidecar_category_probe(
    state: tauri::State<'_, AppState>,
    force: Option<bool>,
) -> Result<serde_json::Value, String> {
    state
        .sidecar
        .request(
            "POST",
            "/category/probe",
            Some(serde_json::json!({ "force": force.unwrap_or(false) })),
        )
        .await
}

/// 查询商智类目枚举状态与结果（state / permission / level1 / level2 / level3 / reason）
#[tauri::command]
async fn sidecar_category_status(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    state.sidecar.request("GET", "/category/status", None).await
}

/// 行业榜单「类目」本地缓存（GET /jd/industry-category）
/// 返回 { cached, category, categoryPath, savedAt }：为空时客户端需先引导用户选择。
#[tauri::command]
async fn sidecar_industry_category(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    state
        .sidecar
        .request("GET", "/jd/industry-category", None)
        .await
}

/// 行业榜单「类目」人工引导（POST /jd/industry-category/guide）
/// 打开商智行业榜单页并绘制遮罩指引，等待用户选择类目并点击查询后写入本机缓存；
/// 成功后自动把类目同步到平台用户行业数据（user_industry_bindings.sub_industry）。
#[tauri::command]
async fn sidecar_industry_category_guide(
    state: tauri::State<'_, AppState>,
    timeout_ms: Option<u64>,
) -> Result<serde_json::Value, String> {
    let timeout = timeout_ms.unwrap_or(300000);
    let mut resp = state
        .sidecar
        .request_with_timeout(
            "POST",
            "/jd/industry-category/guide",
            Some(serde_json::json!({ "timeoutMs": timeout })),
            timeout / 1000 + 30,
        )
        .await?;

    // 本地缓存已写入后，把用户选择的类目同步到平台「行业选择-细分行业」字段；
    // 同步失败不影响本地缓存与后续采集，仅回传 platform 结果供客户端提示。
    let guided_ok = resp.get("ok").and_then(|v| v.as_bool()).unwrap_or(false);
    if guided_ok {
        let category = resp
            .pointer("/data/category")
            .and_then(|v| v.as_str())
            .map(|s| s.trim().to_string())
            .filter(|s| !s.is_empty());
        if let Some(category) = category {
            // 平台口径：主下拉（一级类目）= 行业；细分行业 = 最后一级下拉（最后一个菜单项）——
            // 两级下拉时即二级菜单，三级下拉时即三级菜单。类目路径形如「一级 > 二级（> 三级）」，
            // 缓存里的 category 已是最后一级类目名，故行业取路径首段、细分行业直接取 category。
            let category_path = resp
                .pointer("/data/categoryPath")
                .and_then(|v| v.as_str())
                .unwrap_or("")
                .trim()
                .to_string();
            let industry_name = category_path
                .split(|c| c == '>' || c == '＞')
                .map(|s| s.trim())
                .find(|s| !s.is_empty())
                .unwrap_or("")
                .to_string();
            let sub_industry = category;
            let platform = match ensure_datanexus_token_arc(&state.db).await {
                Ok((token, base)) => {
                    let mut body = serde_json::json!({ "subIndustry": sub_industry });
                    if !industry_name.is_empty() {
                        body["industryName"] = serde_json::Value::String(industry_name);
                    }
                    match platform_api::post_json(&base, &token, "/api/industry/sub-industry", body).await {
                        Ok(_) => serde_json::json!({ "saved": true, "subIndustry": sub_industry }),
                        Err(e) => serde_json::json!({ "saved": false, "error": e }),
                    }
                }
                Err(e) => serde_json::json!({ "saved": false, "error": e }),
            };
            if let Some(data) = resp.get_mut("data").and_then(|v| v.as_object_mut()) {
                data.insert("platform".to_string(), platform);
            }
        }
    }
    Ok(resp)
}

/// 取消行业榜单类目引导（POST /jd/industry-category/cancel）
#[tauri::command]
async fn sidecar_industry_category_cancel(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    state
        .sidecar
        .request("POST", "/jd/industry-category/cancel", None)
        .await
}

/// 客户端「我已选好类目并点击查询」：让引导读取页面当前类目并立即完成（POST /jd/industry-category/force）
#[tauri::command]
async fn sidecar_industry_category_force(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    state
        .sidecar
        .request("POST", "/jd/industry-category/force", None)
        .await
}

/// 读取平台行业绑定 GET /api/industry/binding（返回 binding，未绑定时为 null）
#[tauri::command]
async fn platform_industry_binding(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token_arc(&state.db).await?;
    platform_api::get_json(&base, &token, "/api/industry/binding").await
}

/// 读取平台行业目录 GET /api/industry/catalog（返回 catalog，仅启用项）。
/// 平台未提供面向商户的绑定向导（web 前端提示「联系客服」），故客户端在
/// 首次绑定时让用户在平台行业目录中选行业，保证 industryCode 是正规目录项。
#[tauri::command]
async fn platform_industry_catalog(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token_arc(&state.db).await?;
    platform_api::get_json(&base, &token, "/api/industry/catalog").await
}

/// 绑定行业 POST /api/industry/bind（首次绑定；已绑定后平台仅允许全类目权限用户切换）。
#[tauri::command]
async fn platform_bind_industry(
    state: tauri::State<'_, AppState>,
    industry_code: String,
    industry_name: Option<String>,
    sub_industry: Option<String>,
) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token_arc(&state.db).await?;
    let mut body = serde_json::json!({ "industryCode": industry_code });
    if let Some(name) = industry_name.filter(|s| !s.trim().is_empty()) {
        body["industryName"] = serde_json::Value::String(name);
    }
    if let Some(sub) = sub_industry.filter(|s| !s.trim().is_empty()) {
        body["subIndustry"] = serde_json::Value::String(sub);
    }
    platform_api::post_json(&base, &token, "/api/industry/bind", body).await
}

/// 保存细分行业 POST /api/industry/sub-industry（已绑定行业的用户均可调用）。
/// 平台口径：细分行业 = 京东类目级联的最深选中段（三级优先，无三级回退二级）；
/// 未绑定行业的用户由平台按 industryName（类目路径首段）自动建档。
#[tauri::command]
async fn platform_set_sub_industry(
    state: tauri::State<'_, AppState>,
    sub_industry: String,
    industry_name: Option<String>,
) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token_arc(&state.db).await?;
    let mut body = serde_json::json!({ "subIndustry": sub_industry });
    if let Some(name) = industry_name.filter(|s| !s.trim().is_empty()) {
        body["industryName"] = serde_json::Value::String(name.trim().to_string());
    }
    platform_api::post_json(&base, &token, "/api/industry/sub-industry", body).await
}

/// 确认默认店铺名称 POST /api/settings/confirm-default-shop。
/// 平台店铺名称为默认值（默认店铺/空）时，用户确认京东当前店铺即本店铺后写入；
/// 每个用户仅有一次机会，重复调用由平台拒绝。
#[tauri::command]
async fn platform_confirm_default_shop(
    state: tauri::State<'_, AppState>,
    shop_name: String,
    shop_id: Option<String>,
    merchant_id: Option<String>,
) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token_arc(&state.db).await?;
    let mut body = serde_json::json!({ "shopName": shop_name });
    if let Some(v) = shop_id.filter(|s| !s.trim().is_empty()) {
        body["shopId"] = serde_json::Value::String(v);
    }
    if let Some(v) = merchant_id.filter(|s| !s.trim().is_empty()) {
        body["merchantId"] = serde_json::Value::String(v);
    }
    platform_api::post_json(&base, &token, "/api/settings/confirm-default-shop", body).await
}

/// M8-4 回执到期提醒：GET /api/plan-feedbacks（列表，含 pending/overdue 状态与 dueAt）。
/// 客户端数据采集页取待回执/逾期条目展示提醒（填报仍在网页端回执中心完成）。
/// ⚠️ 效果回执闭环系统尚未实施，平台端该接口当前为占位实现（返回空列表），
/// 提醒条在无数据时静默隐藏；待回执系统落地后无需改客户端。
#[tauri::command]
async fn platform_plan_feedbacks(
    state: tauri::State<'_, AppState>,
) -> Result<serde_json::Value, String> {
    let (token, base) = ensure_datanexus_token_arc(&state.db).await?;
    platform_api::get_json(&base, &token, "/api/plan-feedbacks").await
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    // 文件日志后端：`log` crate 门面不落盘，这里接上文件 logger 使连接/采集日志可追溯
    logging::init_file_logger();

    let app = tauri::Builder::default()
        .plugin(tauri_plugin_opener::init())
                .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            // 当尝试再次启动时，将主窗口显示并聚焦
            if let Some(window) = app.get_webview_window("main") {
                let _ = window.show();
                let _ = window.set_focus();
            }
        }))
        .setup(|app| {
            // 初始化 SQLite，数据库存放在 Tauri app_data_dir
            let db_path = app
                .path()
                .app_data_dir()
                .expect("无法获取 app_data_dir")
                .join("app.db");
            let conn = db::init_db(&db_path).expect("SQLite 初始化失败");
            app.manage(AppState {
                db: Arc::new(TokioMutex::new(conn)),
                scheduler_handle: TokioMutex::new(None),
                keepalive_handle: TokioMutex::new(None),
                sidecar: sidecar_manager::SidecarManager::new(),
                auto_collect_gate: TokioMutex::new(None),
                auto_collect_state: TokioMutex::new(serde_json::json!({
                    "pending": false,
                    "running": false,
                    "targetDate": "",
                    "lastOk": null,
                    "message": "",
                })),
            });

            // 启动会话保活后台任务：程序运行期间每 15 分钟校验一次 token——
            // 余量充足则复用，临期（< 30 分钟）或失效则自动用 refreshToken 轮换（后端 15 天滑动续期），
            // 实现「客户端开着，会话长期不失效」；电脑休眠唤醒后最多 15 分钟内自动恢复。
            // 注意：setup 为同步上下文，必须用 tauri::async_runtime::spawn（不能直接 tokio::spawn，会因无 runtime panic）
            {
                let db = app.state::<AppState>().db.clone();
                let keepalive = tauri::async_runtime::spawn(async move {
                    let mut tick: u64 = 0;
                    loop {
                        tokio::time::sleep(std::time::Duration::from_secs(60)).await;
                        tick += 1;
                        if tick % 15 != 0 {
                            continue;
                        }
                        match ensure_datanexus_token_arc(&db).await {
                            Ok((_token, _base)) => log::debug!("[会话保活] token 校验通过"),
                            Err(e) => log::info!("[会话保活] 校验失败（未登录或会话失效）: {}", e),
                        }
                    }
                });
                if let Ok(mut h) = app.state::<AppState>().keepalive_handle.try_lock() {
                    *h = Some(keepalive);
                }
                log::info!("[会话保活] 后台保活任务已启动（每 15 分钟校验一次，临期自动轮换）");
            }

            // 启动采集/上传日志异步上报任务：本地 emit 的日志异步批量上报到服务器，供用户与管理员排查
            {
                let db = app.state::<AppState>().db.clone();
                let handle = log_sync::start(db);
                if let Ok(mut h) = app.state::<AppState>().keepalive_handle.try_lock() {
                    *h = Some(handle);
                }
                log::info!("[日志同步] 采集日志异步上报任务已启动");
            }

            // 监听主窗口关闭事件，确保 Chrome 进程居除
            let main_window = app.get_webview_window("main").expect("无法获取主窗口");

            // 根据屏幕分辨率将主窗口尺寸复紧到不超过 80%，并设置 max_size + 居中
            if let Ok(Some(monitor)) = main_window.primary_monitor() {
                let phys = monitor.size();
                let scale = monitor.scale_factor().max(1.0);
                let max_w = (phys.width as f64 * 0.8) as u32;
                let max_h = (phys.height as f64 * 0.8) as u32;
                if max_w > 320 && max_h > 240 {
                    // set_max_size 接受逻辑像素，先换算
                    let logical_max = tauri::LogicalSize::new(
                        (max_w as f64) / scale,
                        (max_h as f64) / scale,
                    );
                    let _ = main_window.set_max_size(Some(logical_max));

                    // 如果当前物理尺寸超过上限，夹紧
                    if let Ok(cur) = main_window.outer_size() {
                        let new_w = cur.width.min(max_w);
                        let new_h = cur.height.min(max_h);
                        if new_w != cur.width || new_h != cur.height {
                            let _ = main_window.set_size(tauri::PhysicalSize::new(new_w, new_h));
                        }
                    }
                    let _ = main_window.center();
                    log::info!(
                        "主窗口尺寸上限设置为屏幕 80%: {}x{} (物理)",
                        max_w, max_h
                    );
                }
            }
            main_window.on_window_event(move |event| {
                if let tauri::WindowEvent::CloseRequested { .. } = event {
                    log::info!("主窗口关闭，正在清理 Chrome 进程...");
                    // 同步执行 taskkill，确保关闭时 Chrome 一并退出
                    let _ = std::process::Command::new("taskkill")
                        .creation_flags(CREATE_NO_WINDOW)
                        .args(["/F", "/IM", "chrome.exe"])
                        .output();
                    log::info!("Chrome 进程已清理");
                }
            });

            // 浏览器开发模式桥（仅 debug 构建）：把完整命令分发经本地 HTTP 暴露给
            // 浏览器中的 UI（vite --mode browserdev 页面），见 dev_bridge.rs 模块注释
            #[cfg(debug_assertions)]
            dev_bridge::start(app.handle().clone());

            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            greet,
            get_products,
            get_shop_info_api,
            get_shop_profile,
            db_get_snapshots,
            db_get_daily_data,
            db_get_latest_snapshot,
            db_set_config,
            db_get_config,
            export_products_excel,
            export_daily_data_excel,
            import_products_excel,
            get_product_analytics,
            ai_analyze_reports,
            ai_validate_key,
            ai_scan_folder,
            ai_scan_folder_v2,
            ai_analyze_documents,
            ai_export_report,
            admin_login,
            admin_logout,
            admin_session,
            admin_balance,
            platform_login,
            platform_auto_login,
            platform_set_auto_login,
            platform_session,
            platform_logout,
            platform_get_server_url,
            platform_set_server_url,
            platform_upload,
            platform_upload_daily_raw,
            platform_excel_summary_upload,
            platform_get_collect_schedule,
            platform_set_collect_schedule,
            platform_collect_schedule_info,
            platform_collect_schedule_toggle,
            platform_collect_schedule_respond,
            platform_auto_collect_state,
            platform_auto_collect_report,
            platform_plan_status,
            platform_collect_flow_list,
            platform_ocr_summarize,
            platform_upload_records,
            platform_backend_version,
            platform_check_update,
            platform_open_external,
            platform_start_update,
            app_restart,
            app_is_debug_build,
            dev_mode_verify,
            get_dev_mode,
            set_dev_mode,
            db_get_config,
            db_set_config,
            sidecar_start,
            sidecar_stop,
            sidecar_status,
            sidecar_logs,
            sidecar_run,
            sidecar_run_status,
            sidecar_jd_login,
            sidecar_jd_status,
            sidecar_jd_export,
            sidecar_jd_import,
            sidecar_category_probe,
            sidecar_category_status,
            sidecar_industry_category,
            sidecar_industry_category_guide,
            sidecar_industry_category_cancel,
            sidecar_industry_category_force,
            platform_industry_binding,
            platform_industry_catalog,
            platform_bind_industry,
            platform_set_sub_industry,
            platform_confirm_default_shop,
            platform_plan_feedbacks,
            // 采集流程编辑器（2026-10-10 / 10-14）：六阶段流水线 + 平台采集组管理
            flow_ai_config,
            flow_stage_visit,
            flow_stage_datefilter,
            flow_stage_extract,
            flow_stage_filter,
            flow_stage_summarize,
            flow_stage_upload,
            platform_group_list,
            platform_group_get,
            platform_group_create,
            platform_group_update,
            platform_group_copy,
            platform_group_delete,
            // 分析生成（2026-10-15）：维度清单 / 生成状态 / 触发生成 / 数据准备三阶段
            platform_analysis_entries,
            platform_analysis_latest_all,
            platform_analysis_execute,
            platform_prep_status,
            platform_prep_ensure,
        ])
        .build(tauri::generate_context!())
        .expect("error while building tauri application");

    app.run(|_app_handle, event| {
        if let tauri::RunEvent::Exit = event {
            // 退出前停止采集 sidecar，避免遗留 node/Chromium 子进程
            let mgr = _app_handle.state::<AppState>().sidecar.clone();
            tauri::async_runtime::block_on(async move {
                mgr.stop().await;
            });
        }
    });
}
