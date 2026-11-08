// ==================== 平台后端（Go 平台后端 · https://www.datanexus-agent.com）对接 ====================
// 负责真实商户登录、会话校验、登出、数据上传（经营日报 / 广告 / 成本 / 运营数据）
// 统一响应包裹：{ code: 20000(successCode), msg, data }

use reqwest::multipart::{Form, Part};
use reqwest::Client;
use serde::Deserialize;
use serde_json::{json, Value};
use std::time::Duration;

/// 默认平台后端地址（Go 平台后端对外域名，与用户 web 前端 vite proxy 的 target 一致）
pub const DEFAULT_DATANEXUS_SERVER_URL: &str = "https://www.datanexus-agent.com";

/// Go 平台后端统一成功码
const SUCCESS_CODE: i64 = 20000;

/// 统一响应包裹
#[derive(Deserialize, Debug)]
pub struct Envelope {
    pub code: i64,
    #[serde(default)]
    pub msg: String,
    pub data: Option<Value>,
}

fn unwrap_envelope(env: Envelope, fallback: &str) -> Result<Value, String> {
    if env.code != SUCCESS_CODE {
        return Err(if env.msg.trim().is_empty() {
            format!("{} code={}", fallback, env.code)
        } else {
            env.msg
        });
    }
    env.data.ok_or_else(|| format!("{}：响应缺少 data", fallback))
}

fn client() -> Result<Client, String> {
    Client::builder()
        // 视觉分析（截图 + DOM XML）请求可能较慢：后端 report_standard 预设
        // TimeoutMS=180s（生产可能更高），原 90s 会在读取响应时超时中断，
        // 表现为「解析响应失败: error decoding response body」。上调到 300s 覆盖。
        .timeout(Duration::from_secs(300))
        .build()
        .map_err(|e| format!("构建 HTTP 客户端失败: {}", e))
}

/// 商户登录 POST /api/auth/login
pub async fn login(base: &str, username: &str, password: &str) -> Result<Value, String> {
    let url = format!("{}/api/auth/login", base.trim_end_matches('/'));
    let resp = client()?
        .post(&url)
        .header("Content-Type", "application/json")
        .json(&json!({ "username": username, "password": password }))
        .send()
        .await
        .map_err(|e| format!("连接平台后端失败: {}", e))?;
    let env: Envelope = resp
        .json()
        .await
        .map_err(|e| format!("解析登录响应失败: {}", e))?;
    unwrap_envelope(env, "登录失败")
}

/// 查询当前会话 GET /api/auth/me（校验 token 有效性并刷新用户/权限信息）
pub async fn me(base: &str, token: &str) -> Result<Value, String> {
    let url = format!("{}/api/auth/me", base.trim_end_matches('/'));
    let resp = client()?
        .get(&url)
        .header("Authorization", format!("Bearer {}", token))
        .send()
        .await
        .map_err(|e| format!("连接平台后端失败: {}", e))?;
    let env: Envelope = resp
        .json()
        .await
        .map_err(|e| format!("解析会话响应失败: {}", e))?;
    unwrap_envelope(env, "会话校验失败")
}

/// 刷新令牌 POST /api/auth/refresh
pub async fn refresh(base: &str, refresh_token: &str) -> Result<Value, String> {
    let url = format!("{}/api/auth/refresh", base.trim_end_matches('/'));
    let resp = client()?
        .post(&url)
        .header("Content-Type", "application/json")
        .json(&json!({ "refreshToken": refresh_token }))
        .send()
        .await
        .map_err(|e| format!("连接平台后端失败: {}", e))?;
    let env: Envelope = resp
        .json()
        .await
        .map_err(|e| format!("解析刷新响应失败: {}", e))?;
    unwrap_envelope(env, "刷新会话失败")
}

/// 退出登录 POST /api/auth/logout
pub async fn logout(base: &str, token: &str) -> Result<(), String> {
    let url = format!("{}/api/auth/logout", base.trim_end_matches('/'));
    let resp = client()?
        .post(&url)
        .header("Authorization", format!("Bearer {}", token))
        .send()
        .await
        .map_err(|e| format!("连接平台后端失败: {}", e))?;
    let _: Envelope = resp
        .json()
        .await
        .map_err(|e| format!("解析登出响应失败: {}", e))?;
    Ok(())
}

