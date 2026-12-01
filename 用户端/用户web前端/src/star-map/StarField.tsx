/**
 * 星场背景（Canvas 2D 自绘，2026-11-24）
 *
 * 职责只有一件：画「深空底 + 银河带 + 星云 + 三层星点 + 流星」。
 * 恒星 / 行星 / 引力线全部由 DOM 渲染（文字清晰、可聚焦、可点），不在这里画。
 *
 * 参考了三个开源实现的做法后重写（均未引入依赖，只借思路）：
 * - vive-starry-night：按「星桶」分层渲染（微尘 / 常星 / 亮星），减少逐帧分支；
 *   亮星用预烘焙的十字光芒 sprite，比每帧算渐变便宜一个量级。
 * - CosmicCanvas：星云不是单圆，而是多个偏移光团叠加，避免四个完美圆形；
 *   星空需要一条斜向弥散带（银河）才有「星图」味，而不是均匀撒点。
 * - react-star-field-canvas：鼠标不是「跟随」而是「轻斥力」，粒子被推开再回位，
 *   比整体位移更像真实空间（且不会让边缘露出空白）。
 *
 * 性能策略：
 * - 静态层（底色 + 银河 + 星云 + 暗角）在 resize / 主题切换时烘焙进离屏 canvas，逐帧只 drawImage；
 * - 粒子数按屏幕面积给（452 / 210），帧率持续不足时自动减半；
 * - 坐标用归一化存（0–1），resize 只重映射像素位置，不重建粒子 —— 窗口拖动时星点不会集体跳变；
 * - devicePixelRatio 上限 2；prefers-reduced-motion 时只画一帧静态图，不跑 rAF。
 */

import { useEffect, useRef } from "react";
import type { StarDomain } from "./page-tree";
import "./star-map.css";

interface StarFieldProps {
  isDark: boolean;
  /** 用于定位星云辉光 */
  domains: StarDomain[];
  /** 聚焦某个星域时整体压暗（0–1），默认 1 */
  dim?: number;
}

type Bucket = "dust" | "star" | "bright";

interface Particle {
  /** 归一化坐标，resize 时无需重建 */
  nx: number;
  ny: number;
  /** 景深 0.25–1，决定视差强度、大小、亮度 */
  z: number;
  r: number;
  /** 归一化速度（每帧占屏宽比例） */
  vx: number;
  vy: number;
  base: number;
  phase: number;
  speed: number;
  bucket: Bucket;
  color: string;
}

/**
 * 两套画布配色。
 * night = 深色主题（深夜）；dusk = 浅色主题（黄昏）。
 * 浅色主题下星图**不做白底**：白底上的发光星点对比度只有 1.2:1，
 * 星云和引力线会糊成一片。改用偏蓝的暮色调，保留夜空感，
 * 同时把底色明度抬到 #1c2c49 一档 —— 比纯黑柔和，与浅色 UI 框架衔接不突兀。
 */
const THEMES = {
  night: {
    bg: ["#04060d", "#070b18", "#0a0718"] as const,
    nebula: [0.22, 0.075] as const,
    vignette: "rgba(2,4,10,0.74)",
    milky: 0.06,
    dustBase: 0.16,
    /** 品牌补光：左下玫瑰（谋势粉）/ 右上靛蓝，给深空一层打光 */
    accentRose: 0.085,
    accentViolet: 0.095,
    /** 颗粒强度：消除大色块渐变的分层带 */
    grain: 0.06,
    palette: ["#ffffff", "#ffffff", "#eef2ff", "#c7d2fe", "#a5b4fc", "#8fd8ff", "#ffd9ec"],
  },
  dusk: {
    bg: ["#1f3050", "#16233d", "#0c1424"] as const,
    nebula: [0.28, 0.11] as const,
    vignette: "rgba(7,13,26,0.64)",
    milky: 0.11,
    dustBase: 0.2,
    accentRose: 0.1,
    accentViolet: 0.11,
    grain: 0.05,
    palette: ["#ffffff", "#ffffff", "#ffffff", "#e2eaff", "#c3d4ff", "#cfc6ff", "#ffd9ec"],
  },
};

