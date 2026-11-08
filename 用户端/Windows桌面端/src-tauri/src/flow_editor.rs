// ==================== 采集流程编辑器 ====================
// 为每个 URL 提供 6 阶段流水线，各阶段结果全部回传前端可视化，便于调试定位问题：
//   1. 访问 URL        —— sidecar /browser/goto（返回最终 URL / 标题 / 截图）
//   2. 日期过滤        —— sidecar /browser/date-filter（选择「昨日」口径：点日期控件弹窗）
//   3. 采集组件文本    —— sidecar /browser/text（当前页 innerText）
//   4. 过滤纯文本      —— Rust 本地清洗（去空白/纯符号行、压缩连续空行）
//   5. 大模型总结      —— DeepSeek 直连（API Key 由平台后端 /api/client/ai-provision 下发），
//                         提示词内嵌并随结果回显；业务口径：产出数据总结表，不承担分析功能
//   6. 总结入库        —— 平台后端 /api/client/flow-summary（flow_summaries 表，按商户维度）

use crate::platform_api;
use crate::AppState;
use serde_json::{json, Value};
use std::time::{Duration, Instant};
use tauri::State;
use tokio::sync::Mutex as TokioMutex;

// ---------------- URL 校验 ----------------

fn validate_url(url: &str) -> Result<String, String> {
    let url = url.trim().to_string();
    if !url.starts_with("http://") && !url.starts_with("https://") {
        return Err("URL 必须以 http:// 或 https:// 开头".to_string());
    }
    Ok(url)
}

// ---------------- sidecar 自拉起 ----------------

/// 与 sidecar_run 同口径：未运行或未握手出端口都视为不可用，自动拉起
async fn ensure_sidecar(app: &tauri::AppHandle, state: &State<'_, AppState>) -> Result<(), String> {
    let st = state.sidecar.status().await;
    if !st.running || st.port.is_none() {
        log::info!("[flow_editor] sidecar 自拉起（running={} port={:?}）", st.running, st.port);
        let env = crate::build_sidecar_env(&state.db).await;
        state
            .sidecar
            .start(app, env)
            .await
            .map_err(|e| format!("采集引擎自动启动失败: {}", e))?;
    }
    Ok(())
}

// ---------------- 阶段 1：访问 URL ----------------

#[tauri::command]
pub async fn flow_stage_visit(
    app: tauri::AppHandle,
    state: State<'_, AppState>,
    url: String,
) -> Result<Value, String> {
    let url = validate_url(&url)?;
    ensure_sidecar(&app, &state).await?;
    // goto 内部 domcontentloaded 最长 45s + 落地等待，30s 默认超时不够，放宽到 90s
    state
        .sidecar
        .request_with_timeout("POST", "/browser/goto", Some(json!({ "url": url })), 90)
        .await
}

// ---------------- 阶段 2：日期过滤（选择「昨日」） ----------------

/// 在**当前已打开页面**上执行日期过滤：点击日期控件（商智新版为 ComboDatePicker 的
/// 粒度标签「天」）打开日期弹窗并选择「昨日」，使后续「采集组件文本」拿到昨日口径数据。
/// 复用采集引擎同一实现（sidecar /browser/date-filter），与生产采集口径一致。
#[tauri::command]
pub async fn flow_stage_datefilter(
    state: State<'_, AppState>,
    date: Option<String>,
    date_script: Option<String>,
) -> Result<Value, String> {
    state
        .sidecar
        .request_with_timeout(
            "POST",
            "/browser/date-filter",
            Some(json!({
                "date": date.unwrap_or_default(),
                "dateScript": date_script.unwrap_or_default(),
            })),
            60,
        )
        .await
}

// ---------------- 阶段 3：采集组件文本 ----------------

#[tauri::command]
pub async fn flow_stage_extract(state: State<'_, AppState>) -> Result<Value, String> {
    state.sidecar.request("GET", "/browser/text", None).await
}

// ---------------- 阶段 4：过滤纯文本（AI 友好格式化） ----------------

