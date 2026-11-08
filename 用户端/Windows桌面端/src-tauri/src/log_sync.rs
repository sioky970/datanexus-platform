// ==================== 客户端日志异步上报（Windows 桌面端 → Go 平台后端） ====================
// 采集 / 上传过程中本地 emit 的日志（collect_log 事件）同步上报到服务器
//   POST /api/client/logs（商户鉴权，批量追加），供用户本人与管理后台排查问题。
//
// 设计：
//   - 全局队列（std Mutex + VecDeque），各 emit_log 调用点无阻塞地 enqueue。
//   - 后台 tokio 任务周期性从队列批量取出，用平台 token 调用 /api/client/logs 上传；
//     失败则不丢日志（重新入队队首）并等待下一个周期重试，token 过期自动走 ensure 刷新。
//   - 队列设上限防内存无限增长；单条消息截断到 limit，防止超大字段。
// =========================================================================

use std::collections::VecDeque;
use std::sync::Arc;
use std::sync::{Mutex, OnceLock};
use std::time::Duration;

use rusqlite::Connection;
use serde_json::{json, Value};
use tokio::sync::Mutex as TokioMutex;

#[derive(Clone, Debug)]
struct Entry {
    time: String,
    level: String,
    channel: String,
    message: String,
}

fn queue() -> &'static Mutex<VecDeque<Entry>> {
    static Q: OnceLock<Mutex<VecDeque<Entry>>> = OnceLock::new();
    Q.get_or_init(|| Mutex::new(VecDeque::new()))
}

/// 队列上限：超出后丢弃最旧日志，防止内存无限增长
const MAX_QUEUE: usize = 2000;
/// 单条消息最大字节：超出安全截断，防止异步上报时请求体过大
const MAX_MSG_LEN: usize = 1000;
/// 单批上传最大条数
const MAX_BATCH: usize = 100;
/// 后台任务周期（秒）
const FLUSH_INTERVAL_SECS: u64 = 8;

/// 截断字符串到近似 max 字节（粗略，容忍多字节边界误差）。
fn truncate(s: &str, max: usize) -> String {
    if s.len() <= max {
        return s.to_string();
    }
    let mut end = max;
    while end > 0 && !s.is_char_boundary(end) {
        end -= 1;
    }
    s[..end].to_string()
}

/// 非阻塞入队。channel 一般为采集来源（collect_flow / collect_script / collect），
/// level 为日志级别（info / warn / error / success 等）。
pub fn enqueue(channel: &str, level: &str, message: &str) {
    let msg = message.trim();
    if msg.is_empty() {
        return;
    }
    let mut q = queue().lock().unwrap();
    if q.len() >= MAX_QUEUE {
        q.pop_front();
    }
    q.push_back(Entry {
        time: chrono::Local::now().to_rfc3339(),
        level: level.to_string(),
        channel: channel.to_string(),
        message: truncate(msg, MAX_MSG_LEN),
    });
}

/// 取出最多 max 条日志（队首优先）。
fn drain(max: usize) -> Vec<Entry> {
    let mut q = queue().lock().unwrap();
    let n = max.min(q.len());
    q.drain(..n).collect()
}

/// 启动后台上报任务。需要在 setup 中 db 初始化后调用（用 tauri::async_runtime::spawn）。
pub fn start(db: Arc<TokioMutex<Connection>>) -> tauri::async_runtime::JoinHandle<()> {
    tauri::async_runtime::spawn(async move {
        loop {
            tokio::time::sleep(Duration::from_secs(FLUSH_INTERVAL_SECS)).await;
            run_flush(&db).await;
        }
    })
}

async fn run_flush(db: &Arc<TokioMutex<Connection>>) {
    let batch = drain(MAX_BATCH);
    if batch.is_empty() {
        return;
    }
    // 未登录平台时无 token，丢弃日志避免反复失败（登录后会重新开始定期上报）
    let (token, base) = match crate::ensure_datanexus_token_arc(db).await {
        Ok(v) => v,
        Err(_) => {
            // 未登录/会话不可用：本轮不丢弃（放回队首）会持续阻塞后续日志，
            // 因此改为丢弃并打一条 debug 日志即可。
            log::debug!("[日志同步] 未登录平台，跳过本轮 {} 条日志上报", batch.len());
            return;
        }
    };
    let logs: Vec<Value> = batch
        .iter()
        .map(|e| json!({ "time": e.time, "level": e.level, "channel": e.channel, "message": e.message, "runId": "" }))
        .collect();
    let body = json!({ "clientVersion": "", "logs": logs });
    match crate::platform_api::post_json(&base, &token, "/api/client/logs", body).await {
        Ok(_) => log::debug!("[日志同步] 上报 {} 条采集日志成功", batch.len()),
        Err(e) => {
            // 失败：放回队首下轮重试（仅在队列仍有空间时）
            log::debug!("[日志同步] 上报失败，稍后重试: {}", e);
            let mut q = queue().lock().unwrap();
            for entry in batch.into_iter().rev() {
                if q.len() >= MAX_QUEUE {
                    break;
                }
                q.push_front(entry);
            }
        }
    }
}