const COUNTS = { dust: 300, star: 190, bright: 26 };

/** 玫瑰色（谋势）与靛蓝色（引流）的 rgb 分量，供品牌补光使用 */
const ACCENT_ROSE = "244,114,182";
const ACCENT_VIOLET = "129,120,255";

export default function StarField({ isDark, domains, dim = 1 }: StarFieldProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const dimRef = useRef(dim);
  dimRef.current = dim;
  const domainsRef = useRef(domains);
  domainsRef.current = domains;

  // 只依赖「星域 id + 颜色」，避免父组件每次渲染都重建粒子
  const domainKey = domains.map((d) => `${d.id}:${d.color}`).join("|");

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const theme = isDark ? THEMES.night : THEMES.dusk;

    const reduceMotion =
      typeof window.matchMedia === "function" &&
      window.matchMedia("(prefers-reduced-motion: reduce)").matches;

    // 低端设备：核心数或内存偏低时直接减半粒子，避免首帧就掉帧
    const nav = navigator as Navigator & { deviceMemory?: number };
    const lowEnd = (nav.hardwareConcurrency ?? 8) <= 4 || (nav.deviceMemory ?? 8) <= 4;

    let w = 0;
    let h = 0;
    let dpr = 1;
    let particles: Particle[] = [];
    let buckets: Record<Bucket, Particle[]> = { dust: [], star: [], bright: [] };
    let staticLayer: HTMLCanvasElement | null = null;
    let raf = 0;
    let disposed = false;
    let slowFrames = 0;
    let dimSmooth = 1;

    // 鼠标（视差 + 斥力共用一份坐标）
    const pointer = { x: 0, y: 0, tx: 0, ty: 0, px: -9999, py: -9999, inside: false };

    // 流星
    let meteor: { x: number; y: number; vx: number; vy: number; life: number } | null = null;
    let nextMeteorAt = performance.now() + 4200;

    const rand = (a: number, b: number) => a + Math.random() * (b - a);

    const buildParticles = () => {
      const area = w * h;
      const factor = reduceMotion ? 0 : (lowEnd ? 0.42 : 1) * (area > 520_000 ? 1 : 0.46);
      const palette = theme.palette;
      particles = [];

      const push = (bucket: Bucket, n: number) => {
        for (let i = 0; i < n; i++) {
          const z = bucket === "dust" ? rand(0.18, 0.52) : bucket === "star" ? rand(0.45, 0.84) : rand(0.82, 1);
          const spd = bucket === "dust" ? rand(0.000012, 0.000036) : rand(0.000018, 0.000062);
          // 色温：绝大多数是冷白，少量暖白与玫瑰色，避免整屏同一色温显得像贴图
          const roll = Math.random();
          const color =
            bucket === "dust"
              ? palette[Math.floor(Math.random() * palette.length)]
              : roll > 0.972
                ? "#ffd9ec"
                : roll > 0.942
                  ? "#ffe6c2"
                  : roll > 0.902
                    ? "#dbe7ff"
                    : palette[Math.floor(Math.random() * palette.length)];
          particles.push({
            nx: Math.random(),
            ny: Math.random(),
            z,
            r: bucket === "dust" ? rand(0.35, 0.8) : bucket === "star" ? rand(0.7, 1.35) : rand(1.5, 2.2),
            vx: rand(-spd, spd),
            vy: rand(-spd, spd) * 0.8,
            base:
              bucket === "dust"
                ? theme.dustBase + z * 0.34
                : bucket === "star"
                  ? 0.42 + z * 0.42
                  : 0.82 + z * 0.18,
            phase: Math.random() * Math.PI * 2,
            // 亮星呼吸得慢而明显，微尘几乎不动，避免整屏都在闪（会显廉价）
            speed: bucket === "bright" ? rand(0.0003, 0.0007) : rand(0.0006, 0.0018),
            bucket,
            color,
          });
        }
      };

      push("dust", Math.round(COUNTS.dust * factor));
      push("star", Math.round(COUNTS.star * factor));
      push("bright", Math.round(COUNTS.bright * factor));

      buckets = { dust: [], star: [], bright: [] };
      for (const p of particles) buckets[p.bucket].push(p);
    };

    const buildStaticLayer = () => {
      const layer = document.createElement("canvas");
      layer.width = Math.max(1, Math.floor(w * dpr));
      layer.height = Math.max(1, Math.floor(h * dpr));
      const c = layer.getContext("2d");
      if (!c) return;
      c.scale(dpr, dpr);

      // ── 底色：斜向三段渐变，别用纯色（纯色会让四角发死） ──
      const bg = c.createLinearGradient(0, 0, w * 0.78, h);
      bg.addColorStop(0, theme.bg[0]);
      bg.addColorStop(0.55, theme.bg[1]);
      bg.addColorStop(1, theme.bg[2]);
      c.fillStyle = bg;
      c.fillRect(0, 0, w, h);

      // ── 品牌补光：左下玫瑰 / 右上靛蓝 ──
      // 只是极淡的一层「打光」，让画布不像一块均匀渐变；
      // 玫瑰色同时把谋势星域和品牌粉串起来。
      const maxDim = Math.max(w, h);
      const softBloom = (x: number, y: number, radius: number, rgb: string, alpha: number) => {
        if (alpha <= 0) return;
        const g = c.createRadialGradient(x, y, 0, x, y, radius);
        g.addColorStop(0, `rgba(${rgb},${alpha})`);
        g.addColorStop(0.45, `rgba(${rgb},${alpha * 0.38})`);
        g.addColorStop(1, `rgba(${rgb},0)`);
        c.fillStyle = g;
        c.fillRect(0, 0, w, h);
      };
      softBloom(w * 0.13, h * 0.88, maxDim * 0.78, ACCENT_ROSE, theme.accentRose);
      softBloom(w * 0.9, h * 0.1, maxDim * 0.86, ACCENT_VIOLET, theme.accentViolet);

      // ── 银河带：斜向弥散，是「星图」而不是「撒点」的关键 ──
      c.save();
      c.translate(w / 2, h / 2);
      c.rotate((-24 * Math.PI) / 180);
      const bandH = Math.max(h * 0.42, 220);
      const bandW = Math.max(w * 1.5, 1400);
      // 三层不同宽度的椭圆叠加，边缘由宽到窄自然收敛
      const layers: Array<[number, number]> = [
        [1, 0.42],
        [0.62, 0.8],
        [0.3, 1.35],
      ];
      for (const [scaleY, alphaK] of layers) {
        const g = c.createLinearGradient(0, -bandH * scaleY, 0, bandH * scaleY);
        const a = theme.milky * alphaK;
        g.addColorStop(0, `rgba(190,205,255,0)`);
        g.addColorStop(0.42, `rgba(205,215,255,${a * 0.55})`);
        g.addColorStop(0.5, `rgba(228,234,255,${a})`);
        g.addColorStop(0.58, `rgba(205,215,255,${a * 0.55})`);
        g.addColorStop(1, `rgba(190,205,255,0)`);
        c.fillStyle = g;
        c.beginPath();
        c.ellipse(0, 0, bandW / 2, bandH * scaleY, 0, 0, Math.PI * 2);
        c.fill();
      }
      c.restore();

      // ── 第二条淡银河：与主带交叉，制造「深空不止一层」的纵深 ──
      c.save();
      c.translate(w * 0.58, h * 0.44);
      c.rotate((38 * Math.PI) / 180);
      const g2 = c.createLinearGradient(0, -bandH * 0.34, 0, bandH * 0.34);
      g2.addColorStop(0, "rgba(180,200,255,0)");
      g2.addColorStop(0.5, `rgba(210,220,255,${theme.milky * 0.42})`);
      g2.addColorStop(1, "rgba(180,200,255,0)");
      c.fillStyle = g2;
      c.beginPath();
      c.ellipse(0, 0, bandW * 0.66, bandH * 0.34, 0, 0, Math.PI * 2);
      c.fill();
      c.restore();

      // ── 星云：每个星域 4 个偏移光团，避免四个正圆 ──
      for (const d of domainsRef.current) {
        const cx = d.x * w;
        const cy = d.y * h;
        const radius = Math.max(w, h) * 0.44;
        const blooms: Array<[number, number, number, number]> = [
          [0, 0, 1, 1],
          [-radius * 0.34, radius * 0.2, 0.72, 0.55],
          [radius * 0.28, -radius * 0.26, 0.6, 0.45],
          [radius * 0.12, radius * 0.36, 0.46, 0.34],
        ];
        for (const [ox, oy, rs, as] of blooms) {
          const g = c.createRadialGradient(cx + ox, cy + oy, 0, cx + ox, cy + oy, radius * rs);
          g.addColorStop(0, hexAlpha(d.color, theme.nebula[0] * as));
          g.addColorStop(0.42, hexAlpha(d.color, theme.nebula[1] * as));
          g.addColorStop(1, hexAlpha(d.color, 0));
          c.fillStyle = g;
          c.fillRect(0, 0, w, h);
        }
      }

      // ── 中央枢纽微光：引流是动线中心，给一点「引力井」的亮 ──
      softBloom(w * 0.5, h * 0.55, maxDim * 0.46, "167,161,255", 0.06);

      // ── 暗角：让四角沉下去，中心更像深空 ──
      const v = c.createRadialGradient(
        w / 2,
        h / 2,
        Math.min(w, h) * 0.24,
        w / 2,
        h / 2,
        Math.max(w, h) * 0.76,
      );
      v.addColorStop(0, "rgba(0,0,0,0)");
      v.addColorStop(1, theme.vignette);
      c.fillStyle = v;
      c.fillRect(0, 0, w, h);

      // ── 颗粒：极淡的单色噪点，消除深空渐变的分层带，并带来一点胶片质感 ──
      const tile = noiseTile();
      const pattern = tile ? c.createPattern(tile, "repeat") : null;
      if (pattern) {
        c.globalCompositeOperation = "overlay";
        c.globalAlpha = theme.grain;
        c.fillStyle = pattern;
        c.fillRect(0, 0, w, h);
        c.globalAlpha = 1;
        c.globalCompositeOperation = "source-over";
      }

      staticLayer = layer;
    };

    const resize = () => {
      const rect = canvas.getBoundingClientRect();
      w = Math.max(1, Math.floor(rect.width));
      h = Math.max(1, Math.floor(rect.height));
      dpr = Math.min(2, window.devicePixelRatio || 1);
      canvas.width = Math.floor(w * dpr);
      canvas.height = Math.floor(h * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      buildStaticLayer();
      // 已有粒子时只重算像素位置（归一化坐标本就与尺寸无关），不重建
      if (!particles.length) buildParticles();
      if (reduceMotion) drawFrame(performance.now(), true);
    };

    const drawFrame = (now: number, single = false) => {
      if (!staticLayer) return;
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.drawImage(staticLayer, 0, 0, w, h);

      // 视差与聚焦压暗都做平滑，避免突变
      pointer.x += (pointer.tx - pointer.x) * 0.055;
      pointer.y += (pointer.ty - pointer.y) * 0.055;
      dimSmooth += (dimRef.current - dimSmooth) * 0.06;

      const mx = pointer.px;
      const my = pointer.py;
      const REPEL = 160;
      const REPEL2 = REPEL * REPEL;

      const drawBucket = (list: Particle[], withRepel: boolean) => {
        for (const p of list) {
          if (!single) {
            p.nx += p.vx;
            p.ny += p.vy;
            if (p.nx < -0.02) p.nx = 1.02;
            if (p.nx > 1.02) p.nx = -0.02;
            if (p.ny < -0.02) p.ny = 1.02;
            if (p.ny > 1.02) p.ny = -0.02;
          }
          // 两个不同频率的正弦叠加，闪烁更像大气的闪烁而不是机械呼吸
          const tw1 = 0.5 + 0.5 * Math.sin(now * p.speed + p.phase);
          const tw2 = 0.5 + 0.5 * Math.sin(now * p.speed * 2.63 + p.phase * 1.7);
          const twinkle =
            p.bucket === "bright"
              ? 0.45 + 0.55 * (0.72 * tw1 + 0.28 * tw2)
              : 0.8 + 0.2 * tw1;
          const alpha = p.base * twinkle * dimSmooth;
          if (alpha <= 0.012) continue;

          let px = p.nx * w + pointer.x * p.z * 14;
          let py = p.ny * h + pointer.y * p.z * 14;

          // 轻斥力：被光标推开再回位，比整体跟随更像空间
          if (withRepel && !single) {
            const dx = px - mx;
            const dy = py - my;
            const d2 = dx * dx + dy * dy;
            if (d2 < REPEL2) {
              const d = Math.sqrt(d2) || 1;
              const f = (1 - d / REPEL) ** 2 * 17 * p.z;
              px += (dx / d) * f;
              py += (dy / d) * f;
            }
          }

          ctx.globalAlpha = Math.min(1, alpha);
          if (p.bucket === "bright") {
            // 亮星：柔光 + 预烘焙十字芒，加法混合叠出真实曝光
            const glow = glowSprite(p.color);
            if (glow) {
              const gs = p.r * 34;
              ctx.globalCompositeOperation = "lighter";
              ctx.globalAlpha = Math.min(1, alpha) * 0.22;
              ctx.drawImage(glow, px - gs / 2, py - gs / 2, gs, gs);
              ctx.globalAlpha = Math.min(1, alpha);
            }
            const s = p.r * 20;
            const sprite = flareSprite(p.color);
            if (sprite) ctx.drawImage(sprite, px - s / 2, py - s / 2, s, s);
            ctx.globalCompositeOperation = "source-over";
            continue;
          }
          ctx.fillStyle = p.color;
          ctx.beginPath();
          ctx.arc(px, py, p.r, 0, Math.PI * 2);
          ctx.fill();
          // 近层普通星带一层柔光（同样用 sprite，避免每帧建渐变）
          if (p.bucket === "star" && p.z > 0.74) {
            const glow = glowSprite(p.color);
            if (glow) {
              const gs = p.r * 9;
              ctx.globalCompositeOperation = "lighter";
              ctx.globalAlpha = Math.min(1, alpha) * 0.2;
              ctx.drawImage(glow, px - gs / 2, py - gs / 2, gs, gs);
              ctx.globalCompositeOperation = "source-over";
            }
          }
        }
      };

      drawBucket(buckets.dust, false);
      drawBucket(buckets.star, true);
      drawBucket(buckets.bright, true);
      ctx.globalAlpha = 1;

      // ── 流星：低频、短促，纯装饰 ──
      if (!single) {
        if (!meteor && now > nextMeteorAt) {
          const startX = rand(w * 0.15, w * 0.85);
          meteor = {
            x: startX,
            y: rand(h * 0.05, h * 0.35),
            vx: rand(2.6, 4.4),
            vy: rand(1.1, 1.9),
            life: 1,
          };
          nextMeteorAt = now + rand(9000, 17000);
        }
        if (meteor) {
          meteor.x += meteor.vx;
          meteor.y += meteor.vy;
          meteor.life -= 0.012;
          if (meteor.life <= 0) {
            meteor = null;
          } else {
            const tail = 104;
            const g = ctx.createLinearGradient(
              meteor.x,
              meteor.y,
              meteor.x - tail,
              meteor.y - tail * 0.42,
            );
            g.addColorStop(0, `rgba(255,236,246,${0.72 * meteor.life * dimSmooth})`);
            g.addColorStop(0.35, `rgba(232,238,255,${0.42 * meteor.life * dimSmooth})`);
            g.addColorStop(1, "rgba(232,238,255,0)");
            ctx.strokeStyle = g;
            ctx.lineWidth = 1.5;
            ctx.lineCap = "round";
            ctx.beginPath();
            ctx.moveTo(meteor.x, meteor.y);
            ctx.lineTo(meteor.x - tail, meteor.y - tail * 0.42);
            ctx.stroke();
            // 头部一点亮核，让流星不是一条「划线」
            ctx.globalAlpha = 0.5 * meteor.life * dimSmooth;
            ctx.fillStyle = "#fff6fb";
            ctx.beginPath();
            ctx.arc(meteor.x, meteor.y, 1.6, 0, Math.PI * 2);
            ctx.fill();
            ctx.globalAlpha = 1;
          }
        }
      }
    };

    const loop = (now: number) => {
      if (disposed) return;
      const t0 = performance.now();
      drawFrame(now);
      const cost = performance.now() - t0;
      if (cost > 24 && particles.length > 240) {
        slowFrames += 1;
        if (slowFrames > 36) {
          particles = particles.filter((_, i) => i % 2 === 0);
          buckets = { dust: [], star: [], bright: [] };
          for (const p of particles) buckets[p.bucket].push(p);
          slowFrames = 0;
        }
      } else {
        slowFrames = 0;
      }
      raf = requestAnimationFrame(loop);
    };

    const onPointerMove = (e: PointerEvent) => {
      const rect = canvas.getBoundingClientRect();
      pointer.tx = (e.clientX / window.innerWidth - 0.5) * 2;
      pointer.ty = (e.clientY / window.innerHeight - 0.5) * 2;
      pointer.px = e.clientX - rect.left;
      pointer.py = e.clientY - rect.top;
      pointer.inside = true;
    };
    const onPointerLeave = () => {
      pointer.tx = 0;
      pointer.ty = 0;
      pointer.px = -9999;
      pointer.py = -9999;
      pointer.inside = false;
    };

    resize();
    const ro = new ResizeObserver(() => resize());
    ro.observe(canvas);
    if (!reduceMotion) {
      window.addEventListener("pointermove", onPointerMove, { passive: true });
      window.addEventListener("pointerleave", onPointerLeave);
      raf = requestAnimationFrame(loop);
    } else {
      window.addEventListener("pointermove", onPointerMove, { passive: true });
    }

    return () => {
      disposed = true;
      cancelAnimationFrame(raf);
      ro.disconnect();
      window.removeEventListener("pointermove", onPointerMove);
      window.removeEventListener("pointerleave", onPointerLeave);
    };
  }, [isDark, domainKey]);

  return (
    <canvas
      ref={canvasRef}
      aria-hidden="true"
      className="pointer-events-none absolute inset-0 h-full w-full"
    />
  );
}

