// Windows 桌面 GUI 程序：始终以窗口子系统运行，隐藏黑色控制台窗口（含 debug 构建）。
#![cfg_attr(windows, windows_subsystem = "windows")]

fn main() {
    tauri_app_lib::run()
}
