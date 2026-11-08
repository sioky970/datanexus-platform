// =====================================================================
// sidecar_manager.rs · Windows 客户端采集 sidecar 生命周期管理
// ---------------------------------------------------------------------
// 依据 AGENTS.md「采集引擎统一约定（2026-09-27）」：
//   - 拉起 Node + Playwright 采集 sidecar 子进程，注入本地 token 与 profile 目录
//   - 读取 sidecar stdout 握手行 `SIDECAR_READY {...}` 获知实际监听端口
//   - 调 /status（带 token）完成启动探活与鉴权校验
//   - 子进程异常退出时按退避策略自动重启（上限 MAX_RESTART 次）
//   - 捕获 stdout/stderr 到内存日志环，供前端展示与排障
//   - 主程序退出时优雅关闭（POST /shutdown），超时兜底强杀
//
// 浏览器与采集动作全部在 sidecar 内完成，本模块不驱动浏览器。
// =====================================================================

use std::collections::VecDeque;
use std::path::{Path, PathBuf};
use std::process::Stdio;
use std::sync::Arc;
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use serde::Serialize;
use tauri::{AppHandle, Manager};
use tokio::io::{AsyncBufReadExt, BufReader};
use tokio::process::{Child, Command};
use tokio::sync::Mutex as TokioMutex;

/// sidecar 就绪后向 stdout 输出的握手行前缀
const READY_PREFIX: &str = "SIDECAR_READY ";
/// 内存日志环上限
const MAX_LOG_LINES: usize = 500;
/// 等待 sidecar 就绪的总时限
const READY_TIMEOUT: Duration = Duration::from_secs(40);
/// 异常退出后的自动重启上限
const MAX_RESTART: u32 = 5;
/// 子进程存活轮询间隔
const WATCH_INTERVAL: Duration = Duration::from_secs(1);

#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

/// 暴露给前端的 sidecar 状态
#[derive(Debug, Clone, Default, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SidecarStatus {
    pub running: bool,
    pub healthy: bool,
    pub pid: Option<u32>,
    pub port: Option<u16>,
    pub version: Option<String>,
    pub restarts: u32,
    pub last_error: Option<String>,
}

struct Inner {
    child: Option<Child>,
    status: SidecarStatus,
    /// 本地 HTTP 鉴权 token（每次 start 重新生成，仅存活于内存）
    token: String,
    /// 传给 sidecar 的运行环境变量（平台地址/商户 token/京东账号标识等），
    /// 重启时复用同一份
    env: Vec<(String, String)>,
    logs: VecDeque<String>,
    /// 主程序主动停止中；为真时 supervisor 不做重启
    stopping: bool,
    /// 每次 start 递增，用于让上一轮 supervisor 自行退出，避免重复守护
    supervisor_seq: u64,
}

/// sidecar 生命周期管理器（Clone 即共享同一内部状态）
#[derive(Clone)]
pub struct SidecarManager {
    inner: Arc<TokioMutex<Inner>>,
}

impl Default for SidecarManager {
    fn default() -> Self {
        Self::new()
    }
}

impl SidecarManager {
    pub fn new() -> Self {
        Self {
            inner: Arc::new(TokioMutex::new(Inner {
                child: None,
                status: SidecarStatus::default(),
                token: String::new(),
                env: Vec::new(),
                logs: VecDeque::new(),
                stopping: false,
                supervisor_seq: 0,
            })),
        }
    }

    pub async fn status(&self) -> SidecarStatus {
        self.inner.lock().await.status.clone()
    }

    pub async fn logs(&self, tail: usize) -> Vec<String> {
        let g = self.inner.lock().await;
        let len = g.logs.len();
        let n = if tail == 0 || tail > len { len } else { tail };
        g.logs.iter().skip(len - n).cloned().collect()
    }