/* ── 亮星十字芒 sprite（按颜色缓存） ──
   每帧为每颗亮星算两段线性渐变代价太高，预烘焙后一次 drawImage 即可。 */
const flareCache = new Map<string, HTMLCanvasElement | null>();

function flareSprite(color: string): HTMLCanvasElement | null {
  if (flareCache.has(color)) return flareCache.get(color) ?? null;
  if (typeof document === "undefined") return null;

  const SIZE = 128;
  const half = SIZE / 2;
  const c = document.createElement("canvas");
  c.width = SIZE;
  c.height = SIZE;
  const x = c.getContext("2d");
  if (!x) {
    flareCache.set(color, null);
    return null;
  }

  // 中心光球：白核 → 色晕 → 透明，用多段衰减模拟指数软边（drei Stars 的软点思路）
  const core = x.createRadialGradient(half, half, 0, half, half, half * 0.52);
  core.addColorStop(0, "rgba(255,255,255,1)");
  core.addColorStop(0.16, "rgba(255,255,255,0.96)");
  core.addColorStop(0.34, hexAlpha(color, 0.5));
  core.addColorStop(0.62, hexAlpha(color, 0.13));
  core.addColorStop(1, hexAlpha(color, 0));
  x.fillStyle = core;
  x.beginPath();
  x.arc(half, half, half * 0.52, 0, Math.PI * 2);
  x.fill();

  // 星芒：长横 + 中竖 + 两条极淡斜芒，接近真实镜头的衍射
  x.globalCompositeOperation = "lighter";
  const rays: Array<[number, number, number, number, number]> = [
    [1, 0, 0.99, 0.85, 1.1],
    [-1, 0, 0.99, 0.85, 1.1],
    [0, 1, 0.7, 0.5, 1],
    [0, -1, 0.7, 0.5, 1],
    [0.72, 0.72, 0.4, 0.16, 0.8],
    [-0.72, -0.72, 0.4, 0.16, 0.8],
  ];
  for (const [dx, dy, len, a, lw] of rays) {
    const g = x.createLinearGradient(half, half, half + dx * half * len, half + dy * half * len);
    g.addColorStop(0, hexAlpha(color, a));
    g.addColorStop(0.38, hexAlpha(color, a * 0.24));
    g.addColorStop(1, hexAlpha(color, 0));
    x.strokeStyle = g;
    x.lineWidth = lw;
    x.beginPath();
    x.moveTo(half, half);
    x.lineTo(half + dx * half * len, half + dy * half * len);
    x.stroke();
  }

  flareCache.set(color, c);
  return c;
}

