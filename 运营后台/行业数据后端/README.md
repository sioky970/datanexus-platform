# 行业数据后端 · Industry Data Backend

> 数联千机（DataNexus）平台的行业数据定制后端服务，基于 Go 构建。
> 与 Go 平台后端共用同一 MySQL 实例，使用独立数据库 `datanexus_industry`。

## 技术栈

| 项 | 值 |
|---|---|
| 语言 | Go 1.25 |
| 数据库 | MySQL（共用平台后端实例，独立数据库 `datanexus_industry`） |
| 驱动 | `github.com/go-sql-driver/mysql` v1.8.1 |
| 端口 | `:8082`（平台后端为 `:8080`） |
| 模块名 | `datanexus-industry` |

## 目录结构

```
行业数据后端/
├── go.mod                Go 模块定义
├── main.go               HTTP 服务入口（端口 8082 + 健康检查 + CORS）
├── storage.go            MySQL 连接 + schema 自动初始化
├── .env.example          环境变量示例
├── .gitignore
├── README.md
└── scripts/
    └── deploy-server.ps1  服务器部署脚本
```

## 环境变量

| 变量 | 默认值 | 说明 |
|---|---|---|
| `PORT` | `:8082` | HTTP 服务端口 |
| `MYSQL_HOST` | `127.0.0.1` | MySQL 主机 |
| `MYSQL_PORT` | `3306` | MySQL 端口 |
| `MYSQL_USER` | （必填） | MySQL 用户名 |
| `MYSQL_PASSWORD` | （空） | MySQL 密码 |
| `MYSQL_DATABASE` | `datanexus_industry` | 数据库名（独立于平台后端） |

## 数据库

与 Go 平台后端共用同一 MySQL 实例，使用独立数据库 `datanexus_industry`。

### 初始表结构（ensureSchema 自动创建）

| 表 | 用途 |
|---|---|
| `industry_custom_configs` | 行业数据定制配置 |
| `industry_custom_data` | 行业数据定制数据项 |

### 手动建库

```sql
CREATE DATABASE IF NOT EXISTS datanexus_industry
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;
```

## 开发

```powershell
cd 运营后台\行业数据后端

# 复制环境变量配置
Copy-Item .env.example .env
# 编辑 .env 填入 MySQL 密码

# 运行
go run .
```

## 部署

```powershell
# 在服务器上构建并重启
cd 运营后台\行业数据后端
.\scripts\deploy-server.ps1
```

## API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/health` | 健康检查，返回版本号 |
| GET | `/api/ping` | 连通性探测 |

> 业务接口按需在 `main.go` 的 `handleAPI` 中注册。
