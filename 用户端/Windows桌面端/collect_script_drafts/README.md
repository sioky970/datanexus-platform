# 热门关键词采集脚本草案（方式 A）

配套脚本：`hot_keywords_search.json`（collect_script.rs DSL 格式）。本目录为采集脚本草案，落地时需联调确认选择器并接入细分词注入。

## 1. 页面与结果结构（已实测 2026-08-29）

- 页面：`https://jdsz.jd.com/squidweb/view/industry/hotKeywords.html`（SPA，查询后 URL 不变）
- 搜索表单：搜索词输入框（DOM 为 `input.jmtd-input-input`）+「查询 / 重置」按钮（查询按钮按文本 `查询` 点击）
- 结果表格：`table.jmt-table-main`（`jmt-table-main-css-1d5bznk.jmtv2`），每页 10 行
  - 表头 11 列：排名 ｜ 搜索词 ｜ 搜索人数 ｜ 点击人数 ｜ 点击率 ｜ 成交金额 ｜ 成交转化率 ｜ 搜索推广参考价 ｜ 词下热门商品 ｜ 本店曝光商品 ｜ 操作
  - 行 `tr.jmt-table-row`，单元格 `td.jmt-table-cell`，文本在 `span.jmt-text.jmt-text-main`；指标为**区间文本**（如 `1万~2万`、`5%~7.5%`、`￥6.50`），按原样采集
  - 分页控件 `.jmt-table-render-pagination`；「总共 N 条」文本在表格下方
- 底层接口（备查）：`POST https://szgateway.jd.com/api/squidajax/paasf/v1/hotKeywords/searchKeywordHotList/table.ajax`（词下热门商品/本店曝光商品各有 `searchKeywordHotGoods`、`searchKeywordExposesGoods` 接口）

## 2. 细分词来源（用户数据库字段）

- **字段**：平台后端 MySQL 表 `user_industry_bindings` 的 **`sub_industry`**（细分行业/细分词，JSON 字段名 `subIndustry`，如「按摩椅」「口红」「面霜」）
- **接口**：`GET /api/industry/binding`（需带平台 accessToken，`Authorization: Bearer <token>`），返回当前用户行业绑定，含 `subIndustry`；未绑定时 `subIndustry` 为空
- 绑定/修改细分词的入口：用户 web 前端行业数据页（`用户端/用户web前端/src/pages/IndustryData.tsx`）与管理后台（`运营后台/管理后台前端/arco-design-pro-vite/src/views/admin/merchant/list.vue`）

## 3. 细分词注入方式（两种，落地时选一）

> collect_script.rs 的 `substitute_args` 仅从步骤上下文 `ctx` 替换 `{{key}}`，ctx 默认只由 extract 步骤的 `outputKey` 填充。因此外部值需要从 Rust 侧注入。

- **方案 1（推荐，小改引擎）**：在执行脚本前（`run_collect_script` / `collect_flow` 入口）调用 `GET /api/industry/binding` 拿到 `subIndustry`，写入 ctx 初始值（如 `ctx.insert("subIndustry", json!(sub))`），脚本内直接使用 `{{subIndustry}}`。空值时不执行搜索并提示「未设置细分词」。
- **方案 2（不改引擎）**：Rust 侧获取 `subIndustry` 后，对脚本 JSON 做字符串替换（把 `{{subIndustry}}` 替换为实际值）再传给引擎。

## 4. 落地待确认

- 搜索词输入框 `input.jmtd-input-input` 页面上有两个，脚本取第一个；若落地时定位不准，可按「搜索词」标签就近定位，或改用顶部搜索框 `input.ai-search-input`（需验证是否等同筛选区搜索）
- 翻页采集：DSL 暂无循环原语。可：① 仅采集第 1 页；② 由 Rust 侧按页数多次调用（改页参数）；③ 后续给 DSL 增加循环/分页原语。当前草案默认第 1 页
- 「详情」按钮可进入词下热门商品/曝光商品明细（对应接口），如需采集明细再扩展