/* ── 柔光 sprite（按颜色缓存）──
   亮星的大范围光晕，加法混合叠加，避免每帧 createRadialGradient。 */
const glowCache = new Map<string, HTMLCanvasElement | null>();

function glowSprite(color: string): HTMLCanvasElement | null {
  if (glowCache.has(color)) return glowCache.get(color) ?? null;
  if (typeof document === "undefined") return null;

  const SIZE = 64;
  const half = SIZE / 2;
  const c = document.createElement("canvas");
  c.width = SIZE;
  c.height = SIZE;
  const x = c.getContext("2d");
  if (!x) {
    glowCache.set(color, null);
    return null;
  }

  const g = x.createRadialGradient(half, half, 0, half, half, half);
  g.addColorStop(0, hexAlpha(color, 0.55));
  g.addColorStop(0.32, hexAlpha(color, 0.2));
  g.addColorStop(0.66, hexAlpha(color, 0.05));
  g.addColorStop(1, hexAlpha(color, 0));
  x.fillStyle = g;
  x.fillRect(0, 0, SIZE, SIZE);

  glowCache.set(color, c);
  return c;
}

/** #rrggbb → rgba(...)，用于给星云渐变色加透明度 */
function hexAlpha(hex: string, alpha: number): string {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return hex;
  const n = parseInt(m[1], 16);
  return `rgba(${(n >> 16) & 255},${(n >> 8) & 255},${n & 255},${alpha})`;
}

/* ── 128px 噪声图块（模块级缓存）──
   只在 resize 时用一次：铺进静态层做 overlay，成本可以忽略。
   用中灰随机值，overlay 后只加细微颗粒、不改变整体明度。 */
let noiseTileCache: HTMLCanvasElement | null | undefined;

function noiseTile(): HTMLCanvasElement | null {
  if (noiseTileCache !== undefined) return noiseTileCache;
  if (typeof document === "undefined") return (noiseTileCache = null);

  const SIZE = 128;
  const tile = document.createElement("canvas");
  tile.width = SIZE;
  tile.height = SIZE;
  const c = tile.getContext("2d");
  if (!c) return (noiseTileCache = null);

  const img = c.createImageData(SIZE, SIZE);
  for (let i = 0; i < img.data.length; i += 4) {
    const v = (Math.random() * 255) | 0;
    img.data[i] = v;
    img.data[i + 1] = v;
    img.data[i + 2] = v;
    img.data[i + 3] = 255;
  }
  c.putImageData(img, 0, 0);
  noiseTileCache = tile;
  return tile;
}