    /// 启动 sidecar 并等待就绪；已在运行时直接返回当前状态。
    /// `env` 为需要注入 sidecar 的运行环境（平台地址 / 商户 token / 京东账号标识等），
    /// 由调用方从本地配置与会话读取后传入；崩溃重启时复用同一份。
    pub async fn start(
        &self,
        app: &AppHandle,
        env: Vec<(String, String)>,
    ) -> Result<SidecarStatus, String> {
        {
            let g = self.inner.lock().await;
            // 仅当「进程在且已完成握手（port 已知）」才算已就绪，可直接复用；
            // running=true 但 port 为空 = 有启动流程正在飞（或残留中间态），
            // 此时不能当作已启动直接返回 Ok，否则调用方会拿到不可用状态
            if g.status.running && g.status.port.is_some() {
                return Ok(g.status.clone());
            }
            if g.status.running {
                // 已有启动流程在执行：等待其就绪结果，避免重复拉起进程
                drop(g);
                let port = self.wait_ready(READY_TIMEOUT).await?;
                self.verify(port).await?;
                return Ok(self.status().await);
            }
        }

        let dir = resolve_sidecar_dir(app)?;
        let seq = {
            let mut g = self.inner.lock().await;
            g.stopping = false;
            g.status = SidecarStatus::default();
            g.token = generate_token();
            g.env = env;
            g.supervisor_seq += 1;
            g.supervisor_seq
        };

        // 启动失败时清理残留状态并杀掉半启动进程：否则 running=true + port=None 的
        // 死状态会让后续所有 request 报「未在运行」；last_error 保留失败原因供排障
        if let Err(e) = self.spawn_once(app, &dir, seq).await {
            let mut g = self.inner.lock().await;
            g.status = SidecarStatus::default();
            g.status.last_error = Some(e.clone());
            return Err(e);
        }

        let port = match self.wait_ready(READY_TIMEOUT).await {
            Ok(p) => p,
            Err(e) => {
                let mut g = self.inner.lock().await;
                if let Some(mut c) = g.child.take() {
                    let _ = c.kill();
                }
                g.status = SidecarStatus::default();
                g.status.last_error = Some(e.clone());
                return Err(e);
            }
        };
        if let Err(e) = self.verify(port).await {
            let mut g = self.inner.lock().await;
            if let Some(mut c) = g.child.take() {
                let _ = c.kill();
            }
            g.status = SidecarStatus::default();
            g.status.last_error = Some(e.clone());
            return Err(e);
        }

        let mgr = self.clone();
        let app_handle = app.clone();
        tauri::async_runtime::spawn(async move {
            supervise(mgr, app_handle, dir, seq).await;
        });

        log::info!("[sidecar] 采集 sidecar 已就绪，端口 {}", port);
        Ok(self.status().await)
    }

    /// 优雅停止 sidecar；不阻断调用方（失败仅记录日志）。
    pub async fn stop(&self) {
        let (child, port, token) = {
            let mut g = self.inner.lock().await;
            g.stopping = true;
            // 递增序号让当前 supervisor 立即失效退出
            g.supervisor_seq += 1;
            (g.child.take(), g.status.port, g.token.clone())
        };

        let Some(mut child) = child else {
            let mut g = self.inner.lock().await;
            g.status = SidecarStatus::default();
            g.stopping = false;
            return;
        };

        // 优先经本地接口优雅关闭
        if let Some(port) = port {
            if let Ok(client) = reqwest::Client::builder()
                .timeout(Duration::from_secs(3))
                .build()
            {
                let _ = client
                    .post(format!("http://127.0.0.1:{}/shutdown", port))
                    .header("x-sidecar-token", &token)
                    .send()
                    .await;
            }
            for _ in 0..10 {
                if matches!(child.try_wait(), Ok(Some(_))) {
                    break;
                }
                tokio::time::sleep(Duration::from_millis(200)).await;
            }
        }

        // 兜底强杀
        if !matches!(child.try_wait(), Ok(Some(_))) {
            let _ = child.kill().await;
        }

        let mut g = self.inner.lock().await;
        g.child = None;
        g.status = SidecarStatus::default();
        g.stopping = false;
        Self::push_log_locked(&mut g, "[sidecar] 采集 sidecar 已停止");
        log::info!("[sidecar] 采集 sidecar 已停止");
    }

