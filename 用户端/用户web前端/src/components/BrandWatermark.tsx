/**
 * 品牌水印（2026-11-25 从 Index 抽出）
 *
 * 传统页面和星图里的「页面预览」弹窗都要铺同一层水印，
 * 抽成组件避免预览态出现「无水印」的口子。
 */

import logoLight from "../assets/logo-horizontal.png";
import logoDark from "../assets/logo-dark-horizontal.png";

interface BrandWatermarkProps {
  isDark: boolean;
}

export default function BrandWatermark({ isDark }: BrandWatermarkProps) {
  return (
    <div className="pointer-events-none absolute inset-0 z-[1] overflow-hidden" aria-hidden="true">
      <div className="absolute inset-0 flex flex-wrap content-start items-start justify-center gap-x-12 gap-y-10 pt-12 -rotate-12 scale-[1.25] opacity-[0.05]">
        {Array.from({ length: 120 }).map((_, i) => (
          <div key={i} className="flex items-center gap-2 select-none">
            <img src={isDark ? logoDark : logoLight} alt="" className="h-6 w-auto opacity-80" draggable={false} />
            <span className="text-lg font-semibold tracking-wider text-foreground whitespace-nowrap">
              京策云图 DataNexus
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
