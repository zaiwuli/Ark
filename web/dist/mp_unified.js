/* Ark Unified Single-App MoviePilot Controller (V2 — 6-Item Sidebar & 16 Single-Purpose Plugins) */
(function () {
  if (window.__arkMpUnifiedInit) return;
  window.__arkMpUnifiedInit = true;

  const $ = (id) => document.getElementById(id);

  const ICONS = {
    tasks: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect width="7" height="9" x="3" y="3" rx="1"/><rect width="7" height="5" x="14" y="3" rx="1"/><rect width="7" height="9" x="14" y="12" rx="1"/><rect width="7" height="5" x="3" y="16" rx="1"/></svg>',
    import: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" x2="12" y1="15" y2="3"/></svg>',
    workbench: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 11l3 3L22 4"/><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/></svg>',
    plugins: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v4M12 18v4M4.93 4.93l2.83 2.83M16.24 16.24l2.83 2.83M2 12h4M18 12h4M4.93 19.07l2.83-2.83M16.24 7.76l2.83-2.83"/></svg>',
    storage: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>',
    cloud115: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/></svg>',
    logs: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/></svg>',
    maintenance: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>',
    sources: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="2"/><path d="M16.24 7.76a6 6 0 0 1 0 8.49m-8.48-.01a6 6 0 0 1 0-8.49m11.31-2.82a10 10 0 0 1 0 14.14m-14.14 0a10 10 0 0 1 0-14.14"/></svg>',
    unpack: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="m3.3 7 8.7 5 8.7-5M12 22V12"/></svg>',
    passwords: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6M15.5 7.5l3 3L22 7l-3-3"/></svg>',
    categories: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M20 7h-9l-2-2H4a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2Z"/></svg>',
    naming: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>',
    regex_rules: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>',
    year_rules: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="4" width="18" height="18" rx="2"/><line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/><line x1="3" y1="10" x2="21" y2="10"/><path d="M8 14h.01M12 14h.01M16 14h.01M8 18h.01M12 18h.01"/></svg>',
    junk: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z"/></svg>',
    media_exts: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="4" width="20" height="16" rx="2"/><path d="m10 9 5 3-5 3V9Z"/></svg>',
    schedule: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><polyline points="12 6 12 12 16 14"/></svg>',
    folding: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z"/></svg>',
    ai: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m12 3 1.9 5.8L20 11l-6.1 2.2L12 19l-1.9-5.8L4 11l6.1-2.2Z"/></svg>',
    telegram: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="22" y1="2" x2="11" y2="13"/><polygon points="22 2 15 22 11 13 2 9 22 2"/></svg>',
    webhook: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 16.98h-5.99c-1.1 0-1.95.94-2.48 1.9A4 4 0 0 1 2 17c.01-.7.2-1.4.57-2"/><path d="m6 17 3.13-5.78c.53-.97.1-2.18-.5-3.1a4 4 0 1 1 6.89-4.06"/><path d="m12 6 3.13 5.73C15.66 12.7 16.9 13 18 13a4 4 0 0 1 0 8"/></svg>',
    api: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>'
  };

  const UNIFIED_PLUGINS = [
    // 1. 存储与连接 (2)
    { id: 'cloud115', cat: 'storage', kind: 'ark', paneId: 'set-p115', loader: 'loadP115', name: '115 网盘连接', color: 'mp-ic-blue', desc: '配置 115 Cookie、云根目录 CID 及 30 分钟生活事件增量监测。', defaultStatus: '连接配置', defaultSummary: '账号与云根目录' },
    { id: 'storage', cat: 'storage', kind: 'archiver_storage', name: '默认成品库与目录', color: 'mp-ic-indigo', desc: '集中管理全局默认成品输出目录、SHA1 索引同步、我的常用目录与系统目录。', defaultStatus: '目录中心', defaultSummary: '默认输出库与常用目录' },
    // 2. 采集与解压 (3)
    { id: 'sources', cat: 'ingest', kind: 'ark', paneId: 'src-list-pane', loader: 'loadSources', name: '监控来源管理', color: 'mp-ic-cyan', desc: '管理 115 监控目录与本地触发源，发现新文件自动进入解压与整理流水线。', defaultStatus: '点击查看', defaultSummary: '云端 / 本地监控源' },
    { id: 'unpack', cat: 'ingest', kind: 'ark', paneId: 'archive-rule-pane', loader: 'loadArchiveRule', name: '解压与归档规则', color: 'mp-ic-indigo', desc: '配置解压完成后的原包处理方式以及云端解压失败时的回退策略。', defaultStatus: '核心引擎', defaultSummary: '解压后归档策略' },
    { id: 'passwords', cat: 'ingest', kind: 'ark', paneId: 'set-pwds', loader: 'loadPasswords', name: '压缩包密码本', color: 'mp-ic-orange', desc: '维护常用解压密码候选列表，遇到加密分卷包时自动按序尝试解压。', defaultStatus: '密码库', defaultSummary: '自动尝试候选密码' },
    // 3. 整理与归档 (8 — cleanly split single-purpose plugins)
    { id: 'categories', cat: 'archive', kind: 'archiver', pluginKey: 'categories', name: '分类与归档规则', color: 'mp-ic-blue', desc: '配置媒体分类关键词、目标子目录结构、优先级与默认动作。', defaultStatus: '规则引擎', defaultSummary: '分类目录与关键词' },
    { id: 'naming', cat: 'archive', kind: 'archiver', pluginKey: 'naming', name: '命名清洗词库', color: 'mp-ic-purple', desc: '维护冗余前缀与推广标签词库，以及 Emoji 装饰符号清理开关。', defaultStatus: '词库规则', defaultSummary: '冗余标签与 Emoji 清理' },
    { id: 'regex_rules', cat: 'archive', kind: 'archiver', pluginKey: 'regex_rules', name: '正则清洗规则', color: 'mp-ic-indigo', desc: '查看、修改、停用或删除内置正则，并自由添加自定义正则规则。', defaultStatus: '正则引擎', defaultSummary: '默认正则可改可删' },
    { id: 'year_rules', cat: 'archive', kind: 'archiver', pluginKey: 'year_rules', name: '年份与日期规则', color: 'mp-ic-teal', desc: '设置旧资源直入待删除年份阈值、日期前缀格式，以及指定文件夹固定年份。', defaultStatus: '年份规则', defaultSummary: '年份阈值与目录定年' },
    { id: 'junk', cat: 'archive', kind: 'archiver', pluginKey: 'junk', name: '广告过滤与查重', color: 'mp-ic-rose', desc: '配置低质小视频体积阈值、广告关键词、广告后缀及 SHA1 查重策略。', defaultStatus: '过滤查重', defaultSummary: '广告黑名单与 SHA1' },
    { id: 'media_exts', cat: 'archive', kind: 'archiver', pluginKey: 'media_exts', name: '媒体文件类型', color: 'mp-ic-sky', desc: '自定义视频、图片、音频、压缩包 4 组识别扩展名白名单。', defaultStatus: '后缀配置', defaultSummary: '音视频/图片/压缩包后缀' },
    { id: 'schedule', cat: 'archive', kind: 'archiver', pluginKey: 'schedules', name: '定时自动归档', color: 'mp-ic-teal', desc: '按 Cron 计划定时扫描指定目录并自动执行安全整理项，支持熔断保护。', defaultStatus: '定时计划', defaultSummary: 'Cron 计划与熔断上限' },
    { id: 'folding', cat: 'archive', kind: 'archiver', pluginKey: 'folding', name: '日期目录自动折叠', color: 'mp-ic-amber', desc: '按天数自动合并折叠零散日期目录到历史归档，保持网盘目录整洁。', defaultStatus: '目录整理', defaultSummary: '自动折叠历史日期壳' },
    { id: 'ai', cat: 'archive', kind: 'archiver', pluginKey: 'ai', name: 'AI 辅助整理', color: 'mp-ic-pink', desc: '使用 AI 提示词模板批量识别复杂乱码文件名，并一键导入整理方案。', defaultStatus: 'AI 增强', defaultSummary: '提示词与 JSON 导入' },
    // 4. 通知与接入 (3)
    { id: 'telegram', cat: 'notify', kind: 'ark', paneId: 'set-tg', loader: 'loadTelegram', name: 'Telegram 机器人通知', color: 'mp-ic-sky', desc: '离线完成、解压异常或归档结束后实时推送通知，支持机器人交互菜单。', defaultStatus: '消息推送', defaultSummary: 'Bot Token 与交互菜单' },
    { id: 'webhook', cat: 'notify', kind: 'ark', paneId: 'set-webhook', loader: 'loadWebhook', name: 'Webhook 通用回调', color: 'mp-ic-slate', desc: '支持 Bark、企业微信或自定义 HTTP 端点接收任务事件 JSON 通知。', defaultStatus: 'HTTP 回调', defaultSummary: '自定义通知端点' },
    { id: 'api', cat: 'notify', kind: 'ark', paneId: 'set-tokens', loader: 'loadTokens', name: 'API 令牌与外部接入', color: 'mp-ic-steel', desc: '管理外部脚本、苹果快捷指令或 Bark 联动调用 Ark 接口的访问令牌。', defaultStatus: '接口鉴权', defaultSummary: '外部令牌管理' }
  ];

  const UNIFIED_TITLES = {
    tasks: '任务中心',
    import: '离线导入',
    workbench: '整理工作台',
    plugins: '插件中心',
    logs: '运行日志',
    maintenance: '系统维护'
  };

  let currentUnifiedTab = 'tasks';
  let pluginCatFilter = 'all';
  let pluginSearchQuery = '';
  let archiverReady = false;
  let pendingFrameMessages = [];
  let activeArkPaneId = null;
  let archiverPluginMeta = {};

  function getTheme() {
    return (document.documentElement.getAttribute('data-theme') || 'dark') === 'light' ? 'light' : 'dark';
  }

  function sendToArchiver(payload) {
    const frame = $('archiver-frame');
    if (!frame) return;
    if (!frame.getAttribute('src') || !frame.getAttribute('src').includes('unified=1')) {
      archiverReady = false;
      pendingFrameMessages.push(payload);
      frame.src = `/archiver/?embed=1&unified=1&theme=${encodeURIComponent(getTheme())}`;
      return;
    }
    if (!archiverReady) {
      pendingFrameMessages.push(payload);
      return;
    }
    try {
      frame.contentWindow.postMessage(payload, window.location.origin);
    } catch {}
  }

  function flushPendingFrameMessages() {
    const frame = $('archiver-frame');
    if (!frame || !frame.contentWindow) return;
    const queue = pendingFrameMessages.slice();
    pendingFrameMessages = [];
    queue.forEach((msg) => {
      try {
        frame.contentWindow.postMessage(msg, window.location.origin);
      } catch {}
    });
  }

  function ensureUnifiedDOM() {
    // 1. Clean 6-item Sidebar (Storage folded into Plugin Center)
    const navGroup = document.querySelector('.sidebar .nav-group');
    if (navGroup && !$('mp-nav-unified-ready')) {
      const existingTaskCount = $('nav-task-count');
      const taskCountVal = existingTaskCount ? existingTaskCount.textContent : '0';
      navGroup.id = 'mp-nav-unified-ready';
      navGroup.innerHTML = `
        <div class="mp-nav-group-label">工作台</div>
        <button type="button" class="nav-item active" data-utab="tasks" data-tab="tasks">
          ${ICONS.tasks}<span>任务中心</span><span id="nav-task-count" class="nav-count">${taskCountVal}</span>
        </button>
        <button type="button" class="nav-item" data-utab="import" data-tab="import">
          ${ICONS.import}<span>离线导入</span>
        </button>
        <button type="button" class="nav-item" id="nav-archiver-link" data-utab="workbench" data-tab="archiver">
          ${ICONS.workbench}<span>整理工作台</span><span id="mp-nav-review-count" class="nav-count" style="display:none;">0</span>
        </button>

        <div class="mp-nav-group-label">配置中心</div>
        <button type="button" class="nav-item" data-utab="plugins">
          ${ICONS.plugins}<span>插件中心</span><span class="nav-count">${UNIFIED_PLUGINS.length}</span>
        </button>

        <div class="mp-nav-group-label">系统</div>
        <button type="button" class="nav-item" data-utab="logs" data-tab="logs">
          ${ICONS.logs}<span>运行日志</span>
        </button>
        <button type="button" class="nav-item" data-utab="maintenance">
          ${ICONS.maintenance}<span>系统维护</span>
        </button>
      `;
      navGroup.querySelectorAll('[data-utab]').forEach((btn) => {
        btn.addEventListener('click', () => unifiedSwitchTab(btn.dataset.utab));
      });
    }

    // 2. Clean 5-item Mobile Tabbar
    const mBar = document.querySelector('.mobile-tabbar');
    if (mBar && !mBar.dataset.mpUnified) {
      mBar.dataset.mpUnified = '1';
      mBar.innerHTML = `
        <button type="button" class="m-tab active" data-utab="tasks">${ICONS.tasks}<span>任务</span></button>
        <button type="button" class="m-tab" data-utab="import">${ICONS.import}<span>导入</span></button>
        <button type="button" class="m-tab" data-utab="workbench">${ICONS.workbench}<span>整理</span></button>
        <button type="button" class="m-tab" data-utab="plugins">${ICONS.plugins}<span>插件</span></button>
        <button type="button" class="m-tab" data-utab="maintenance">${ICONS.maintenance}<span>维护</span></button>
      `;
      mBar.querySelectorAll('[data-utab]').forEach((btn) => {
        btn.addEventListener('click', () => unifiedSwitchTab(btn.dataset.utab));
      });
    }

    // 3. Park Dock + Unified Full-Page View for Ark Native Plugins
    if (!$('mp-ark-dock')) {
      const dock = document.createElement('div');
      dock.id = 'mp-ark-dock';
      document.body.appendChild(dock);
    }
    const mainForArk = document.querySelector('main.content') || document.querySelector('main');
    if (mainForArk && !$('view-ark-plugin')) {
      const secArkPlugin = document.createElement('section');
      secArkPlugin.id = 'view-ark-plugin';
      secArkPlugin.className = 'view';
      secArkPlugin.innerHTML = `
        <div class="mp-plugin-backbar">
          <div class="mp-plugin-backbar-inner">
            <div class="mp-plugin-backbar-left">
              <button type="button" class="mp-plugin-back-btn" id="mp-ark-back-plugins">← 返回插件中心</button>
              <h2 class="mp-plugin-head-title" id="mp-ark-plugin-title">插件配置</h2>
            </div>
            <div class="mp-plugin-top-actions" id="mp-ark-top-actions"></div>
          </div>
        </div>
        <div class="mp-ark-plugin-wrap">
          <div class="mp-ark-plugin-sheet" id="mp-ark-plugin-body"></div>
        </div>
      `;
      mainForArk.appendChild(secArkPlugin);
      $('mp-ark-back-plugins').addEventListener('click', () => returnFromPluginPage(false));
    }

    // 4. Unified Plugin Center & Maintenance Views
    const main = document.querySelector('main.content') || document.querySelector('main');
    if (main && !$('view-plugins')) {
      const secPlugins = document.createElement('section');
      secPlugins.id = 'view-plugins';
      secPlugins.className = 'view';
      secPlugins.innerHTML = `
        <div class="mp-u-toolbar">
          <div class="mp-u-pills" id="mp-u-pills">
            <button type="button" class="mp-u-pill active" data-cat="all">全部插件 (${UNIFIED_PLUGINS.length})</button>
            <button type="button" class="mp-u-pill" data-cat="storage">存储与连接 (${UNIFIED_PLUGINS.filter(p => p.cat === 'storage').length})</button>
            <button type="button" class="mp-u-pill" data-cat="ingest">采集与解压 (${UNIFIED_PLUGINS.filter(p => p.cat === 'ingest').length})</button>
            <button type="button" class="mp-u-pill" data-cat="archive">整理与归档 (${UNIFIED_PLUGINS.filter(p => p.cat === 'archive').length})</button>
            <button type="button" class="mp-u-pill" data-cat="notify">通知与接入 (${UNIFIED_PLUGINS.filter(p => p.cat === 'notify').length})</button>
          </div>
          <input type="text" class="mp-u-search" id="mp-u-search" placeholder="搜索插件名称或功能..." />
        </div>
        <div id="mp-u-plugin-list"></div>
      `;
      main.appendChild(secPlugins);

      $('mp-u-pills').addEventListener('click', (e) => {
        const btn = e.target.closest('.mp-u-pill');
        if (!btn) return;
        pluginCatFilter = btn.dataset.cat;
        $('mp-u-pills').querySelectorAll('.mp-u-pill').forEach((b) => b.classList.toggle('active', b === btn));
        renderUnifiedPlugins();
    mountUXPolish();
      });
      $('mp-u-search').addEventListener('input', (e) => {
        pluginSearchQuery = e.target.value || '';
        renderUnifiedPlugins();
      });
    }

    if (main && !$('view-maintenance')) {
      const secMnt = document.createElement('section');
      secMnt.id = 'view-maintenance';
      secMnt.className = 'view';
      const setStatus = $('set-status');
      if (setStatus) secMnt.appendChild(setStatus);
      main.appendChild(secMnt);
    }

    // 5. Plugin Back Bar inside #view-archiver
    const viewArchiver = $('view-archiver');
    if (viewArchiver && !$('mp-plugin-backbar')) {
      const backbar = document.createElement('div');
      backbar.id = 'mp-plugin-backbar';
      backbar.className = 'mp-plugin-backbar';
      backbar.innerHTML = `
        <div class="mp-plugin-backbar-inner">
          <div class="mp-plugin-backbar-left">
            <button type="button" class="mp-plugin-back-btn" id="mp-btn-back-plugins">← 返回插件中心</button>
            <h2 class="mp-plugin-head-title" id="mp-plugin-backbar-title">插件配置</h2>
          </div>
          <div class="mp-plugin-top-actions" id="mp-frame-top-actions"></div>
        </div>
      `;
      viewArchiver.insertBefore(backbar, viewArchiver.firstChild);
      $('mp-btn-back-plugins').addEventListener('click', () => returnFromPluginPage(false));
    }

    // 6. Park Ark plugin panes into hidden dock
    const dock = $('mp-ark-dock');
    ['src-list-pane', 'archive-rule-pane', 'set-p115', 'set-tg', 'set-webhook', 'set-pwds', 'set-tokens'].forEach((pid) => {
      const el = $(pid);
      if (el && el.parentElement !== dock) dock.appendChild(el);
    });
  }

  function parkActiveArkPane() {
    const dock = $('mp-ark-dock');
    if (activeArkPaneId && dock) {
      const prev = $(activeArkPaneId);
      if (prev) dock.appendChild(prev);
      activeArkPaneId = null;
    }
  }

  function openArkPluginPage(title, paneId, loaderName) {
    const body = $('mp-ark-plugin-body');
    const dock = $('mp-ark-dock');
    if (!body || !dock) return;
    parkActiveArkPane();
    const pane = $(paneId);
    if (!pane) return;
    $('mp-ark-plugin-title').textContent = title;
    renderArkTopActions(paneId);
    body.innerHTML = '';
    body.appendChild(pane);
    activeArkPaneId = paneId;

    document.body.classList.remove('mp-mode-archiver', 'mp-mode-storage', 'mp-mode-plugin-frame', 'tab-archiver');
    document.body.classList.add('mp-mode-ark-plugin');
    document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === 'view-ark-plugin'));
    window.scrollTo({ top: 0, behavior: 'instant' });

    pushPluginHistory(paneId);
    if (loaderName && typeof window[loaderName] === 'function') {
      try { window[loaderName](); } catch {}
    }
  }

  function getPluginBadge(p) {
    if (p.id === 'cloud115') {
      const st = $('p115-status');
      if (st && st.textContent.trim()) {
        const ok = st.textContent.includes('已') || st.textContent.includes('正常');
        return { text: ok ? '已连接' : '待配置', muted: !ok, summary: '115 Cookie 与云根目录' };
      }
    }
    if (p.id === 'telegram') {
      const b = $('tg-badge');
      if (b && b.textContent.trim()) return { text: b.textContent.trim(), muted: b.textContent.includes('未') };
    }
    if (p.id === 'webhook') {
      const cb = $('wh-enabled');
      if (cb) return { text: cb.checked ? '已启用' : '未启用', muted: !cb.checked };
    }
    if (p.id === 'sources') {
      const rows = document.querySelectorAll('#src-list tr');
      if (rows.length > 0 && !rows[0].textContent.includes('暂无')) {
        return { text: `已配置 ${rows.length} 路`, muted: false };
      }
    }
    if (p.id === 'passwords') {
      const ta = $('pwd-list');
      if (ta && ta.value.trim()) {
        const cnt = ta.value.trim().split('\n').filter(Boolean).length;
        return { text: `已存 ${cnt} 条`, muted: false };
      }
    }
    if (p.kind === 'archiver_storage' && archiverPluginMeta.storage) {
      const m = archiverPluginMeta.storage;
      return { text: m.badge || p.defaultStatus, muted: !!m.muted, summary: m.summary || p.defaultSummary };
    }
    if (p.kind === 'archiver' && archiverPluginMeta[p.pluginKey]) {
      const m = archiverPluginMeta[p.pluginKey];
      return { text: m.badge || p.defaultStatus, muted: !!m.muted, summary: m.summary || p.defaultSummary };
    }
    return { text: p.defaultStatus, muted: false, summary: p.defaultSummary };
  }

  function renderUnifiedPlugins() {
    const wrap = $('mp-u-plugin-list');
    if (!wrap) return;
    const q = pluginSearchQuery.trim().toLowerCase();
    const groups = [
      { key: 'storage', title: '存储与连接', desc: '115 网盘账号连接、全局默认成品库与常用目录' },
      { key: 'ingest', title: '采集与解压', desc: '监控来源、7z 解压策略与压缩包密码本' },
      { key: 'archive', title: '整理与归档', desc: '拆分为单一职责插件，每项配置一目了然' },
      { key: 'notify', title: '通知与接入', desc: 'Telegram、Webhook 回调与 API 外部鉴权' }
    ];
    let html = '';
    groups.forEach((g) => {
      if (pluginCatFilter !== 'all' && pluginCatFilter !== g.key) return;
      const list = UNIFIED_PLUGINS.filter((p) =>
        p.cat === g.key && (!q || p.name.toLowerCase().includes(q) || p.desc.toLowerCase().includes(q))
      );
      if (!list.length) return;
      html += `<div class="mp-u-sec-head"><div><h2 class="mp-u-sec-title">${g.title}<span class="mp-u-count">${list.length}</span></h2><p class="mp-u-sec-desc">${g.desc}</p></div></div>`;
      html += '<div class="mp-u-grid">';
      list.forEach((p) => {
        const meta = getPluginBadge(p);
        html += `
          <div class="mp-u-card" data-uplugin="${p.id}">
            <div class="mp-u-card-top">
              <div class="mp-u-icon ${p.color}">${ICONS[p.id] || ''}</div>
              <div class="mp-u-meta">
                <div class="mp-u-name-row">
                  <h3 class="mp-u-name">${p.name}</h3>
                  <span class="mp-u-badge ${meta.muted ? 'muted' : ''}">${meta.text}</span>
                </div>
                <p class="mp-u-desc">${p.desc}</p>
              </div>
            </div>
            <div class="mp-u-foot">
              <span>${meta.summary || p.defaultSummary}</span>
              <span class="mp-u-action">配置 →</span>
            </div>
          </div>`;
      });
      html += '</div>';
    });
    wrap.innerHTML = html || '<div style="padding:32px;text-align:center;color:var(--muted);">没有找到匹配的插件</div>';

    wrap.querySelectorAll('[data-uplugin]').forEach((card) => {
      card.addEventListener('click', () => {
        const p = UNIFIED_PLUGINS.find((x) => x.id === card.dataset.uplugin);
        if (!p) return;
        if (p.kind === 'ark') {
          openArkPluginPage(p.name, p.paneId, p.loader);
        } else if (p.kind === 'archiver_storage') {
          openArchiverStoragePlugin(p);
        } else {
          openArchiverPluginView(p);
        }
      });
    });
  }

  function openArchiverStoragePlugin(p) {
    document.body.classList.remove('mp-mode-archiver', 'mp-mode-storage');
    document.body.classList.add('mp-mode-plugin-frame', 'tab-archiver');
    document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === 'view-archiver'));
    const titleEl = $('mp-plugin-backbar-title');
    if (titleEl) titleEl.textContent = p.name;
    const actEl = $('mp-frame-top-actions');
    if (actEl) actEl.innerHTML = '';
    sendToArchiver({ type: 'ark-theme', theme: getTheme() });
    pushPluginHistory(p.id);
    sendToArchiver({ type: 'ark-unified-nav', tab: 'schedules', mode: 'storage' });
  }

  function openArchiverPluginView(p) {
    document.body.classList.remove('mp-mode-archiver', 'mp-mode-storage');
    document.body.classList.add('mp-mode-plugin-frame', 'tab-archiver');
    document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === 'view-archiver'));
    const titleEl = $('mp-plugin-backbar-title');
    if (titleEl) titleEl.textContent = p.name;
    renderArchiverTopActions(p.pluginKey);
    sendToArchiver({ type: 'ark-theme', theme: getTheme() });
    pushPluginHistory(p.id);
    sendToArchiver({ type: 'ark-unified-open-plugin', plugin: p.pluginKey });
  }

  function unifiedSwitchTab(utab) {
    currentUnifiedTab = utab;
    if (typeof window.__arkSyncTab === 'function') { try { window.__arkSyncTab(utab); } catch {} }
    inPluginSubpage = false;
    if (window.location.hash.startsWith('#plugin/')) {
      try { window.history.replaceState(null, '', window.location.pathname + window.location.search); } catch {}
    }
    parkActiveArkPane();
    document.body.classList.remove('mp-mode-archiver', 'mp-mode-storage', 'mp-mode-plugin-frame', 'mp-mode-ark-plugin', 'tab-archiver');
    document.querySelectorAll('.nav-item, .m-tab').forEach((n) => {
      n.classList.toggle('active', n.dataset.utab === utab);
    });
    const pt = $('page-title');
    if (pt) pt.textContent = UNIFIED_TITLES[utab] || '方舟';

    if (utab === 'workbench') {
      document.body.classList.add('mp-mode-archiver', 'tab-archiver');
      document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === 'view-archiver'));
      sendToArchiver({ type: 'ark-theme', theme: getTheme() });
      sendToArchiver({ type: 'ark-unified-nav', tab: 'review', mode: 'workbench' });
      return;
    }

    if (utab === 'plugins') {
      document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === 'view-plugins'));
      ['loadP115', 'loadSources', 'loadTelegram', 'loadWebhook', 'loadPasswords'].forEach((fn) => {
        if (typeof window[fn] === 'function') { try { window[fn](); } catch {} }
      });
      sendToArchiver({ type: 'ark-unified-ping-meta' });
      renderUnifiedPlugins();
      window.setTimeout(renderUnifiedPlugins, 600);
      return;
    }

    if (utab === 'maintenance') {
      document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === 'view-maintenance'));
      if (typeof window.refreshTelemetry === 'function') { try { window.refreshTelemetry(true); } catch {} }
      if (typeof window.loadMaintenance === 'function') { try { window.loadMaintenance(); } catch {} }
      return;
    }

    document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === 'view-' + utab));
    if (utab === 'tasks' && typeof window.loadPipelines === 'function') { try { window.loadPipelines(); } catch {} }
    if (utab === 'logs' && typeof window.loadLogs === 'function') { try { window.loadLogs(); } catch {} }
  }

  const origSwitchTab = window.switchTab;
  window.switchTab = function (tab) {
    if (tab === 'archiver') return unifiedSwitchTab('workbench');
    if (tab === 'sources' || tab === 'settings' || tab === 'storage') return unifiedSwitchTab('plugins');
    if (['tasks', 'import', 'logs', 'workbench', 'plugins', 'maintenance'].includes(tab)) {
      return unifiedSwitchTab(tab);
    }
    if (typeof origSwitchTab === 'function') return origSwitchTab(tab);
  };

  window.addEventListener('message', (ev) => {
    if (ev.origin !== window.location.origin) return;
    const data = ev.data || {};
    if (data.type === 'ark-unified-ready') {
      archiverReady = true;
      flushPendingFrameMessages();
    } else if (data.type === 'ark-unified-back' || data.type === 'ark-unified-plugin-closed') {
      returnFromPluginPage(false);
    } else if (data.type === 'ark-unified-goto-plugin' && data.plugin) {
      const targetP = UNIFIED_PLUGINS.find((x) => x.pluginKey === data.plugin || x.id === data.plugin);
      if (targetP) openArchiverPluginView(targetP);
    } else if (data.type === 'ark-unified-goto-workbench') {
      unifiedSwitchTab('workbench');
      if (data.tab) {
        window.setTimeout(() => sendToArchiver({ type: 'ark-unified-nav', tab: data.tab, mode: 'workbench' }), 80);
      }
    } else if (data.type === 'ark-unified-meta') {
      if (typeof data.pendingCount === 'number') {
        const badge = $('mp-nav-review-count');
        if (badge) {
          badge.textContent = String(data.pendingCount);
          badge.style.display = data.pendingCount > 0 ? '' : 'none';
        }
      }
      if (data.plugins && typeof data.plugins === 'object') {
        archiverPluginMeta = data.plugins;
        if (currentUnifiedTab === 'plugins') renderUnifiedPlugins();
      }
    }
  });

  function boot() {
    ensureUnifiedDOM();
    renderUnifiedPlugins();

  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }

  function renderArkTopActions(paneId) {
    const slot = $('mp-ark-top-actions');
    if (!slot) return;
    slot.innerHTML = '';
    const map = {
      'set-p115': [
        { label: '一键初始化 3 目录结构', cls: 'btn btn-secondary', sel: '#set-p115 button[onclick*="initCloudRoot"]' },
        { label: '保存连接', cls: 'btn btn-primary', sel: '#set-p115 button[onclick*="saveP115"]' }
      ],
      'src-list-pane': [
        { label: '添加监控来源', cls: 'btn btn-primary', sel: '#src-submit-btn' }
      ],
      'archive-rule-pane': [
        { label: '保存解压规则', cls: 'btn btn-primary', sel: '#archive-rule-pane button[onclick*="saveArchiveRule"]' }
      ],
      'set-pwds': [
        { label: '保存密码本', cls: 'btn btn-primary', sel: '#set-pwds button[onclick*="savePasswords"]' }
      ],
      'set-tg': [
        { label: '发送测试消息', cls: 'btn btn-secondary', sel: '#set-tg button[onclick*="testTelegram"]' },
        { label: '保存配置', cls: 'btn btn-primary', sel: '#set-tg button[onclick*="saveTelegram"]' }
      ],
      'set-webhook': [
        { label: '保存配置', cls: 'btn btn-primary', sel: '#set-webhook button[onclick*="saveWebhook"]' }
      ],
      'set-tokens': [
        { label: '生成新令牌', cls: 'btn btn-primary', sel: '#set-tokens button[onclick*="createToken"]' }
      ]
    };
    (map[paneId] || []).forEach((item) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = item.cls;
      btn.textContent = item.label;
      const origTarget = document.querySelector(item.sel);
      if (origTarget && typeof MutationObserver !== 'undefined') {
        const syncState = () => {
          btn.disabled = !!origTarget.disabled;
          if (origTarget.id === 'src-submit-btn' && origTarget.textContent.trim()) {
            btn.textContent = origTarget.textContent.trim();
          }
        };
        syncState();
        new MutationObserver(syncState).observe(origTarget, { attributes: true, childList: true, characterData: true, subtree: true });
      }
      btn.addEventListener('click', () => {
        const target = document.querySelector(item.sel);
        if (target && !target.disabled) target.click();
      });
      slot.appendChild(btn);
    });
  }

  function renderArchiverTopActions(pluginKey) {
    const slot = $('mp-frame-top-actions');
    if (!slot) return;
    slot.innerHTML = '';
    let btns = [];
    if (pluginKey === 'regex_rules') {
      btns = [
        { label: '恢复默认正则', cls: 'btn btn-secondary', action: 'restore_default_regex' },
        { label: '保存规则', cls: 'btn btn-secondary', action: 'save_rules' },
        { label: '保存并重算当前方案', cls: 'btn btn-primary', action: 'save_recompute' }
      ];
    } else if (['categories', 'naming', 'year_rules', 'junk', 'media_exts'].includes(pluginKey)) {
      btns = [
        { label: '保存规则', cls: 'btn btn-secondary', action: 'save_rules' },
        { label: '保存并重算当前方案', cls: 'btn btn-primary', action: 'save_recompute' }
      ];
    } else if (pluginKey === 'schedules') {
      btns = [
        { label: '+ 新建定时任务', cls: 'btn btn-primary', action: 'new_schedule' }
      ];
    } else if (pluginKey === 'folding') {
      btns = [
        { label: '推荐 7 天缓冲', cls: 'btn btn-secondary', action: 'fold_preset' },
        { label: '预览', cls: 'btn btn-secondary', action: 'fold_preview' },
        { label: '保存配置', cls: 'btn btn-secondary', action: 'fold_save' },
        { label: '立即折叠', cls: 'btn btn-primary', action: 'fold_run' }
      ];
    }
    btns.forEach((b) => {
      const el = document.createElement('button');
      el.type = 'button';
      el.className = b.cls;
      el.textContent = b.label;
      el.addEventListener('click', () => {
        sendToArchiver({ type: 'ark-unified-action', action: b.action });
      });
      slot.appendChild(el);
    });
  }


  /* === Esc, Browser/PWA Back (popstate), and Left-Edge Swipe Back === */
  let inPluginSubpage = false;

  function pushPluginHistory(pluginId) {
    inPluginSubpage = true;
    try {
      window.history.pushState({ mpPlugin: pluginId }, '', '#plugin/' + encodeURIComponent(pluginId));
    } catch {}
  }

  function returnFromPluginPage(fromPopstate) {
    const isPluginActive = document.body.classList.contains('mp-mode-ark-plugin')
      || document.body.classList.contains('mp-mode-plugin-frame');
    if (!isPluginActive) return false;
    inPluginSubpage = false;
    parkActiveArkPane();
    if (!fromPopstate && window.location.hash.startsWith('#plugin/')) {
      try { window.history.replaceState(null, '', window.location.pathname + window.location.search); } catch {}
    }
    unifiedSwitchTab('plugins');
    return true;
  }

  window.addEventListener('popstate', () => {
    if (inPluginSubpage || document.body.classList.contains('mp-mode-ark-plugin') || document.body.classList.contains('mp-mode-plugin-frame')) {
      returnFromPluginPage(true);
    }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (returnFromPluginPage(false)) {
        e.preventDefault();
      }
    }
  });

  (function bindSwipeBack() {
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
        returnFromPluginPage(false);
      }
    }, { passive: true });
  })();


  /* === Audit Fixes: Live Theme Sync, triggerArchiverScan, and openSettingsStatus === */
  if (typeof MutationObserver !== 'undefined') {
    new MutationObserver(() => {
      const frame = $('archiver-frame');
      if (frame && frame.getAttribute('src') && archiverReady) {
        sendToArchiver({ type: 'ark-theme', theme: getTheme() });
      }
    }).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  }

  window.triggerArchiverScan = function () {
    if (currentUnifiedTab !== 'workbench') unifiedSwitchTab('workbench');
    sendToArchiver({ type: 'ark-archiver-open-scan' });
  };

  window.openSettingsStatus = function () {
    unifiedSwitchTab('maintenance');
  };


  /* === UX Polish Enhancements (Mobile Logs Entry, Offline Quick Jump, 115 Onboarding, Copy Fixes) === */
  function mountUXPolish() {
    // 1. Mobile Topbar Logs quick button
    const topRight = document.querySelector('.topbar-right');
    if (topRight && !$('mp-mobile-logs-btn')) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.id = 'mp-mobile-logs-btn';
      btn.className = 'btn btn-secondary btn-sm mp-mobile-logs-btn';
      btn.textContent = '日志';
      btn.addEventListener('click', () => unifiedSwitchTab('logs'));
      topRight.insertBefore(btn, topRight.firstChild);
    }

    // 2. Maintenance <-> Logs quick switcher inside #view-maintenance
    const mntView = $('view-maintenance');
    if (mntView && !$('mp-mnt-tabs')) {
      const tabs = document.createElement('div');
      tabs.id = 'mp-mnt-tabs';
      tabs.className = 'mp-mnt-tabs';
      tabs.innerHTML = `
        <button type="button" class="mp-mnt-tab active" data-mt="maintenance">系统维护与状态</button>
        <button type="button" class="mp-mnt-tab" data-mt="logs">运行日志</button>
      `;
      mntView.insertBefore(tabs, mntView.firstChild);
      tabs.querySelectorAll('[data-mt]').forEach((b) => {
        b.addEventListener('click', () => unifiedSwitchTab(b.dataset.mt));
      });
    }

    // 3. Offline Import -> Quick Jump to Task Center button
    const impView = $('view-import');
    if (impView && !$('mp-import-goto-tasks')) {
      const submitBtn = impView.querySelector('button[onclick*="submitImport"], button.btn-primary');
      if (submitBtn && submitBtn.parentElement) {
        const jump = document.createElement('button');
        jump.type = 'button';
        jump.id = 'mp-import-goto-tasks';
        jump.className = 'btn btn-secondary';
        jump.textContent = '去任务中心查看进度 →';
        jump.addEventListener('click', () => unifiedSwitchTab('tasks'));
        submitBtn.parentElement.appendChild(jump);
      }
    }

    // 4. Fix stale path wording in #set-tokens & #p115-root hint
    const tokPane = $('set-tokens');
    if (tokPane) {
      tokPane.querySelectorAll('.field-help, p, li').forEach((el) => {
        if (el.textContent.includes('来源与规则')) {
          el.textContent = el.textContent.replace(/来源与规则/g, '插件中心 → 监控来源管理');
        }
      });
    }
    const p115Root = $('p115-root');
    if (p115Root) {
      p115Root.placeholder = '填云端目录 CID（填 0 表示 115 网盘根目录）';
    }

    // 5. 115 First-Time Onboarding Banner in #view-tasks when not connected
    const p115Status = $('p115-status');
    const tasksView = $('view-tasks');
    if (p115Status && tasksView && typeof MutationObserver !== 'undefined') {
      const checkOnboard = () => {
        const txt = p115Status.textContent || '';
        const notReady = txt.includes('未配置') || txt.includes('未连接') || txt.includes('失效');
        let banner = $('mp-onboard-banner');
        if (notReady) {
          if (!banner) {
            banner = document.createElement('div');
            banner.id = 'mp-onboard-banner';
            banner.className = 'mp-onboard-banner';
            banner.innerHTML = `
              <span><strong>首次使用引导：</strong>尚未连接 115 网盘，配置 Cookie 与云根目录后即可开启自动离线与整理。</span>
              <button type="button" class="btn btn-primary btn-sm" id="mp-onboard-go">去配置 115 网盘连接 →</button>
            `;
            tasksView.insertBefore(banner, tasksView.firstChild);
            $('mp-onboard-go').addEventListener('click', () => {
              const p = UNIFIED_PLUGINS.find((x) => x.id === 'cloud115');
              if (p) openArkPluginPage(p.name, p.paneId, p.loader);
            });
          }
        } else if (banner) {
          banner.remove();
        }
      };
      new MutationObserver(checkOnboard).observe(p115Status, { childList: true, subtree: true, characterData: true });
      if (typeof window.loadP115 === 'function') { try { window.loadP115(); } catch {} }
    }
  }

})();