    /// 向 sidecar 的本地接口发起请求（自动带上鉴权头），返回响应体中的 data 字段。
    /// 用于把「触发采集 / 查询进度 / 推送 token」等能力经 Rust 暴露给前端，
    /// 前端无需（也无法）直接访问 sidecar 的端口与 token。
    pub async fn request(
        &self,
        method: &str,
        path: &str,
        body: Option<serde_json::Value>,
    ) -> Result<serde_json::Value, String> {
        self.request_with_timeout(method, path, body, 30).await
    }

    /// 同 request，但允许调用方指定超时秒数（如流程编辑器的 goto 需放宽到 90s）。
    pub async fn request_with_timeout(
        &self,
        method: &str,
        path: &str,
        body: Option<serde_json::Value>,
        timeout_secs: u64,
    ) -> Result<serde_json::Value, String> {
        let (port, token, running) = {
            let g = self.inner.lock().await;
            (g.status.port, g.token.clone(), g.status.running)
        };
        if !running || port.is_none() {
            return Err("采集 sidecar 未在运行，请先启动".to_string());
        }
        let url = format!("http://127.0.0.1:{}{}", port.unwrap(), path);
        let client = reqwest::Client::builder()
            .timeout(Duration::from_secs(timeout_secs))
            .build()
            .map_err(|e| format!("创建 HTTP 客户端失败: {}", e))?;
        let mut req = client.request(
            reqwest::Method::from_bytes(method.as_bytes())
                .map_err(|e| format!("非法 HTTP 方法: {}", e))?,
            &url,
        );
        req = req.header("x-sidecar-token", &token);
        if let Some(b) = body {
            req = req.json(&b);
        }
        let resp = req
            .send()
            .await
            .map_err(|e| format!("调用采集 sidecar 失败: {}", e))?;
        let status = resp.status();
        let json: serde_json::Value = resp
            .json()
            .await
            .map_err(|e| format!("解析采集 sidecar 响应失败: {}", e))?;
        if !status.is_success() || json.get("ok").and_then(|v| v.as_bool()) == Some(false) {
            let msg = json
                .get("error")
                .and_then(|v| v.as_str())
                .unwrap_or("未知错误");
            return Err(format!("采集 sidecar 返回 {}: {}", status.as_u16(), msg));
        }
        Ok(json.get("data").cloned().unwrap_or(serde_json::Value::Null))
    }

    // ── 内部实现 ──

