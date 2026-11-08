package main

// sanitizeAIJSON 构造性 JSON 重建器单元测试。
// 覆盖 2026-08-16 生产环境真实出现的 5 种错误变体 + 构造边界用例。
// 核心断言：任何输入，输出必须可被 json.Unmarshal 解析（构造性保证）。

import (
	"encoding/json"
	"strings"
	"testing"
)

// mustSanitize 断言输出可解析并返回输出。
func mustSanitize(t *testing.T, name, input string) string {
	t.Helper()
	got := sanitizeAIJSON(input)
	var probe interface{}
	if err := json.Unmarshal([]byte(got), &probe); err != nil {
		t.Errorf("%s: 输出仍不可解析: %v\n输出: %s", name, err, got)
	}
	return got
}

// TestHistoricalVariants 生产环境 2026-08-16 真实出现的 5 种错误变体。
func TestHistoricalVariants(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		// ① 03:18 基础数据与近期动态：中文顿号作分隔符（'ã' 是顿号 UTF-8 首字节）
		{"中文顿号作分隔符", `{"metrics":{"gmv":25000}、"advice":"关注生鲜"}`},
		// ② 05:36 竞品监控：字符串内裸换行
		{"字符串内裸换行", "{\"user_persona\":{\"summary\":\"第一段\\n第二段继续分析\n第三段内容\"}}"},
		// ③ 06:11 用户画像：key 位置孤立反斜杠（LLM 转义残留）
		{"key位置孤立反斜杠", "{\"user_persona\":{\"a\":1,\\\n\"summary\":\"画像\"}}"},
		// ④ 08:12 选品分析：value 位置反斜杠（含 \\n 双重转义残留）
		{"value位置反斜杠", "{\"product_analysis\":{\"items\":[1,2],\\n\"advice\":\"建议\"}}"},
		// ⑤ 11:47 用户画像：逗号错位（冒号后悬空逗号）
		{"逗号错位", "{\"user_persona\":{\"summary\":,\"detail\":\"内容\"}}"},
	}
	for _, c := range cases {
		mustSanitize(t, c.name, c.input)
	}
}

// TestStructuralRepairs 结构性缺失/错位修复。
func TestStructuralRepairs(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"尾随逗号对象", `{"a":1,}`},
		{"尾随逗号数组", `[1,2,]`},
		{"双逗号", `{"a":1,,"b":2}`},
		{"数组双逗号", `[1,,2]`},
		{"裸key", `{a:1,b:2}`},
		{"缺冒号", `{"a" 1}`},
		{"空值", `{"a":}`},
		{"悬挂key", `{"a", "b":2}`},
		{"多余闭合", `{"a":1}}`},
		{"多余闭合数组", `[1,2]]`},
		{"漏闭合数组", `{"a":[1}`},
		{"成员间杂散中文", `{"a":1,以下是说明文字"b":2}`},
		{"字符串后杂散句号", `{"a":1。 "b":2}`},
		{"顶层杂散前缀", `好的，以下是结果：{"a":1}`},
		{"markdown围栏", "```json\n{\"a\":1}\n```"},
		{"弯引号包裹", `{"a":“值内容”}`},
		{"空对象输入残留", `{,}`},
		{"转义残留孤立n", `{"a":1,n"b":2}`},
		{"悬挂反斜杠结尾", `{"a":"abc\`},
		{"非法u转义", `{"a":"\uZZZZ"}`},
		{"非法转义x", `{"a":"\x41内容"}`},
		{"截断未闭合字符串", `{"a":"内容未完`},
		{"截断嵌套", `{"user_persona":{"summary":"分析中",`},
		{"数组顶层", `[1,2,3,`},
		{"字符串内未转义引号", `{"a":"他说"你好"然后离开"}`},
		{"弯引号字符串内裸换行", "{\"a\":“第一行\n第二行”}"},
		{"数字字面量多种", `{"a":1.5,"b":-3,"c":2e10,"d":[1.5,-2,3.14]}`},
		{"结构位置中文冒号", `{"a"：1}`},
		{"顿号分隔数组", `[1、2、3]`},
		{"混合多重错误", "{\"user_persona\":{\"summary\":\"分析\n内容\",、\"detail\":\"补充\",\\n\"extra\":\"更多\"}}"},
		{"对象key位置裸数字", `{"1":"第一画像","2":"第二画像","a":3}`},
		{"编号key嵌套混数字值", `{"user_persona":{"1":"画像A","count":2}}`},
		{"value位置数字不受影响", `{"a":[1,2,3],"ratio":50.5,"qty":-4}`},
		{"裸数字key后字符串value", `{1: "item1", 2: "item2"}`},
	}
	for _, c := range cases {
		mustSanitize(t, c.name, c.input)
	}
}

