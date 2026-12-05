/* Ark Archiver — MoviePilot-Style Phase 1 UI Redesign
 * - "功能插件" (Plugin Card Wall): Categories, Naming, Junk/Dedup, Schedules, Date Folding, AI Assistant
 * - "存储与目录" (Storage Center): Display-first Default Output Library + System Dirs + Custom Favorites
 * - Clean Scan/Schedule Modals: Deduped target select, 3-way output mode, collapsible advanced options
 */
(() => {
  'use strict';

  const IN_PLACE_SENTINEL = '__IN_PLACE__';
  const BASE_PATH = window.location.pathname.startsWith('/archiver') ? '/archiver' : '';
  const TOKEN_KEY = 'archiver_access_token';

  let cachedTargets = [];
  let cachedRules = {};
  let cachedSchedules = [];
  let cachedDateCfg = null;
  let cachedIndexStats = { indexed_count: 0 };
  let activePluginKey = '';

  const $ = (id) => document.getElementById(id);

  function apiUrl(path) {
    if (!path) return BASE_PATH || '/';
    if (/^https?:\/\//i.test(path)) return path;
    return `${BASE_PATH}${path.startsWith('/') ? path : '/' + path}`;
  }

  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function getToken() {
    try { return window.localStorage.getItem(TOKEN_KEY) || ''; } catch { return ''; }
  }

  async function apiReq(path, options = {}) {
    const headers = Object.assign({}, options.headers || {});
    const token = getToken();
    if (token) headers.Authorization = `Bearer ${token}`;
    let body = options.body;
    if (body !== undefined && typeof body !== 'string') {
      headers['Content-Type'] = 'application/json; charset=utf-8';
      body = JSON.stringify(body);
    }
    const resp = await window.fetch(apiUrl(path), {
      method: options.method || 'GET',
      headers,
      body,
    });
    const txt = await resp.text();
    let data = null;
    if (txt) {
      try { data = JSON.parse(txt); } catch { data = null; }
    }
    if (!resp.ok) {
      const msg = (data && data.error && (data.error.message || data.error)) || `HTTP ${resp.status}`;
      throw new Error(msg);
    }
    return data || {};
  }

  function toast(msg, type = 'ok') {
    const box = $('toast-container');
    if (!box) return;
    const el = document.createElement('div');
    el.className = `toast ${type}`;
    el.textContent = msg;
    box.appendChild(el);
    window.setTimeout(() => el.remove(), 3500);
  }

  function defaultOutCID() {
    return String((cachedRules && cachedRules.default_output_root_cid) || '').trim();
  }

  function targetNameByCID(cid) {
    if (!cid) return '';
    const hit = cachedTargets.find((t) => String(t.cid || '').trim() === String(cid).trim());
    return hit ? (hit.name || hit.target_key || cid) : '';
  }

  function formatDefaultOutLabel() {
    const cid = defaultOutCID();
    if (!cid) return '跟随全局默认（当前未设，即原地整理）';
    const name = targetNameByCID(cid);
    return name ? `跟随全局默认（${name}）` : `跟随全局默认（CID: ${cid}）`;
  }

  /* ==================== 1. Relabel Tabs to MP Architecture ==================== */
  function relabelNavigation() {
    document.querySelectorAll('[data-tab="schedules"] span').forEach((sp) => {
      if (sp.textContent.includes('定时')) sp.textContent = '存储与目录';
    });
    document.querySelectorAll('[data-tab="rules"] span').forEach((sp) => {
      if (sp.textContent.includes('规则')) sp.textContent = '功能插件';
    });
  }

  /* ==================== 2. MP Plugin Card Wall (replaces #view-rules) ==================== */
  const PLUGINS = [
    {
      key: 'categories',
      paneId: 'rules-pane-categories',
      name: '分类与归档规则',
      desc: '定义文件如何按关键词、扩展名或日期自动归类到目标子目录。',
      iconClass: 'mp-icon-green',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>',
      kind: 'rules',
    },
    {
      key: 'naming',
      paneId: 'rules-pane-naming',
      name: '命名清洗词库',
      desc: '自动去除广告网址前缀、冗余标签，并设定老旧资源直入待删除的年份线。',
      iconClass: 'mp-icon-blue',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>',
      kind: 'rules',
    },
    {
      key: 'regex_rules',
      paneId: 'mp-pane-regex-rules',
      name: '正则清洗规则',
      desc: '查看、修改、停用或删除内置正则，并自由添加自定义正则规则。',
      iconClass: 'mp-icon-indigo',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>',
      kind: 'rules',
    },
    {
      key: 'year_rules',
      paneId: 'mp-pane-year-rules',
      name: '年份与日期规则',
      desc: '设置旧资源年份阈值、日期前缀格式与指定文件夹固定年份。',
      iconClass: 'mp-icon-cyan',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/></svg>',
      kind: 'rules',
    },
    {
      key: 'junk',
      paneId: 'rules-pane-junk',
      name: '广告过滤与查重',
      desc: '识别低质小视频、广告宣传文件，并配置 SHA1 完全重复文件的保留策略。',
      iconClass: 'mp-icon-rose',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>',
      kind: 'rules',
    },
    {
      key: 'media_exts',
      paneId: 'mp-pane-media-exts',
      name: '媒体文件类型',
      desc: '自定义视频、图片、音频与压缩包 4 组识别扩展名白名单。',
      iconClass: 'mp-icon-blue',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="4" width="20" height="16" rx="2"/><path d="m10 9 5 3-5 3V9Z"/></svg>',
      kind: 'rules',
    },
    {
      key: 'schedules',
      paneId: 'sched-pane-content',
      name: '定时自动归档',
      desc: '按 Cron 计划定时扫描指定目录并自动执行高置信度安全条目，支持熔断保护。',
      iconClass: 'mp-icon-amber',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>',
      kind: 'schedules',
    },
    {
      key: 'folding',
      paneId: 'sched-pane-folding',
      name: '日期目录自动折叠',
      desc: '将昨日及更早的 YYYY-MM-DD 日期目录自动归并至「归档区/历史归档」，清理空壳。',
      iconClass: 'mp-icon-teal',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect width="18" height="18" x="3" y="4" rx="2"/><line x1="16" x2="16" y1="2" y2="6"/><line x1="8" x2="8" y1="2" y2="6"/><line x1="3" x2="21" y1="10" y2="10"/></svg>',
      kind: 'folding',
    },
    {
      key: 'ai',
      paneId: 'rules-pane-ai',
      name: 'AI 辅助整理',
      desc: '导出目录采样或待确认项给外部 AI 生成分类与命名建议，粘贴 JSON 一键导入。',
      iconClass: 'mp-icon-purple',
      iconSvg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m12 3-1.9 5.8a2 2 0 0 1-1.3 1.3L3 12l5.8 1.9a2 2 0 0 1 1.3 1.3L12 21l1.9-5.8a2 2 0 0 1 1.3-1.3L21 12l-5.8-1.9a2 2 0 0 1-1.3-1.3Z"/></svg>',
      kind: 'ai',
    },
  ];

  function ensureDockAndModals() {
    if (!$('mp-pane-dock')) {
      const dock = document.createElement('div');
      dock.id = 'mp-pane-dock';
      dock.className = 'ux-hidden';
      document.body.appendChild(dock);
    }

    if (!$('mp-plugin-modal')) {
      const overlay = document.createElement('div');
      overlay.id = 'mp-plugin-modal';
      overlay.className = 'modal-overlay hidden';
      overlay.setAttribute('role', 'dialog');
      overlay.setAttribute('aria-modal', 'true');
      overlay.innerHTML = `
        <div class="modal">
          <div class="modal-header">
            <h3 id="mp-plugin-modal-title" class="modal-title">插件配置</h3>
            <button type="button" id="mp-plugin-modal-close" class="btn btn-ghost btn-xs btn-icon-only" aria-label="关闭">✕</button>
          </div>
          <div id="mp-plugin-modal-body"></div>
          <div id="mp-plugin-modal-footer" class="modal-footer"></div>
        </div>`;
      document.body.appendChild(overlay);

      $('mp-plugin-modal-close').addEventListener('click', closePluginModal);
      overlay.addEventListener('click', (e) => { if (e.target === overlay) closePluginModal(); });
    }

    if (!$('mp-default-dir-modal')) {
      const overlay = document.createElement('div');
      overlay.id = 'mp-default-dir-modal';
      overlay.className = 'modal-overlay hidden';
      overlay.setAttribute('role', 'dialog');
      overlay.setAttribute('aria-modal', 'true');
      overlay.innerHTML = `
        <div class="modal" style="max-width:500px;">
          <div class="modal-header">
            <h3 class="modal-title">设置默认成品输出目录</h3>
            <button type="button" id="mp-defdir-close" class="btn btn-ghost btn-xs btn-icon-only" aria-label="关闭">✕</button>
          </div>
          <div class="modal-body" style="display:flex;flex-direction:column;gap:14px;">
            <div class="field">
              <label for="mp-defdir-select" class="field-label">选择成品库目录</label>
              <select id="mp-defdir-select" class="select"></select>
              <div class="field-hint">新建扫描和定时任务选“跟随全局默认”时，会自动把整理后的成品输出到此目录。</div>
            </div>
            <div id="mp-defdir-manual-wrap" class="field ux-hidden">
              <label for="mp-defdir-cid" class="field-label">手动输入目录 CID</label>
              <input id="mp-defdir-cid" type="text" class="input" placeholder="例如：3576362885481235479" />
            </div>
          </div>
          <div class="modal-footer">
            <button type="button" id="mp-defdir-cancel" class="btn btn-ghost">取消</button>
            <button type="button" id="mp-defdir-save" class="btn btn-primary">保存设置</button>
          </div>
        </div>`;
      document.body.appendChild(overlay);

      const closeFn = () => overlay.classList.add('hidden');
      $('mp-defdir-close').addEventListener('click', closeFn);
      $('mp-defdir-cancel').addEventListener('click', closeFn);
      overlay.addEventListener('click', (e) => { if (e.target === overlay) closeFn(); });
      $('mp-defdir-select').addEventListener('change', () => {
        const isManual = $('mp-defdir-select').value === '__MANUAL__';
        $('mp-defdir-manual-wrap').classList.toggle('ux-hidden', !isManual);
        if (isManual) $('mp-defdir-cid').focus();
      });
      $('mp-defdir-save').addEventListener('click', async () => {
        const v = $('mp-defdir-select').value;
        const cid = v === '__MANUAL__' ? $('mp-defdir-cid').value.trim() : v;
        await saveDefaultOutputCID(cid);
        closeFn();
      });
    }
  }

  function parkExistingPanes() {
    ensureDockAndModals();
    const dock = $('mp-pane-dock');
    PLUGINS.forEach((p) => {
      const el = $(p.paneId);
      if (el && el.parentElement !== dock) {
        dock.appendChild(el);
      }
    });
  }

  function mountPluginWall() {
    const viewRules = $('view-rules');
    if (!viewRules || $('mp-plugin-wall')) return;

    parkExistingPanes();
    const oldCard = viewRules.querySelector(':scope > .card');
    if (oldCard) oldCard.classList.add('ux-hidden');

    const wall = document.createElement('div');
    wall.id = 'mp-plugin-wall';
    wall.innerHTML = `
      <div class="mp-section-head">
        <div>
          <h2 class="mp-section-title">功能插件中心</h2>
          <p class="mp-section-sub">点击任意功能卡片即可打开独立配置面板，所有规则修改均支持零请求本地重算预览。</p>
        </div>
      </div>
      <div id="mp-plugin-grid" class="mp-plugin-grid"></div>
    `;
    viewRules.appendChild(wall);
    renderPluginCards();
  }

  function pluginStatusSummary(key) {
    if (key === 'categories') {
      const cats = Array.isArray(cachedRules.categories) ? cachedRules.categories : [];
      const enabled = cats.filter((c) => c.enabled !== false).length;
      return { badge: `${enabled} 条生效`, badgeCls: 'badge-ok', stat: `共 ${cats.length} 条分类规则` };
    }
    if (key === 'naming') {
      const cnt = Array.isArray(cachedRules.strip_prefixes) ? cachedRules.strip_prefixes.length : 0;
      const yr = cachedRules.delete_before_year || 2020;
      return { badge: `<${yr} 待删`, badgeCls: 'badge-info', stat: `自定义清洗词 ${cnt} 条` };
    }
    if (key === 'junk') {
      const mb = cachedRules.small_video_mb ?? 100;
      const kws = Array.isArray(cachedRules.ad_keywords) ? cachedRules.ad_keywords.length : 0;
      return { badge: `小视频 <${mb}MB`, badgeCls: 'badge-warn', stat: `广告词 ${kws} 条` };
    }
    if (key === 'schedules') {
      const en = cachedSchedules.filter((s) => s.enabled).length;
      return {
        badge: en > 0 ? `已启用 ${en} 个` : '未启用',
        badgeCls: en > 0 ? 'badge-ok' : 'badge-neutral',
        stat: `共 ${cachedSchedules.length} 个定时任务`,
      };
    }
    if (key === 'folding') {
      const on = Boolean(cachedDateCfg && cachedDateCfg.auto_enabled);
      const mode = cachedDateCfg && cachedDateCfg.retention_mode === 'days'
        ? `保留近 ${(cachedDateCfg.retention_days != null ? cachedDateCfg.retention_days : 14)} 天`
        : '保留当月';
      return {
        badge: on ? '自动开启' : '仅手动',
        badgeCls: on ? 'badge-ok' : 'badge-neutral',
        stat: mode,
      };
    }
    if (key === 'regex_rules') {
      const rx = (cachedRules && cachedRules.clean_options && Array.isArray(cachedRules.clean_options.regex_rules)) ? cachedRules.clean_options.regex_rules : [];
      const enabled = rx.filter((r) => r.enabled !== false).length;
      return { badge: `${enabled} / ${rx.length} 条启用`, badgeCls: enabled > 0 ? 'badge-ok' : 'badge-neutral', stat: '默认正则可修改或删除' };
    }
    if (key === 'year_rules') {
      const yr = (cachedRules && cachedRules.delete_before_year) || 2020;
      const ov = (cachedRules && Array.isArray(cachedRules.folder_year_overrides)) ? cachedRules.folder_year_overrides.length : 0;
      return { badge: `阈值 ${yr} 年`, badgeCls: 'badge-info', stat: ov > 0 ? `已指定 ${ov} 个目录固定年份` : '旧片年份线与日期前缀' };
    }
    if (key === 'media_exts') {
      const me = (cachedRules && cachedRules.media_extensions) || {};
      const vc = Array.isArray(me.video) ? me.video.length : 12;
      return { badge: `${vc} 种视频后缀`, badgeCls: 'badge-info', stat: '视频 / 图片 / 音频 / 压缩包' };
    }
    return { badge: 'Prompt / JSON', badgeCls: 'badge-info', stat: '支持目录采样与方案导入' };
  }

  function renderPluginCards() {
    const grid = $('mp-plugin-grid');
    if (!grid) return;
    grid.innerHTML = PLUGINS.map((p) => {
      const st = pluginStatusSummary(p.key);
      const quickBtn = p.key === 'folding'
        ? `<button type="button" class="btn btn-secondary btn-xs" data-mp-quick-fold="1">立即折叠</button>`
        : '';
      return `
        <article class="mp-plugin-card" data-mp-plugin="${p.key}">
          <div class="mp-plugin-top">
            <div class="mp-plugin-icon ${p.iconClass}">${p.iconSvg}</div>
            <div class="mp-plugin-meta">
              <div class="mp-plugin-title-row">
                <span class="mp-plugin-name">${esc(p.name)}</span>
                <span class="badge ${st.badgeCls}">${esc(st.badge)}</span>
              </div>
              <p class="mp-plugin-desc">${esc(p.desc)}</p>
            </div>
          </div>
          <div class="mp-plugin-footer">
            <span class="mp-plugin-stat">${esc(st.stat)}</span>
            <div class="mp-plugin-actions">
              ${quickBtn}
              <button type="button" class="btn btn-primary btn-xs" data-mp-open="${p.key}">配置</button>
            </div>
          </div>
        </article>`;
    }).join('');

    grid.querySelectorAll('[data-mp-plugin]').forEach((card) => {
      card.addEventListener('click', (e) => {
        if (e.target.closest('[data-mp-quick-fold]')) {
          e.stopPropagation();
          openPluginModal('folding');
          window.setTimeout(() => { const b = $('btn-ark-da-run'); if (b) b.click(); }, 80);
          return;
        }
        openPluginModal(card.dataset.mpPlugin);
      });
    });
  }

  function openPluginModal(key) {
    const plugin = PLUGINS.find((p) => p.key === key);
    if (!plugin) return;
    ensureDockAndModals();
    const body = $('mp-plugin-modal-body');
    const footer = $('mp-plugin-modal-footer');
    const dock = $('mp-pane-dock');

    // Return any previously mounted pane to dock
    Array.from(body.children).forEach((ch) => dock.appendChild(ch));

    const pane = $(plugin.paneId);
    if (!pane) return;
    activePluginKey = key;
    $('mp-plugin-modal-title').textContent = plugin.name;
    body.appendChild(pane);

    // Build context-aware modal footer wired to original buttons
    if (plugin.kind === 'rules') {
      footer.innerHTML = `
        <button type="button" class="btn btn-ghost btn-sm" id="mp-foot-close">关闭</button>
        <div class="mp-modal-footer-right">
          <button type="button" class="btn btn-secondary btn-sm" id="mp-foot-save">保存规则</button>
          <button type="button" class="btn btn-primary btn-sm" id="mp-foot-save-recompute">保存并重算当前方案</button>
        </div>`;
      $('mp-foot-save').addEventListener('click', () => { const b = $('btn-rules-save'); if (b) b.click(); });
      $('mp-foot-save-recompute').addEventListener('click', () => { const b = $('btn-rules-save-recompute'); if (b) b.click(); });
    } else if (plugin.kind === 'schedules') {
      footer.innerHTML = `
        <button type="button" class="btn btn-ghost btn-sm" id="mp-foot-close">关闭</button>
        <div class="mp-modal-footer-right">
          <button type="button" class="btn btn-primary btn-sm" id="mp-foot-new-sched">+ 新建定时任务</button>
        </div>`;
      $('mp-foot-new-sched').addEventListener('click', () => {
        const b = $('btn-new-schedule');
        if (b) b.click();
      });
      // Ensure latest schedules are loaded
      const schedBtn = document.querySelector('[data-sched-tab="content"]');
      if (schedBtn) schedBtn.click();
    } else if (plugin.kind === 'folding') {
      footer.innerHTML = `
        <button type="button" class="btn btn-ghost btn-sm" id="mp-foot-close">关闭</button>
        <div class="mp-modal-footer-right">
          <button type="button" class="btn btn-ghost btn-sm" id="mp-foot-fold-preset">推荐 7 天缓冲</button>
          <button type="button" class="btn btn-secondary btn-sm" id="mp-foot-fold-save">保存配置</button>
          <button type="button" class="btn btn-secondary btn-sm" id="mp-foot-fold-prev">预览</button>
          <button type="button" class="btn btn-primary btn-sm" id="mp-foot-fold-run">立即折叠</button>
        </div>`;
      $('mp-foot-fold-preset').addEventListener('click', () => { const b = $('btn-ark-da-preset7'); if (b) b.click(); });
      $('mp-foot-fold-save').addEventListener('click', () => { const b = $('btn-ark-da-save'); if (b) b.click(); });
      $('mp-foot-fold-prev').addEventListener('click', () => { const b = $('btn-ark-da-preview'); if (b) b.click(); });
      $('mp-foot-fold-run').addEventListener('click', () => { const b = $('btn-ark-da-run'); if (b) b.click(); });
      const foldTab = document.querySelector('[data-sched-tab="folding"]');
      if (foldTab) foldTab.click();
    } else {
      footer.innerHTML = `<div class="mp-modal-footer-right"><button type="button" class="btn btn-primary btn-sm" id="mp-foot-close">完成</button></div>`;
    }

    const closeBtn = $('mp-foot-close');
    if (closeBtn) closeBtn.addEventListener('click', closePluginModal);
    $('mp-plugin-modal').classList.remove('hidden');
  }

  function closePluginModal() {
    const overlay = $('mp-plugin-modal');
    const body = $('mp-plugin-modal-body');
    const dock = $('mp-pane-dock');
    if (body && dock) {
      Array.from(body.children).forEach((ch) => dock.appendChild(ch));
    }
    if (overlay) overlay.classList.add('hidden');
    activePluginKey = '';
    refreshAllMetadata();
  }

  /* ==================== 3. MP Storage & Directories Center (replaces #view-schedules) ==================== */
  function mountStorageCenter() {
    const viewSched = $('view-schedules');
    if (!viewSched || $('mp-storage-center')) return;

    parkExistingPanes();
    const oldCard = viewSched.querySelector(':scope > .card');
    if (oldCard) oldCard.classList.add('ux-hidden');

    const wrap = document.createElement('div');
    wrap.id = 'mp-storage-center';
    wrap.className = 'mp-storage-wrap';
    wrap.innerHTML = `
      <div class="mp-hero-dir-card">
        <div class="mp-hero-dir-left">
          <div class="mp-plugin-icon mp-icon-green">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/><path d="M9 14l2 2 4-4"/></svg>
          </div>
          <div class="mp-hero-dir-info">
            <div class="mp-hero-dir-label">全局默认成品输出目录</div>
            <div id="mp-hero-def-val" class="mp-hero-dir-value">读取中...</div>
            <div class="field-hint">新建扫描与定时任务选择“跟随全局默认”时，所有整理后的成品都会输出到此目录。</div>
          </div>
        </div>
        <div class="mp-hero-dir-right">
          <label class="toggle-switch" title="把旧日期目录搬空后自动删除空壳">
            <input type="checkbox" id="mp-hero-clean-shells" role="switch" checked />
            <span class="toggle-track" aria-hidden="true"></span>
            <span class="toggle-label">自动清理空日期壳</span>
          </label>
          <span id="mp-hero-sha1-badge" class="badge badge-neutral">SHA1 索引 0</span>
          <button type="button" id="mp-hero-sync-btn" class="btn btn-secondary btn-sm">同步索引</button>
          <button type="button" id="mp-hero-change-btn" class="btn btn-primary btn-sm">更改目录</button>
        </div>
      </div>

      <div>
        <div class="mp-section-head">
          <div>
            <h2 class="mp-section-title">常用整理目录</h2>
            <p class="mp-section-sub">先在这里给常用 115 目录起好别名，全站新建扫描和定时任务直接选中文名即可，不再反复填 CID。</p>
          </div>
          <button type="button" id="mp-btn-add-target" class="btn btn-primary btn-sm">+ 添加常用目录</button>
        </div>
        <div id="mp-custom-dirs-grid" class="mp-dir-card-grid"></div>
      </div>

      <div>
        <div class="mp-section-head">
          <div>
            <h2 class="mp-section-title">Ark 系统初始化目录</h2>
            <p class="mp-section-sub">由主程序“一键初始化云根目录”自动维护的标准 115 目录层级。</p>
          </div>
        </div>
        <div id="mp-sys-dirs-grid" class="mp-dir-card-grid"></div>
      </div>
    `;
    viewSched.appendChild(wrap);

    $('mp-hero-change-btn').addEventListener('click', openDefaultDirModal);
    $('mp-hero-sync-btn').addEventListener('click', () => {
      const b = $('btn-sync-output-index');
      if (b) b.click();
    });
    $('mp-hero-clean-shells').addEventListener('change', async (e) => {
      const checked = e.target.checked;
      const origChk = $('rule-clean-shells');
      if (origChk) origChk.checked = checked;
      try {
        const nextRules = Object.assign({}, cachedRules, { auto_clean_empty_date_shells: checked });
        cachedRules = await apiReq('/api/v1/rules', { method: 'PUT', body: nextRules });
        toast(checked ? '已开启搬空旧日期壳自动清理' : '已关闭自动清理空日期壳', 'ok');
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    $('mp-btn-add-target').addEventListener('click', () => {
      const proxyBtn = document.querySelector('[data-manage-targets]');
      if (proxyBtn) proxyBtn.click();
    });

    renderStorageCenter();
  }

  async function saveDefaultOutputCID(cid) {
    try {
      const rules = Object.keys(cachedRules).length ? cachedRules : await apiReq('/api/v1/rules');
      const next = Object.assign({}, rules, { default_output_root_cid: String(cid || '').trim() });
      cachedRules = await apiReq('/api/v1/rules', { method: 'PUT', body: next });
      const origInp = $('rule-default-output-cid');
      if (origInp) origInp.value = cachedRules.default_output_root_cid || '';
      toast(cachedRules.default_output_root_cid ? '默认成品输出目录已更新' : '已切换为默认原地整理', 'ok');
      renderStorageCenter();
      OUTPUT_PAIRS.forEach((p) => syncOutputModeUI(p, false));
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  function openDefaultDirModal() {
    ensureDockAndModals();
    const sel = $('mp-defdir-select');
    const cur = defaultOutCID();
    const opts = ['<option value="">不设独立成品库（默认在源目录原地整理）</option>'];
    let matched = false;
    cachedTargets.forEach((t) => {
      if (!t.cid) return;
      const cid = String(t.cid).trim();
      if (cid === cur) matched = true;
      opts.push(`<option value="${esc(cid)}">${esc(t.name || t.target_key || cid)}（CID: ${esc(cid)}）</option>`);
    });
    opts.push('<option value="__MANUAL__">手动输入其他目录 CID…</option>');
    sel.innerHTML = opts.join('');

    if (!cur) {
      sel.value = '';
      $('mp-defdir-manual-wrap').classList.add('ux-hidden');
      $('mp-defdir-cid').value = '';
    } else if (matched) {
      sel.value = cur;
      $('mp-defdir-manual-wrap').classList.add('ux-hidden');
      $('mp-defdir-cid').value = cur;
    } else {
      sel.value = '__MANUAL__';
      $('mp-defdir-manual-wrap').classList.remove('ux-hidden');
      $('mp-defdir-cid').value = cur;
    }
    $('mp-default-dir-modal').classList.remove('hidden');
    attachFolderPickersToArchiverCIDs();
  }

  function renderStorageCenter() {
    const defVal = $('mp-hero-def-val');
    if (!defVal) return;

    const curDef = defaultOutCID();
    const curName = targetNameByCID(curDef);
    if (!curDef) {
      defVal.innerHTML = `<span>原地整理</span><span class="badge badge-neutral">未指定独立成品库</span>`;
    } else if (curName) {
      defVal.innerHTML = `<span>${esc(curName)}</span><span class="badge badge-ok">CID: ${esc(curDef)}</span>`;
    } else {
      defVal.innerHTML = `<span>自定义目录</span><span class="badge badge-ok">CID: ${esc(curDef)}</span>`;
    }

    const chk = $('mp-hero-clean-shells');
    if (chk) chk.checked = cachedRules.auto_clean_empty_date_shells !== false;
    const sha1El = $('mp-hero-sha1-badge');
    if (sha1El) sha1El.textContent = `SHA1 索引 ${cachedIndexStats.indexed_count || 0}`;

    const sysDirs = cachedTargets.filter((t) => !t.deletable);
    const customDirs = cachedTargets.filter((t) => t.deletable);

    const renderDirCard = (t, allowDel) => {
      const cid = String(t.cid || '').trim();
      const isDef = Boolean(curDef && cid === curDef);
      return `
        <div class="mp-dir-card ${isDef ? 'is-default' : ''}">
          <div class="mp-dir-card-top">
            <div class="mp-dir-name">${esc(t.name || t.target_key)}</div>
            ${isDef ? '<span class="badge badge-ok">当前默认成品库</span>' : `<span class="badge badge-neutral">${allowDel ? '自定义' : '系统目录'}</span>`}
          </div>
          <div class="mp-dir-cid">CID: ${esc(cid || '--')} · 深度 ${t.depth || 10}</div>
          <div class="mp-dir-card-foot">
            ${isDef
              ? '<span class="text-xs text-muted">新建任务默认输出到此</span>'
              : `<button type="button" class="btn btn-secondary btn-xs" data-mp-set-def="${esc(cid)}">设为默认成品库</button>`}
            ${allowDel ? `<button type="button" class="btn btn-ghost btn-xs" data-mp-del-target="${esc(t.id)}">删除</button>` : ''}
          </div>
        </div>`;
    };

    const customGrid = $('mp-custom-dirs-grid');
    if (customGrid) {
      customGrid.innerHTML = customDirs.length
        ? customDirs.map((t) => renderDirCard(t, true)).join('')
        : `<div class="mp-dir-card" style="grid-column:1/-1;align-items:center;text-align:center;padding:24px;">
             <div class="text-muted">还没有添加自定义常用目录，点击右上角「+ 添加常用目录」为你的成品库或待整理目录起个好记的名字。</div>
           </div>`;
    }

    const sysGrid = $('mp-sys-dirs-grid');
    if (sysGrid) {
      sysGrid.innerHTML = sysDirs.length
        ? sysDirs.map((t) => renderDirCard(t, false)).join('')
        : '<div class="text-muted text-xs">尚未初始化 115 云根目录，请在主站「插件中心 → 115 网盘连接」中一键初始化。</div>';
    }

    document.querySelectorAll('[data-mp-set-def]').forEach((btn) => {
      btn.addEventListener('click', () => saveDefaultOutputCID(btn.dataset.mpSetDef));
    });
    document.querySelectorAll('[data-mp-del-target]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        try {
          await apiReq(`/api/v1/targets/${encodeURIComponent(btn.dataset.mpDelTarget)}`, { method: 'DELETE' });
          toast('已移除常用目录', 'ok');
          await refreshAllMetadata();
        } catch (err) {
          toast(err.message, 'error');
        }
      });
    });
  }

  /* ==================== 4. Clean Scan & Schedule Modals ==================== */
  const TARGET_PAIRS = [
    { selectId: 'scan-target-select', inputId: 'scan-target-cid', label: '扫描目标目录' },
    { selectId: 'sched-target-select', inputId: 'sched-target-cid', label: '定时整理目标目录' },
    { selectId: 'ai-cid-target-select', inputId: 'ai-cid-input', label: '采样目标目录' },
  ];
  const OUTPUT_PAIRS = [
    { inputId: 'scan-output-cid', modeId: 'scan-output-mode', quickId: 'scan-output-quick' },
    { inputId: 'sched-output-cid', modeId: 'sched-output-mode', quickId: 'sched-output-quick' },
  ];

  function cleanTargetOptions(sel) {
    if (!sel) return;
    Array.from(sel.options).forEach((opt) => {
      if (opt.value === '') { opt.textContent = '手动输入其他 CID…'; return; }
      const cleaned = opt.textContent.replace(/\s*\(CID:\s*[^)]*\)\s*$/i, '').trim();
      if (cleaned) opt.textContent = cleaned;
    });
    const emptyOpt = Array.from(sel.options).find((o) => o.value === '');
    if (emptyOpt && sel.options.length > 1) sel.appendChild(emptyOpt);
  }

  function syncTargetPair(pair) {
    const sel = $(pair.selectId);
    const inp = $(pair.inputId);
    if (!sel || !inp) return;
    const fieldWrap = inp.closest('.field');
    const badgeId = `${pair.selectId}-cid-hint`;
    let badge = $(badgeId);
    if (!badge) {
      badge = document.createElement('div');
      badge.id = badgeId;
      badge.className = 'ux-cid-badge';
      const parentField = sel.closest('.field');
      if (parentField) parentField.appendChild(badge);
    }
    if (sel.value) {
      if (fieldWrap) fieldWrap.classList.add('ux-hidden');
      const cid = inp.value.trim();
      badge.textContent = cid ? `当前目录 CID：${cid}` : '';
      badge.classList.toggle('ux-hidden', !cid);
    } else {
      if (fieldWrap) fieldWrap.classList.remove('ux-hidden');
      badge.classList.add('ux-hidden');
    }
  }

  function initModalEnhancements() {
    TARGET_PAIRS.forEach((pair) => {
      const sel = $(pair.selectId);
      const inp = $(pair.inputId);
      if (!sel || !inp) return;
      const lbl = document.querySelector(`label[for="${pair.selectId}"]`);
      if (lbl) lbl.textContent = pair.label;
      const inpLbl = document.querySelector(`label[for="${pair.inputId}"]`);
      if (inpLbl) inpLbl.textContent = '手动填写目录 CID';
      sel.addEventListener('change', () => window.setTimeout(() => syncTargetPair(pair), 10));
      cleanTargetOptions(sel);
      syncTargetPair(pair);
    });

    OUTPUT_PAIRS.forEach((pair) => {
      const inp = $(pair.inputId);
      if (!inp || $(pair.modeId)) return;
      const field = inp.closest('.field');
      if (!field) return;
      const lbl = field.querySelector(`label[for="${pair.inputId}"]`);
      if (lbl) lbl.textContent = '整理后输出到哪里';

      const modeSel = document.createElement('select');
      modeSel.id = pair.modeId;
      modeSel.className = 'select';
      modeSel.innerHTML = `
        <option value="follow_default">${esc(formatDefaultOutLabel())}</option>
        <option value="in_place">在源目录原地整理（不移动出源目录）</option>
        <option value="custom">指定其他输出目录…</option>`;

      const customWrap = document.createElement('div');
      customWrap.id = `${pair.modeId}-custom-wrap`;
      customWrap.className = 'ux-hidden';
      customWrap.style.cssText = 'display:flex;flex-direction:column;gap:8px;margin-top:8px;';

      const quickSel = document.createElement('select');
      quickSel.id = pair.quickId;
      quickSel.className = 'select';
      quickSel.addEventListener('change', () => { if (quickSel.value) inp.value = quickSel.value; });

      inp.placeholder = '输入目标输出目录的 115 CID';
      field.insertBefore(modeSel, inp);
      customWrap.appendChild(quickSel);
      customWrap.appendChild(inp);
      field.appendChild(customWrap);

      modeSel.addEventListener('change', () => syncOutputModeUI(pair, false));
      syncOutputModeUI(pair, true);
    });

    // Collapse advanced options in New Scan & Schedule modals
    const scanForm = $('form-scan');
    if (scanForm && !$('ux-scan-adv')) {
      const recentField = $('scan-recent-days') && $('scan-recent-days').closest('.field');
      const depthRow = $('scan-depth') && $('scan-depth').closest('.form-grid-2');
      const footer = scanForm.querySelector('.modal-footer');
      if (recentField && depthRow && footer) {
        const det = document.createElement('details');
        det.id = 'ux-scan-adv';
        det.className = 'ux-adv-box';
        det.innerHTML = '<summary>高级选项（扫描深度 / 最近天数 / 快照刷新）</summary><div class="ux-adv-body"></div>';
        det.querySelector('.ux-adv-body').append(recentField, depthRow);
        scanForm.insertBefore(det, footer);
      }
    }

    const schedForm = $('form-schedule');
    if (schedForm && !$('ux-sched-adv')) {
      const depthField = $('sched-depth') && $('sched-depth').closest('.field');
      const recentField = $('sched-recent-days') && $('sched-recent-days').closest('.field');
      const maxField = $('sched-max-items') && $('sched-max-items').closest('.field');
      const pauseToggle = $('sched-pause-ark') && $('sched-pause-ark').closest('.toggle-switch');
      const footer = schedForm.querySelector('.modal-footer');
      if (depthField && recentField && maxField && footer) {
        const det = document.createElement('details');
        det.id = 'ux-sched-adv';
        det.className = 'ux-adv-box';
        det.innerHTML = '<summary>高级选项（扫描深度 / 最近天数 / 熔断上限 / 暂停巡检）</summary><div class="ux-adv-body"></div>';
        const body = det.querySelector('.ux-adv-body');
        const g = document.createElement('div');
        g.className = 'form-grid-2';
        g.append(depthField, recentField);
        body.append(g, maxField);
        if (pauseToggle) body.appendChild(pauseToggle);
        schedForm.insertBefore(det, footer);
      }
    }

    ['form-scan', 'form-schedule'].forEach((fid) => {
      const form = $(fid);
      if (!form) return;
      form.querySelectorAll('.form-grid-2').forEach((g) => {
        if (g.children.length <= 1) g.classList.add('ux-grid-single');
      });
    });

    const addHint = (id, text) => {
      const el = $(id);
      const field = el && el.closest('.field');
      if (!field || field.querySelector(`[data-mp-hint="${id}"]`)) return;
      const d = document.createElement('div');
      d.className = 'field-hint';
      d.dataset.mpHint = id;
      d.textContent = text;
      field.appendChild(d);
    };
    const cronLbl = document.querySelector('label[for="sched-cron"]');
    if (cronLbl) cronLbl.textContent = '定时触发时间（点下方快捷选项或手填 Cron）';
    addHint('sched-depth', '递归扫描的子目录层数，默认 10 层。');
    addHint('scan-depth', '递归扫描的子目录层数，默认 10 层。');
    addHint('sched-recent-days', '填 0 表示全量扫描；日常增量建议填 3~7 天。');
    addHint('scan-recent-days', '填 0 表示扫描全部；填 7 仅扫近 7 天日期目录。');
    addHint('sched-max-items', '安全保护：单次待执行条目超过此数量时自动暂停，防止误操作大批量搬乱文件。');
    addHint('rule-delete-year', '早于此年份的老旧资源将直接归入“待删除”分类，等待确认清理。');
    addHint('rule-strip-prefixes', '区分大小写，每行填一条（如 www.98T.la@）；开头的常见网址和 Emoji 已内置自动清除。');
    addHint('rule-small-video', '小于该体积（MB）的视频将归入待清理；设为 0 表示不按体积过滤。');
    addHint('rule-ad-max-mb', '仅当文件命中广告词且体积小于此上限时才判定为广告，避免误伤大体积正片。');
    addHint('rule-dedup-policy', '发现内容（SHA1）完全相同的重复文件时，优先保留哪一份。');
    addHint('rule-small-dirs', '仅对路径包含这些关键词的目录启用小视频过滤；留空则对所有目录生效。');
  }

  function syncOutputModeUI(pair, fromInput = false) {
    const inp = $(pair.inputId);
    const modeSel = $(pair.modeId);
    const quickSel = $(pair.quickId);
    if (!inp || !modeSel) return;

    const defOpt = modeSel.querySelector('option[value="follow_default"]');
    if (defOpt) defOpt.textContent = formatDefaultOutLabel();

    if (fromInput) {
      const raw = inp.value.trim();
      if (!raw) modeSel.value = 'follow_default';
      else if (raw === IN_PLACE_SENTINEL) modeSel.value = 'in_place';
      else modeSel.value = 'custom';
    }

    const mode = modeSel.value;
    const customWrap = $(`${pair.modeId}-custom-wrap`);
    if (mode === 'follow_default') {
      inp.value = '';
      if (customWrap) customWrap.classList.add('ux-hidden');
    } else if (mode === 'in_place') {
      inp.value = IN_PLACE_SENTINEL;
      if (customWrap) customWrap.classList.add('ux-hidden');
    } else {
      if (inp.value === IN_PLACE_SENTINEL) inp.value = '';
      if (customWrap) customWrap.classList.remove('ux-hidden');
      if (quickSel) {
        const opts = ['<option value="">-- 从已有目录快捷选择，或在下方手填 CID --</option>'];
        cachedTargets.forEach((t) => {
          if (t.cid) opts.push(`<option value="${esc(t.cid)}">${esc(t.name || t.target_key || t.cid)}</option>`);
        });
        quickSel.innerHTML = opts.join('');
        if (inp.value && Array.from(quickSel.options).some((o) => o.value === inp.value)) quickSel.value = inp.value;
      }
    }
  }

  async function refreshAllMetadata() {
    try {
      const [tData, rData, sData, dData, iData] = await Promise.all([
        apiReq('/api/v1/targets').catch(() => null),
        apiReq('/api/v1/rules').catch(() => null),
        apiReq('/api/v1/schedules').catch(() => null),
        apiReq('/api/v1/ark-date-archive/config').catch(() => null),
        apiReq('/api/v1/output-index/stats').catch(() => null),
      ]);
      if (tData && Array.isArray(tData.items)) cachedTargets = tData.items;
      if (rData && typeof rData === 'object') cachedRules = rData;
      if (sData && Array.isArray(sData.items)) cachedSchedules = sData.items;
      if (dData && typeof dData === 'object') cachedDateCfg = dData;
      if (iData && typeof iData === 'object') cachedIndexStats = iData;

      renderPluginCards();
      renderStorageCenter();
      TARGET_PAIRS.forEach((p) => { cleanTargetOptions($(p.selectId)); syncTargetPair(p); });
      OUTPUT_PAIRS.forEach((p) => syncOutputModeUI(p, false));
    } catch {}
  }

  // Observe fetch mutations to keep Plugin Wall & Storage Center fresh
  let mpRulesPopulated = false;
  const origFetch = window.fetch.bind(window);
  window.fetch = async function mpFetch(input, init) {
    let nextInit = init;
    try {
      const url = typeof input === 'string' ? input : (input && input.url) || '';
      const method = (init && init.method) ? String(init.method).toUpperCase() : 'GET';
      const skipMerge = !!(init && init.headers && (init.headers['X-MP-Partial-Save'] === '1'));
      if (method === 'PUT' && /\/api\/v1\/rules(?:\?|$)/.test(url) && init && typeof init.body === 'string' && mpRulesPopulated && !skipMerge) {
        const parsed = JSON.parse(init.body);
        const extra = collectEditableBuiltinRules();
        nextInit = Object.assign({}, init, { body: JSON.stringify(Object.assign({}, parsed, extra)) });
      }
    } catch {}
    const resp = await origFetch(input, nextInit);
    try {
      const url = typeof input === 'string' ? input : (input && input.url) || '';
      const method = (init && init.method) ? String(init.method).toUpperCase() : 'GET';
      if (resp.ok && method === 'GET' && /\/api\/v1\/rules(?:\?|$)/.test(url)) {
        resp.clone().json().then((d) => {
          const r = d && (d.rules || d.data || d);
          if (r) {
            const editingRules = document.body.classList.contains('mp-unified-mode-plugin') && mpRulesPopulated;
            if (!editingRules) {
              populateEditableBuiltinRules(r);
              mpRulesPopulated = true;
            }
          }
        }).catch(() => {});
      }
    } catch {}
    try {
      const url = typeof input === 'string' ? input : (input && input.url) || '';
      const method = (init && init.method) ? String(init.method).toUpperCase() : 'GET';
      if (resp.ok && method !== 'GET' && /\/api\/v1\/(rules|targets|schedules|ark-date-archive|output-index)/.test(url)) {
        window.setTimeout(refreshAllMetadata, 120);
      } else if (resp.ok && /\/api\/v1\/targets(?:\?|$)/.test(url)) {
        window.setTimeout(() => {
          TARGET_PAIRS.forEach((p) => { cleanTargetOptions($(p.selectId)); syncTargetPair(p); });
        }, 40);
      }
    } catch {}
    return resp;
  };

  document.addEventListener('DOMContentLoaded', () => {
    relabelNavigation();
    mountPluginWall();
    mountEditableBuiltinRules();
    organizeSplitPluginPanes();
    mountRegexPluginPane();
    mountLiveRegexTester();
    wireUnifiedJumpsAndLiveSearch();
    attachFolderPickersToArchiverCIDs();
    applyPlainChineseTerminology();
    mountVisualScheduleFrequency();
    mountReviewDoneNextStep();
    if (isUnifiedEmbed && window.parent !== window) { try { window.parent.postMessage({ type: 'ark-unified-ready' }, window.location.origin); } catch {} }
    mountUnifiedWorkbenchBar();
    mountStorageCenter();
    initModalEnhancements();
    refreshAllMetadata();

    document.querySelectorAll('[data-tab="schedules"]').forEach((btn) => {
      btn.addEventListener('click', () => {
        window.setTimeout(() => {
          const t = $('page-title');
          if (t) t.textContent = '存储与目录';
          refreshAllMetadata();
        }, 20);
      });
    });
    document.querySelectorAll('[data-tab="rules"]').forEach((btn) => {
      btn.addEventListener('click', () => {
        window.setTimeout(() => {
          const t = $('page-title');
          if (t) t.textContent = '功能插件';
          refreshAllMetadata();
        }, 20);
      });
    });
    const aiShortcut = $('btn-review-goto-ai');
    if (aiShortcut) {
      aiShortcut.addEventListener('click', () => {
        window.setTimeout(() => openPluginModal('ai'), 60);
      });
    }

    ['modal-scan', 'modal-schedule'].forEach((id) => {
      const modal = $(id);
      if (!modal || typeof MutationObserver === 'undefined') return;
      const obs = new MutationObserver(() => {
        if (!modal.classList.contains('hidden')) {
          window.setTimeout(() => {
            TARGET_PAIRS.forEach((p) => { cleanTargetOptions($(p.selectId)); syncTargetPair(p); });
            OUTPUT_PAIRS.forEach((p) => syncOutputModeUI(p, true));
          }, 30);
        }
      });
      obs.observe(modal, { attributes: true, attributeFilter: ['class'] });
    });
  });

  /* === Unified Single-App Embed Bridge (?embed=1&unified=1) === */
  const isUnifiedEmbed = new URLSearchParams(window.location.search).get('unified') === '1';
  let unifiedOpenedPlugin = false;

  function postParentMeta() {
    if (!isUnifiedEmbed || window.parent === window) return;
    try {
      const pendingEl = $('nav-review-badge') || $('embed-review-badge');
      const pendingCount = pendingEl && !pendingEl.classList.contains('hidden')
        ? parseInt(pendingEl.textContent || '0', 10) || 0
        : 0;
      const pluginsMeta = {};
      document.querySelectorAll('#mp-plugin-grid [data-mp-plugin]').forEach((card) => {
        const key = card.dataset.mpPlugin;
        const badge = card.querySelector('.badge');
        const foot = card.querySelector('.mp-plugin-stat');
        pluginsMeta[key] = {
          badge: badge ? badge.textContent.trim() : '',
          muted: badge ? badge.classList.contains('badge-neutral') : false,
          summary: foot ? foot.textContent.trim() : ''
        };
      });
      const defCid = defaultOutCID();
      const defName = targetNameByCID(defCid) || (defCid ? `CID: ${defCid}` : '未设置（原地整理）');
      const idxCnt = (cachedIndexStats && cachedIndexStats.indexed_count) || 0;
      pluginsMeta.storage = {
        badge: defCid ? '已设默认库' : '原地整理',
        muted: !defCid,
        summary: `${defName} · SHA1 索引 ${idxCnt}`,
      };
      window.parent.postMessage({ type: 'ark-unified-meta', pendingCount, plugins: pluginsMeta }, window.location.origin);
    } catch {}
  }

  if (isUnifiedEmbed) {
    document.body.classList.add('mp-unified-embed');
    window.addEventListener('message', (ev) => {
      if (ev.origin !== window.location.origin) return;
      const d = ev.data || {};
      if (d.type === 'ark-unified-nav') {
        unifiedOpenedPlugin = false;
        document.body.classList.remove('mp-unified-mode-storage', 'mp-unified-mode-plugin');
        if (d.mode === 'storage') document.body.classList.add('mp-unified-mode-storage');
        const btn = document.querySelector(`.embed-subtab[data-tab="${d.tab}"], .nav-item[data-tab="${d.tab}"]`);
        if (btn) btn.click();
        window.setTimeout(() => { refreshAllMetadata(); postParentMeta(); }, 80);
      } else if (d.type === 'ark-unified-open-plugin') {
        unifiedOpenedPlugin = true;
        document.body.classList.remove('mp-unified-mode-storage');
        document.body.classList.add('mp-unified-mode-plugin');
        const btn = document.querySelector('.embed-subtab[data-tab="rules"], .nav-item[data-tab="rules"]');
        if (btn) btn.click();
        window.setTimeout(() => {
          openPluginModal(d.plugin);
        }, 50);
      } else if (d.type === 'ark-unified-ping-meta') {
        refreshAllMetadata();
        window.setTimeout(postParentMeta, 250);
      } else if (d.type === 'ark-unified-action') {
        const map = {
          save_rules: 'btn-rules-save',
          save_recompute: 'btn-rules-save-recompute',
          new_schedule: 'btn-new-schedule',
          fold_preset: 'btn-ark-da-preset7',
          fold_preview: 'btn-ark-da-preview',
          fold_save: 'btn-ark-da-save',
          fold_run: 'btn-ark-da-run',
        };
        if (d.action === 'restore_default_regex') {
          if (!window.confirm('确定恢复为 4 条默认正则吗？当前未保存或自定义的正则将被替换。')) return;
          renderRegexRulesList(DEFAULT_REGEX_RULES);
          toast('已恢复 4 条默认正则，点击「保存规则」生效');
          return;
        }
        const targetBtn = $(map[d.action]);
        if (targetBtn) targetBtn.click();
      }
    });

    // Notify parent when plugin modal closes so parent returns smoothly to unified Plugin Center
    document.addEventListener('click', (e) => {
      if (!unifiedOpenedPlugin) return;
      const modal = $('mp-plugin-modal');
      if (!modal) return;
      if (e.target === modal || e.target.closest('#mp-plugin-modal-close') || e.target.closest('[data-mp-close-modal]')) {
        unifiedOpenedPlugin = false;
        window.setTimeout(() => {
          try {
            window.parent.postMessage({ type: 'ark-unified-plugin-closed' }, window.location.origin);
          } catch {}
          postParentMeta();
        }, 60);
      }
    });

    window.addEventListener('load', () => {
      window.setTimeout(() => {
        try { window.parent.postMessage({ type: 'ark-unified-ready' }, window.location.origin); } catch {}
        postParentMeta();
      }, 150);
    });
  }


  /* === Editable Built-in Rules UI (CleanOptions, FolderYearOverrides, MediaExtensions) === */
  function appendYearOverrideRow(keyword = '', year = '') {
    const list = $('mp-year-override-list');
    if (!list) return;
    const row = document.createElement('div');
    row.className = 'mp-year-row';
    row.innerHTML = `
      <input type="text" class="input" data-yo-kw placeholder="目录名或路径关键词，如：2023合集" value="${esc(keyword)}" />
      <input type="number" class="input" data-yo-yr min="1990" max="2099" placeholder="年份(如2023)" value="${esc(year ? String(year) : '')}" />
      <button type="button" class="btn btn-ghost btn-xs" data-yo-del>移除</button>`;
    row.querySelector('[data-yo-del]').addEventListener('click', () => row.remove());
    list.appendChild(row);
  }

  function mountEditableBuiltinRules() {
    const namingPane = $('rules-pane-naming');
    if (namingPane && !$('mp-builtin-clean-box')) {
      const box = document.createElement('div');
      box.id = 'mp-builtin-clean-box';
      box.className = 'mp-builtin-box';
      box.innerHTML = `
        <h4 class="mp-builtin-title">内置清洗规则与自定义正则</h4>
        <div class="mp-check-grid">
          <label class="mp-check-item"><input type="checkbox" id="mp-co-url" checked /> 清除开头网址前缀（如 www.xxx.com@）</label>
          <label class="mp-check-item"><input type="checkbox" id="mp-co-emoji" checked /> 清除 Emoji 与装饰符号</label>
          <label class="mp-check-item"><input type="checkbox" id="mp-co-today" checked /> 清除【今日X月X日】时间标记</label>
          <label class="mp-check-item"><input type="checkbox" id="mp-co-index" checked /> 清除末尾 (1) / _1 重复序号</label>
          <label class="mp-check-item"><input type="checkbox" id="mp-co-meaningless" checked /> 过滤无意义文件名（img_ / video / 纯数字）</label>
        </div>
        <div class="field">
          <label class="field-label" for="mp-co-datefmt">输出文件名日期前缀格式</label>
          <select class="select" id="mp-co-datefmt">
            <option value="auto">自动（完整日期优先：YYYY-MM-DD / YYYY-MM / YYYY）</option>
            <option value="ym">仅年月（YYYY-MM）</option>
            <option value="year">仅年份（YYYY）</option>
            <option value="none">不添加日期前缀</option>
          </select>
        </div>
        <div class="field">
          <label class="field-label" for="mp-co-regexes">自定义清洗正则（每行一条，留空则不启用）</label>
          <textarea class="textarea" id="mp-co-regexes" rows="3" placeholder="例如：\[.*?推广.*?\]"></textarea>
          <div class="field-hint">使用标准正则匹配并清除文件名中的自定义噪声片段，无效正则会自动跳过。</div>
        </div>
      `;
      namingPane.appendChild(box);

      const yearBox = document.createElement('div');
      yearBox.id = 'mp-year-override-box';
      yearBox.className = 'mp-builtin-box';
      yearBox.innerHTML = `
        <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
          <h4 class="mp-builtin-title">指定文件夹固定年份</h4>
          <button type="button" class="btn btn-secondary btn-xs" id="mp-btn-add-year-override">+ 添加年份指定</button>
        </div>
        <div class="field-hint">当文件路径包含指定关键词时，强制使用该年份进行归档和命名（优先于文件名自动识别）。</div>
        <div id="mp-year-override-list" style="display:flex;flex-direction:column;gap:8px;"></div>
      `;
      namingPane.appendChild(yearBox);
      $('mp-btn-add-year-override').addEventListener('click', () => appendYearOverrideRow('', '2025'));
    }

    const junkPane = $('rules-pane-junk');
    if (junkPane && !$('mp-media-exts-box')) {
      const mBox = document.createElement('div');
      mBox.id = 'mp-media-exts-box';
      mBox.className = 'mp-builtin-box';
      mBox.innerHTML = `
        <h4 class="mp-builtin-title">内置媒体与压缩包扩展名（逗号分隔）</h4>
        <div class="form-grid-2">
          <div class="field">
            <label class="field-label" for="mp-me-video">视频扩展名</label>
            <input type="text" class="input" id="mp-me-video" value=".mp4, .mkv, .avi, .mov, .wmv, .flv, .ts, .m4v, .rmvb, .webm, .mpg, .mpeg" />
          </div>
          <div class="field">
            <label class="field-label" for="mp-me-image">图片扩展名</label>
            <input type="text" class="input" id="mp-me-image" value=".jpg, .jpeg, .png, .webp, .gif, .bmp, .heic" />
          </div>
          <div class="field">
            <label class="field-label" for="mp-me-audio">音频扩展名</label>
            <input type="text" class="input" id="mp-me-audio" value=".mp3, .flac, .wav, .aac, .m4a, .ogg" />
          </div>
          <div class="field">
            <label class="field-label" for="mp-me-archive">压缩包扩展名</label>
            <input type="text" class="input" id="mp-me-archive" value=".zip, .rar, .7z, .tar, .gz, .001" />
          </div>
        </div>
      `;
      junkPane.appendChild(mBox);
    }
  }

  function populateEditableBuiltinRules(rules) {
    if (!rules || typeof rules !== 'object') return;
    mountEditableBuiltinRules();
    const co = rules.clean_options || {};
    if ($('mp-co-url')) $('mp-co-url').checked = co.strip_url_prefix !== false;
    if ($('mp-co-emoji')) $('mp-co-emoji').checked = co.strip_emoji !== false;
    if ($('mp-co-today')) $('mp-co-today').checked = co.strip_today_marker !== false;
    if ($('mp-co-index')) $('mp-co-index').checked = co.strip_trailing_index !== false;
    if ($('mp-co-meaningless')) $('mp-co-meaningless').checked = co.strip_meaningless !== false;
    if ($('mp-co-datefmt')) $('mp-co-datefmt').value = co.date_prefix_format || 'auto';
    if (Array.isArray(co.regex_rules)) renderRegexRulesList(co.regex_rules);

    const yList = $('mp-year-override-list');
    if (yList) {
      yList.innerHTML = '';
      (rules.folder_year_overrides || []).forEach((ov) => appendYearOverrideRow(ov.keyword || '', ov.year || ''));
    }

    const me = rules.media_extensions || {};
    if ($('mp-me-video') && Array.isArray(me.video) && me.video.length) $('mp-me-video').value = me.video.join(', ');
    if ($('mp-me-image') && Array.isArray(me.image) && me.image.length) $('mp-me-image').value = me.image.join(', ');
    if ($('mp-me-audio') && Array.isArray(me.audio) && me.audio.length) $('mp-me-audio').value = me.audio.join(', ');
    if ($('mp-me-archive') && Array.isArray(me.archive) && me.archive.length) $('mp-me-archive').value = me.archive.join(', ');
  }

  function collectEditableBuiltinRules() {
    const parseExts = (id) => {
      const el = $(id);
      if (!el) return [];
      return String(el.value || '').split(/[\r\n,，]+/).map((s) => s.trim()).filter(Boolean);
    };
    const overrides = [];
    document.querySelectorAll('#mp-year-override-list .mp-year-row').forEach((row) => {
      const kw = (row.querySelector('[data-yo-kw]')?.value || '').trim();
      const yr = parseInt(row.querySelector('[data-yo-yr]')?.value || '', 10);
      if (kw && yr >= 1990 && yr <= 2099) overrides.push({ keyword: kw, year: yr });
    });
    return {
      clean_options: {
        strip_url_prefix: $('mp-co-url') ? $('mp-co-url').checked : true,
        strip_emoji: $('mp-co-emoji') ? $('mp-co-emoji').checked : true,
        strip_today_marker: $('mp-co-today') ? $('mp-co-today').checked : true,
        strip_trailing_index: $('mp-co-index') ? $('mp-co-index').checked : true,
        strip_meaningless: $('mp-co-meaningless') ? $('mp-co-meaningless').checked : true,
        date_prefix_format: $('mp-co-datefmt') ? $('mp-co-datefmt').value : 'auto',
        custom_strip_regexes: [],
        regex_rules: collectRegexRulesList(),
      },
      folder_year_overrides: overrides,
      media_extensions: {
        video: parseExts('mp-me-video'),
        image: parseExts('mp-me-image'),
        audio: parseExts('mp-me-audio'),
        archive: parseExts('mp-me-archive'),
      },
    };
  }


  /* === V2 Split Panes (year_rules & media_exts) + Clean Tasks-Style Workbench Bar === */
  function organizeSplitPluginPanes() {
    ensureDockAndModals();
    const dock = $('mp-pane-dock');
    if (!dock) return;

    if (!$('mp-pane-year-rules')) {
      const yPane = document.createElement('div');
      yPane.id = 'mp-pane-year-rules';
      yPane.className = 'rule-pane';
      dock.appendChild(yPane);

      const delYearInput = $('rule-delete-year');
      if (delYearInput) {
        const delField = delYearInput.closest('.field');
        if (delField) yPane.appendChild(delField);
      }
      const fmtSel = $('mp-co-datefmt');
      if (fmtSel) {
        const fmtField = fmtSel.closest('.field');
        if (fmtField) yPane.appendChild(fmtField);
      }
      const yearBox = $('mp-year-override-box');
      if (yearBox) yPane.appendChild(yearBox);
    }

    if (!$('mp-pane-media-exts')) {
      const mPane = document.createElement('div');
      mPane.id = 'mp-pane-media-exts';
      mPane.className = 'rule-pane';
      dock.appendChild(mPane);

      const mBox = $('mp-media-exts-box');
      if (mBox) mPane.appendChild(mBox);
    }
  }

  function mountUnifiedWorkbenchBar() {
    if (!isUnifiedEmbed || $('mp-wb-unified-bar')) return;
    const content = document.querySelector('main.content');
    if (!content || !content.parentNode) return;

    const bar = document.createElement('div');
    bar.id = 'mp-wb-unified-bar';
    bar.className = 'mp-wb-unified-bar';
    bar.innerHTML = `
      <div class="mp-wb-tabs" role="tablist" aria-label="整理工作台切换">
        <button type="button" class="mp-wb-tab active" data-wb-tab="review"><span>人工确认</span><span id="mp-wb-badge" class="nav-badge hidden">0</span></button>
        <button type="button" class="mp-wb-tab" data-wb-tab="overview"><span>计划总览</span></button>
        <button type="button" class="mp-wb-tab" data-wb-tab="runs"><span>执行记录</span></button>
      </div>
      <div class="mp-wb-actions" id="mp-wb-actions"></div>
    `;
    content.parentNode.insertBefore(bar, content);

    const actions = $('mp-wb-actions');
    const planSwitcher = document.querySelector('.topbar .plan-switcher');
    const openScanBtn = $('btn-open-scan');
    if (planSwitcher && actions) actions.appendChild(planSwitcher);
    if (openScanBtn && actions) actions.appendChild(openScanBtn);

    bar.querySelectorAll('[data-wb-tab]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const t = btn.dataset.wbTab;
        bar.querySelectorAll('[data-wb-tab]').forEach((b) => b.classList.toggle('active', b === btn));
        const orig = document.querySelector(`.embed-subtab[data-tab="${t}"], .nav-item[data-tab="${t}"]`);
        if (orig) orig.click();
      });
    });

    const srcBadge = $('embed-review-badge') || $('nav-review-badge');
    const dstBadge = $('mp-wb-badge');
    if (srcBadge && dstBadge && typeof MutationObserver !== 'undefined') {
      const syncB = () => {
        dstBadge.textContent = srcBadge.textContent;
        dstBadge.classList.toggle('hidden', srcBadge.classList.contains('hidden'));
      };
      syncB();
      new MutationObserver(syncB).observe(srcBadge, { attributes: true, childList: true, characterData: true, subtree: true });
    }
  }


  /* === V4 Standalone Editable Regex Rules Plugin === */
  const DEFAULT_REGEX_RULES = [
    {
      id: 'builtin_url_prefix',
      name: '清除开头网址前缀',
      pattern: '(?i)^(?:\\[[^\\]]*url[^\\]]*\\]\\s*|https?://[^\\s/]+[/\\s@_-]*|(?:www\\.)?[a-z0-9][a-z0-9.-]*\\.(?:com|net|org|la|cc|tv|me|vip|xyz|top|info|club|cn)[@_\\-\\s]+)',
      mode: 'strip',
      enabled: true,
      description: '剥离文件名开头的广告网址或域名@前缀'
    },
    {
      id: 'builtin_today_marker',
      name: '清除【今日X月X日】标记',
      pattern: '(?:[【\\[]\\s*今日\\s*\\d{1,2}\\s*[-./月]\\s*\\d{1,2}\\s*日?\\s*[】\\]]|今日\\s*\\d{1,2}\\s*月\\s*\\d{1,2}\\s*日)',
      mode: 'strip',
      enabled: true,
      description: '清除发布日期临时标签'
    },
    {
      id: 'builtin_trailing_index',
      name: '清除末尾 (1) / _1 序号',
      pattern: '(?:\\s*[\\(（]\\d{1,3}[\\)）]|\\s*_\\d{1,3})$',
      mode: 'strip',
      enabled: true,
      description: '去除重复下载产生的末尾编号'
    },
    {
      id: 'builtin_meaningless',
      name: '过滤无意义文件名',
      pattern: '(?i)^(?:img[_\\-]?\\d+|mp4[_\\-]?\\d+|vid[_\\-]?\\d+|v\\d+|p\\d+|\\d{1,12}|video|movie|new)$',
      mode: 'meaningless',
      enabled: true,
      description: '命中后清空无意义主名，优先使用日期或外层目录名'
    }
  ];

  function appendRegexRuleCard(rule) {
    const list = $('mp-rx-list');
    if (!list) return;
    const r = rule || { id: 'custom_rx_' + Date.now(), name: '', pattern: '', mode: 'strip', enabled: true };
    const card = document.createElement('div');
    card.className = 'mp-rx-card';
    card.dataset.rxId = r.id || ('custom_rx_' + Date.now());
    card.innerHTML = `
      <div class="mp-rx-top">
        <label class="mp-check-item" title="启用/停用"><input type="checkbox" data-rx-enabled ${r.enabled !== false ? 'checked' : ''} /></label>
        <input type="text" class="input" data-rx-name placeholder="规则名称，如：清除广告括号" value="${esc(r.name || '')}" />
        <select class="select" data-rx-mode>
          <option value="strip" ${r.mode !== 'meaningless' ? 'selected' : ''}>清除匹配片段</option>
          <option value="meaningless" ${r.mode === 'meaningless' ? 'selected' : ''}>判定无意义主名</option>
        </select>
        <button type="button" class="btn btn-danger-outline btn-xs" data-rx-del>删除</button>
      </div>
      <input type="text" class="input mp-rx-pattern" data-rx-pattern placeholder="Go 正则表达式，如：\\[.*?推广.*?\\]" value="${esc(r.pattern || '')}" />
    `;
    card.querySelector('[data-rx-del]').addEventListener('click', () => card.remove());
    list.appendChild(card);
  }

  function renderRegexRulesList(rulesArr) {
    const list = $('mp-rx-list');
    if (!list) return;
    list.innerHTML = '';
    const arr = Array.isArray(rulesArr) ? rulesArr : DEFAULT_REGEX_RULES;
    arr.forEach((r) => appendRegexRuleCard(r));
  }

  function collectRegexRulesList() {
    const out = [];
    document.querySelectorAll('#mp-rx-list .mp-rx-card').forEach((card, idx) => {
      const pattern = (card.querySelector('[data-rx-pattern]')?.value || '').trim();
      if (!pattern) return;
      out.push({
        id: card.dataset.rxId || ('rx_' + (idx + 1)),
        name: (card.querySelector('[data-rx-name]')?.value || '').trim() || ('正则规则 ' + (idx + 1)),
        pattern,
        mode: card.querySelector('[data-rx-mode]')?.value === 'meaningless' ? 'meaningless' : 'strip',
        enabled: !!card.querySelector('[data-rx-enabled]')?.checked,
      });
    });
    return out;
  }

  function mountRegexPluginPane() {
    ensureDockAndModals();
    const dock = $('mp-pane-dock');
    if (!dock) return;

    // Simplify #mp-builtin-clean-box inside #rules-pane-naming to ONLY keep Emoji toggle
    const cleanBox = $('mp-builtin-clean-box');
    if (cleanBox && !cleanBox.dataset.v4Slim) {
      cleanBox.dataset.v4Slim = '1';
      const emojiCb = $('mp-co-emoji');
      const emojiChecked = emojiCb ? emojiCb.checked : true;
      cleanBox.innerHTML = `
        <h4 class="mp-builtin-title">字符清理开关</h4>
        <label class="mp-check-item"><input type="checkbox" id="mp-co-emoji" ${emojiChecked ? 'checked' : ''} /> 清除 Emoji 与装饰符号（⭐✨🔥🔞 等）</label>
        <div class="field-hint">正则类清洗规则已独立拆至「插件中心 → 正则清洗规则」，可自由修改、停用或删除默认正则。</div>
      `;
    }

    if (!$('mp-pane-regex-rules')) {
      const rxPane = document.createElement('div');
      rxPane.id = 'mp-pane-regex-rules';
      rxPane.className = 'rule-pane';
      rxPane.innerHTML = `
        <div style="display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:10px;">
          <div>
            <h4 class="mp-builtin-title" style="margin:0;">正则清洗规则列表（默认正则可修改、停用或删除）</h4>
            <div class="field-hint">采用 Go 标准正则语法，按顺序执行；删除默认正则不会影响分类与查重，仅保留对应原字符。</div>
          </div>
          <button type="button" class="btn btn-secondary btn-sm" id="mp-btn-add-rx">+ 新增正则规则</button>
        </div>
        <div class="mp-rx-list" id="mp-rx-list"></div>
      `;
      dock.appendChild(rxPane);
      $('mp-btn-add-rx').addEventListener('click', () => appendRegexRuleCard({ name: '', pattern: '', mode: 'strip', enabled: true }));
      renderRegexRulesList(DEFAULT_REGEX_RULES);
    }
  }


  /* === Forward Esc & Left-Edge Swipe-Right Back to Parent Unified Shell === */
  if (isUnifiedEmbed) {
    function notifyParentBack() {
      // First close any inner sub-modal (e.g. scan / category / schedule / default-dir) if open
      const subModals = Array.from(document.querySelectorAll('.modal-overlay:not(.hidden)'))
        .filter((m) => m.id !== 'mp-plugin-modal');
      if (subModals.length > 0) {
        subModals.forEach((m) => m.classList.add('hidden'));
        return;
      }
      if (document.body.classList.contains('mp-unified-mode-plugin') || document.body.classList.contains('mp-unified-mode-storage')) {
        unifiedOpenedPlugin = false;
        try { window.parent.postMessage({ type: 'ark-unified-back' }, window.location.origin); } catch {}
      }
    }

    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        const subModals = Array.from(document.querySelectorAll('.modal-overlay:not(.hidden)'))
          .filter((m) => m.id !== 'mp-plugin-modal');
        if (subModals.length > 0) {
          subModals.forEach((m) => m.classList.add('hidden'));
          e.preventDefault();
          e.stopImmediatePropagation();
          return;
        }
        notifyParentBack();
      }
    }, true);

    let sx = 0, sy = 0, tracking = false;
    document.addEventListener('touchstart', (e) => {
      if (!e.touches || e.touches.length !== 1) return;
      const t = e.touches[0];
      if (t.clientX <= 44) {
        sx = t.clientX;
        sy = t.clientY;
        tracking = true;
      } else {
        tracking = false;
      }
    }, { passive: true });
    document.addEventListener('touchend', (e) => {
      if (!tracking || !e.changedTouches || !e.changedTouches.length) return;
      tracking = false;
      const t = e.changedTouches[0];
      const dx = t.clientX - sx;
      const dy = Math.abs(t.clientY - sy);
      if (dx >= 65 && dx > dy * 1.4) {
        notifyParentBack();
      }
    }, { passive: true });
  }


  /* === V5 UX Polish: Live Regex Tester, Unified Workbench Jumps, Debounced Search, Plain Chinese Toasts === */
  function mountLiveRegexTester() {
    const rxPane = $('mp-pane-regex-rules');
    if (!rxPane || $('mp-rx-tester')) return;
    const box = document.createElement('div');
    box.id = 'mp-rx-tester';
    box.className = 'mp-rx-tester';
    box.innerHTML = `
      <div class="field">
        <label class="field-label" for="mp-rx-test-in">正则清洗实时试跑（输入测试文件名，实时预览生效结果）</label>
        <input type="text" class="input" id="mp-rx-test-in" value="www.98t.la@【今日3月15日】2025-05-01测试视频(1).mp4" placeholder="粘贴一个文件名试试..." />
      </div>
      <div class="mp-rx-test-out" id="mp-rx-test-out"></div>
    `;
    rxPane.appendChild(box);

    const runPreview = () => {
      const raw = ($('mp-rx-test-in')?.value || '').trim();
      const outEl = $('mp-rx-test-out');
      if (!outEl) return;
      if (!raw) { outEl.textContent = '请输入样例文件名查看清洗效果'; return; }
      const dotIdx = raw.lastIndexOf('.');
      let stem = dotIdx > 0 ? raw.slice(0, dotIdx) : raw;
      const ext = dotIdx > 0 ? raw.slice(dotIdx) : '';
      const rules = collectRegexRulesList();
      const errs = [];
      rules.forEach((r) => {
        if (!r.enabled || !r.pattern) return;
        try {
          let pat = r.pattern;
          let flags = 'g';
          if (pat.startsWith('(?i)')) { pat = pat.slice(4); flags = 'gi'; }
          const re = new RegExp(pat, flags);
          if (r.mode === 'meaningless') {
            if (re.test(stem.trim())) stem = '（判定为无意义主名 → 改用日期/外层目录名）';
          } else {
            stem = stem.replace(re, '').trim();
          }
        } catch (err) {
          errs.push(`${r.name}: 语法不兼容预览`);
        }
      });
      outEl.textContent = `清洗结果：${stem}${ext}` + (errs.length ? `  [提示: ${errs.join('; ')}]` : '');
    };
    $('mp-rx-test-in').addEventListener('input', runPreview);
    rxPane.addEventListener('input', runPreview);
    rxPane.addEventListener('change', runPreview);
    rxPane.addEventListener('click', () => window.setTimeout(runPreview, 40));
    runPreview();
  }

  function wireUnifiedJumpsAndLiveSearch() {
    if (isUnifiedEmbed) {
      // 1. Intercept 配置分类 & AI 提示词/导入 so they open in unified Plugin Center instead of breaking frame
      const catBtn = $('btn-ov-manage-cats');
      if (catBtn) {
        catBtn.addEventListener('click', (e) => {
          e.preventDefault();
          e.stopImmediatePropagation();
          try { window.parent.postMessage({ type: 'ark-unified-goto-plugin', plugin: 'categories' }, window.location.origin); } catch {}
        }, true);
      }
      const aiBtn = $('btn-review-goto-ai');
      if (aiBtn) {
        aiBtn.addEventListener('click', (e) => {
          e.preventDefault();
          e.stopImmediatePropagation();
          try { window.parent.postMessage({ type: 'ark-unified-goto-plugin', plugin: 'ai' }, window.location.origin); } catch {}
        }, true);
      }
      // 2. Intercept 定时归档「查看最近方案」so it closes plugin overlay and jumps to Workbench Overview
      document.addEventListener('click', (e) => {
        const sp = e.target.closest('[data-sched-plan]');
        if (!sp) return;
        closePluginModal();
        window.setTimeout(() => {
          try { window.parent.postMessage({ type: 'ark-unified-goto-workbench', tab: 'overview' }, window.location.origin); } catch {}
        }, 50);
      }, true);
    }

    // 3. Debounced live search on #review-q and #overview-q (no Enter required on mobile!)
    [['review-q', 'btn-review-refresh'], ['overview-q', 'btn-ov-refresh']].forEach(([inId, btnId]) => {
      const inp = $(inId);
      if (!inp || inp.dataset.mpLiveSearch) return;
      inp.dataset.mpLiveSearch = '1';
      let timer = null;
      inp.addEventListener('input', () => {
        window.clearTimeout(timer);
        timer = window.setTimeout(() => {
          const btn = $(btnId);
          if (btn) btn.click();
        }, 380);
      });
    });

    // 4. Translate leftover English decision codes in toasts (approve/skip/trash -> Chinese)
    const toastBox = $('toast-container');
    if (toastBox && typeof MutationObserver !== 'undefined') {
      const zhMap = { approve: '已确认', skip: '已跳过', trash: '直删回收站', move_delete: '移入待删除', reset: '已重置' };
      new MutationObserver((muts) => {
        muts.forEach((m) => m.addedNodes.forEach((n) => {
          if (n.nodeType === 1 && n.textContent) {
            let t = n.textContent;
            Object.keys(zhMap).forEach((k) => { t = t.replace(new RegExp(`：${k}\\b`, 'g'), `：${zhMap[k]}`); });
            if (t !== n.textContent) n.textContent = t;
          }
        }));
      }).observe(toastBox, { childList: true });
    }
  }


  /* === V6 Usability Overhaul: 115 Visual Folder Picker, Plain Chinese Terms, Next-Step Banners, Visual Cron Picker === */
  const fpPendingRequests = new Map();

  function request115FolderPick(initialCid, onPicked) {
    const reqId = 'fp_' + Date.now() + '_' + Math.random().toString(36).slice(2, 6);
    fpPendingRequests.set(reqId, onPicked);
    if (isUnifiedEmbed && window.parent !== window) {
      try {
        window.parent.postMessage({ type: 'ark-open-folder-picker', requestId: reqId, initialCid: initialCid || '0' }, window.location.origin);
        return;
      } catch {}
    }
    toast('请在主控制台内使用可视化 115 目录浏览，或直接输入目录 CID', 'info');
  }

  window.addEventListener('message', (ev) => {
    if (ev.origin !== window.location.origin) return;
    const d = ev.data || {};
    if (d.type === 'ark-folder-picked' && d.requestId && fpPendingRequests.has(d.requestId)) {
      const cb = fpPendingRequests.get(d.requestId);
      fpPendingRequests.delete(d.requestId);
      if (typeof cb === 'function') cb({ cid: d.cid, name: d.name });
    }
  });

  function attachFolderPickersToArchiverCIDs() {
    if (!isUnifiedEmbed) return;
    const cidInputs = [
      'target-new-cid', 'mp-defdir-cid', 'scan-target-cid', 'scan-out-cid',
      'sched-target-cid', 'sched-out-cid', 'ai-cid-input', 'rule-default-output-cid'
    ];
    cidInputs.forEach((id) => {
      const inp = $(id);
      if (!inp || inp.dataset.mpFpAttached) return;
      inp.dataset.mpFpAttached = '1';
      const wrap = document.createElement('div');
      wrap.className = 'mp-cid-row';
      inp.parentNode.insertBefore(wrap, inp);
      wrap.appendChild(inp);
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'btn btn-secondary btn-sm';
      btn.style.flexShrink = '0';
      btn.textContent = '浏览网盘';
      btn.addEventListener('click', () => {
        request115FolderPick(inp.value.trim() || '0', (picked) => {
          inp.value = picked.cid;
          inp.dispatchEvent(new Event('input', { bubbles: true }));
          inp.dispatchEvent(new Event('change', { bubbles: true }));
          // Also auto-fill folder name if adding a custom dir
          if (id === 'target-new-cid') {
            const nameIn = $('target-new-name');
            if (nameIn && !nameIn.value.trim() && picked.name) nameIn.value = picked.name;
          }
        });
      });
      wrap.appendChild(btn);
    });
  }

  function applyPlainChineseTerminology() {
    // 1. Friendly Dry Run & Real Exec labels
    const dryBtn = $('btn-exec-dryrun');
    if (dryBtn && dryBtn.textContent.includes('Dry Run')) {
      dryBtn.textContent = '先模拟检查（不改文件）';
    }
    const realBtn = $('btn-exec-real');
    if (realBtn && realBtn.textContent.trim() === '正式执行') {
      realBtn.textContent = '开始整理';
    }
    // 2. Friendly P0~P4 phase chips
    const phaseMap = {
      '0': '清理广告', '1': '隔离旧片', '2': '移动目录', '3': '整理单文件', '4': '清理空壳'
    };
    document.querySelectorAll('#run-banner-phases .phase-chip').forEach((chip) => {
      const p = chip.dataset.phase;
      if (phaseMap[p]) chip.textContent = phaseMap[p];
    });
    // 3. Friendly policy dropdown options in Schedule modal
    const polSel = $('sched-policy');
    if (polSel) {
      Array.from(polSel.options).forEach((opt) => {
        if (opt.value === 'auto_safe_only') opt.textContent = '仅自动整理安全项（推荐）';
        if (opt.value === 'plan_only') opt.textContent = '仅生成预览方案（不改动文件）';
      });
    }
  }

  function mountVisualScheduleFrequency() {
    const cronIn = $('sched-cron');
    if (!cronIn || $('mp-sched-simple')) return;
    const box = document.createElement('div');
    box.id = 'mp-sched-simple';
    box.className = 'mp-sched-simple';
    box.innerHTML = `
      <select class="select" id="mp-sched-freq" aria-label="执行频率">
        <option value="daily">每天定时执行</option>
        <option value="weekly_sun">每周日定时执行</option>
        <option value="every6h">每隔 6 小时执行</option>
        <option value="custom">自定义 Cron 表达式</option>
      </select>
      <input type="time" class="input" id="mp-sched-time" value="03:30" aria-label="执行时间" />
    `;
    cronIn.parentNode.insertBefore(box, cronIn);

    const hint = document.createElement('div');
    hint.id = 'mp-sched-human-hint';
    hint.className = 'field-hint';
    cronIn.parentNode.insertBefore(hint, cronIn.nextSibling);

    const syncFromVisual = () => {
      const freq = $('mp-sched-freq').value;
      const tVal = $('mp-sched-time').value || '03:30';
      const [hh, mm] = tVal.split(':').map((x) => parseInt(x, 10) || 0);
      if (freq === 'daily') {
        cronIn.value = `${mm} ${hh} * * *`;
        hint.textContent = `将于每天 ${String(hh).padStart(2, '0')}:${String(mm).padStart(2, '0')} 自动执行`;
        $('mp-sched-time').style.display = '';
      } else if (freq === 'weekly_sun') {
        cronIn.value = `${mm} ${hh} * * 0`;
        hint.textContent = `将于每周日 ${String(hh).padStart(2, '0')}:${String(mm).padStart(2, '0')} 自动执行`;
        $('mp-sched-time').style.display = '';
      } else if (freq === 'every6h') {
        cronIn.value = `0 */6 * * *`;
        hint.textContent = '将于每隔 6 小时整点自动执行一次';
        $('mp-sched-time').style.display = 'none';
      } else {
        hint.textContent = '当前使用自定义 5 段 Cron 表达式（分 时 日 月 周）';
        $('mp-sched-time').style.display = 'none';
      }
      cronIn.dispatchEvent(new Event('input', { bubbles: true }));
    };

    $('mp-sched-freq').addEventListener('change', syncFromVisual);
    $('mp-sched-time').addEventListener('change', syncFromVisual);
    syncFromVisual();
  }

  function mountReviewDoneNextStep() {
    const revList = $('review-list');
    const revView = $('view-review');
    if (!revList || !revView || typeof MutationObserver === 'undefined') return;
    const syncDoneBar = () => {
      const planSel = $('plan-select');
      const hasPlan = !!(planSel && planSel.value);
      const badge = $('nav-review-badge') || $('embed-review-badge');
      const pending = badge && !badge.classList.contains('hidden') ? (parseInt(badge.textContent || '0', 10) || 0) : 0;
      let bar = $('mp-review-done-bar');
      if (hasPlan && pending === 0) {
        if (!bar) {
          bar = document.createElement('div');
          bar.id = 'mp-review-done-bar';
          bar.className = 'mp-nextstep-banner';
          bar.innerHTML = `
            <span><strong>所有待确认条目已处理完毕！</strong>可以前往「计划总览」检查并开始整理。</span>
            <button type="button" class="btn btn-primary btn-sm" id="mp-goto-overview-btn">前往检查并执行 →</button>
          `;
          revView.insertBefore(bar, revView.firstChild);
          $('mp-goto-overview-btn').addEventListener('click', () => {
            const ovTab = document.querySelector('[data-wb-tab="overview"], .embed-subtab[data-tab="overview"], .nav-item[data-tab="overview"]');
            if (ovTab) ovTab.click();
          });
        }
      } else if (bar) {
        bar.remove();
      }
    };
    new MutationObserver(syncDoneBar).observe(revList, { childList: true });
    window.setTimeout(syncDoneBar, 900);
  }

})();
