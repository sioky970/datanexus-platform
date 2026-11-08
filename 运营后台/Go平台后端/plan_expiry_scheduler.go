package main

// =====================================================================
// plan_expiry_scheduler.go 商户套餐到期自动翻转（2026-09-16 套餐有效期闭环）
// ---------------------------------------------------------------------
// 商户套餐（merchant_plans）status='active' 且 expired_at 已过的记录，
// 由本调度器自动翻转为 'expired'：
//   - 后端启动时立即执行一次（无需延迟，纯本地 SQL）；
//   - 之后每 30 分钟轮询一次。
// 翻转不联动页面权限、不发送通知（保持最小闭环）；业务上不存在自动续费，
// 续费由管理员在「用户套餐」重新分配（active + 新到期时间）。
// 用户侧 AI 生成类请求的运行时拦截见 billing.go ensureMerchantPlanActive。
// =====================================================================

import (
	"context"
	"log"
	"time"
)

// startPlanExpiryScheduler 启动套餐到期翻转后台 goroutine
func (a *app) startPlanExpiryScheduler(ctx context.Context) {
	go func() {
		a.expireMerchantPlans("startup")

		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.expireMerchantPlans("scheduler")
			}
		}
	}()
}

// expireMerchantPlans 将已到期的 active 套餐批量翻转为 expired
func (a *app) expireMerchantPlans(source string) {
	now := time.Now().UTC()
	res, err := a.db.Exec(`UPDATE merchant_plans SET status = 'expired', updated_at = ?
		WHERE status = 'active' AND expired_at IS NOT NULL AND expired_at <= ?`, now, now)
	if err != nil {
		log.Printf("[plan-expiry] flip failed (source=%s): %v", source, err)
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		log.Printf("[plan-expiry] flipped %d expired plan(s) (source=%s)", n, source)
	}
}
