package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ===== 行业数据生成进度事件 =====
//
// industryProgressEvent 是行业数据流式生成过程中由 generator goroutine 发射、
// 由 SSE handler (handleIndustryDataProgressSSE) 消费的事件。
// 事件类型见 Type 字段注释，协议详见《行业数据流式传输实现方案.md》第四节。

type industryProgressEvent struct {
	// Type 取值：batch_start | batch_progress | batch_done | complete | error | close
	Type          string          `json:"type"`
	BatchIndex    int             `json:"batchIndex,omitempty"`
	BatchName     string          `json:"batchName,omitempty"`
	Chapters      []string        `json:"chapters,omitempty"`
	CharsReceived int             `json:"charsReceived,omitempty"`
	Delta         string          `json:"delta,omitempty"`  // batch_progress 时携带自上次推送以来的 AI 增量流文本（供前端流式渲染）
	Data          json.RawMessage `json:"data,omitempty"`   // batch_done 时携带该批结构化字段
	Tokens        *industryTokens `json:"tokens,omitempty"` // batch_done / complete 时携带累计 token
	DataID        string          `json:"dataId,omitempty"`     // complete 时
	ModelName     string          `json:"modelName,omitempty"`  // complete 时
	Message       string          `json:"message,omitempty"`    // error 时
	Timestamp     string          `json:"timestamp"`
}

// industryTokens 是面向进度事件的 token 摘要（不含成本，成本由计费侧单独落库）。
type industryTokens struct {
	Prompt     int `json:"prompt"`
	Completion int `json:"completion"`
	Total      int `json:"total"`
}

// industryProgressHub 是行业数据生成进度的事件分发中心，连接 generator goroutine
// 与 SSE handler。每个 userID 对应一组订阅 channel；goroutine 侧 emit，SSE 侧 subscribe。
// 设计与 workflowProgressHub（workflow_test_center.go）一致：非阻塞 emit，满则丢，
// 避免慢消费者（SSE 连接）阻塞生成主流程。
type industryProgressHub struct {
	mu       sync.RWMutex
	channels map[string][]chan industryProgressEvent // key = userID
}

func newIndustryProgressHub() *industryProgressHub {
	return &industryProgressHub{channels: make(map[string][]chan industryProgressEvent)}
}

// subscribe 为指定 userID 创建一个带缓冲的订阅 channel，并返回它。
// 调用方在 SSE 连接关闭时必须调用 unsubscribe 清理。
func (h *industryProgressHub) subscribe(userID string) chan industryProgressEvent {
	ch := make(chan industryProgressEvent, 64)
	h.mu.Lock()
	h.channels[userID] = append(h.channels[userID], ch)
	h.mu.Unlock()
	return ch
}

// unsubscribe 从 userID 的订阅列表中移除指定 channel 并关闭它。
func (h *industryProgressHub) unsubscribe(userID string, ch chan industryProgressEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.channels[userID]
	for i, c := range list {
		if c == ch {
			h.channels[userID] = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(h.channels[userID]) == 0 {
		delete(h.channels, userID)
	}
	close(ch)
}

// emit 向 userID 的所有订阅者非阻塞发送事件。
// 如果某个 channel 缓冲已满，该事件被丢弃，避免慢消费者阻塞生成主流程。
func (h *industryProgressHub) emit(userID string, event industryProgressEvent) {
	if event.Timestamp == "" {
		event.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	h.mu.RLock()
	list := h.channels[userID]
	h.mu.RUnlock()
	for _, ch := range list {
		select {
		case ch <- event:
		default:
			// channel full, drop event（与 workflowProgressHub 策略一致）
		}
	}
}

// hasSubscribers 返回某 userID 当前是否有订阅者（用于判断是否值得 emit）。
func (h *industryProgressHub) hasSubscribers(userID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.channels[userID]) > 0
}

// writeIndustrySSEEvent 将一条行业进度事件以 SSE data 帧格式写入并 flush。
// 签名与 workflow_test_center.go 的 writeSSEEvent 保持一致（w + flusher 分离）。
func writeIndustrySSEEvent(w http.ResponseWriter, flusher http.Flusher, event industryProgressEvent) {
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "data: %s\n\n", payload)
	flusher.Flush()
}

// writeIndustrySSEClose 推送一个 type=close 的特殊事件，通知前端关闭 EventSource。
func writeIndustrySSEClose(w http.ResponseWriter, flusher http.Flusher) {
	fmt.Fprintf(w, "data: {\"type\":\"close\"}\n\n")
	flusher.Flush()
}