/// 拉取平台后端版本号 GET /api/health（免鉴权）
pub async fn backend_version(base: &str) -> Result<String, String> {
    let url = format!("{}/api/health", base.trim_end_matches('/'));
    let resp = client()?
        .get(&url)
        .send()
        .await
        .map_err(|e| format!("连接平台后端失败: {}", e))?;
    let v: Value = resp
        .json()
        .await
        .map_err(|e| format!("解析健康检查响应失败: {}", e))?;
    Ok(v.get("version")
        .and_then(|x| x.as_str())
        .unwrap_or("")
        .to_string())
}

/// 拉取平台最新客户端版本清单 GET /api/app/client-version（免鉴权）
/// 返回 { version, downloadUrl, notes }，供客户端「检查更新」使用
pub async fn check_client_update(base: &str) -> Result<Value, String> {
    let url = format!("{}/api/app/client-version", base.trim_end_matches('/'));
    let resp = client()?
        .get(&url)
        .send()
        .await
        .map_err(|e| format!("连接平台后端失败: {}", e))?;
    let env: Envelope = resp
        .json()
        .await
        .map_err(|e| format!("解析更新检查响应失败: {}", e))?;
    unwrap_envelope(env, "检查更新失败")
}

/// 校验开发模式密码 POST /api/auth/dev-mode/verify（商户登录态，所有用户通用）。
/// 成功返回 data：{ ok: bool, message?: string }。
pub async fn verify_dev_mode_password(
    base: &str,
    token: &str,
    password: &str,
) -> Result<Value, String> {
    let url = format!("{}/api/auth/dev-mode/verify", base.trim_end_matches('/'));
    let resp = client()?
        .post(&url)
        .header("Authorization", format!("Bearer {}", token))
        .header("Content-Type", "application/json")
        .json(&json!({ "password": password }))
        .send()
        .await
        .map_err(|e| format!("连接平台后端失败: {}", e))?;
    let env: Envelope = resp
        .json()
        .await
        .map_err(|e| format!("解析校验响应失败: {}", e))?;
    unwrap_envelope(env, "校验开发模式密码失败")
}

/// 通用 multipart 文件上传（经营日报 / 广告上传走此通道）
pub async fn upload_multipart(
    base: &str,
    token: &str,
    path: &str,
    file_field: &str,
    file_name: &str,
    file_bytes: Vec<u8>,
    fields: &[(&str, String)],
) -> Result<Value, String> {
    let url = format!("{}{}", base.trim_end_matches('/'), path);
    let mut form = Form::new();
    let part = Part::bytes(file_bytes).file_name(file_name.to_string());
    form = form.part(file_field.to_string(), part);
    for (k, v) in fields {
        form = form.text(k.to_string(), v.clone());
    }
    let resp = client()?
        .post(&url)
        .header("Authorization", format!("Bearer {}", token))
        .multipart(form)
        .send()
        .await
        .map_err(|e| format!("上传请求失败: {}", e))?;
    let env: Envelope = resp
        .json()
        .await
        .map_err(|e| format!("解析上传响应失败: {}", e))?;
    unwrap_envelope(env, "上传失败")
}

/// 通用带鉴权的 JSON POST（成本上传 / 运营数据入库走此通道）
pub async fn post_json(base: &str, token: &str, path: &str, body: Value) -> Result<Value, String> {
    let url = format!("{}{}", base.trim_end_matches('/'), path);
    let resp = client()?
        .post(&url)
        .header("Authorization", format!("Bearer {}", token))
        .header("Content-Type", "application/json")
        .json(&body)
        .send()
        .await
        .map_err(|e| format!("请求失败: {}", e))?;
    let env: Envelope = resp
        .json()
        .await
        .map_err(|e| format!("解析响应失败: {}", e))?;
    unwrap_envelope(env, "请求失败")
}

