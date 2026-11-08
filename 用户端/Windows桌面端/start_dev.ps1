# 启动 tauri dev（分离进程，脱离终端生命周期）；输出重定向到日志供轮询
$env:CARGO_TARGET_DIR = "C:\Users\97066\AppData\Local\Temp\dnx-target"
$log = "E:\项目\DataNexus\用户端\Windows桌面端\dev_log.txt"
Set-Content -Path $log -Value ("START " + (Get-Date -Format 'HH:mm:ss')) -Encoding utf8
try {
    npm.cmd run tauri:dev *>> $log
    Add-Content -Path $log -Value ("EXIT " + $LASTEXITCODE) -Encoding utf8
} catch {
    Add-Content -Path $log -Value ("ERR " + $_.Exception.Message) -Encoding utf8
}