/// 无意义文本过滤 + AI 大模型友好格式化。原则：**只删不改**，正文逐字保留（数据保真）。
/// 清洗规则（每类可解释、可统计，UI 展示分类剔除数）：
///   1. 空白归一：行首尾空白、NBSP → 空格；连续空行压缩为单个空行（段落分隔保留）
///   2. 符号行：不含任何字母/数字/汉字的纯符号行（分隔线、装饰符）
///   3. 版权/法务噪声：Copyright / 京ICP / 备案 / 用户协议 / 营业执照 / 隐私政策 等
///   4. UI 孤行碎片：独立成行的界面动词（详情/操作/查看更多/帮助/反馈/咨询等）
///      与 1-2 位纯数字/符号残片（翻页器、评分碎片等）
///   5. 重复行：紧邻的完全相同行只保留第一份（表头重复、模板复制）
/// 输出保留智能提取的结构：` | ` 单元格分隔、[结构化表格] 分节、空行分段，
/// 该格式已对齐 AI 分析最优输入（键值相邻、列对齐、段落清晰）。
#[tauri::command]
pub fn flow_stage_filter(raw_text: String) -> Result<Value, String> {
    let in_chars = raw_text.chars().count();

    const UI_ORPHANS: [&str; 12] = [
        "详情", "操作", "查看更多", "帮助", "反馈", "咨询", "调研", "更多", "展开", "收起",
        "登录", "注册",
    ];
    let is_copy_noise = |t: &str| {
        const WORDS: [&str; 10] = [
            "copyright",
            "京icp",
            "icp证",
            "备案",
            "用户协议",
            "营业执照",
            "注销流程",
            "隐私政策",
            "法律声明",
            "免责声明",
        ];
        let lower = t.to_lowercase();
        WORDS.iter().any(|w| lower.contains(w))
    };
    // 仅数字、标点、空白、货币/百分号组成（无字母无汉字）
    let is_numeric_fragment = |t: &str| {
        t.chars().all(|c| {
            c.is_ascii_digit()
                || matches!(
                    c,
                    ' ' | '\t' | '.' | ',' | '%' | '￥' | '¥' | '-' | '+' | ':' | '/' | '．' | '，'
                )
        })
    };

    let mut stat_blank = 0usize;
    let mut stat_symbol = 0usize;
    let mut stat_ui = 0usize;
    let mut stat_copy = 0usize;
    let mut stat_dup = 0usize;

    let mut out_lines: Vec<String> = Vec::new();
    let mut blank_run = 0usize;
    for line in raw_text.lines() {
        let t = line.trim().replace('\u{00a0}', " ");
        if t.is_empty() {
            blank_run += 1;
            if blank_run > 1 {
                stat_blank += 1;
                continue;
            }
            out_lines.push(String::new());
            continue;
        }
        blank_run = 0;

        if is_copy_noise(&t) {
            stat_copy += 1;
            continue;
        }
        if !t.chars().any(|c| c.is_alphanumeric()) {
            // 纯符号/装饰行
            stat_symbol += 1;
            continue;
        }
        let compact: String = t.chars().filter(|c| !c.is_whitespace()).collect();
        let has_han = compact.chars().any(|c| matches!(c as u32, 0x4E00..=0x9FFF));
        if compact.chars().count() <= 2 && !has_han && is_numeric_fragment(&t) {
            // 1-2 位纯数字/符号残片
            stat_ui += 1;
            continue;
        }
        if compact.chars().count() <= 4 && UI_ORPHANS.contains(&t.as_str()) {
            stat_ui += 1;
            continue;
        }
        if out_lines.last().map(|p: &String| p == &t).unwrap_or(false) {
            stat_dup += 1;
            continue;
        }
        out_lines.push(t);
    }

    let clean_text = out_lines.join("\n").trim().to_string();
    let out_chars = clean_text.chars().count();
    let dropped_lines = stat_blank + stat_symbol + stat_ui + stat_copy + stat_dup;
    Ok(json!({
        "inChars": in_chars,
        "outChars": out_chars,
        "droppedLines": dropped_lines,
        "cleanText": clean_text,
        "stats": {
            "blank": stat_blank,
            "symbol": stat_symbol,
            "ui": stat_ui,
            "copyright": stat_copy,
            "duplicate": stat_dup,
        },
    }))
}

// ---------------- 大模型配置（平台下发，10 分钟缓存） ----------------

