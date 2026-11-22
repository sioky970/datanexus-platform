# 运维凭证（仅私人仓库）

> 本目录只允许存放在**私人仓库**。公开仓库严禁存放任何密钥、私钥或证书。

## SSH 私钥：`SSH/lhins-ex4xbjqa.pem`

| 项 | 值 |
|---|---|
| 实例 ID | `lhins-ex4xbjqa` |
| 公网 IP | `82.156.147.251` |
| 私网 IP | `10.2.0.12` |
| 地域 | 北京六区（`ap-beijing-6`） |
| 系统 | Ubuntu Server 26.04 LTS 64bit |
| 配置 | 4 核 4G / 60G SSD |
| 登录用户 | `ubuntu` |
| 密钥对 | `datanexus_bj_20261123`（`lhkp-164b6ujm`） |
| 用途 | **Ubuntu 客户端开发测试用** |
| 备份时间 | 2026-11-23 |

登录：

```bash
ssh -i lhins-ex4xbjqa.pem ubuntu@82.156.147.251
```

注意事项：

- 绑定密钥对后密码登录已失效，只能使用本私钥登录。
- 私钥一旦泄露，立即在 Lighthouse 控制台解绑并删除该密钥对，重新生成。
- 禁止复制到公开仓库、公开聊天、工单或截图中。

## SSH 私钥：`SSH/lhins-5yr06emm.pem`

| 项 | 值 |
|---|---|
| 实例 ID | `lhins-5yr06emm` |
| 公网 IP | `49.233.176.207` |
| 私网 IP | `10.2.4.8` |
| 地域 | 北京七区（`ap-beijing-7`） |
| 系统 | Ubuntu Server 26.04 LTS 64bit |
| 配置 | 2 核 2G / 50G SSD |
| 登录用户 | `ubuntu` |
| 密钥对 | `datanexus_bj2_20261123`（`lhkp-dp868yby`） |
| 用途 | **Ubuntu 客户端测试机** |
| 备份时间 | 2026-11-23 |

登录：

```bash
ssh -i lhins-5yr06emm.pem ubuntu@49.233.176.207
```

说明：系统为 2026-11-12 创建的近乎全新环境，无 Docker、无 Node/Go/Rust，除腾讯云组件外无额外服务。

## DeepSeek Harness 部署（lhins-5yr06emm）

| 项 | 值 |
|---|---|
| 版本 | `@deepseek-ai/dsh@0.2.2-rc.5`（开源 npm 包） |
| Node | v24.22.3（`/usr/local/lib/nodejs/`） |
| 服务 | `dsh.service`（systemd，开机自启） |
| 监听 | `127.0.0.1:3080`（未开放公网） |
| 工作目录 | `/home/ubuntu/workspace` |
| 模型路由 | SiliconFlow（`openai-completions`） |
| 默认模型 | `deepseek-ai/DeepSeek-V4.1-Flash` |
| 备用模型 | `deepseek-ai/DeepSeek-V4-Pro` |
| 凭据 | 服务器 `~/.dsh/.credentials.yaml` 的 `refs.SILICONFLOW_API_KEY`；本机 `C:\Users\97066\.dsh-siliconflow.key` |
| 配置补丁 | `~/.dsh/profiles/web/cordis.patch.yml` |
| 内存占用 | 约 380–430MB |

常用命令：

```bash
sudo systemctl status dsh
sudo systemctl restart dsh
sudo journalctl -u dsh -n 20 --no-pager | grep 'dsh web:'
```

本机访问（SSH 隧道）：

```powershell
ssh -i C:\Users\97066\.ssh\lhins-5yr06emm.pem -L 3080:127.0.0.1:3080 ubuntu@49.233.176.207
```

保持隧道后，打开日志中带 `?token=` 的地址。服务每次重启 token 会变化，需重新获取。
