//! 文件日志后端
//!
//! `log` crate 只提供日志门面（`log::info!` 等宏），本身不落盘；
//! 本模块提供一个写文件的 `log::Log` 实现，在应用启动时（`lib::run()`）初始化，
//! 使连接 / 采集链路的全部日志写入
//! `%APPDATA%\com.datanexus.app\logs\datanexus.log`，方便后续排查连接或采集失败问题。

use log::{LevelFilter, Log, Metadata, Record};
use std::fs::{self, OpenOptions};
use std::io::Write;
use std::path::PathBuf;
use std::sync::Mutex;

/// 日志文件落盘目录（与 WebView2 profile 同根：`%APPDATA%\com.datanexus.app\logs`）
fn log_dir() -> PathBuf {
    std::env::var_os("APPDATA")
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("."))
        .join("com.datanexus.app")
        .join("logs")
}

/// 写文件的日志后端（行级加锁，逐条 flush，保证崩溃前日志不丢）
struct FileLogger {
    file: Mutex<fs::File>,
}

impl Log for FileLogger {
    fn enabled(&self, metadata: &Metadata) -> bool {
        metadata.level() <= log::max_level()
    }

    fn log(&self, record: &Record) {
        if !self.enabled(record.metadata()) {
            return;
        }
        let line = format!(
            "[{}] [{}] [{}:{}] {}",
            chrono::Local::now().format("%Y-%m-%d %H:%M:%S%.3f"),
            record.level(),
            record.file().unwrap_or("<unknown>"),
            record.line().unwrap_or(0),
            record.args()
        );
        if let Ok(mut f) = self.file.lock() {
            let _ = writeln!(f, "{}", line);
            let _ = f.flush();
        }
    }

    fn flush(&self) {
        if let Ok(mut f) = self.file.lock() {
            let _ = f.flush();
        }
    }
}

/// 初始化文件日志后端（幂等；重复调用由 `log::set_boxed_logger` 自动忽略）。
/// 日志文件按追加模式写入，保留历史便于回溯；单条日志带时间戳 / 级别 / 源码位置。
pub fn init_file_logger() {
    let dir = log_dir();
    if let Err(e) = fs::create_dir_all(&dir) {
        eprintln!("[logging] 无法创建日志目录 {}: {}", dir.display(), e);
        return;
    }
    let path = dir.join("datanexus.log");
    let file = OpenOptions::new()
        .create(true)
        .append(true)
        .open(&path);
    let file = match file {
        Ok(f) => f,
        Err(e) => {
            eprintln!("[logging] 无法打开日志文件 {}: {}", path.display(), e);
            return;
        }
    };

    let logger = FileLogger {
        file: Mutex::new(file),
    };
    // 已存在后端时返回 Err，忽略（保持既有配置）
    if log::set_boxed_logger(Box::new(logger)).is_ok() {
        log::set_max_level(LevelFilter::Debug);
    }
    log::info!("[logging] 日志后端已初始化: {}", path.display());
}