/// 平台后端 GET 请求（Bearer 鉴权），返回 data 字段。
/// GET 为幂等读：传输层失败（DNS/连接/TLS/重置等瞬断）自动重试 2 次（退避 0.8s/1.6s），
/// 避免一次网络抖动直接把整条业务流程打断（2026-10-12 实测出现过一次瞬断）。
pub async fn get_json(base: &str, token: &str, path: &str) -> Result<Value, String> {
    let url = format!("{}{}", base.trim_end_matches('/'), path);
    let mut last_err = String::new();
    for attempt in 0..3u32 {
        if attempt > 0 {
            tokio::time::sleep(Duration::from_millis(800 * attempt as u64)).await;
        }
        match client()?
            .get(&url)
            .header("Authorization", format!("Bearer {}", token))
            .send()
            .await
        {
            Ok(resp) => {
                let env: Envelope = resp
                    .json()
                    .await
                    .map_err(|e| format!("解析响应失败: {}", e))?;
                return unwrap_envelope(env, "请求失败");
            }
            Err(e) => {
                last_err = format!("请求失败: {}", e);
            }
        }
    }
    Err(format!("{}（已重试 2 次；请检查网络后重试）", last_err))
}

// ---- 本地采集数据 → 上传文件/报文生成 ----

fn cell_str(v: &Value) -> String {
    v.as_str().unwrap_or("").to_string()
}

fn cell_i64(v: &Value) -> i64 {
    v.as_i64().unwrap_or(0)
}

/// 从本地每日经营数据生成「经营日报」Excel（供 /api/analysis/report/upload）
pub fn build_report_excel(daily: &[Value]) -> Result<Vec<u8>, String> {
    use rust_xlsxwriter::*;
    let mut wb = Workbook::new();
    let ws = wb.add_worksheet();
    ws.set_name("经营日报").map_err(|e| e.to_string())?;
    let headers = [
        "日期", "成交金额", "订单量", "客户数", "访客数", "浏览量", "商品件数",
        "广告花费", "展现数", "点击数", "点击率", "待发货", "待处理售后",
    ];
    for (col, h) in headers.iter().enumerate() {
        ws.write_string(0, col as u16, *h).map_err(|e| e.to_string())?;
    }
    for (i, d) in daily.iter().enumerate() {
        let r = (i + 1) as u32;
        ws.write_string(r, 0, &cell_str(d.get("date").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 1, &cell_str(d.get("sales_amount").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 2, &cell_str(d.get("order_count").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 3, &cell_str(d.get("customer_count").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 4, &cell_str(d.get("visitor_count").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 5, &cell_str(d.get("page_view_count").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 6, &cell_str(d.get("item_sold_count").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 7, &cell_str(d.get("ad_cost").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 8, &cell_str(d.get("ad_impression").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 9, &cell_str(d.get("ad_click").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 10, &cell_str(d.get("ad_ctr").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_number(r, 11, cell_i64(d.get("ship_pending").unwrap_or(&Value::Null)) as f64).map_err(|e| e.to_string())?;
        ws.write_number(r, 12, cell_i64(d.get("aftersale_pending").unwrap_or(&Value::Null)) as f64).map_err(|e| e.to_string())?;
    }
    ws.set_column_width(0, 14).map_err(|e| e.to_string())?;
    wb.save_to_buffer().map_err(|e| e.to_string())
}

/// 从本地每日经营数据生成「广告数据」Excel（供 /api/analysis/ad/upload）
pub fn build_ad_excel(daily: &[Value]) -> Result<Vec<u8>, String> {
    use rust_xlsxwriter::*;
    let mut wb = Workbook::new();
    let ws = wb.add_worksheet();
    ws.set_name("广告数据").map_err(|e| e.to_string())?;
    let headers = ["日期", "广告花费", "展现数", "点击数", "点击率"];
    for (col, h) in headers.iter().enumerate() {
        ws.write_string(0, col as u16, *h).map_err(|e| e.to_string())?;
    }
    for (i, d) in daily.iter().enumerate() {
        let r = (i + 1) as u32;
        ws.write_string(r, 0, &cell_str(d.get("date").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 1, &cell_str(d.get("ad_cost").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 2, &cell_str(d.get("ad_impression").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 3, &cell_str(d.get("ad_click").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
        ws.write_string(r, 4, &cell_str(d.get("ad_ctr").unwrap_or(&Value::Null))).map_err(|e| e.to_string())?;
    }
    ws.set_column_width(0, 14).map_err(|e| e.to_string())?;
    wb.save_to_buffer().map_err(|e| e.to_string())
}
