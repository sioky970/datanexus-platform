// =====================================================================
// dev_bridge.rs · 浏览器开发模式桥（仅 debug 构建启用）
// ---------------------------------------------------------------------
// 背景：开发期希望把客户端 UI 跑在浏览器里（vite dev 页面）调试 ——
// 浏览器 DevTools 更顺手，也便于自动化操作；发布打包仍使用 Tauri UI。
//
// 实现：浏览器里的 invoke() 被前端 shim（src/lib/devbridge/core.ts）
// 转发到 vite 代理 /__bridge/*，落到本模块的本地 HTTP 服务；本模块通过
// Tauri 官方入口 Webview::on_message 复用「完整命令分发」—— 即与打包版
// 执行的是同一份 #[tauri::command] 实现（含 State / ACL / 异步语义），
// 不存在第二份逻辑实现；未来新增命令零改动即可在浏览器中调试。
//
// 端点（仅监听 127.0.0.1，仅 debug 构建）：
//   POST /__bridge/invoke   { cmd, args }      → { ok, data } | { ok, error }
//   POST /__bridge/emit     { event, payload } → 转发到 Tauri 事件总线
//   GET  /__bridge/events                      → SSE 推送 Tauri 事件（listen 兼容）
//   GET  /__bridge/health                      → { ok: true }
//
// 安全边界：仅监听 127.0.0.1；请求须携带 x-datanexus-devbridge 头
// （浏览器跨站请求会因预检被挡）；invoke_key 由本模块从运行期读取注入，
// 与真实 WebView 调用的鉴权路径完全一致。
// =====================================================================

use std::time::Duration;

use tauri::ipc::{
    CallbackFn, InvokeBody, InvokeResponse, InvokeResponseBody, OwnedInvokeResponder,
};
use tauri::webview::InvokeRequest;
use tauri::{AppHandle, Emitter, Listener, Manager};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::{TcpListener, TcpStream};
use tokio::sync::{broadcast, oneshot};

/// 默认监听端口（可经环境变量 DATANEXUS_DEV_BRIDGE_PORT 覆盖）
const DEFAULT_PORT: u16 = 19223;
/// 单条命令等待上限（goto/京东登录等长任务留足余量）
const COMMAND_TIMEOUT: Duration = Duration::from_secs(300);
/// SSE 心跳间隔（防止代理/浏览器空闲断连）
const SSE_PING: Duration = Duration::from_secs(15);
/// 请求必须携带的自定义头（跨站请求会因 CORS 预检被浏览器拦截）
const BRIDGE_HEADER: &str = "x-datanexus-devbridge";

/// 转发给浏览器的事件名（与 UI listen() 订阅面保持一致；新增事件在此追加）
const FORWARD_EVENTS: &[&str] = &[
    "collect_log",       // 采集日志（DataFetchCenter）
    "update_progress",   // 更新下载进度（UpdateDialog）
    "upload_progress",   // 数据上传进度
    "task_status",       // 定时任务状态
    "analysis_progress", // AI 分析进度
];

/// 启动开发桥（在 tauri setup 内调用；仅 debug 构建调用本模块）
pub fn start(app: AppHandle) {
    let port: u16 = std::env::var("DATANEXUS_DEV_BRIDGE_PORT")
        .ok()
        .and_then(|v| v.trim().parse().ok())
        .unwrap_or(DEFAULT_PORT);

    let (tx, _rx) = broadcast::channel::<(String, String)>(512);
    for name in FORWARD_EVENTS {
        let tx = tx.clone();
        // 监听器按事件名注册，回调不携带事件名，这里捕获注册名
        let event_name = name.to_string();
        let _ = app.listen_any(*name, move |ev| {
            let _ = tx.send((event_name.clone(), ev.payload().to_string()));
        });
    }

    tauri::async_runtime::spawn(async move {
        let listener = match TcpListener::bind(("127.0.0.1", port)).await {
            Ok(l) => l,
            Err(e) => {
                log::warn!("[dev-bridge] 启动失败（127.0.0.1:{}）: {}", port, e);
                return;
            }
        };
        log::info!(
            "[dev-bridge] 浏览器开发桥已就绪：http://127.0.0.1:{}（浏览器 UI 经 vite 代理 /__bridge 访问）",
            port
        );
        loop {
            match listener.accept().await {
                Ok((stream, _)) => {
                    let app = app.clone();
                    let tx = tx.clone();
                    tokio::spawn(async move {
                        if let Err(e) = handle_conn(app, tx, stream).await {
                            log::debug!("[dev-bridge] 连接处理结束: {}", e);
                        }
                    });
                }
                Err(e) => {
                    log::debug!("[dev-bridge] accept 失败: {}", e);
                    tokio::time::sleep(Duration::from_millis(50)).await;
                }
            }
        }
    });
}