// TestValidJSONPassthrough 合法 JSON 必须原样通过（零副作用）。
func TestValidJSONPassthrough(t *testing.T) {
	cases := []string{
		`{}`,
		`{"a":1}`,
		`{"a":"含\n转义","b":"路径C:\\dir","c":"中文内容"}`,
		`{"unicode":"\u4e2d\u6587"}`,
		`{"float":1.5e3,"neg":-2.5,"arr":[1,2.5,-3],"bool":[true,false,null]}`,
		`{"nested":{"deep":{"deeper":[{"x":"y"}]}}}`,
		`["顶层数组",2,true]`,
		`{"emoji":"🦀","中文标点内容":"内容含、和，以及：都合法"}`,
	}
	for _, c := range cases {
		got := cleanIndustryJSONText(c)
		if got != c {
			t.Errorf("合法JSON被改动:\n原: %s\n新: %s", c, got)
		}
	}
}

// TestSemanticPreservation 关键语义保留：业务字段值在重建后不丢失。
func TestSemanticPreservation(t *testing.T) {
	got := mustSanitize(t, "语义保留-裸换行", "{\"user_persona\":{\"summary\":\"第一行\\n第二行\n第三行\"}}")
	if !strings.Contains(got, "第一行") || !strings.Contains(got, "第三行") {
		t.Errorf("字符串内容丢失: %s", got)
	}

	got = mustSanitize(t, "语义保留-顿号", `{"metrics":{"gmv":25000}、"advice":"关注生鲜"}`)
	if !strings.Contains(got, "25000") || !strings.Contains(got, "关注生鲜") {
		t.Errorf("顿号场景数值/文本丢失: %s", got)
	}

	got = mustSanitize(t, "语义保留-数字精度", `{"a":1.5,"b":[1,2,3]}`)
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if m["a"] != 1.5 {
		t.Errorf("数字精度丢失: %v", m["a"])
	}

	got = mustSanitize(t, "语义保留-弯引号", `{"a":“值内容”}`)
	if !strings.Contains(got, "值内容") {
		t.Errorf("弯引号内容丢失: %s", got)
	}
}

// TestLongTextSimulation 模拟真实批次形态：多章节长文本 + 混合错误。
func TestLongTextSimulation(t *testing.T) {
	input := `{"user_persona":{` +
		`"summary":"25-45岁家庭消费者，注重品质与性价比。\n决策路径：种草→比价→复购。",` +
		`\n"segments":[` +
		`{"name":"品质敏感型","ratio":"35%","traits":"高客单、重评价、季芧行为明显"},` +
		`{"name":"价格敏感型","ratio":"40%","traits":"促销驱动、凑单行为突出"}` +
		`],、"advice":"围绕礼券场景强化内容种草"}` +
		`、 "charts":[{"id":"c1","title":"人群结构"}]}`
	got := mustSanitize(t, "长文本混合错误", input)
	if !strings.Contains(got, "品质敏感型") || !strings.Contains(got, "人群结构") {
		t.Errorf("长文本语义丢失: %s", got)
	}
}

// TestNoJSONSkeleton 无 JSON 骨架的输入原样返回（交上层报错）。
func TestNoJSONSkeleton(t *testing.T) {
	got := sanitizeAIJSON("这不是JSON，只是普通文本说明。")
	if got != "这不是JSON，只是普通文本说明。" {
		t.Errorf("无骨架输入应原样返回: %s", got)
	}
}