    /// 拉起一个 sidecar 子进程（不含就绪等待），并接管其日志输出。
    async fn spawn_once(&self, app: &AppHandle, dir: &Path, seq: u64) -> Result<(), String> {
        let token = { self.inner.lock().await.token.clone() };
        let profiles_dir = app
            .path()
            .app_data_dir()
            .map_err(|e| format!("无法获取 app_data_dir: {}", e))?
            .join("jd-profiles");
        let node_bin = resolve_node_bin(app);
        let extra_env = { self.inner.lock().await.env.clone() };

        let mut cmd = Command::new(&node_bin);
        cmd.arg("src/main.js")
            .current_dir(dir)
            .env("SIDECAR_PORT", "0")
            .env("SIDECAR_TOKEN", &token)
            .env("PROFILES_DIR", &profiles_dir)
            .stdin(Stdio::null())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .kill_on_drop(true);
        // 平台地址 / 商户 token / 京东账号标识等由调用方从本地配置与会话注入
        for (k, v) in &extra_env {
            cmd.env(k, v);
        }
        // 生产态（安装包 resources）注入打包 Chromium：Playwright 按 `chromium-<ver>`
        // 目录名在 PLAYWRIGHT_BROWSERS_PATH 父目录下查找；dev 态不注入，走本机 ms-playwright
        // （dev 的 resource_dir 指向 target/debug，若存在 prepare-package 产物会被误判为安装包，
        //   导致 Playwright 去 target/debug/browser 找 winldd 等辅助组件而报 400）
        if !cfg!(debug_assertions) {
            if let Ok(res) = app.path().resource_dir() {
                let browser_dir = res.join("browser");
                let bundled_sidecar = res.join("playwright-sidecar").join("src").join("main.js");
                let has_chromium = browser_dir
                    .read_dir()
                    .map(|mut it| it.next().is_some())
                    .unwrap_or(false);
                if bundled_sidecar.is_file() && has_chromium {
                    cmd.env("PLAYWRIGHT_BROWSERS_PATH", browser_dir);
                }
            }
        }
        #[cfg(windows)]
        cmd.creation_flags(CREATE_NO_WINDOW);

        let mut child = cmd.spawn().map_err(|e| {
            format!(
                "启动采集 sidecar 失败（node 可执行文件 `{}`，可经环境变量 DATANEXUS_NODE_BIN 指定）: {}",
                node_bin, e
            )
        })?;
        let pid = child.id();

        if let Some(stdout) = child.stdout.take() {
            let mgr = self.clone();
            tauri::async_runtime::spawn(async move {
                let mut lines = BufReader::new(stdout).lines();
                while let Ok(Some(line)) = lines.next_line().await {
                    let ready = parse_ready_line(&line);
                    mgr.push_log(&line).await;
                    if let Some((port, version)) = ready {
                        let mut g = mgr.inner.lock().await;
                        if g.supervisor_seq == seq {
                            g.status.port = Some(port);
                            g.status.version = version;
                            g.status.pid = pid;
                        }
                    }
                }
            });
        }

        if let Some(stderr) = child.stderr.take() {
            let mgr = self.clone();
            tauri::async_runtime::spawn(async move {
                let mut lines = BufReader::new(stderr).lines();
                while let Ok(Some(line)) = lines.next_line().await {
                    mgr.push_log(&format!("[stderr] {}", line)).await;
                }
            });
        }

        {
            let mut g = self.inner.lock().await;
            g.child = Some(child);
            g.status.running = true;
            g.status.healthy = false;
            g.status.pid = pid;
            g.status.port = None;
        }
        log::info!("[sidecar] 已拉起采集 sidecar 子进程 pid={:?}", pid);
        Ok(())
    }

    /// 等待握手行报告端口
    async fn wait_ready(&self, timeout: Duration) -> Result<u16, String> {
        let deadline = tokio::time::Instant::now() + timeout;
        loop {
            {
                let mut g = self.inner.lock().await;
                if let Some(port) = g.status.port {
                    return Ok(port);
                }
                if !g.status.running {
                    return Err("采集 sidecar 在就绪前已退出，请查看日志".to_string());
                }
                // 子进程已退出但握手行未出现（如依赖缺失秒退）→ 立即失败并给出退出码，
                // 避免 40s 假等待期间 running=true/port=None 造成「未在运行」误报
                if let Some(child) = g.child.as_mut() {
                    if let Ok(Some(status)) = child.try_wait() {
                        let msg = format!("采集 sidecar 启动后立即退出（{}），请查看日志", status);
                        g.status.running = false;
                        g.status.healthy = false;
                        g.status.port = None;
                        g.status.last_error = Some(msg.clone());
                        SidecarManager::push_log_locked(&mut g, &format!("[sidecar] {}", msg));
                        return Err(msg);
                    }
                }
            }
            if tokio::time::Instant::now() >= deadline {
                return Err(format!(
                    "等待采集 sidecar 就绪超时（{}s）",
                    timeout.as_secs()
                ));
            }
            tokio::time::sleep(Duration::from_millis(200)).await;
        }
    }