/// 处理一条 HTTP 连接（极简协议：Connection: close，仅供本地 shim 使用）
async fn handle_conn(
    app: AppHandle,
    tx: broadcast::Sender<(String, String)>,
    mut stream: TcpStream,
) -> std::io::Result<()> {
    let mut buf: Vec<u8> = Vec::with_capacity(8192);
    let mut tmp = [0u8; 8192];
    let header_end = loop {
        if let Some(pos) = find_subslice(&buf, b"\r\n\r\n") {
            break pos + 4;
        }
        if buf.len() > 64 * 1024 {
            return write_json(&mut stream, 400, r#"{"ok":false,"error":"header too large"}"#).await;
        }
        let n = stream.read(&mut tmp).await?;
        if n == 0 {
            return Ok(());
        }
        buf.extend_from_slice(&tmp[..n]);
    };

    let head = String::from_utf8_lossy(&buf[..header_end]).to_string();
    let mut lines = head.split("\r\n");
    let request_line = lines.next().unwrap_or_default();
    let mut parts = request_line.split_whitespace();
    let method = parts.next().unwrap_or_default().to_string();
    let path = parts.next().unwrap_or_default().to_string();

    let mut content_length = 0usize;
    let mut has_bridge_header = false;
    for line in lines {
        if let Some((k, v)) = line.split_once(':') {
            let key = k.trim().to_ascii_lowercase();
            if key == "content-length" {
                content_length = v.trim().parse().unwrap_or(0);
            } else if key == BRIDGE_HEADER {
                has_bridge_header = true;
            }
        }
    }

    // 只读探活不需要自定义头；其余端点必须携带（本机 shim/代理会带）
    let needs_header = path != "/__bridge/health";
    if needs_header && !has_bridge_header {
        return write_json(
            &mut stream,
            403,
            r#"{"ok":false,"error":"missing x-datanexus-devbridge header"}"#,
        )
        .await;
    }

    let mut body = buf[header_end..].to_vec();
    while body.len() < content_length {
        let n = stream.read(&mut tmp).await?;
        if n == 0 {
            break;
        }
        body.extend_from_slice(&tmp[..n]);
    }
    if content_length > 0 && body.len() > content_length {
        body.truncate(content_length);
    }

    match (method.as_str(), path.as_str()) {
        ("GET", "/__bridge/health") => {
            write_json(&mut stream, 200, r#"{"ok":true,"bridge":"datanexus-dev"}"#).await
        }
        ("POST", "/__bridge/invoke") => {
            let req: serde_json::Value = match serde_json::from_slice(&body) {
                Ok(v) => v,
                Err(e) => {
                    return write_json(
                        &mut stream,
                        400,
                        &serde_json::json!({ "ok": false, "error": format!("请求体解析失败: {}", e) })
                            .to_string(),
                    )
                    .await
                }
            };
            let cmd = req
                .get("cmd")
                .and_then(|v| v.as_str())
                .unwrap_or_default()
                .to_string();
            if cmd.is_empty() {
                return write_json(&mut stream, 400, r#"{"ok":false,"error":"cmd 不能为空"}"#).await;
            }
            let args = req
                .get("args")
                .cloned()
                .unwrap_or_else(|| serde_json::json!({}));
            let resp = invoke_command(&app, cmd, args).await;
            let payload = match resp {
                Ok(data) => serde_json::json!({ "ok": true, "data": data }),
                Err(err) => serde_json::json!({ "ok": false, "error": err }),
            };
            write_json(&mut stream, 200, &payload.to_string()).await
        }
        ("POST", "/__bridge/emit") => {
            if let Ok(v) = serde_json::from_slice::<serde_json::Value>(&body) {
                if let Some(name) = v.get("event").and_then(|x| x.as_str()) {
                    let payload = v
                        .get("payload")
                        .cloned()
                        .unwrap_or(serde_json::Value::Null);
                    let _ = app.emit(name, payload);
                }
            }
            write_json(&mut stream, 200, r#"{"ok":true}"#).await
        }
        ("GET", "/__bridge/events") => stream_events(tx, stream).await,
        _ => write_json(&mut stream, 404, r#"{"ok":false,"error":"not found"}"#).await,
    }
}

/// 经 Tauri 官方 IPC 入口分发命令（复用 generate_handler 完整分发）
async fn invoke_command(
    app: &AppHandle,
    cmd: String,
    args: serde_json::Value,
) -> Result<serde_json::Value, serde_json::Value> {
    let webview = match app.get_webview_window("main") {
        Some(w) => w.as_ref().clone(),
        None => {
            return Err(serde_json::Value::String(
                "主窗口不存在，无法分发命令".to_string(),
            ))
        }
    };
    let url = app
        .config()
        .build
        .dev_url
        .clone()
        .unwrap_or_else(|| {
            tauri::Url::parse("http://localhost:1420").expect("默认 devUrl 解析失败")
        });

    let (tx, rx) = oneshot::channel::<InvokeResponse>();
    let responder: Box<OwnedInvokeResponder<tauri::Wry>> =
        Box::new(move |_webview, _cmd, response, _callback, _error| {
            let _ = tx.send(response);
        });

    webview.on_message(
        InvokeRequest {
            cmd: cmd.clone(),
            callback: CallbackFn(0),
            error: CallbackFn(1),
            url,
            body: InvokeBody::Json(args),
            headers: tauri::http::HeaderMap::new(),
            invoke_key: app.invoke_key().to_string(),
        },
        responder,
    );

    let response = tokio::time::timeout(COMMAND_TIMEOUT, rx)
        .await
        .map_err(|_| {
            serde_json::Value::String(format!(
                "命令 {} 执行超时（{}s）",
                cmd,
                COMMAND_TIMEOUT.as_secs()
            ))
        })?
        .map_err(|_| serde_json::Value::String(format!("命令 {} 无响应", cmd)))?;

    match response {
        InvokeResponse::Ok(body) => match body {
            InvokeResponseBody::Json(s) => {
                Ok(serde_json::from_str(&s).unwrap_or(serde_json::Value::String(s)))
            }
            InvokeResponseBody::Raw(_) => Err(serde_json::Value::String(
                "暂不支持二进制响应".to_string(),
            )),
        },
        InvokeResponse::Err(err) => Err(err.0),
    }
}

/// SSE：把 Tauri 事件推给浏览器（EventSource）
async fn stream_events(
    tx: broadcast::Sender<(String, String)>,
    mut stream: TcpStream,
) -> std::io::Result<()> {
    stream
        .write_all(
            b"HTTP/1.1 200 OK\r\nContent-Type: text/event-stream; charset=utf-8\r\nCache-Control: no-cache\r\nConnection: keep-alive\r\nAccess-Control-Allow-Origin: *\r\n\r\n: connected\n\n",
        )
        .await?;
    stream.flush().await?;

    let mut rx = tx.subscribe();
    loop {
        match tokio::time::timeout(SSE_PING, rx.recv()).await {
            Ok(Ok((event, payload))) => {
                let frame = format!(
                    "data: {{\"event\":{},\"payload\":{}}}\n\n",
                    serde_json::Value::String(event),
                    payload
                );
                if stream.write_all(frame.as_bytes()).await.is_err() {
                    return Ok(());
                }
            }
            Ok(Err(broadcast::error::RecvError::Lagged(_))) => continue,
            Ok(Err(broadcast::error::RecvError::Closed)) => return Ok(()),
            Err(_) => {
                // 心跳，防止代理/浏览器空闲断连
                if stream.write_all(b": ping\n\n").await.is_err() {
                    return Ok(());
                }
            }
        }
        if stream.flush().await.is_err() {
            return Ok(());
        }
    }
}

/// 输出一个 JSON 响应（Connection: close）
async fn write_json(stream: &mut TcpStream, status: u16, body: &str) -> std::io::Result<()> {
    let reason = match status {
        200 => "OK",
        400 => "Bad Request",
        403 => "Forbidden",
        _ => "Not Found",
    };
    let head = format!(
        "HTTP/1.1 {} {}\r\nContent-Type: application/json; charset=utf-8\r\nContent-Length: {}\r\nAccess-Control-Allow-Origin: *\r\nConnection: close\r\n\r\n",
        status,
        reason,
        body.len()
    );
    stream.write_all(head.as_bytes()).await?;
    stream.write_all(body.as_bytes()).await?;
    stream.flush().await?;
    let _ = stream.shutdown().await;
    Ok(())
}

/// 在字节串中查找子串位置（用于定位请求头结束）
fn find_subslice(haystack: &[u8], needle: &[u8]) -> Option<usize> {
    haystack.windows(needle.len()).position(|w| w == needle)
}