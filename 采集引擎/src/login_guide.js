// =====================================================================
// login_guide.js 京东商家后台扫码登录页面指引（2026-11-01）
// ---------------------------------------------------------------------
// 登录页打开后，在页面上绘制：
//   1. 半透明灰色遮罩（其余区域变暗）；
//   2. 二维码处挖透明洞（二维码清晰可见、可正常扫码）；
//   3. 顶部横幅 + 动态指向箭头 + 气泡提示「用京东APP扫一扫」。
// 由 jdlogin.js 在拿到二维码后调用，登录成功后清理。
// 本模块只依赖 Playwright Page，不读写账号目录。
// =====================================================================

export const LOGIN_GUIDE_ID = 'dn-login-guide';
const LOGIN_GUIDE_STYLE_ID = 'dn-login-guide-style';

/** 在登录页绘制扫码指引（幂等：已存在则直接返回，由页面内定时器持续跟随二维码位置） */
export async function drawLoginGuide(page) {
  if (!page || page.isClosed()) return;
  await page
    .evaluate(() => {
      if (document.getElementById('dn-login-guide')) return;

      if (!document.getElementById('dn-login-guide-style')) {
        const st = document.createElement('style');
        st.id = 'dn-login-guide-style';
        st.textContent = [
          '@keyframes dn-login-bob{0%,100%{transform:translateY(0)}50%{transform:translateY(10px)}}',
          '@keyframes dn-login-pulse{0%{box-shadow:0 0 0 0 rgba(124,58,237,.55)}70%{box-shadow:0 0 0 14px rgba(124,58,237,0)}100%{box-shadow:0 0 0 0 rgba(124,58,237,0)}}',
          '#dn-login-guide,#dn-login-guide *{box-sizing:border-box;font-family:system-ui,-apple-system,\'PingFang SC\',sans-serif}',
        ].join('\n');
        document.head.appendChild(st);
      }

      const box = document.createElement('div');
      box.id = 'dn-login-guide';
      box.style.cssText =
        'position:fixed;left:0;top:0;width:100%;height:100%;pointer-events:none;z-index:2147483646';
      box.innerHTML =
        '<svg id="dn-login-mask" style="position:absolute;left:0;top:0;transition:opacity .25s ease" width="0" height="0">' +
        '<defs><mask id="dn-login-mask-def" maskUnits="userSpaceOnUse">' +
        '<rect id="dn-login-mask-bg" x="0" y="0" fill="#fff"></rect>' +
        '<rect id="dn-login-hole" rx="14" ry="14" fill="#000"></rect>' +
        '</mask></defs>' +
        '<rect id="dn-login-dim" x="0" y="0" fill="rgba(17,24,39,.55)" mask="url(#dn-login-mask-def)"></rect>' +
        '</svg>' +
        '<div id="dn-login-ring" style="position:absolute;border:2px solid #7c3aed;border-radius:14px;' +
        'animation:dn-login-pulse 1.8s ease-out infinite;transition:all .25s ease"></div>' +
        '<div id="dn-login-arrow" style="position:absolute;width:46px;height:56px;margin-left:-23px;' +
        'animation:dn-login-bob 1.1s ease-in-out infinite;filter:drop-shadow(0 8px 14px rgba(124,58,237,.45));' +
        'transition:left .3s ease,top .3s ease,opacity .25s ease">' +
        '<svg id="dn-login-arrow-svg" width="46" height="56" viewBox="0 0 46 56" style="display:block;transform-origin:center;transition:transform .3s ease">' +
        '<path d="M23 54 L6 34 H18 V3 H28 V34 H40 Z" fill="#7c3aed"></path></svg></div>' +
        '<div id="dn-login-bubble" style="position:absolute;background:#fff;color:#3f3f46;border:1px solid #7c3aed;' +
        'border-radius:12px;padding:8px 12px;font-size:13px;box-shadow:0 8px 24px rgba(124,58,237,.28);' +
        'white-space:nowrap;transition:left .25s ease,top .25s ease,opacity .25s ease">① 用京东APP扫一扫</div>' +
        '<div style="position:absolute;left:50%;top:18px;transform:translateX(-50%);' +
        'background:linear-gradient(135deg,#4338ca,#6d28d9);color:#fff;border-radius:14px;' +
        'padding:12px 18px;box-shadow:0 10px 30px rgba(67,56,202,.35);' +
        'font-size:14px;line-height:1.6;max-width:640px;text-align:center;">' +
        '<b>请扫码登录京东商家后台</b>' +
        '<div style="font-size:12.5px;opacity:.92;margin-top:4px">使用京东APP扫描下方二维码，扫码成功后窗口会自动跳转</div>' +
        '<div style="font-size:12px;opacity:.8;margin-top:2px">若二维码已过期，请在页面上点击「刷新」后重新扫码</div>' +
        '</div>';
      document.body.appendChild(box);

      function qrImg() {
        const list = [
          'img[alt="二维码"]',
          '.qrcode-scan .qrcode > img',
          '.qrcode img',
          '[class*="qrcode"] img',
        ];
        for (const sel of list) {
          const el = document.querySelector(sel);
          if (el) {
            const r = el.getBoundingClientRect();
            if (r.width > 60 && r.height > 60) return el;
          }
        }
        return null;
      }

      function layout() {
        const vw = window.innerWidth;
        const vh = window.innerHeight;
        const svg = document.getElementById('dn-login-mask');
        const bg = document.getElementById('dn-login-mask-bg');
        const dim = document.getElementById('dn-login-dim');
        const hole = document.getElementById('dn-login-hole');
        const ring = document.getElementById('dn-login-ring');
        const arrow = document.getElementById('dn-login-arrow');
        const arrowSvg = document.getElementById('dn-login-arrow-svg');
        const bubble = document.getElementById('dn-login-bubble');
        if (!svg || !bg || !dim || !hole || !ring || !arrow || !arrowSvg || !bubble) return;

        svg.setAttribute('width', String(vw));
        svg.setAttribute('height', String(vh));
        bg.setAttribute('width', String(vw));
        bg.setAttribute('height', String(vh));
        dim.setAttribute('width', String(vw));
        dim.setAttribute('height', String(vh));

        const qr = qrImg();
        if (!qr) {
          // 还没渲染出二维码：先整体不压暗，避免挡住登录页操作
          svg.style.opacity = '0';
          ring.style.display = 'none';
          arrow.style.opacity = '0';
          bubble.style.opacity = '0';
          return;
        }
        svg.style.opacity = '1';
        const r = qr.getBoundingClientRect();
        const pad = 16;
        const x = Math.max(0, r.left - pad);
        const y = Math.max(0, r.top - pad);
        const w = r.width + pad * 2;
        const h = r.height + pad * 2;
        hole.setAttribute('x', String(x));
        hole.setAttribute('y', String(y));
        hole.setAttribute('width', String(w));
        hole.setAttribute('height', String(h));
        ring.style.display = 'block';
        ring.style.left = x + 'px';
        ring.style.top = y + 'px';
        ring.style.width = w + 'px';
        ring.style.height = h + 'px';

        const cx = r.left + r.width / 2;
        // 二维码上方若贴得太近（会被顶部横幅压住），箭头改放到下方朝上
        const above = y >= 190;
        arrow.style.opacity = '1';
        arrow.style.left = cx + 'px';
        arrow.style.top = (above ? y - 62 : y + h + 8) + 'px';
        arrowSvg.style.transform = above ? 'rotate(0deg)' : 'rotate(180deg)';

        bubble.style.opacity = '1';
        bubble.style.left = Math.max(12, above ? r.right + 18 : cx + 34) + 'px';
        bubble.style.top = (above ? y : y + h + 10) + 'px';
      }

      layout();
      if (window.__dnLoginGuideTimer) clearInterval(window.__dnLoginGuideTimer);
      window.__dnLoginGuideTimer = setInterval(layout, 500);
      window.addEventListener('resize', layout, { passive: true });
    })
    .catch(() => {});
}

/** 清理登录指引（登录成功/页面关闭时调用） */
export async function clearLoginGuide(page) {
  if (!page || page.isClosed()) return;
  await page
    .evaluate(() => {
      const box = document.getElementById('dn-login-guide');
      if (box) box.remove();
      const st = document.getElementById('dn-login-guide-style');
      if (st) st.remove();
      if (window.__dnLoginGuideTimer) {
        clearInterval(window.__dnLoginGuideTimer);
        window.__dnLoginGuideTimer = null;
      }
    })
    .catch(() => {});
}