    /// 带 token 调 /status，同时验证探活与鉴权注入是否正确
    async fn verify(&self, port: u16) -> Result<(), String> {
        let token = { self.inner.lock().await.token.clone() };
        let client = reqwest::Client::builder()
            .timeout(Duration::from_secs(8))
            .build()
            .map_err(|e| format!("创建 HTTP 客户端失败: {}", e))?;
        let resp = client
            .get(format!("http://127.0.0.1:{}/status", port))
            .header("x-sidecar-token", &token)
            .send()
            .await
            .map_err(|e| format!("采集 sidecar 探活请求失败: {}", e))?;
        if !resp.status().is_success() {
            return Err(format!(
                "采集 sidecar 探活返回 {}（token 注入可能不一致）",
                resp.status()
            ));
        }
        {
            let mut g = self.inner.lock().await;
            g.status.healthy = true;
        }
        Ok(())
    }

    async fn push_log(&self, line: &str) {
        let mut g = self.inner.lock().await;
        Self::push_log_locked(&mut g, line);
    }

    fn push_log_locked(g: &mut Inner, line: &str) {
        g.logs.push_back(line.to_string());
        if g.logs.len() > MAX_LOG_LINES {
            let overflow = g.logs.len() - MAX_LOG_LINES;
            g.logs.drain(0..overflow);
        }
    }
}

/// 守护任务：监听子进程退出，按策略自动重启；被 stop() 或新一轮 start() 取代时退出。
async fn supervise(mgr: SidecarManager, app: AppHandle, dir: PathBuf, seq: u64) {
    loop {
        tokio::time::sleep(WATCH_INTERVAL).await;

        let exited = {
            let mut g = mgr.inner.lock().await;
            if g.supervisor_seq != seq {
                return; // 已被新一轮 start 取代
            }
            let Some(child) = g.child.as_mut() else {
                return; // 已被 stop()
            };
            match child.try_wait() {
                Ok(Some(status)) => Some(format!("退出码/信号: {}", status)),
                Ok(None) => None,
                Err(e) => Some(format!("wait 探测失败: {}", e)),
            }
        };

        let Some(reason) = exited else { continue };

        let attempt = {
            let mut g = mgr.inner.lock().await;
            if g.supervisor_seq != seq {
                return;
            }
            g.child = None;
            g.status.running = false;
            g.status.healthy = false;
            g.status.port = None;
            if g.stopping {
                return;
            }
            if g.status.restarts >= MAX_RESTART {
                let msg = format!(
                    "采集 sidecar 异常退出（{}），已达自动重启上限 {} 次，停止重试",
                    reason, MAX_RESTART
                );
                g.status.last_error = Some(msg.clone());
                SidecarManager::push_log_locked(&mut g, &format!("[sidecar] {}", msg));
                log::error!("[sidecar] {}", msg);
                return;
            }
            g.status.restarts += 1;
            g.status.last_error = Some(format!("异常退出（{}），正在自动重启", reason));
            g.status.restarts
        };

        log::warn!(
            "[sidecar] 子进程异常退出（{}），第 {} 次自动重启",
            reason,
            attempt
        );
        tokio::time::sleep(Duration::from_secs(2)).await;

        if let Err(e) = mgr.spawn_once(&app, &dir, seq).await {
            let mut g = mgr.inner.lock().await;
            g.status.last_error = Some(e.clone());
            SidecarManager::push_log_locked(&mut g, &format!("[sidecar] 重启失败: {}", e));
            log::error!("[sidecar] 重启失败: {}", e);
            return;
        }

        match mgr.wait_ready(READY_TIMEOUT).await {
            Ok(port) => {
                if let Err(e) = mgr.verify(port).await {
                    let mut g = mgr.inner.lock().await;
                    g.status.last_error = Some(e.clone());
                    log::error!("[sidecar] 重启后探活失败: {}", e);
                } else {
                    log::info!("[sidecar] 第 {} 次重启成功，端口 {}", attempt, port);
                }
            }
            Err(e) => {
                let mut g = mgr.inner.lock().await;
                g.status.last_error = Some(e.clone());
                log::error!("[sidecar] 重启后就绪等待失败: {}", e);
            }
        }
    }
}

