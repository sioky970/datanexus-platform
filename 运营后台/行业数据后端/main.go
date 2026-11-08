package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const appVersion = "0.6.1"

// app 持有全局依赖与路由表
type app struct {
	db              *sql.DB
	liveState       *liveMarketState
	jdLiveState     *jdTrafficLiveState
	skuMonitorState *skuMonitorLiveState
}

func main() {
	// PORT 环境变量兼容 "8082" 与 ":8082" 两种写法（与平台后端保持一致）
	port := envOr("PORT", "8082")
	addr := ":" + strings.TrimPrefix(port, ":")

	db, err := openDatabase()
	if err != nil {
		log.Fatalf("[industry_backend] 数据库连接失败: %v", err)
	}
	defer db.Close()

	if err := ensureSchema(db); err != nil {
		log.Fatalf("[industry_backend] 数据库初始化失败: %v", err)
	}

	a := &app{db: db}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", a.handleHealth)
	mux.HandleFunc("/api/ping", a.handleAPI) // 连通性探测

	// ── 管理员侧认证（登录端点拒绝 role=user）──
	mux.HandleFunc("/api/admin/auth/login", a.handleAdminLogin)
	mux.HandleFunc("/api/admin/auth/logout", a.requireRole("admin", a.handleLogout))
	mux.HandleFunc("/api/admin/auth/refresh", a.handleRefresh)
	mux.HandleFunc("/api/admin/auth/me", a.requireRole("admin", a.handleMe))

	// ── 用户管理 CRUD（仅管理员）──
	mux.HandleFunc("/api/admin/users", a.requireRole("admin", a.handleAdminUsers))
	mux.HandleFunc("/api/admin/users/", a.requireRole("admin", a.handleAdminUserRoutes))

	// ── 用户侧认证（登录端点拒绝 role=admin）──
	mux.HandleFunc("/api/user/auth/login", a.handleUserLogin)
	mux.HandleFunc("/api/user/auth/logout", a.requireRole("user", a.handleLogout))
	mux.HandleFunc("/api/user/auth/refresh", a.handleRefresh)
	mux.HandleFunc("/api/user/auth/me", a.requireRole("user", a.handleMe))

	// ── 市场指数（公开查看 / 管理员生成）──
	// 市场指数为公共数据，无需用户级鉴权，主平台后端可直接代理
	mux.HandleFunc("/api/user/market-index", func(w http.ResponseWriter, r *http.Request) { a.handleUserMarketIndex(w, r, nil) })
	mux.HandleFunc("/api/user/market-index/live", func(w http.ResponseWriter, r *http.Request) { a.handleUserMarketIndexLive(w, r, nil) })
	mux.HandleFunc("/api/admin/market-index/generate", a.requireRole("admin", a.handleAdminMarketIndexGenerate))
	mux.HandleFunc("/api/admin/market-index/status", a.requireRole("admin", a.handleAdminMarketIndexStatus))

	// ── 京东单日流量分布（用户查看）──
	mux.HandleFunc("/api/user/jd-traffic", a.requireRole("user", a.handleUserJdTraffic))
	mux.HandleFunc("/api/user/jd-traffic/live", a.requireRole("user", a.handleUserJdTrafficLive))

	// ── 广告直通车投放计划（用户生成/查看）──
	mux.HandleFunc("/api/user/ad-plan", a.requireRole("user", a.handleUserAdPlanGet))
      mux.HandleFunc("/api/user/ad-plan/generate", a.requireRole("user", a.handleUserAdPlanGenerate))

      // ── 产品文本方案（用户生成/查看）──
      mux.HandleFunc("/api/user/product-copy", a.requireRole("user", a.handleUserProductCopyGet))
      mux.HandleFunc("/api/user/product-copy/generate", a.requireRole("user", a.handleUserProductCopyGenerate))
      mux.HandleFunc("/api/user/product-copy/config", a.requireRole("user", a.handleUserProductCopyConfig))
      mux.HandleFunc("/api/user/product-copy/region-keywords", a.requireRole("user", a.handleUserProductCopyRegionKeywords))

	// ── SKU监控（用户添加/查看/删除 + 历史数据 + 实时指数）──
	mux.HandleFunc("/api/user/sku-monitor", a.requireRole("user", a.handleUserSkuMonitor))
	mux.HandleFunc("/api/user/sku-monitor/data", a.requireRole("user", a.handleUserSkuMonitorData))
	mux.HandleFunc("/api/user/sku-monitor/live", a.requireRole("user", a.handleUserSkuMonitorLive))
	mux.HandleFunc("/api/user/sku-monitor/refresh", a.requireRole("user", a.handleUserSkuMonitorRefresh))

	// 启动市场指数定时调度器（每日 0:00 AM CST 生成当日指数）
	startMarketIndexScheduler(a)

	// 异步刷新历史交易规模多维数据：先全量重算（加抖动，一次性），再回填遗漏行
	go func() {
		a.recomputeAllMarketIndexMetrics()
		a.backfillMarketIndexMetrics()
	}()

	// 初始化实时数据模拟器（5s 推进 + 60s 基准刷新，驱动前端动效）
	a.initLiveMarketSimulator()

	// 初始化京东流量实时模拟器（5s 推进 / 30s 基准刷新，驱动前端动效）
	initJdTrafficSimulator(a)

	// 初始化SKU监控实时模拟器（1min 更新指数 + 立即入库）
	a.initSkuMonitorSimulator()

	handler := withCORS(withLogging(mux))

	log.Printf("[industry_backend] 行业数据后端 listening on %s (version %s)", addr, appVersion)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("[industry_backend] 服务启动失败: %v", err)
	}
}

// ─── 中间件 ──────────────────────────────────────────

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("[industry_backend] %s %s %s (%dms)", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start).Milliseconds())
	})
}

// ─── 工具函数 ────────────────────────────────────────

func envOr(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

// cstLocation 服务器运行在 UTC 时区，但业务按北京時間（CST, UTC+8）定义「自然日」与「当前时段」。
// 所有日界判断、小时权重、累计进度均须使用 CST 时间，避免午夜前后日期/时段错位。
var cstLocation = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return loc
}()

// cstNow 返回当前北京時間（CST, UTC+8），用于所有业务时间判断。
func cstNow() time.Time {
	return time.Now().In(cstLocation)
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func writeSuccess(w http.ResponseWriter, data interface{}) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"code": 20000,
		"msg":  "ok",
		"data": data,
	})
}

func writeError(w http.ResponseWriter, status int, msg string, code int) {
	writeJSON(w, status, map[string]interface{}{
		"code": code,
		"msg":  msg,
		"data": map[string]interface{}{"traceId": fmt.Sprintf("%d", time.Now().UnixNano())},
	})
}

// ─── 路由处理 ────────────────────────────────────────

func (a *app) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeSuccess(w, map[string]interface{}{
		"status":  "ok",
		"version": appVersion,
	})
}

func (a *app) handleAPI(w http.ResponseWriter, r *http.Request) {
	// /api/ping 连通性探测
	writeSuccess(w, map[string]interface{}{"pong": time.Now().Format(time.RFC3339)})
}