#[derive(Debug, Clone)]
struct AiProvision {
    base_url: String,
    api_key: String,
    model: String,
}

static AI_PROVISION_CACHE: std::sync::OnceLock<TokioMutex<Option<(Instant, AiProvision)>>> =
    std::sync::OnceLock::new();
fn ai_provision_cache() -> &'static TokioMutex<Option<(Instant, AiProvision)>> {
    AI_PROVISION_CACHE.get_or_init(|| TokioMutex::new(None))
}

async fn load_ai_provision(state: &State<'_, AppState>) -> Result<AiProvision, String> {
    {
        let g = ai_provision_cache().lock().await;
        if let Some((at, p)) = g.as_ref() {
            if at.elapsed() < Duration::from_secs(600) {
                return Ok(p.clone());
            }
        }
    }
    let (token, _refresh) = crate::ensure_datanexus_token_arc(&state.db).await?;
    let base = crate::read_datanexus_base_arc(&state.db).await;
    let data = platform_api::get_json(&base, &token, "/api/client/ai-provision").await?;
    let p = AiProvision {
        base_url: data
            .get("baseUrl")
            .and_then(|v| v.as_str())
            .unwrap_or("")
            .trim()
            .trim_end_matches('/')
            .to_string(),
        api_key: data
            .get("apiKey")
            .and_then(|v| v.as_str())
            .unwrap_or("")
            .trim()
            .to_string(),
        model: data
            .get("defaultModel")
            .and_then(|v| v.as_str())
            .unwrap_or("deepseek-chat")
            .trim()
            .to_string(),
    };
    if p.api_key.is_empty() || p.base_url.is_empty() {
        return Err("平台尚未下发可用的大模型配置（baseUrl/apiKey 为空）".to_string());
    }
    *ai_provision_cache().lock().await = Some((Instant::now(), p.clone()));
    Ok(p)
}

/// 查询大模型配置状态（不回传完整 Key，仅回传尾 4 位供核对）
#[tauri::command]
pub async fn flow_ai_config(state: State<'_, AppState>) -> Result<Value, String> {
    match load_ai_provision(&state).await {
        Ok(p) => {
            // 仅回显尾 4 位（正确顺序）供核对，不回传完整 Key
            let n = p.api_key.chars().count();
            let tail: String = p.api_key.chars().skip(n.saturating_sub(4)).collect();
            Ok(json!({
                "ready": true,
                "baseUrl": p.base_url,
                "model": p.model,
                "keyTail": tail,
            }))
        }
        Err(e) => Ok(json!({ "ready": false, "error": e })),
    }
}

// ---------------- 阶段 5：DeepSeek 总结 ----------------

/// 构建总结提示词（业务口径：产出结构化 JSON 数据表，供入库与后续机读对比，不承担分析功能）。
/// 完整提示词随结果回显给前端展示。
pub fn build_summary_prompt(clean_text: &str) -> String {
    format!(
        "你是电商数据整理助手。请把下面的网页文本整理为**严格 JSON**（只做信息提炼与结构化，不承担分析功能）：\n\
         1) 只输出一个 JSON 对象：禁止 markdown 代码围栏、禁止任何解释文字；\n\
         2) 结构：{{\"pageType\":\"页面主题\",\"capturedAt\":\"页面中的当前数据时间，无则空串\",\"sections\":[{{\"category\":\"板块名\",\"metrics\":[{{\"name\":\"指标名\",\"value\":\"数值/信息\",\"compare\":\"环比/同比/备注，无则空串\"}}],\"rows\":[{{\"name\":\"行名称（商品名/店铺名/渠道名/搜索词等）\",\"columns\":{{\"列名\":\"值\"}}}}]}}]}}；\n\
         3) 指标类信息放 metrics，表格/排行/榜单类放 rows（columns 键用表头列名）；\n\
         4) **排除非店铺经营数据，不得出现在输出中**：平台公告/系统下线通知/迁移指引、活动福利与营销横幅、导航菜单、页脚版权与备案、帮助/咨询/反馈入口；\n\
         5) 店铺经营数据必须完整保留：经营概览、店铺概况、商品分析、流量分析、行竞分析、商品/渠道/行业排行明细等（行业与竞对数据属于行竞信息，保留）；\n\
         6) 数值与文字一律照抄原文：禁止换算、四舍五入、单位补全、编造；原文没有的键值对不要造；无法解析的内容直接省略，不要猜测。\n\n\
         【网页文本开始】\n{}\n【网页文本结束】",
        clean_text
    )
}

