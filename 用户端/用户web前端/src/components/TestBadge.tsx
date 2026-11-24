/**
 * 测试版角标（2026-11-24）
 *
 * 只在测试版构建渲染。目的是让试用同学一眼知道自己不在正式版，
 * 避免把测试数据当成真实经营数据、或在测试页面上做正式操作。
 */

import { IS_TEST, SHARE_STORAGE } from "@/lib/build-env";

const BUILD_ID: string = typeof __APP_BUILD_ID__ === "string" ? __APP_BUILD_ID__ : "";

export default function TestBadge() {
  if (!IS_TEST) return null;

  return (
    <div
      className="fixed bottom-3 left-3 z-40 select-none rounded-full border border-amber-500/60 bg-amber-100/95 px-2.5 py-1 text-[11px] font-medium leading-none text-amber-900 shadow-sm"
      title={
        SHARE_STORAGE
          ? `测试版构建 ${BUILD_ID || "-"}｜存储未隔离：在此登录会覆盖正式版登录态｜数据与正式环境共用`
          : `测试版构建 ${BUILD_ID || "-"}｜存储已隔离，不影响正式版登录态｜数据与正式环境共用`
      }
    >
      {SHARE_STORAGE ? "测试版 · 共用正式登录态" : "测试版 · 非正式环境"}
    </div>
  );
}