/// 解析握手行 `SIDECAR_READY {"port":..,"version":"..","pid":..}`
fn parse_ready_line(line: &str) -> Option<(u16, Option<String>)> {
    let rest = line.strip_prefix(READY_PREFIX)?;
    let v: serde_json::Value = serde_json::from_str(rest.trim()).ok()?;
    let port = v.get("port").and_then(|p| p.as_u64())? as u16;
    let version = v
        .get("version")
        .and_then(|x| x.as_str())
        .map(|s| s.to_string());
    Some((port, version))
}

/// 定位 sidecar 目录：debug 构建优先源码目录（改一行采集脚本即时生效，无需重编译），
/// 否则用安装包 resources；仅在生产（release）走 resources → 源码目录回退链。
fn resolve_sidecar_dir(app: &AppHandle) -> Result<PathBuf, String> {
    // 开发态：源码目录（用户端/Windows桌面端/sidecar/playwright-sidecar）。
    // 注意 sidecar 刻意放在 src-tauri 之外——tauri dev 默认监听整个 src-tauri 树，
    // 若 sidecar 在其内，改一行采集脚本都会触发 Rust 重建（实测 .taurignore 不生效）。
    // ⚠️ 必须先于 resource_dir 检查：tauri dev 会把 resources 拷到 target/debug，
    // dev 下 resource_dir() 指向 target/debug，那里是构建时的陈旧快照（2026-10-12 实证）。
    if cfg!(debug_assertions) {
        let dev = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
            .join("..")
            .join("sidecar")
            .join("playwright-sidecar");
        if dev.join("src").join("main.js").is_file() {
            return Ok(dev);
        }
    }
    if let Ok(res) = app.path().resource_dir() {
        let prod = res.join("playwright-sidecar");
        if prod.join("src").join("main.js").is_file() {
            return Ok(prod);
        }
    }
    let dev = PathBuf::from(env!("CARGO_MANIFEST_DIR"))
        .join("..")
        .join("sidecar")
        .join("playwright-sidecar");
    if dev.join("src").join("main.js").is_file() {
        return Ok(dev);
    }
    Err(format!(
        "未找到采集 sidecar 目录（已检查安装包 resources/playwright-sidecar 与源码目录 {}）",
        dev.display()
    ))
}

/// node 可执行文件：优先安装包内置（resources/node/node.exe），其次环境变量
/// DATANEXUS_NODE_BIN，最后 PATH 上的 node（开发态）。
fn resolve_node_bin(app: &AppHandle) -> String {
    if let Ok(res) = app.path().resource_dir() {
        let bundled = res.join("node").join("node.exe");
        if bundled.is_file() {
            return bundled.to_string_lossy().to_string();
        }
    }
    std::env::var("DATANEXUS_NODE_BIN").unwrap_or_else(|_| "node".to_string())
}

/// 生成本地 IPC 鉴权 token（splitmix64 混淆 时间/进程/栈地址，仅用于本机接口隔离）
fn generate_token() -> String {
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_nanos() as u64)
        .unwrap_or(0);
    let stack_addr = &nanos as *const u64 as u64;
    let mut x = nanos ^ ((std::process::id() as u64) << 32) ^ stack_addr;

    let mut out = String::with_capacity(32);
    for _ in 0..4 {
        x = x.wrapping_add(0x9E37_79B9_7F4A_7C15);
        let mut z = x;
        z = (z ^ (z >> 30)).wrapping_mul(0xBF58_476D_1CE4_E5B9);
        z = (z ^ (z >> 27)).wrapping_mul(0x94D0_49BB_1331_11EB);
        z ^= z >> 31;
        out.push_str(&format!("{:016x}", z));
    }
    out
}