/// 容错解析模型输出为 JSON：剥 ``` 围栏、截取最外层花括号；失败返回 Null（入库仍存原文，不失败）。
fn normalize_model_json(content: &str) -> Value {
    let t = content.trim();
    let stripped = if t.starts_with("```") {
        t.trim_start_matches("```json")
            .trim_start_matches("```")
            .trim_end_matches("```")
            .trim()
    } else {
        t
    };
    if let (Some(a), Some(b)) = (stripped.find('{'), stripped.rfind('}')) {
        if a < b {
            if let Ok(v) = serde_json::from_str(&stripped[a..=b]) {
                return v;
            }
        }
    }
    if let Ok(v) = serde_json::from_str(stripped) {
        return v;
    }
    Value::Null
}

#[tauri::command]
pub async fn flow_stage_summarize(
    state: State<'_, AppState>,
    clean_text: String,
) -> Result<Value, String> {
    if clean_text.trim().is_empty() {
        return Err("过滤后文本为空，请先执行阶段 1-4".to_string());
    }
    let p = load_ai_provision(&state).await?;
    let prompt = build_summary_prompt(&clean_text);
    let url = format!("{}/chat/completions", p.base_url);
    let body = json!({
        "model": p.model,
        "messages": [{ "role": "user", "content": prompt }],
        "temperature": 0.2,
        "stream": false,
    });
    let started = Instant::now();
    let client = reqwest::Client::builder()
        .timeout(Duration::from_secs(180))
        .build()
        .map_err(|e| format!("构建 HTTP 客户端失败: {}", e))?;
    let resp = client
        .post(&url)
        .bearer_auth(&p.api_key)
        .json(&body)
        .send()
        .await
        .map_err(|e| format!("调用大模型失败: {}", e))?;
    let status = resp.status();
    let v: Value = resp
        .json()
        .await
        .map_err(|e| format!("解析大模型响应失败: {}", e))?;
    let duration_ms = started.elapsed().as_millis() as u64;
    if !status.is_success() {
        let msg = v
            .pointer("/error/message")
            .and_then(|m| m.as_str())
            .unwrap_or("未知错误");
        return Err(format!("大模型接口错误 (HTTP {}): {}", status.as_u16(), msg));
    }
    let content = v
        .pointer("/choices/0/message/content")
        .and_then(|c| c.as_str())
        .unwrap_or("")
        .to_string();
    if content.is_empty() {
        let dump = serde_json::to_string(&v).unwrap_or_default();
        return Err(format!(
            "大模型返回内容为空: {}",
            dump.chars().take(300).collect::<String>()
        ));
    }
    let parsed = normalize_model_json(&content);
    Ok(json!({
        "prompt": prompt,
        "model": p.model,
        "baseUrl": p.base_url,
        "content": content,
        "parsed": parsed,
        "durationMs": duration_ms,
        "usage": v.get("usage").cloned().unwrap_or(Value::Null),
        "finishReason": v.pointer("/choices/0/finish_reason").cloned().unwrap_or(Value::Null),
    }))
}

// ---------------- 阶段 6：总结入库 ----------------

#[tauri::command]
pub async fn flow_stage_upload(
    state: State<'_, AppState>,
    url: String,
    page_title: String,
    model: String,
    prompt: String,
    summary_md: String,
    source_chars: i64,
) -> Result<Value, String> {
    if summary_md.trim().is_empty() {
        return Err("总结内容为空，请先执行阶段 5".to_string());
    }
    let (token, _refresh) = crate::ensure_datanexus_token_arc(&state.db).await?;
    let base = crate::read_datanexus_base_arc(&state.db).await;
    platform_api::post_json(
        &base,
        &token,
        "/api/client/flow-summary",
        json!({
            "url": url,
            "pageTitle": page_title,
            "modelName": model,
            "summaryMd": summary_md,
            "promptText": prompt,
            "sourceChars": source_chars,
        }),
    )
    .await
}
