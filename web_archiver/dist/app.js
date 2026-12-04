(() => {
  'use strict';

  const TOKEN_KEY = 'archiver_access_token';
  const THEME_KEY = 'archiver_theme';

  const REVIEW_REASONS = {
    '': '全部待确认',
    undated_desc: '未标注年份_有文字描述',
    undated_batch: '未标注日期_批次合集',
    undated_seq: '纯序号无批次',
    pending_unclear: '过渡待定',
    suspected_dup: '疑似重复',
    multi_rule_conflict: '规则冲突',
    pre2020_check: '2020年前待核',
  };
  const ACTION_LABELS = {
    file_move: '单文件移动',
    folder_move: '整夹移动',
    trash: '直删回收站',
    cleanup: '移入待清理',
    delete: '移入待删除',
  };
  const CAT_MODE_LABELS = {
    junk: '垃圾直删',
    quarantine: '旧资源/查重隔离',
    keyword_sub: '关键词/子目录',
    archive: '压缩包分类',
    date_tree: '按年月归档',
    fallback: '兜底待确认',
  };
  const DECISION_LABELS = {
    auto_ready: '自动就绪',
    pending_review: '待人工确认',
    approved: '已确认',
    skipped: '已跳过',
    executed: '已执行',
    failed: '执行失败',
  };
  const MODE_LABELS = {
    scan: '扫描生成方案',
    dry_run: '安全预演 (Dry Run)',
    exec: '正式执行',
    rollback: '安全回滚',
  };
  const STATUS_LABELS = {
    queued: '排队中',
    running: '运行中',
    done: '已完成',
    cancelled: '已中止',
    failed: '失败',
    scanning: '扫描中',
    ready: '就绪',
    executing: '执行中',
    completed: '已完成',
  };
  const ERROR_HINTS = {
    VALIDATION_ERROR: '参数校验失败，请检查输入格式（路径禁止包含 ..）',
    LOGIN_REQUIRED: '需要访问令牌，请输入 ARCHIVER_ACCESS_TOKEN',
    INVALID_TOKEN: '访问令牌无效，请重新输入',
    CROSS_ORIGIN_FORBIDDEN: '跨站写请求被拦截',
    NOT_FOUND: '目标记录不存在或已被删除',
    JOB_BUSY: '旁路已有运行中的任务，请等待其完成或中止后再试',
    ARK_ORGANIZE_BUSY: 'Ark 主程序 (5656) 整理中心正忙，请稍后重试',
    ARK_P115_CIRCUIT_OPEN: 'Ark 115 客户端已触发风控熔断或未配置 Cookie',
    DRY_RUN_REQUIRED: '当前方案版本尚未通过 0 致命错误预演，请先执行预演',
    ITEM_ARK_LOCKED: '该条目正被 Ark 活跃流水线锁定保护，禁止修改或执行',
    TRASH_CONFIRM_REQUIRED: '包含直删 115 回收站条目，必须勾选二次确认',
    ARK_UNREACHABLE: '无法连通 Ark 主程序 (5656)，请检查容器状态',
    INVALID_AI_JSON: '无法解析合法的 AI JSON，或缺少 item_suggestions / rule_changes',
  };
  const TAB_TITLES = {
    review: '人工确认工作台',
    overview: '方案总览与安全执行',
    runs: '执行历史与审计回滚',
    schedules: '定时归档管理',
    rules: '规则词库',
  };

  const state = {
    activeTab: 'review',
    activeRuleTab: 'categories',
    status: null,
    targets: [],
    plans: [],
    currentPlanId: '',
    currentPlan: null,

    review: {
      reason: '',
      decision: 'pending_review',
      arkLocked: '',
      q: '',
      page: 1,
      pageSize: 50,
      total: 0,
      items: [],
      selectedIds: new Set(),
    },

    overview: {
      category: '',
      actionType: '',
      decision: '',
      q: '',
      page: 1,
      pageSize: 50,
      total: 0,
      items: [],
      selectedIds: new Set(),
    },

    runs: {
      onlyCurrentPlan: false,
      page: 1,
      pageSize: 20,
      total: 0,
      items: [],
    },

    schedules: [],
    rules: null,
    categoriesDraft: [],
    outputIndex: null,
    arkDateConfig: null,
    arkSources: [],
    selectedExtraSourceIds: new Set(),

    overviewTab: 'summary',
    runsTab: 'batches',
    schedTab: 'content',
    aiStep: 'generate',

    activeRunId: '',
    activeRun: null,
    pollTimer: null,
    statusTimer: null,
    previewTimer: null,
    auditRunId: '',
    auditPaneRunId: '',
    aiPromptMode: 'cid',
    aiImportPreviewOk: false,
    targetsModalCaller: '',
  };

  const $ = (id) => document.getElementById(id);

  function escapeHtml(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function formatBytes(bytes) {
    const n = Number(bytes || 0);
    if (!Number.isFinite(n) || n <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.min(Math.floor(Math.log(n) / Math.log(1024)), units.length - 1);
    const val = n / Math.pow(1024, i);
    return `${val >= 100 || i === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[i]}`;
  }

  function formatTime(ts) {
    if (!ts) return '--';
    const ms = ts < 1e12 ? ts * 1000 : ts;
    const d = new Date(ms);
    if (Number.isNaN(d.getTime())) return '--';
    const pad = (v) => String(v).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
  }

  function showToast(message, type = 'ok') {
    const box = $('toast-container');
    if (!box) return;
    const el = document.createElement('div');
    el.className = `toast ${type}`;
    el.textContent = message;
    box.appendChild(el);
    window.setTimeout(() => el.remove(), 3800);
  }

  /* ==================== Theme (Light / Dark) + Cross-App Sync ==================== */
  const BASE_PATH = window.location.pathname.startsWith('/archiver') ? '/archiver' : '';
  function apiUrl(path) {
    return `${BASE_PATH}${path}`;
  }

  function getArkUrl(theme) {
    const resolved = theme === 'light' ? 'light' : 'dark';
    if (BASE_PATH === '/archiver') {
      return `/?theme=${encodeURIComponent(resolved)}`;
    }
    let port = '';
    if (state.status && state.status.ark_base_url) {
      try {
        const parsed = new URL(state.status.ark_base_url);
        if (parsed.port) port = parsed.port;
      } catch {}
    }
    if (!port) {
      const curPort = parseInt(window.location.port, 10);
      port = Number.isFinite(curPort) && curPort > 1 ? String(curPort - 1) : '5656';
    }
    return `${window.location.protocol}//${window.location.hostname}:${port}/?theme=${encodeURIComponent(resolved)}`;
  }

  function syncArkLinks(theme) {
    const resolved = theme || document.documentElement.getAttribute('data-theme') || 'dark';
    const href = getArkUrl(resolved);
    ['nav-ark-link', 'mobile-ark-link'].forEach((id) => {
      const el = $(id);
      if (el) el.href = href;
    });
  }

  function applyTheme(theme) {
    const resolved = theme === 'light' ? 'light' : 'dark';
    document.documentElement.setAttribute('data-theme', resolved);
    try { window.localStorage.setItem(THEME_KEY, resolved); } catch {}
    const meta = $('meta-theme-color');
    if (meta) meta.setAttribute('content', resolved === 'light' ? '#FFFFFF' : '#0F172A');
    const sun = $('icon-theme-sun');
    const moon = $('icon-theme-moon');
    const label = $('theme-toggle-label');
    if (sun) sun.classList.toggle('hidden', resolved === 'light');
    if (moon) moon.classList.toggle('hidden', resolved === 'dark');
    if (label) label.textContent = resolved === 'light' ? '深色' : '浅色';
    syncArkLinks(resolved);
  }

  function initTheme() {
    let saved = '';
    try {
      const url = new URL(window.location.href);
      const q = url.searchParams.get('theme');
      if (q === 'light' || q === 'dark') {
        saved = q;
        url.searchParams.delete('theme');
        const clean = url.pathname + (url.searchParams.toString() ? `?${url.searchParams.toString()}` : '') + url.hash;
        window.history.replaceState(null, '', clean);
      }
    } catch {}
    if (!saved) {
      try { saved = window.localStorage.getItem(THEME_KEY) || 'dark'; } catch { saved = 'dark'; }
    }
    applyTheme(saved);
  }

  function toggleTheme() {
    const cur = document.documentElement.getAttribute('data-theme') || 'dark';
    applyTheme(cur === 'dark' ? 'light' : 'dark');
  }

  /* ==================== Auth & API ==================== */
  function getToken() {
    try { return window.localStorage.getItem(TOKEN_KEY) || ''; } catch { return ''; }
  }

  function setToken(token) {
    try {
      if (token) window.localStorage.setItem(TOKEN_KEY, token);
      else window.localStorage.removeItem(TOKEN_KEY);
    } catch {}
  }

  async function api(path, options = {}) {
    const headers = Object.assign({}, options.headers || {});
    const token = getToken();
    if (token) headers.Authorization = `Bearer ${token}`;

    let body = options.body;
    if (body !== undefined && typeof body !== 'string') {
      headers['Content-Type'] = 'application/json; charset=utf-8';
      body = JSON.stringify(body);
    }
    const resp = await fetch(apiUrl(path), {
      method: options.method || 'GET',
      headers,
      body,
    });

    if (options.rawResponse) {
      if (!resp.ok) {
        let errMsg = `HTTP ${resp.status}`;
        try { errMsg = formatApiError(await resp.json(), resp.status); } catch {}
        throw new Error(errMsg);
      }
      return resp;
    }

    let data = null;
    const text = await resp.text();
    if (text) {
      try { data = JSON.parse(text); } catch { data = null; }
    }

    if (!resp.ok) {
      const code = data && data.error ? data.error.code : '';
      if (resp.status === 401 || code === 'LOGIN_REQUIRED' || code === 'INVALID_TOKEN') {
        openModal('modal-auth');
      }
      const err = new Error(formatApiError(data, resp.status));
      err.code = code;
      err.status = resp.status;
      throw err;
    }
    return data;
  }

  function formatApiError(data, status) {
    const code = data && data.error && data.error.code ? data.error.code : '';
    const msg = data && data.error && data.error.message ? data.error.message : '';
    if (msg) return code ? `[${code}] ${msg}` : msg;
    if (code && ERROR_HINTS[code]) return `[${code}] ${ERROR_HINTS[code]}`;
    return `请求失败 (HTTP ${status})`;
  }

  /* ==================== Dynamic Categories Helpers ==================== */
  function getDynamicCategories() {
    const list = [];
    const seen = new Set();
    const ruleCats = (state.rules && Array.isArray(state.rules.categories)) ? state.rules.categories : [];
    const sorted = [...ruleCats].sort((a, b) => (Number(a.priority) || 999) - (Number(b.priority) || 999));
    sorted.forEach((c) => {
      if (!c || !c.name || seen.has(c.name)) return;
      seen.add(c.name);
      list.push(c);
    });
    const planCounts = (state.currentPlan && state.currentPlan.category_counts) || {};
    Object.keys(planCounts).forEach((name) => {
      if (!name || seen.has(name)) return;
      seen.add(name);
      list.push({ id: `plan_${name}`, name, target_path: name, mode: 'keyword_sub', default_action: 'file_move', priority: 999, enabled: true });
    });
    return list;
  }

  function syncCategorySelects() {
    const cats = getDynamicCategories();
    const fill = (selectId, emptyLabel) => {
      const sel = $(selectId);
      if (!sel) return;
      const prev = sel.value;
      const opts = [`<option value="">${escapeHtml(emptyLabel)}</option>`];
      cats.forEach((c) => {
        const suffix = c.enabled === false ? ' (已停用)' : '';
        opts.push(`<option value="${escapeHtml(c.name)}">${escapeHtml(c.name + suffix)}</option>`);
      });
      sel.innerHTML = opts.join('');
      if (prev && cats.some((c) => c.name === prev)) sel.value = prev;
    };
    fill('batch-category', '不改分类');
    fill('overview-cat-filter', '全部分类');
    fill('edit-category', '沿用默认');
  }

  /* ==================== Modals ==================== */
  function openModal(id) {
    const el = $(id);
    if (!el) return;
    el.classList.remove('hidden');
    const firstInput = el.querySelector('input:not([type="hidden"]), select, button');
    if (firstInput) firstInput.focus();
  }

  function closeModal(id) {
    const el = $(id);
    if (el) el.classList.add('hidden');
  }

  function closeAllModals() {
    const topModal = $('modal-targets');
    if (topModal && !topModal.classList.contains('hidden')) {
      topModal.classList.add('hidden');
      return;
    }
    document.querySelectorAll('.modal-overlay').forEach((m) => m.classList.add('hidden'));
  }

  /* ==================== Tab Switching ==================== */
  function switchTab(tab) {
    state.activeTab = tab;
    $('page-title').textContent = TAB_TITLES[tab] || '整理与归档中心';
    document.querySelectorAll('.view').forEach((v) => v.classList.toggle('active', v.id === `view-${tab}`));
    document.querySelectorAll('.nav-item, .mobile-nav-item, .embed-subtab').forEach((btn) => {
      const active = btn.dataset.tab === tab;
      btn.classList.toggle('active', active);
      if (active) btn.setAttribute('aria-current', 'page');
      else btn.removeAttribute('aria-current');
    });

    if (tab === 'review') loadReviewItems();
    else if (tab === 'overview') {
      renderOverviewSummary();
      if (state.overviewTab === 'detail') loadOverviewItems();
    } else if (tab === 'runs') {
      if (state.runsTab === 'audit') populateAuditRunSelect(state.auditPaneRunId);
      else loadRuns();
    } else if (tab === 'schedules') {
      if (state.schedTab === 'folding') {
        loadArkDateArchiveConfig();
        loadArkSources();
      } else {
        loadSchedules();
      }
    } else if (tab === 'rules') {
      loadRules();
      loadOutputIndexStats();
    }
  }

  function switchRuleTab(subTab) {
    state.activeRuleTab = subTab;
    document.querySelectorAll('#rules-subtabs [data-rule-tab]').forEach((btn) => {
      const active = btn.dataset.ruleTab === subTab;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-selected', String(active));
    });
    document.querySelectorAll('#view-rules .rule-pane').forEach((pane) => {
      pane.classList.toggle('active', pane.id === `rules-pane-${subTab}`);
    });
    if (subTab === 'ai') {
      if (state.targets.length === 0) loadTargets();
      syncAIImportScopeUI();
    }
  }

  function switchOverviewTab(tab) {
    state.overviewTab = tab === 'detail' ? 'detail' : 'summary';
    document.querySelectorAll('#overview-seg-tabs [data-ov-tab]').forEach((btn) => {
      const active = btn.dataset.ovTab === state.overviewTab;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-selected', String(active));
    });
    $('ov-pane-summary').classList.toggle('active', state.overviewTab === 'summary');
    $('ov-pane-detail').classList.toggle('active', state.overviewTab === 'detail');
    if (state.overviewTab === 'detail') loadOverviewItems();
  }

  function switchRunsTab(tab, preferRunId) {
    state.runsTab = tab === 'audit' ? 'audit' : 'batches';
    document.querySelectorAll('#runs-seg-tabs [data-runs-tab]').forEach((btn) => {
      const active = btn.dataset.runsTab === state.runsTab;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-selected', String(active));
    });
    $('runs-pane-batches').classList.toggle('active', state.runsTab === 'batches');
    $('runs-pane-audit').classList.toggle('active', state.runsTab === 'audit');
    $('runs-batches-actions').classList.toggle('hidden', state.runsTab !== 'batches');
    $('runs-audit-actions').classList.toggle('hidden', state.runsTab !== 'audit');
    if (state.runsTab === 'audit') {
      populateAuditRunSelect(preferRunId || state.auditPaneRunId);
    } else {
      loadRuns();
    }
  }

  function switchSchedTab(tab) {
    state.schedTab = tab === 'folding' ? 'folding' : 'content';
    document.querySelectorAll('#sched-seg-tabs [data-sched-tab]').forEach((btn) => {
      const active = btn.dataset.schedTab === state.schedTab;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-selected', String(active));
    });
    $('sched-pane-content').classList.toggle('active', state.schedTab === 'content');
    $('sched-pane-folding').classList.toggle('active', state.schedTab === 'folding');
    $('sched-content-actions').classList.toggle('hidden', state.schedTab !== 'content');
    $('sched-folding-actions').classList.toggle('hidden', state.schedTab !== 'folding');
    if (state.schedTab === 'folding') {
      loadArkDateArchiveConfig();
      loadArkSources();
    } else {
      loadSchedules();
    }
  }

  function switchAIStep(step) {
    state.aiStep = step === 'import' ? 'import' : 'generate';
    document.querySelectorAll('#ai-step-tabs [data-ai-step]').forEach((btn) => {
      const active = btn.dataset.aiStep === state.aiStep;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-selected', String(active));
    });
    $('ai-pane-generate').classList.toggle('active', state.aiStep === 'generate');
    $('ai-pane-import').classList.toggle('active', state.aiStep === 'import');
    if (state.aiStep === 'import') syncAIImportScopeUI();
  }

  /* ==================== System Status & Polling ==================== */
  async function loadStatus() {
    try {
      const s = await api('/api/v1/status');
      state.status = s;
      renderStatus(s);

      if (s.auth && s.auth.no_auth_mode === false) {
        $('btn-sidebar-auth').classList.remove('hidden');
        $('btn-topbar-auth').classList.remove('hidden');
        if (!s.auth.authenticated && !getToken()) openModal('modal-auth');
      } else {
        $('btn-sidebar-auth').classList.add('hidden');
        $('btn-topbar-auth').classList.add('hidden');
      }

      if (s.active_run_id && s.active_run_id !== state.activeRunId) {
        startRunPolling(s.active_run_id);
      }
    } catch (err) {
      renderStatusError(err.message);
    }
  }

  function renderStatus(s) {
    $('brand-ver').textContent = `${s.app || 'Ark Archiver'} · ${s.version || '1.4.0'}`;
    syncArkLinks();
    const setDot = (id, text, cls) => {
      const el = $(id);
      if (!el) return;
      el.textContent = text;
      el.className = `status-dot-text ${cls}`;
    };

    setDot('sb-ark-status', s.ark_reachable ? '已连通' : '不可达', s.ark_reachable ? 'ok' : 'danger');
    if (!s.ark_p115_enabled) setDot('sb-p115-status', '未启用', 'warn');
    else if (s.ark_circuit_open) setDot('sb-p115-status', '风控熔断中', 'danger');
    else setDot('sb-p115-status', '正常', 'ok');
    setDot('sb-sched-status', s.ark_scheduler_paused ? '已暂停' : '运行中', s.ark_scheduler_paused ? 'warn' : 'ok');
    setDot('sb-center-status', s.ark_center_status || 'idle', s.ark_center_status === 'running' ? 'warn' : 'ok');

    const mobArk = $('mob-ark-pill');
    mobArk.textContent = s.ark_reachable ? 'Ark 在线' : 'Ark 离线';
    mobArk.className = `mini-pill ${s.ark_reachable ? 'ok' : 'danger'}`;

    const mobP115 = $('mob-p115-pill');
    mobP115.textContent = s.ark_circuit_open ? '115 熔断' : (s.ark_p115_enabled ? '115 正常' : '115 未配置');
    mobP115.className = `mini-pill ${s.ark_circuit_open ? 'danger' : (s.ark_p115_enabled ? 'ok' : 'warn')}`;

    const alertBox = $('system-alert');
    const warnings = [];
    if (!s.ark_reachable) warnings.push(`无法连通 Ark 主程序 (${s.ark_base_url || '5656'})，扫描与执行功能暂不可用。`);
    if (s.ark_circuit_open) warnings.push('Ark 115 客户端当前处于风控熔断状态，已自动阻断新任务提交。');
    if (s.ark_center_status === 'running') warnings.push('Ark 主程序 (5656) 整理中心正在运行任务，旁路互斥锁已激活。');

    if (warnings.length > 0) {
      alertBox.textContent = warnings.join(' ');
      alertBox.classList.remove('hidden');
    } else {
      alertBox.classList.add('hidden');
    }
  }

  function renderStatusError(msg) {
    const el = $('sb-ark-status');
    if (el) { el.textContent = '连接异常'; el.className = 'status-dot-text danger'; }
    const alertBox = $('system-alert');
    alertBox.textContent = `状态获取失败：${msg}`;
    alertBox.classList.remove('hidden');
  }

  function startRunPolling(runId) {
    if (!runId) return;
    state.activeRunId = runId;
    if (state.pollTimer) window.clearInterval(state.pollTimer);
    pollActiveRun();
    state.pollTimer = window.setInterval(() => {
      if (!document.hidden) pollActiveRun();
    }, 1500);
  }

  function stopRunPolling() {
    if (state.pollTimer) {
      window.clearInterval(state.pollTimer);
      state.pollTimer = null;
    }
  }

  async function pollActiveRun() {
    if (!state.activeRunId) return;
    try {
      const run = await api(`/api/v1/runs/${encodeURIComponent(state.activeRunId)}`);
      state.activeRun = run;
      renderActiveRunBanner(run);

      const finished = run.status === 'done' || run.status === 'failed' || run.status === 'cancelled';
      if (finished) {
        stopRunPolling();
        state.activeRunId = '';
        const modeText = MODE_LABELS[run.mode] || run.mode;
        if (run.status === 'done') showToast(`${modeText}已完成`, 'ok');
        else if (run.status === 'cancelled') showToast(`${modeText}已中止`, 'warn');
        else showToast(`${modeText}失败：${(run.errors && run.errors[0]) || '请查看日志'}`, 'error');
        await loadPlans(run.plan_id || state.currentPlanId);
        if (state.activeTab === 'runs') await loadRuns();
        await loadStatus();
      }
    } catch {
      stopRunPolling();
    }
  }

  function renderActiveRunBanner(run) {
    const banner = $('active-run-banner');
    if (!run) { banner.classList.add('hidden'); return; }
    banner.classList.remove('hidden');
    const isRunning = run.status === 'running' || run.status === 'queued';
    $('run-banner-mode').textContent = `${MODE_LABELS[run.mode] || run.mode} · ${STATUS_LABELS[run.status] || run.status}`;
    $('run-banner-mode').className = `badge ${run.status === 'failed' ? 'badge-danger' : (run.status === 'done' ? 'badge-ok' : 'badge-info')}`;
    $('run-banner-stage').textContent = run.stage_label || '处理中...';
    const batchText = run.batch_total > 0 ? `批次 ${run.batch_cur}/${run.batch_total} · ` : '';
    $('run-banner-meta').textContent = `${batchText}进度 ${run.progress_cur || 0}/${run.progress_total || 0}`;

    const pct = run.progress_total > 0
      ? Math.min(100, Math.round((run.progress_cur / run.progress_total) * 100))
      : (run.status === 'done' ? 100 : 12);
    $('run-banner-progress').style.width = `${pct}%`;
    $('run-banner-pct').textContent = `${pct}%`;

    const phasesWrap = $('run-banner-phases');
    if (run.mode === 'exec' || run.mode === 'dry_run') {
      phasesWrap.classList.remove('hidden');
      phasesWrap.querySelectorAll('.phase-chip').forEach((chip) => {
        const p = Number(chip.dataset.phase);
        chip.classList.remove('active', 'done');
        if (run.status === 'done' || p < run.phase) chip.classList.add('done');
        else if (p === run.phase && isRunning) chip.classList.add('active');
      });
    } else {
      phasesWrap.classList.add('hidden');
    }
    $('btn-banner-cancel').classList.toggle('hidden', !isRunning);
  }

  /* ==================== Targets & Plans ==================== */
  async function loadTargets() {
    try {
      const data = await api('/api/v1/targets');
      state.targets = Array.isArray(data && data.items) ? data.items : [];
      populateTargetSelect($('scan-target-select'), state.targets);
      populateTargetSelect($('sched-target-select'), state.targets);
      populateTargetSelect($('ai-cid-target-select'), state.targets);
    } catch {
      state.targets = [];
    }
  }

  function populateTargetSelect(sel, targets) {
    if (!sel) return;
    const prev = sel.value;
    const opts = ['<option value="">-- 手动填写下方目标 CID --</option>'];
    targets.forEach((t) => {
      const label = `${t.name || t.target_key} (CID: ${t.cid || '--'})`;
      opts.push(`<option value="${escapeHtml(t.target_key)}" data-cid="${escapeHtml(t.cid || '')}" data-depth="${escapeHtml(t.depth || 10)}">${escapeHtml(label)}</option>`);
    });
    sel.innerHTML = opts.join('');
    if (prev && targets.some((t) => t.target_key === prev)) sel.value = prev;
  }

  /* ==================== V1.5 Custom Targets Manager ==================== */
  async function openTargetsModal(callerCtx) {
    state.targetsModalCaller = callerCtx || '';
    $('target-new-name').value = '';
    $('target-new-cid').value = '';
    $('target-new-depth').value = '10';
    openModal('modal-targets');
    await loadTargets();
    renderTargetsManagerList();
  }

  function renderTargetsManagerList() {
    const wrap = $('targets-manager-list');
    if (!wrap) return;
    if (!state.targets || state.targets.length === 0) {
      wrap.innerHTML = renderEmptyState('暂无目录', '可在上方添加常用 115 目录 CID。');
      return;
    }
    wrap.innerHTML = state.targets.map((t) => {
      const canDel = Boolean(t.deletable) || (t.source === 'organizer_target') || String(t.target_key || '').startsWith('custom:');
      const delId = t.id || t.target_key;
      return `
        <div class="cat-rule-row">
          <div class="cat-rule-info">
            <div class="cat-rule-head">
              <strong>${escapeHtml(t.name || t.target_key)}</strong>
              <span class="badge ${canDel ? 'badge-ok' : 'badge-neutral'}">${canDel ? '自定义' : '内置'}</span>
              <span class="text-xs text-muted">深度 ${t.depth || 10}</span>
            </div>
            <div class="text-xs text-muted">CID: <code>${escapeHtml(t.cid || '--')}</code> · <code>${escapeHtml(t.target_key || '')}</code></div>
          </div>
          <div class="item-actions">
            ${canDel ? `<button type="button" class="btn btn-danger-outline btn-xs" data-target-del="${escapeHtml(delId)}">删除</button>` : '<span class="badge badge-neutral">内置</span>'}
          </div>
        </div>`;
    }).join('');
  }

  function selectCreatedTargetInCaller(item) {
    if (!item || !item.target_key) return;
    const caller = state.targetsModalCaller;
    if (caller === 'scan') {
      $('scan-target-select').value = item.target_key;
      $('scan-target-cid').value = item.cid || '';
      if (item.depth) $('scan-depth').value = item.depth;
      if (!$('scan-name').value.trim()) $('scan-name').value = `${item.name || item.cid}-整理扫描`;
    } else if (caller === 'sched') {
      $('sched-target-select').value = item.target_key;
      $('sched-target-cid').value = item.cid || '';
      if (item.depth) $('sched-depth').value = item.depth;
    } else if (caller === 'ai') {
      $('ai-cid-target-select').value = item.target_key;
      $('ai-cid-input').value = item.cid || '';
    }
  }

  async function createCustomTarget(e) {
    e.preventDefault();
    const name = $('target-new-name').value.trim();
    const cid = $('target-new-cid').value.trim();
    const depth = Math.min(10, Math.max(1, Number($('target-new-depth').value) || 10));
    if (!name || !cid) { showToast('名称与目录 CID 不能为空', 'warn'); return; }
    if (/[\\/]|(\.\.)/.test(name) || /[\\/]|(\.\.)/.test(cid)) {
      showToast('名称与 CID 禁止包含 / \\ 或 ..', 'error');
      return;
    }
    try {
      const resp = await api('/api/v1/targets', {
        method: 'POST',
        body: { name, cid, depth },
      });
      $('target-new-name').value = '';
      $('target-new-cid').value = '';
      $('target-new-depth').value = '10';
      await loadTargets();
      renderTargetsManagerList();
      if (resp && resp.item) selectCreatedTargetInCaller(resp.item);
      showToast(`已添加常用目录：${name}`, 'ok');
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  async function deleteCustomTarget(id) {
    if (!id) return;
    if (!window.confirm('确认删除该自定义常用目录？（仅移除快捷入口，不影响网盘文件）')) return;
    try {
      await api(`/api/v1/targets/${encodeURIComponent(id)}`, { method: 'DELETE' });
      await loadTargets();
      renderTargetsManagerList();
      showToast('已删除常用目录', 'ok');
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  async function loadPlans(preferPlanId) {
    try {
      const data = await api('/api/v1/plans?page=1&page_size=50');
      state.plans = Array.isArray(data && data.items) ? data.items : [];
      const select = $('plan-select');
      if (state.plans.length === 0) {
        select.innerHTML = '<option value="">暂无方案，请先新建扫描</option>';
        state.currentPlanId = '';
        state.currentPlan = null;
      } else {
        select.innerHTML = state.plans.map((p) => {
          const text = `${p.name || p.id} (${p.total_items}项 · ${STATUS_LABELS[p.status] || p.status})`;
          return `<option value="${escapeHtml(p.id)}">${escapeHtml(text)}</option>`;
        }).join('');
        const targetId = preferPlanId && state.plans.some((p) => p.id === preferPlanId)
          ? preferPlanId
          : (state.currentPlanId && state.plans.some((p) => p.id === state.currentPlanId)
            ? state.currentPlanId
            : state.plans[0].id);
        state.currentPlanId = targetId;
        select.value = targetId;
        state.currentPlan = state.plans.find((p) => p.id === targetId) || null;
      }

      syncCategorySelects();
      updatePlanControls();
      renderPlanBadges();
      renderOverviewSummary();
      if (state.activeTab === 'review') await loadReviewItems();
      else if (state.activeTab === 'overview' && state.overviewTab === 'detail') await loadOverviewItems();
    } catch (err) {
      showToast(`加载方案列表失败：${err.message}`, 'error');
    }
  }

  function applyPlanSummary(plan) {
    if (!plan) return;
    state.currentPlan = plan;
    const idx = state.plans.findIndex((p) => p.id === plan.id);
    if (idx >= 0) state.plans[idx] = plan;
    syncCategorySelects();
    updatePlanControls();
    renderPlanBadges();
    renderOverviewSummary();
  }

  function updatePlanControls() {
    const hasPlan = Boolean(state.currentPlanId);
    $('btn-recompute-plan').disabled = !hasPlan;
    $('btn-delete-plan').disabled = !hasPlan;
  }

  function renderPlanBadges() {
    const p = state.currentPlan;
    const pending = p ? Number(p.review_pending_count || 0) : 0;
    const navBadge = $('nav-review-badge');
    navBadge.textContent = String(pending);
    navBadge.classList.toggle('hidden', pending <= 0);
    const embedBadge = $('embed-review-badge');
    if (embedBadge) {
      embedBadge.textContent = String(pending);
      embedBadge.classList.toggle('hidden', pending <= 0);
    }

    const rc = (p && p.review_reason_counts) || {};
    const tabsWrap = $('review-reason-tabs');
    if (!tabsWrap) return;

    const reasonKeys = [];
    const seen = new Set();
    Object.keys(REVIEW_REASONS).forEach((k) => {
      if (!k || seen.has(k)) return;
      if (Number(rc[k] || 0) > 0) {
        seen.add(k);
        reasonKeys.push(k);
      }
    });
    Object.keys(rc).forEach((k) => {
      if (!k || seen.has(k)) return;
      if (Number(rc[k] || 0) > 0) {
        seen.add(k);
        reasonKeys.push(k);
      }
    });

    let resetToAll = false;
    if (state.review.reason && !seen.has(state.review.reason)) {
      state.review.reason = '';
      state.review.page = 1;
      resetToAll = true;
    }

    const tabsHtml = [
      `<button type="button" class="reason-tab ${state.review.reason === '' ? 'active' : ''}" data-reason="" role="tab" aria-selected="${state.review.reason === ''}"><span>全部待确认</span><span class="tab-count" id="rc-all">${pending}</span></button>`,
    ];
    reasonKeys.forEach((k) => {
      const active = state.review.reason === k;
      const label = REVIEW_REASONS[k] || k;
      tabsHtml.push(
        `<button type="button" class="reason-tab ${active ? 'active' : ''}" data-reason="${escapeHtml(k)}" role="tab" aria-selected="${active}"><span>${escapeHtml(label)}</span><span class="tab-count">${Number(rc[k] || 0)}</span></button>`
      );
    });
    tabsWrap.innerHTML = tabsHtml.join('');

    if (resetToAll && state.activeTab === 'review') {
      loadReviewItems();
    }
  }

  /* ==================== View 1: Review Workbench ==================== */
  async function loadReviewItems() {
    const listEl = $('review-list');
    if (!state.currentPlanId) {
      listEl.innerHTML = renderEmptyState('尚未选择整理方案', '点击右上角「新建扫描」选择网盘目录开始生成方案。');
      $('review-total-hint').textContent = '共 0 条';
      $('review-pagination').innerHTML = '';
      return;
    }

    const r = state.review;
    const qs = new URLSearchParams();
    qs.set('review_only', 'true');
    if (r.reason) qs.set('review_reason', r.reason);
    if (r.decision) qs.set('decision_status', r.decision);
    if (r.arkLocked) qs.set('ark_locked', r.arkLocked);
    if (r.q.trim()) qs.set('q', r.q.trim());
    qs.set('page', String(r.page));
    qs.set('page_size', String(r.pageSize));

    try {
      const data = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/items?${qs.toString()}`);
      r.items = Array.isArray(data && data.items) ? data.items : [];
      r.total = Number((data && data.total) || 0);
      $('review-total-hint').textContent = `共 ${r.total} 条待确认记录`;
      renderItemList(listEl, r.items, r.selectedIds, 'review');
      renderPagination($('review-pagination'), r.page, r.pageSize, r.total, (nextPage) => {
        r.page = nextPage;
        loadReviewItems();
      });
      syncBatchBar('review');
    } catch (err) {
      listEl.innerHTML = renderEmptyState('加载待确认条目失败', err.message);
    }
  }

  /* ==================== View 2: Overview (V1.4 Minimalist + Output Info) ==================== */
  function renderOverviewSummary() {
    const p = state.currentPlan;
    if (p) {
      $('ov-plan-title').textContent = p.name || p.id;
      const outLabel = (p.output_root_cid && p.output_root_cid !== p.root_cid)
        ? `输出库 ${p.output_root_cid}`
        : '原地整理';
      const recentLabel = p.recent_days > 0 ? ` · 近 ${p.recent_days} 天` : '';
      $('ov-plan-meta').textContent = `${p.snapshot_file_count || 0} 文件 · ${p.total_items || 0} 变更 · ${outLabel}${recentLabel}`;
    } else {
      $('ov-plan-title').textContent = '未选择方案';
      $('ov-plan-meta').textContent = '';
    }
    renderOutputIndexBadges();

    $('kpi-pending').textContent = p ? String(p.review_pending_count || 0) : '0';
    $('kpi-move').textContent = p ? String(p.ready_move_count || 0) : '0';
    $('kpi-trash').textContent = p ? String(p.ready_trash_count || 0) : '0';
    $('kpi-locked-skip').textContent = p ? String(p.ark_locked_count || 0) : '0';
    $('overview-total-hint').textContent = String(p ? (p.total_items || 0) : 0);

    const catGrid = $('overview-cat-grid');
    const counts = (p && p.category_counts) || {};
    const cats = getDynamicCategories();
    if (cats.length === 0) {
      catGrid.innerHTML = '<div class="text-muted text-sm">暂无分类</div>';
    } else {
      catGrid.innerHTML = cats.map((c) => {
        const active = state.overview.category === c.name ? 'active' : '';
        const isDanger = c.default_action === 'trash' || c.default_action === 'delete' || c.mode === 'junk' || c.mode === 'quarantine';
        const isWarn = c.mode === 'fallback';
        const cls = isDanger ? 'cat-danger' : (isWarn ? 'cat-warn' : '');
        return `
          <button type="button" class="cat-chip ${cls} ${active}" data-ov-cat="${escapeHtml(c.name)}">
            <span class="cat-chip-name" title="${escapeHtml(c.name)}">${escapeHtml(c.name)}</span>
            <span class="cat-chip-num">${Number(counts[c.name] || 0)}</span>
          </button>`;
      }).join('');
    }

    const dryBadge = $('dry-run-badge');
    const btnDry = $('btn-exec-dryrun');
    const btnReal = $('btn-exec-real');

    if (!p) {
      dryBadge.textContent = '未选择';
      dryBadge.className = 'badge badge-neutral';
      btnDry.disabled = true;
      btnReal.disabled = true;
      return;
    }

    const busy = Boolean(state.activeRunId) || p.status === 'scanning' || p.status === 'executing';
    const circuitOpen = Boolean(state.status && state.status.ark_circuit_open);
    btnDry.disabled = busy || circuitOpen;

    if (p.dry_run_passed) {
      dryBadge.textContent = '预演通过';
      dryBadge.className = 'badge badge-ok';
      btnReal.disabled = busy || circuitOpen;
    } else {
      dryBadge.textContent = '待预演';
      dryBadge.className = 'badge badge-warn';
      btnReal.disabled = true;
    }
  }

  async function loadOverviewItems() {
    const listEl = $('overview-items-list');
    if (!state.currentPlanId) {
      listEl.innerHTML = renderEmptyState('尚未选择整理方案', '请先新建扫描或从顶栏选择已有方案。');
      $('overview-pagination').innerHTML = '';
      return;
    }

    const o = state.overview;
    const qs = new URLSearchParams();
    if (o.category) qs.set('category', o.category);
    if (o.actionType) qs.set('action_type', o.actionType);
    if (o.decision) qs.set('decision_status', o.decision);
    if (o.q.trim()) qs.set('q', o.q.trim());
    qs.set('page', String(o.page));
    qs.set('page_size', String(o.pageSize));

    try {
      const data = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/items?${qs.toString()}`);
      o.items = Array.isArray(data && data.items) ? data.items : [];
      o.total = Number((data && data.total) || 0);
      $('overview-total-hint').textContent = String(o.total);
      renderItemList(listEl, o.items, o.selectedIds, 'overview');
      renderPagination($('overview-pagination'), o.page, o.pageSize, o.total, (nextPage) => {
        o.page = nextPage;
        loadOverviewItems();
      });
      syncBatchBar('overview');
    } catch (err) {
      listEl.innerHTML = renderEmptyState('加载方案条目失败', err.message);
    }
  }

  /* ==================== Shared Item Card Renderer ==================== */
  function renderItemList(container, items, selectedSet, ctxName) {
    if (!items || items.length === 0) {
      container.innerHTML = renderEmptyState('当前筛选条件下无条目', '可切换筛选条件或点击刷新。');
      return;
    }

    container.innerHTML = items.map((item) => {
      const locked = Boolean(item.ark_locked);
      const isTrash = item.action_type === 'trash';
      const checked = !locked && selectedSet.has(item.id) ? 'checked' : '';
      const cardCls = [
        'item-card',
        locked ? 'is-locked' : '',
        isTrash ? 'is-trash' : '',
        item.decision_status === 'approved' ? 'is-approved' : '',
      ].filter(Boolean).join(' ');

      const typeIcon = item.is_dir
        ? '<svg class="icon-sm" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>'
        : '<svg class="icon-sm" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/></svg>';

      const actionBadgeCls = isTrash ? 'badge-danger' : (item.action_type === 'delete' || item.action_type === 'cleanup' ? 'badge-warn' : 'badge-info');
      const decisionBadgeCls = item.decision_status === 'approved' || item.decision_status === 'executed'
        ? 'badge-ok'
        : (item.decision_status === 'pending_review' ? 'badge-warn' : (item.decision_status === 'failed' ? 'badge-danger' : 'badge-neutral'));

      const dstDisplay = isTrash
        ? '<span class="path-tag trash">直删回收站</span><span class="path-text text-danger">调用 p115.BatchDelete 直入 115 回收站（不可自动回滚）</span>'
        : `<span class="path-tag dst">目标路径</span><span class="path-text">${escapeHtml(item.dst_path || item.suggested_dst_path || '--')}</span>`;

      const lockedBadge = locked
        ? '<span class="badge badge-warn" title="命中 Ark 活跃流水线保护，禁止修改或提交执行">Ark 活跃锁定</span>'
        : '';

      const reasonBadge = item.review_reason
        ? `<span class="badge badge-neutral">${escapeHtml(REVIEW_REASONS[item.review_reason] || item.review_reason)}</span>`
        : '';

      const disAttr = locked ? 'disabled' : '';

      // AI suggestion box (if present)
      let aiBoxHtml = '';
      if (item.ai_suggestion) {
        const s = item.ai_suggestion;
        const confPct = Math.round(Number(s.confidence || 0) * 100);
        aiBoxHtml = `
          <div class="ai-suggest-box">
            <div class="ai-suggest-body">
              <div class="ai-suggest-head">
                <span class="badge badge-info">AI 建议 · ${confPct}%</span>
                <span class="badge badge-neutral">${escapeHtml(s.model || 'AI')}</span>
                <span>分类：<strong>${escapeHtml(s.category || '--')}</strong>${s.sub_bucket ? ` / <code>${escapeHtml(s.sub_bucket)}</code>` : ''}</span>
              </div>
              <div>建议名：<code>${escapeHtml(s.suggested_name || '--')}</code></div>
              ${s.reason ? `<div class="text-xs text-muted">理由：${escapeHtml(s.reason)}</div>` : ''}
            </div>
            <button type="button" class="btn btn-primary btn-xs" data-ai-adopt="${escapeHtml(item.id)}" data-ctx="${ctxName}" ${disAttr}>采纳建议</button>
          </div>`;
      }

      return `
        <article class="${cardCls}" data-item-id="${escapeHtml(item.id)}" data-ctx="${ctxName}">
          <div class="item-top">
            <div class="item-head-left">
              <input type="checkbox" class="item-checkbox" data-check-item="${escapeHtml(item.id)}" data-ctx="${ctxName}" ${checked} ${disAttr} aria-label="选择条目" />
              ${typeIcon}
              <span class="badge ${actionBadgeCls}">${escapeHtml(ACTION_LABELS[item.action_type] || item.action_type)} · P${item.exec_phase}</span>
              <span class="badge badge-neutral">${escapeHtml(item.category || '--')}</span>
              <span class="badge ${decisionBadgeCls}">${escapeHtml(DECISION_LABELS[item.decision_status] || item.decision_status)}</span>
              ${reasonBadge}
              ${lockedBadge}
            </div>
            <div class="item-meta">
              <span>${formatBytes(item.size_bytes)}</span>
              ${item.is_dir ? `<span>子项 ${item.child_count || 0}</span>` : ''}
              <span>置信度: ${escapeHtml(item.confidence || '--')}</span>
              <span>${item.rollbackable ? '可回滚' : '不可回滚'}</span>
            </div>
          </div>

          <div class="path-diff">
            <div class="path-row">
              <span class="path-tag src">原路径</span>
              <span class="path-text">${escapeHtml(item.src_path)}</span>
            </div>
            <div class="path-row">
              ${dstDisplay}
            </div>
          </div>

          ${aiBoxHtml}

          <div class="item-footer">
            <div class="item-reason">
              <span>规则：${escapeHtml(item.rule_reason || '默认规则')}</span>
              ${item.group_key ? `<span>分组：<code>${escapeHtml(item.group_key)}</code></span>` : ''}
            </div>
            <div class="item-actions">
              <button type="button" class="btn btn-secondary btn-xs" data-item-edit="${escapeHtml(item.id)}" data-ctx="${ctxName}" ${disAttr}>编辑 / 改名</button>
              <button type="button" class="btn btn-primary btn-xs" data-quick-decision="approve" data-item-id="${escapeHtml(item.id)}" ${disAttr}>确认</button>
              <button type="button" class="btn btn-ghost btn-xs" data-quick-decision="move_delete" data-item-id="${escapeHtml(item.id)}" ${disAttr}>待删除</button>
              <button type="button" class="btn btn-danger-outline btn-xs" data-quick-decision="trash" data-item-id="${escapeHtml(item.id)}" ${disAttr}>直删回收站</button>
              <button type="button" class="btn btn-ghost btn-xs" data-quick-decision="skip" data-item-id="${escapeHtml(item.id)}" ${disAttr}>跳过</button>
            </div>
          </div>
        </article>`;
    }).join('');
  }

  function renderEmptyState(title, subtitle) {
    return `
      <div class="empty-state">
        <strong>${escapeHtml(title)}</strong>
        <span class="text-sm">${escapeHtml(subtitle || '')}</span>
      </div>`;
  }

  function renderPagination(container, page, pageSize, total, onPageChange) {
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    if (total <= 0) { container.innerHTML = ''; return; }
    container.innerHTML = `
      <span class="text-muted text-sm">第 ${page} / ${totalPages} 页 · 共 ${total} 条</span>
      <div class="pagination-btns">
        <button type="button" class="btn btn-secondary btn-xs" data-pg="prev" ${page <= 1 ? 'disabled' : ''}>上一页</button>
        <button type="button" class="btn btn-secondary btn-xs" data-pg="next" ${page >= totalPages ? 'disabled' : ''}>下一页</button>
      </div>`;
    container.querySelector('[data-pg="prev"]').addEventListener('click', () => { if (page > 1) onPageChange(page - 1); });
    container.querySelector('[data-pg="next"]').addEventListener('click', () => { if (page < totalPages) onPageChange(page + 1); });
  }

  function syncBatchBar(ctxName) {
    const bucket = ctxName === 'review' ? state.review : state.overview;
    const count = bucket.selectedIds.size;
    const bar = $(ctxName === 'review' ? 'review-batch-bar' : 'overview-batch-bar');
    const countEl = $(ctxName === 'review' ? 'review-selected-count' : 'overview-selected-count');
    const checkPage = $(ctxName === 'review' ? 'review-check-page' : 'overview-check-page');

    countEl.textContent = String(count);
    bar.classList.toggle('hidden', count === 0);

    const unlocked = bucket.items.filter((it) => !it.ark_locked);
    checkPage.checked = unlocked.length > 0 && unlocked.every((it) => bucket.selectedIds.has(it.id));
    if (ctxName === 'review') $('review-select-all').checked = checkPage.checked;
  }

  /* ==================== Item Decision, AI Suggest & Adopt ==================== */
  async function submitQuickDecision(itemId, decision) {
    if (!state.currentPlanId) return;
    try {
      const resp = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/items/${encodeURIComponent(itemId)}`, {
        method: 'PATCH',
        body: { decision },
      });
      if (resp && resp.plan) applyPlanSummary(resp.plan);
      showToast(`已更新决策：${decision}`, 'ok');
      if (state.activeTab === 'review') await loadReviewItems();
      else await loadOverviewItems();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  async function adoptAISuggestion(itemId, ctxName) {
    if (!state.currentPlanId) return;
    const bucket = ctxName === 'review' ? state.review : state.overview;
    const item = bucket.items.find((it) => it.id === itemId);
    if (!item || !item.ai_suggestion || item.ark_locked) return;

    const s = item.ai_suggestion;
    const sub = String(s.sub_bucket || '').trim();
    const isDateBucket = /^\d{4}(-\d{2})?$/.test(sub);
    const body = {
      decision: 'approve',
      category: s.category || '',
      year_month: isDateBucket ? sub : '',
      author_or_sub: isDateBucket ? '' : sub,
      custom_name: s.suggested_name || '',
    };

    try {
      const resp = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/items/${encodeURIComponent(itemId)}`, {
        method: 'PATCH',
        body,
      });
      if (resp && resp.plan) applyPlanSummary(resp.plan);
      showToast('已采纳 AI 建议并确认（预演状态已重置）', 'ok');
      if (ctxName === 'review') await loadReviewItems();
      else await loadOverviewItems();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  function openItemEditModal(itemId, ctxName) {
    const bucket = ctxName === 'review' ? state.review : state.overview;
    const item = bucket.items.find((it) => it.id === itemId);
    if (!item || item.ark_locked) return;

    syncCategorySelects();
    $('edit-item-id').value = item.id;
    $('edit-src-path').textContent = item.src_path || '--';
    $('edit-suggested-path').textContent = item.suggested_dst_path || item.dst_path || '--';
    $('edit-decision').value = item.action_type === 'trash' ? 'trash' : (item.decision_status === 'skipped' ? 'skip' : 'approve');
    $('edit-category').value = item.category || '';
    $('edit-year-month').value = '';
    $('edit-author').value = '';
    const baseName = (item.src_path || '').split('/').pop() || '';
    $('edit-custom-name').value = baseName;
    $('edit-custom-dst').value = '';
    $('edit-cleaned-preview').textContent = '正在获取清洗预览...';

    openModal('modal-item-edit');
    triggerPreviewName();
  }

  function triggerPreviewName() {
    if (!state.currentPlanId) return;
    if (state.previewTimer) window.clearTimeout(state.previewTimer);
    state.previewTimer = window.setTimeout(async () => {
      const rawName = $('edit-custom-name').value.trim();
      const yearMonth = $('edit-year-month').value.trim();
      const previewEl = $('edit-cleaned-preview');
      if (!rawName) { previewEl.textContent = '输入名称后自动预览...'; return; }
      try {
        const res = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/preview-name`, {
          method: 'POST',
          body: { raw_name: rawName, year_month: yearMonth },
        });
        previewEl.textContent = (res && res.cleaned_name) || rawName;
      } catch (err) {
        previewEl.textContent = `预览失败：${err.message}`;
      }
    }, 240);
  }

  async function submitBatchDecision(ctxName, decision) {
    const bucket = ctxName === 'review' ? state.review : state.overview;
    const ids = Array.from(bucket.selectedIds);
    if (!state.currentPlanId || ids.length === 0) return;

    const payload = { item_ids: ids, decision };
    if (ctxName === 'review') {
      const cat = $('batch-category').value;
      const ym = $('batch-year-month').value.trim();
      const author = $('batch-author').value.trim();
      if (ym && !/^\d{4}(-\d{2})?$/.test(ym)) {
        showToast('年月格式应为 YYYY 或 YYYY-MM（例如 2026-10）', 'warn');
        return;
      }
      if (cat) payload.category = cat;
      if (ym) payload.year_month = ym;
      if (author) payload.author_or_sub = author;
    }

    try {
      const resp = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/items/batch`, {
        method: 'POST',
        body: payload,
      });
      bucket.selectedIds.clear();
      if (resp && resp.plan) applyPlanSummary(resp.plan);
      showToast(`批量更新成功，共影响 ${resp.updated || ids.length} 条`, 'ok');
      if (ctxName === 'review') await loadReviewItems();
      else await loadOverviewItems();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  /* ==================== Two-Step Safe Execution ==================== */
  function buildExecutePayload(dryRun, confirmTrash) {
    const scope = $('exec-scope').value;
    const batchSize = Math.min(1500, Math.max(100, Number($('exec-batch-size').value) || 1500));
    const batchInterval = Math.min(120, Math.max(5, Number($('exec-batch-interval').value) || 30));
    const payload = {
      dry_run: dryRun,
      scope,
      confirm_trash: Boolean(confirmTrash),
      refresh_ark_snapshot: $('exec-refresh-ark').checked,
      sync_junk_sha1: $('exec-sync-sha1').checked,
      batch_size: batchSize,
      batch_interval_sec: batchInterval,
    };
    if (scope === 'selected') payload.item_ids = Array.from(state.overview.selectedIds);
    return payload;
  }

  async function runDryRun() {
    if (!state.currentPlanId) return;
    const payload = buildExecutePayload(true, false);
    if (payload.scope === 'selected' && (!payload.item_ids || payload.item_ids.length === 0)) {
      showToast('已选范围为「仅下方已勾选项」，请先展开全量预览并勾选条目', 'warn');
      return;
    }
    try {
      const resp = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/execute`, {
        method: 'POST',
        body: payload,
      });
      showToast('已启动安全预演 (Dry Run)', 'ok');
      if (resp && resp.run_id) startRunPolling(resp.run_id);
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  function openRealExecConfirm() {
    const p = state.currentPlan;
    if (!p || !p.dry_run_passed) {
      showToast('请先完成安全预演 (Dry Run)', 'warn');
      return;
    }
    const scope = $('exec-scope').value;
    let moveCount = Number(p.ready_move_count || 0);
    let trashCount = Number(p.ready_trash_count || 0);

    if (scope === 'selected') {
      const ids = state.overview.selectedIds;
      if (ids.size === 0) {
        showToast('已选范围为「仅下方已勾选项」，请先勾选条目', 'warn');
        return;
      }
      moveCount = 0;
      trashCount = 0;
      state.overview.items.forEach((it) => {
        if (!ids.has(it.id)) return;
        if (it.action_type === 'trash') trashCount += 1;
        else moveCount += 1;
      });
    }

    $('confirm-move-count').textContent = String(moveCount);
    $('confirm-trash-count').textContent = String(trashCount);
    $('confirm-trash-inline').textContent = String(trashCount);

    const gate = $('confirm-trash-gate');
    const chk = $('confirm-trash-checkbox');
    const submitBtn = $('btn-confirm-exec-submit');
    chk.checked = false;

    if (trashCount > 0) {
      gate.classList.remove('hidden');
      submitBtn.disabled = true;
    } else {
      gate.classList.add('hidden');
      submitBtn.disabled = false;
    }
    openModal('modal-exec-confirm');
  }

  async function submitRealExec() {
    if (!state.currentPlanId) return;
    const trashCount = Number($('confirm-trash-count').textContent || 0);
    const confirmTrash = trashCount > 0 ? $('confirm-trash-checkbox').checked : false;
    if (trashCount > 0 && !confirmTrash) {
      showToast('请先勾选回收站直删二次确认框', 'warn');
      return;
    }
    const payload = buildExecutePayload(false, confirmTrash);
    try {
      const resp = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/execute`, {
        method: 'POST',
        body: payload,
      });
      closeModal('modal-exec-confirm');
      showToast('已提交正式执行，正在监控四段式进度', 'ok');
      if (resp && resp.run_id) startRunPolling(resp.run_id);
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  /* ==================== View 3: Runs, Rollback & Audit ==================== */
  async function loadRuns() {
    const listEl = $('runs-list');
    const qs = new URLSearchParams();
    if (state.runs.onlyCurrentPlan && state.currentPlanId) qs.set('plan_id', state.currentPlanId);
    qs.set('page', String(state.runs.page));
    qs.set('page_size', String(state.runs.pageSize));

    try {
      const data = await api(`/api/v1/runs?${qs.toString()}`);
      state.runs.items = Array.isArray(data && data.items) ? data.items : [];
      state.runs.total = Number((data && data.total) || 0);
      renderRunsList(listEl, state.runs.items);
      renderPagination($('runs-pagination'), state.runs.page, state.runs.pageSize, state.runs.total, (nextPage) => {
        state.runs.page = nextPage;
        loadRuns();
      });
    } catch (err) {
      listEl.innerHTML = renderEmptyState('加载执行历史失败', err.message);
    }
  }

  function renderRunsList(container, runs) {
    if (!runs || runs.length === 0) {
      container.innerHTML = renderEmptyState('暂无执行记录', '触发扫描、预演或正式执行后将显示在此处。');
      return;
    }
    container.innerHTML = runs.map((r) => {
      const sum = r.summary || {};
      const stCls = r.status === 'done' ? 'badge-ok' : (r.status === 'failed' ? 'badge-danger' : (r.status === 'running' ? 'badge-info' : 'badge-warn'));
      const canRollback = r.mode === 'exec' && Number(sum.rollbackable_entries || 0) > 0;
      const hasTrash = Number(sum.trashed || 0) > 0 || r.mode === 'exec';
      return `
        <div class="run-card">
          <div class="run-card-top">
            <div class="item-head-left">
              <span class="badge ${stCls}">${escapeHtml(STATUS_LABELS[r.status] || r.status)}</span>
              <span class="badge badge-neutral">${escapeHtml(MODE_LABELS[r.mode] || r.mode)}</span>
              <strong><code>${escapeHtml(r.run_id)}</code></strong>
              <span class="text-muted text-xs">${escapeHtml(r.stage_label || '')}</span>
            </div>
            <div class="text-muted text-xs">
              开始：${formatTime(r.started_at)} ${r.finished_at ? `· 结束：${formatTime(r.finished_at)}` : ''}
            </div>
          </div>
          <div class="run-card-bottom">
            <div class="run-summary-chips">
              <span>移动: <strong>${sum.moved || 0}</strong></span>
              <span>改名: <strong>${sum.renamed || 0}</strong></span>
              <span class="text-danger">直删回收站: <strong>${sum.trashed || 0}</strong></span>
              <span>跳过: <strong>${sum.skipped || 0}</strong></span>
              <span>失败: <strong>${sum.failed || 0}</strong></span>
              <span>可回滚: <strong>${sum.rollbackable_entries || 0}</strong></span>
              <span>黑名单回写: <strong>${sum.sha1_synced || 0}</strong></span>
              <span>Ark快照刷新: <strong>${sum.ark_snapshot_refreshed ? '已触发' : '否'}</strong></span>
            </div>
            <div class="item-actions">
              <button type="button" class="btn btn-secondary btn-xs" data-run-detail="${escapeHtml(r.run_id)}">日志详情</button>
              ${hasTrash ? `<button type="button" class="btn btn-ghost btn-xs" data-run-audit="${escapeHtml(r.run_id)}">回收站审计</button>` : ''}
              ${canRollback ? `<button type="button" class="btn btn-danger-outline btn-xs" data-run-rollback="${escapeHtml(r.run_id)}">回滚移动/改名</button>` : ''}
            </div>
          </div>
        </div>`;
    }).join('');
  }

  async function openRunDetail(runId) {
    try {
      const r = await api(`/api/v1/runs/${encodeURIComponent(runId)}`);
      const sum = r.summary || {};
      $('run-detail-meta').innerHTML = `
        <div><span class="text-muted">Run ID:</span> <code>${escapeHtml(r.run_id)}</code></div>
        <div><span class="text-muted">模式:</span> ${escapeHtml(MODE_LABELS[r.mode] || r.mode)}</div>
        <div><span class="text-muted">状态:</span> ${escapeHtml(STATUS_LABELS[r.status] || r.status)}</div>
        <div><span class="text-muted">阶段 / 批次:</span> P${r.phase} · ${r.batch_cur}/${r.batch_total}</div>
        <div><span class="text-muted">进度:</span> ${r.progress_cur}/${r.progress_total}</div>
        <div><span class="text-muted">统计:</span> 移${sum.moved || 0} / 改${sum.renamed || 0} / 删${sum.trashed || 0} / 败${sum.failed || 0}</div>`;
      $('run-detail-logs').textContent = (r.logs && r.logs.length > 0) ? r.logs.join('\n') : '暂无日志输出';
      const errWrap = $('run-detail-errors-wrap');
      if (r.errors && r.errors.length > 0) {
        $('run-detail-errors').textContent = r.errors.join('\n');
        errWrap.classList.remove('hidden');
      } else {
        errWrap.classList.add('hidden');
      }
      openModal('modal-run-detail');
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  async function triggerRollback(runId) {
    const ok = window.confirm(`确认对批次 ${runId} 执行安全回滚？\n\n注意：仅回滚可回滚的移动与改名记录（run_undo_batches），绝不触碰已进入 115 回收站的条目。`);
    if (!ok) return;
    try {
      const resp = await api(`/api/v1/runs/${encodeURIComponent(runId)}/rollback`, { method: 'POST' });
      showToast('已启动安全回滚任务', 'ok');
      if (resp && resp.run_id) startRunPolling(resp.run_id);
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  async function openTrashAudit(runId) {
    state.auditRunId = runId;
    $('audit-subtitle').textContent = `Run ID: ${runId} · 来源：run_trash_audit（不可自动回滚）`;
    const listEl = $('trash-audit-list');
    listEl.innerHTML = '<div class="text-muted">正在加载审计记录...</div>';
    openModal('modal-trash-audit');

    try {
      const data = await api(`/api/v1/runs/${encodeURIComponent(runId)}/trash-audit?format=json`);
      const items = Array.isArray(data && data.items) ? data.items : [];
      if (items.length === 0) {
        listEl.innerHTML = renderEmptyState('该批次无回收站直删记录', '本次执行未产生 trash 审计条目。');
        return;
      }
      listEl.innerHTML = items.map((e) => `
        <div class="audit-row">
          <div class="run-card-top">
            <strong>${escapeHtml(e.name || e.fid)}</strong>
            <div class="item-meta">
              <span>${formatBytes(e.size_bytes)}</span>
              <span>${e.sha1_synced ? 'SHA1 已回写黑名单' : '未回写黑名单'}</span>
              <span>${formatTime(e.deleted_at)}</span>
            </div>
          </div>
          <div class="path-code text-muted">${escapeHtml(e.src_path)}</div>
          <div class="text-xs text-muted">FID: <code>${escapeHtml(e.fid)}</code> · CID: <code>${escapeHtml(e.src_cid)}</code> · 原因：${escapeHtml(e.reason || '--')}</div>
        </div>`).join('');
    } catch (err) {
      listEl.innerHTML = renderEmptyState('加载审计明细失败', err.message);
    }
  }

  async function exportTrashAuditCsv(overrideRunId) {
    const targetRunId = overrideRunId || state.auditRunId;
    if (!targetRunId) return;
    try {
      const resp = await api(`/api/v1/runs/${encodeURIComponent(targetRunId)}/trash-audit?format=csv`, { rawResponse: true });
      const blob = await resp.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `trash-audit-${targetRunId}.csv`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      showToast('CSV 审计表已开始下载', 'ok');
    } catch (err) {
      showToast(`导出 CSV 失败：${err.message}`, 'error');
    }
  }

  async function populateAuditRunSelect(preferRunId) {
    const sel = $('audit-run-select');
    const listEl = $('audit-pane-list');
    const exportBtn = $('btn-audit-pane-export');
    let runs = Array.isArray(state.runs.items) ? state.runs.items : [];
    if (runs.length === 0) {
      try {
        const data = await api('/api/v1/runs?page=1&page_size=50');
        runs = Array.isArray(data && data.items) ? data.items : [];
      } catch {
        runs = [];
      }
    }
    const execRuns = runs.filter((r) => r.mode === 'exec' || Number((r.summary && r.summary.trashed) || 0) > 0);
    const list = execRuns.length > 0 ? execRuns : runs;
    if (list.length === 0) {
      sel.innerHTML = '<option value="">暂无可审计批次</option>';
      state.auditPaneRunId = '';
      exportBtn.disabled = true;
      listEl.innerHTML = renderEmptyState('暂无回收站审计记录', '执行正式归档后，可在此查看回收站直删明细并导出 CSV。');
      return;
    }
    sel.innerHTML = list.map((r) => {
      const sum = r.summary || {};
      const label = `${r.run_id} (${MODE_LABELS[r.mode] || r.mode} · 直删 ${sum.trashed || 0})`;
      return `<option value="${escapeHtml(r.run_id)}">${escapeHtml(label)}</option>`;
    }).join('');
    const chosen = (preferRunId && list.some((r) => r.run_id === preferRunId))
      ? preferRunId
      : (state.auditPaneRunId && list.some((r) => r.run_id === state.auditPaneRunId) ? state.auditPaneRunId : list[0].run_id);
    sel.value = chosen;
    state.auditPaneRunId = chosen;
    exportBtn.disabled = !chosen;
    await loadInlineTrashAudit(chosen);
  }

  async function loadInlineTrashAudit(runId) {
    const listEl = $('audit-pane-list');
    const exportBtn = $('btn-audit-pane-export');
    state.auditPaneRunId = runId || '';
    exportBtn.disabled = !runId;
    if (!runId) {
      listEl.innerHTML = renderEmptyState('请选择执行批次', '从右上角下拉框选择需要审计的批次。');
      return;
    }
    listEl.innerHTML = '<div class="text-muted text-sm">正在加载审计记录...</div>';
    try {
      const data = await api(`/api/v1/runs/${encodeURIComponent(runId)}/trash-audit?format=json`);
      const items = Array.isArray(data && data.items) ? data.items : [];
      if (items.length === 0) {
        listEl.innerHTML = renderEmptyState('该批次无回收站直删记录', '本次执行未产生 trash 审计条目。');
        return;
      }
      listEl.innerHTML = items.map((e) => `
        <div class="audit-row">
          <div class="run-card-top">
            <strong>${escapeHtml(e.name || e.fid)}</strong>
            <div class="item-meta">
              <span>${formatBytes(e.size_bytes)}</span>
              <span>${e.sha1_synced ? 'SHA1 已回写黑名单' : '未回写黑名单'}</span>
              <span>${formatTime(e.deleted_at)}</span>
            </div>
          </div>
          <div class="path-code text-muted">${escapeHtml(e.src_path)}</div>
          <div class="text-xs text-muted">FID: <code>${escapeHtml(e.fid)}</code> · CID: <code>${escapeHtml(e.src_cid)}</code> · 原因：${escapeHtml(e.reason || '--')}</div>
        </div>`).join('');
    } catch (err) {
      listEl.innerHTML = renderEmptyState('加载审计明细失败', err.message);
    }
  }

  /* ==================== View 4: Schedules ==================== */
  async function loadSchedules() {
    const grid = $('schedules-list');
    try {
      const data = await api('/api/v1/schedules');
      state.schedules = Array.isArray(data && data.items) ? data.items : [];
      if (state.schedules.length === 0) {
        grid.innerHTML = renderEmptyState('暂无定时归档任务', '点击右上角「新建定时任务」配置每日自动安全归档（默认关闭，需手动启用）。');
        return;
      }
      grid.innerHTML = state.schedules.map((s) => `
        <article class="schedule-card">
          <div class="schedule-card-top">
            <div>
              <strong>${escapeHtml(s.name)}</strong>
              <div class="text-xs text-muted">CID: <code>${escapeHtml(s.target_cid)}</code> · 深度 ${s.depth}</div>
            </div>
            <span class="badge ${s.enabled ? 'badge-ok' : 'badge-neutral'}">${s.enabled ? '已启用' : '已关闭'}</span>
          </div>
          <div class="schedule-meta">
            <div>Cron：<strong><code>${escapeHtml(s.cron_expr)}</code></strong></div>
            <div>策略：<strong>${escapeHtml(s.policy === 'auto_safe_only' ? '自动安全项' : '仅生成方案')}</strong></div>
            <div>熔断上限：<strong>${s.max_auto_items} 条</strong></div>
            <div>输出去向：<strong>${escapeHtml(s.output_root_cid || '默认/原地')}${s.recent_days > 0 ? ` · 近${s.recent_days}天` : ''}</strong></div>
            <div>下次触发：<strong>${formatTime(s.next_run_at)}</strong></div>
            <div>上次运行：<strong>${formatTime(s.last_run_at)}</strong></div>
          </div>
          ${s.last_summary ? `<div class="text-xs text-muted">最近摘要：${escapeHtml(s.last_summary)} (${escapeHtml(s.last_status || '--')})</div>` : ''}
          <div class="item-actions">
            <button type="button" class="btn btn-secondary btn-xs" data-sched-toggle="${escapeHtml(s.id)}">${s.enabled ? '停用' : '启用'}</button>
            <button type="button" class="btn btn-primary btn-xs" data-sched-trigger="${escapeHtml(s.id)}">立即试跑</button>
            <button type="button" class="btn btn-ghost btn-xs" data-sched-edit="${escapeHtml(s.id)}">编辑</button>
            ${s.last_plan_id ? `<button type="button" class="btn btn-ghost btn-xs" data-sched-plan="${escapeHtml(s.last_plan_id)}">查看最近方案</button>` : ''}
            <button type="button" class="btn btn-danger-outline btn-xs" data-sched-del="${escapeHtml(s.id)}">删除</button>
          </div>
        </article>`).join('');
    } catch (err) {
      grid.innerHTML = renderEmptyState('加载定时任务失败', err.message);
    }
  }

  function openScheduleModal(sched) {
    $('modal-sched-title').textContent = sched ? '编辑定时归档任务' : '新建定时归档任务';
    $('sched-id').value = sched ? (sched.id || '') : '';
    $('sched-name').value = sched ? (sched.name || '') : '';
    $('sched-target-select').value = sched ? (sched.target_key || '') : '';
    $('sched-target-cid').value = sched ? (sched.target_cid || '') : '';
    $('sched-output-cid').value = sched ? (sched.output_root_cid || '') : '';
    $('sched-recent-days').value = sched ? (sched.recent_days ?? 0) : 0;
    $('sched-depth').value = sched ? (sched.depth || 10) : 10;
    $('sched-cron').value = sched ? (sched.cron_expr || '30 3 * * *') : '30 3 * * *';
    $('sched-policy').value = sched ? (sched.policy || 'auto_safe_only') : 'auto_safe_only';
    $('sched-max-items').value = sched ? (sched.max_auto_items || 2000) : 2000;
    $('sched-enabled').checked = Boolean(sched && sched.enabled);
    $('sched-pause-ark').checked = Boolean(sched && sched.pause_ark_scheduler);
    openModal('modal-schedule');
  }

  /* ==================== View 5: Rules (V1.3 Four Sub-Tabs) ==================== */
  async function loadRules() {
    try {
      const r = await api('/api/v1/rules');
      state.rules = r || {};
      state.categoriesDraft = Array.isArray(r.categories) ? JSON.parse(JSON.stringify(r.categories)) : [];

      $('rule-delete-year').value = r.delete_before_year ?? 2020;
      $('rule-strip-prefixes').value = (r.strip_prefixes || []).join('\n');
      $('rule-default-output-cid').value = r.default_output_root_cid || '';
      $('rule-clean-shells').checked = r.auto_clean_empty_date_shells !== false;

      $('rule-small-video').value = r.small_video_mb ?? 100;
      $('rule-ad-max-mb').value = r.ad_keyword_max_mb ?? 20;
      $('rule-dedup-policy').value = r.dedup_keep_policy || 'cleanest';
      $('rule-ad-keywords').value = (r.ad_keywords || []).join('\n');
      $('rule-ad-exts').value = (r.ad_exts || []).join(', ');
      $('rule-small-dirs').value = (r.small_video_dirs || []).join('\n');

      renderCategoriesList();
      syncCategorySelects();
      renderOverviewSummary();
      syncAIImportScopeUI();
    } catch (err) {
      showToast(`加载规则词库失败：${err.message}`, 'error');
    }
  }

  function renderCategoriesList() {
    const wrap = $('categories-list');
    if (!wrap) return;
    if (!state.categoriesDraft || state.categoriesDraft.length === 0) {
      wrap.innerHTML = renderEmptyState('暂无分类规则', '点击「新增分类」或「恢复默认分类模板」。');
      return;
    }
    const indexed = state.categoriesDraft
      .map((c, idx) => ({ c, idx }))
      .sort((a, b) => (Number(a.c.priority) || 999) - (Number(b.c.priority) || 999));

    wrap.innerHTML = indexed.map(({ c, idx }) => {
      const kwCount = (c.keywords || []).length;
      const extCount = (c.extensions || []).length;
      const subCount = (c.sub_rules || []).length;
      const actCls = c.default_action === 'trash' ? 'badge-danger' : (c.default_action === 'delete' || c.default_action === 'cleanup' ? 'badge-warn' : 'badge-info');
      return `
        <div class="cat-rule-row ${c.enabled === false ? 'disabled-row' : ''}">
          <div class="cat-rule-info">
            <div class="cat-rule-head">
              <span class="badge badge-neutral">P${c.priority}</span>
              <strong>${escapeHtml(c.name)}</strong>
              <span class="badge badge-neutral">${escapeHtml(CAT_MODE_LABELS[c.mode] || c.mode)}</span>
              <span class="badge ${actCls}">${escapeHtml(ACTION_LABELS[c.default_action] || c.default_action)}</span>
              ${c.builtin ? '<span class="badge badge-neutral">预置</span>' : '<span class="badge badge-ok">自定义</span>'}
            </div>
            <div class="text-xs text-muted">
              目标目录：<code>${escapeHtml(c.target_path || '--')}</code> · 关键词 ${kwCount} · 扩展名 ${extCount} · 子规则 ${subCount}
            </div>
          </div>
          <div class="item-actions">
            <button type="button" class="btn btn-secondary btn-xs" data-cat-toggle="${idx}">${c.enabled === false ? '启用' : '停用'}</button>
            <button type="button" class="btn btn-ghost btn-xs" data-cat-edit="${idx}">编辑</button>
            <button type="button" class="btn btn-danger-outline btn-xs" data-cat-del="${idx}">删除</button>
          </div>
        </div>`;
    }).join('');
  }

  function appendSubRuleRow(folder = '', keywordsStr = '') {
    const wrap = $('cat-sub-rules-list');
    const row = document.createElement('div');
    row.className = 'author-rule-row';
    row.innerHTML = `
      <input type="text" class="input" data-sr-folder placeholder="子目录名" value="${escapeHtml(folder)}" />
      <input type="text" class="input" data-sr-keywords placeholder="关键词，逗号分隔" value="${escapeHtml(keywordsStr)}" />
      <button type="button" class="btn btn-ghost btn-xs" data-sr-remove>移除</button>`;
    row.querySelector('[data-sr-remove]').addEventListener('click', () => row.remove());
    wrap.appendChild(row);
  }

  function openCategoryModal(idx) {
    const isEdit = idx >= 0 && idx < state.categoriesDraft.length;
    const c = isEdit ? state.categoriesDraft[idx] : {
      id: `cat_custom_${Date.now()}`,
      name: '',
      target_path: '',
      mode: 'keyword_sub',
      default_action: 'file_move',
      priority: 60,
      enabled: true,
      builtin: false,
      keywords: [],
      extensions: [],
      sub_rules: [],
    };
    $('modal-cat-title').textContent = isEdit ? `编辑分类：${c.name}` : '新增自定义分类';
    $('cat-edit-index').value = String(isEdit ? idx : -1);
    $('cat-edit-id').value = c.id || `cat_custom_${Date.now()}`;
    $('cat-edit-builtin').value = String(Boolean(c.builtin));
    $('cat-name').value = c.name || '';
    $('cat-target-path').value = c.target_path || '';
    $('cat-mode').value = c.mode || 'keyword_sub';
    $('cat-default-action').value = c.default_action || 'file_move';
    $('cat-priority').value = c.priority || 60;
    $('cat-keywords').value = (c.keywords || []).join(', ');
    $('cat-extensions').value = (c.extensions || []).join(', ');
    $('cat-enabled').checked = c.enabled !== false;

    const subWrap = $('cat-sub-rules-list');
    subWrap.innerHTML = '';
    (c.sub_rules || []).forEach((sr) => appendSubRuleRow(sr.folder || '', (sr.keywords || []).join(', ')));
    openModal('modal-category');
  }

  function splitLines(text) {
    return String(text || '').split(/[\r\n]+/).map((s) => s.trim()).filter(Boolean);
  }

  function splitTokens(text) {
    return String(text || '').split(/[\r\n,，]+/).map((s) => s.trim()).filter(Boolean);
  }

  function collectRulesPayload() {
    const primaryKeywordSub = state.categoriesDraft.find((c) => c.mode === 'keyword_sub' && Array.isArray(c.sub_rules) && c.sub_rules.length > 0);
    const authorRules = primaryKeywordSub ? primaryKeywordSub.sub_rules : ((state.rules && state.rules.author_rules) || []);

    return {
      delete_before_year: Number($('rule-delete-year').value) || 2020,
      small_video_mb: Math.max(0, Number($('rule-small-video').value) || 0),
      small_video_dirs: splitLines($('rule-small-dirs').value),
      author_rules: authorRules,
      strip_prefixes: splitLines($('rule-strip-prefixes').value),
      ad_exts: splitTokens($('rule-ad-exts').value),
      ad_keywords: splitLines($('rule-ad-keywords').value),
      ad_keyword_max_mb: Math.max(0, Number($('rule-ad-max-mb').value) || 0),
      dedup_keep_policy: $('rule-dedup-policy').value || 'cleanest',
      categories: state.categoriesDraft,
      default_output_root_cid: $('rule-default-output-cid').value.trim(),
      auto_clean_empty_date_shells: $('rule-clean-shells').checked,
    };
  }

  async function saveRules(andRecompute) {
    try {
      const payload = collectRulesPayload();
      const saved = await api('/api/v1/rules', { method: 'PUT', body: payload });
      state.rules = saved;
      state.categoriesDraft = Array.isArray(saved.categories) ? JSON.parse(JSON.stringify(saved.categories)) : [];
      renderCategoriesList();
      syncCategorySelects();
      renderOverviewSummary();
      showToast('规则词库已保存', 'ok');

      if (andRecompute) {
        if (!state.currentPlanId) {
          showToast('当前无选中方案，已仅保存规则', 'warn');
          return;
        }
        const plan = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/recompute`, {
          method: 'POST',
          body: { reset_manual: false },
        });
        applyPlanSummary(plan);
        showToast('已基于本地快照 0 请求重算当前方案', 'ok');
      }
    } catch (err) {
      showToast(`保存规则失败：${err.message}`, 'error');
    }
  }

  /* ==================== V1.3 AI Prompt (CID / Plan / Rules) & JSON Import ==================== */
  function switchAIPromptMode(mode) {
    state.aiPromptMode = mode || 'cid';
    const sel = $('ai-prompt-mode-select');
    if (sel && sel.value !== state.aiPromptMode) sel.value = state.aiPromptMode;
    $('ai-cid-options').classList.toggle('hidden', state.aiPromptMode !== 'cid');
    $('ai-plan-options').classList.toggle('hidden', state.aiPromptMode !== 'plan');
  }

  function syncAIImportScopeUI() {
    const hasPlan = Boolean(state.currentPlanId);
    $('import-apply-items').disabled = !hasPlan;
    if (!hasPlan) $('import-apply-items').checked = false;
    $('import-apply-items-wrap').classList.toggle('hidden', !hasPlan);
    $('import-recompute').disabled = !hasPlan;
    if (!hasPlan) $('import-recompute').checked = false;
    $('import-recompute-wrap').classList.toggle('hidden', !hasPlan);
  }

  async function generateAIPrompt() {
    const mode = state.aiPromptMode;
    const statsEl = $('ai-prompt-stats');
    const outEl = $('ai-prompt-output');
    const userNote = $('ai-user-note').value.trim();

    statsEl.innerHTML = '<span class="badge badge-info">正在生成...</span>';
    $('btn-ai-gen-prompt').disabled = true;

    try {
      if (mode === 'cid') {
        const targetKey = $('ai-cid-target-select').value;
        const targetCid = $('ai-cid-input').value.trim();
        if (!targetKey && !targetCid) {
          showToast('请先选择 Ark 目标或填入目录 CID', 'warn');
          statsEl.innerHTML = '';
          return;
        }
        const res = await api('/api/v1/ai/prompt-from-cid', {
          method: 'POST',
          body: {
            target_cid: targetCid,
            target_key: targetKey,
            depth: Math.min(10, Math.max(1, Number($('ai-cid-depth').value) || 4)),
            max_samples: Math.min(300, Math.max(10, Number($('ai-cid-max-samples').value) || 120)),
            force_refresh: $('ai-cid-force-refresh').checked,
            user_note: userNote,
          },
        });
        outEl.value = (res && res.prompt) || '';
        const srcLabel = res.source === 'cached_plan_snapshot' ? '本地快照' : 'Ark 采样';
        statsEl.innerHTML = `
          <span class="badge badge-ok">${srcLabel}</span>
          <span class="badge badge-neutral">扫描 ${res.total_files_scanned || 0}</span>
          <span class="badge badge-neutral">目录 ${res.sampled_dirs || 0}</span>
          <span class="badge badge-neutral">样本 ${res.sampled_files || 0}</span>
          <span class="badge badge-warn">未清晰 ${res.unmatched_sample_count || 0}</span>`;
      } else {
        const planId = mode === 'plan' && state.currentPlanId ? state.currentPlanId : '_rules';
        if (mode === 'plan' && !state.currentPlanId) {
          showToast('当前无方案，已切换为仅导出规则', 'warn');
        }
        const body = {
          review_only: true,
          max_items: Math.min(300, Math.max(1, Number($('ai-plan-max-items').value) || 80)),
          include_rules: mode === 'rules' ? true : $('ai-plan-include-rules').checked,
          user_note: userNote,
        };
        if (planId !== '_rules' && state.review.selectedIds.size > 0) {
          body.item_ids = Array.from(state.review.selectedIds);
        }
        const res = await api(`/api/v1/plans/${encodeURIComponent(planId)}/ai-prompt`, { method: 'POST', body });
        outEl.value = (res && res.prompt) || '';
        statsEl.innerHTML = `
          <span class="badge badge-neutral">条目 ${res.item_count || 0}</span>
          <span class="badge badge-neutral">分类 ${res.rule_category_count || 0}</span>
          <span class="badge badge-neutral">字符 ${res.char_count || 0}</span>`;
      }
      const hasText = Boolean(outEl.value);
      $('btn-copy-prompt').disabled = !hasText;
      $('btn-download-prompt').disabled = !hasText;
      showToast('提示词已生成', 'ok');
    } catch (err) {
      statsEl.innerHTML = `<span class="badge badge-danger">${escapeHtml(err.message)}</span>`;
      showToast(err.message, 'error');
    } finally {
      $('btn-ai-gen-prompt').disabled = false;
    }
  }

  async function copyAIPrompt() {
    const text = $('ai-prompt-output').value;
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      showToast('已复制到剪贴板', 'ok');
    } catch {
      $('ai-prompt-output').select();
      document.execCommand('copy');
      showToast('已复制', 'ok');
    }
  }

  function downloadAIPrompt() {
    const text = $('ai-prompt-output').value;
    if (!text) return;
    const blob = new Blob([text], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `ark-ai-prompt-${state.aiPromptMode}.txt`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  async function runAIImport(dryRun) {
    const raw = $('ai-import-raw').value.trim();
    if (!raw) {
      showToast('请先粘贴 AI 返回的 JSON 内容', 'warn');
      return;
    }
    const planId = state.currentPlanId || '_rules';
    const hasPlan = Boolean(state.currentPlanId);
    const body = {
      raw_text: raw,
      dry_run: dryRun,
      apply_rules: $('import-apply-rules').checked,
      apply_items: hasPlan ? $('import-apply-items').checked : false,
      recompute_after_rules: hasPlan ? $('import-recompute').checked : false,
    };

    try {
      const res = await api(`/api/v1/plans/${encodeURIComponent(planId)}/ai-import`, { method: 'POST', body });
      renderAIImportDiff(res);
      if (dryRun) {
        const validTotal = Number(res.valid_item_count || 0) + Number(res.valid_rule_count || 0);
        state.aiImportPreviewOk = validTotal > 0;
        $('btn-ai-import-apply').disabled = !state.aiImportPreviewOk;
        showToast(validTotal > 0 ? `Diff 预览完成：${validTotal} 项合法可应用` : '无合法可应用项', validTotal > 0 ? 'ok' : 'warn');
      } else {
        state.aiImportPreviewOk = false;
        $('btn-ai-import-apply').disabled = true;
        if (res.rules && Object.keys(res.rules).length > 0) {
          state.rules = res.rules;
          state.categoriesDraft = Array.isArray(res.rules.categories) ? JSON.parse(JSON.stringify(res.rules.categories)) : [];
          renderCategoriesList();
          syncCategorySelects();
        }
        if (res.plan) applyPlanSummary(res.plan);
        else if (res.recomputed && state.currentPlanId) await loadPlans(state.currentPlanId);
        showToast(`已应用：规则 ${res.valid_rule_count || 0} 条，条目建议 ${res.valid_item_count || 0} 条`, 'ok');
      }
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  function renderAIImportDiff(res) {
    $('ai-import-diff-wrap').classList.remove('hidden');
    $('ai-import-summary').innerHTML = `
      <span class="badge badge-ok">合法规则 ${res.valid_rule_count || 0}</span>
      <span class="badge ${res.blocked_rule_count > 0 ? 'badge-danger' : 'badge-neutral'}">拦截规则 ${res.blocked_rule_count || 0}</span>
      <span class="badge badge-ok">合法条目 ${res.valid_item_count || 0}</span>
      <span class="badge ${res.blocked_item_count > 0 ? 'badge-danger' : 'badge-neutral'}">拦截条目 ${res.blocked_item_count || 0}</span>`;

    const ruleDiffs = Array.isArray(res.rule_diffs) ? res.rule_diffs : [];
    $('ai-import-rule-diffs').innerHTML = ruleDiffs.length === 0
      ? '<div class="text-muted text-xs">无规则变更</div>'
      : ruleDiffs.map((d) => {
        const blocked = d.status === 'blocked';
        return `
          <div class="diff-item ${blocked ? 'is-blocked' : ''}">
            <div class="item-head-left">
              <span class="badge ${blocked ? 'badge-danger' : 'badge-ok'}">${blocked ? '拦截' : '合法'}</span>
              <strong>${escapeHtml(d.op || '')}</strong>
              <span>${escapeHtml(d.target || '')}</span>
            </div>
            <div>${escapeHtml(d.summary || d.after || '')}</div>
            ${d.error ? `<div class="text-danger">${escapeHtml(d.error)}</div>` : ''}
          </div>`;
      }).join('');

    const itemDiffs = Array.isArray(res.item_diffs) ? res.item_diffs : [];
    $('ai-import-item-diffs').innerHTML = itemDiffs.length === 0
      ? '<div class="text-muted text-xs">无条目建议</div>'
      : itemDiffs.map((d) => {
        const blocked = d.status === 'blocked';
        return `
          <div class="diff-item ${blocked ? 'is-blocked' : ''}">
            <div class="item-head-left">
              <span class="badge ${blocked ? 'badge-danger' : 'badge-ok'}">${blocked ? '拦截' : '合法'}</span>
              <code>${escapeHtml(d.item_id || '')}</code>
              <span>${escapeHtml(d.current_category || '')} → <strong>${escapeHtml(d.suggested_category || '')}</strong></span>
            </div>
            <div class="text-muted">${escapeHtml(d.src_path || '')}</div>
            ${d.suggested_name ? `<div>建议名：<code>${escapeHtml(d.suggested_name)}</code></div>` : ''}
            ${d.error ? `<div class="text-danger">${escapeHtml(d.error)}</div>` : ''}
          </div>`;
      }).join('');
  }

  /* ==================== V1.4 Output SHA1 Index & Ark Date Folding ==================== */
  async function loadOutputIndexStats() {
    try {
      const data = await api('/api/v1/output-index/stats');
      state.outputIndex = data || null;
      renderOutputIndexBadges();
    } catch {
      state.outputIndex = null;
    }
  }

  function renderOutputIndexBadges() {
    const idx = state.outputIndex;
    const count = idx ? Number(idx.indexed_count || 0) : 0;
    const ruleBadge = $('output-index-badge');
    if (ruleBadge) ruleBadge.textContent = `SHA1 索引 ${count}`;

    const hasOutCid = Boolean(
      (idx && idx.output_root_cid) ||
      (state.rules && state.rules.default_output_root_cid) ||
      (state.currentPlan && state.currentPlan.output_root_cid && state.currentPlan.output_root_cid !== state.currentPlan.root_cid)
    );
    const ovPill = $('ov-index-pill');
    const ovSyncBtn = $('btn-ov-sync-index');
    if (ovPill) {
      ovPill.textContent = `成品库索引 ${count}`;
      ovPill.classList.toggle('hidden', !hasOutCid);
    }
    if (ovSyncBtn) ovSyncBtn.classList.toggle('hidden', !hasOutCid);
  }

  async function syncOutputIndex(overrideCid) {
    const cid = (overrideCid !== undefined ? overrideCid : '').trim()
      || ($('rule-default-output-cid') ? $('rule-default-output-cid').value.trim() : '')
      || (state.rules && state.rules.default_output_root_cid)
      || (state.currentPlan && state.currentPlan.output_root_cid)
      || '';
    if (!cid) {
      showToast('请先填写默认成品输出目录 CID', 'warn');
      return;
    }
    showToast('正在同步成品库 SHA1 索引...', 'ok');
    try {
      const res = await api('/api/v1/output-index/sync', {
        method: 'POST',
        body: { output_root_cid: cid, depth: 10, force_refresh: true },
      });
      showToast(`索引同步完成：扫描 ${res.scanned_files || 0} 文件，入库 ${res.indexed_sha1 || 0} 条 SHA1`, 'ok');
      await loadOutputIndexStats();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  function syncArkDateRetentionUI() {
    const mode = $('ark-da-mode').value || 'days';
    const daysInput = $('ark-da-days');
    if (daysInput) daysInput.disabled = mode === 'current_month';
  }

  async function loadArkSources() {
    const wrap = $('ark-da-extra-sources');
    if (!wrap) return;
    try {
      const data = await api('/api/v1/ark-sources');
      state.arkSources = Array.isArray(data && data.items) ? data.items : [];
      renderArkSourcesChips();
    } catch (err) {
      state.arkSources = [];
      wrap.innerHTML = `<span class="text-xs text-muted">无法读取 Ark 监控来源：${escapeHtml(err.message)}</span>`;
    }
  }

  function renderArkSourcesChips() {
    const wrap = $('ark-da-extra-sources');
    if (!wrap) return;
    if (!state.arkSources || state.arkSources.length === 0) {
      wrap.innerHTML = '<span class="text-xs text-muted">Ark 未配置额外监控来源（可在 Ark 主控制台监控来源中添加）</span>';
      return;
    }
    wrap.innerHTML = state.arkSources.map((src) => {
      const checked = state.selectedExtraSourceIds.has(src.id) ? 'checked' : '';
      const typeLabel = src.type === 'local' ? '本地' : '云端';
      return `
        <label class="sel-chip" title="${escapeHtml(src.detail || src.id)}">
          <input type="checkbox" class="sel-chip-input" data-ark-source-id="${escapeHtml(src.id)}" ${checked} />
          <span class="sel-chip-body">
            <svg class="chip-check-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="20 6 9 17 4 12"/></svg>
            <span>${escapeHtml(src.name || src.id)}</span>
            <span class="chip-badge">${typeLabel}</span>
            ${src.detail ? `<span class="chip-sub">${escapeHtml(src.detail)}</span>` : ''}
          </span>
        </label>`;
    }).join('');
  }

  async function loadArkDateArchiveConfig() {
    try {
      const cfg = await api('/api/v1/ark-date-archive/config');
      state.arkDateConfig = cfg || {};
      $('ark-da-auto').checked = Boolean(cfg.auto_enabled);
      const modeVal = cfg.retention_mode === 'current_month' ? 'current_month' : 'days';
      $('ark-da-mode').value = modeVal;
      $('ark-da-days').value = cfg.retention_days ?? 7;
      syncArkDateRetentionUI();
      $('ark-da-clean-empty').checked = cfg.clean_empty !== false;
      $('ark-da-cloud').checked = cfg.include_cloud !== false;
      $('ark-da-local').checked = Boolean(cfg.include_local);
      const cats = Array.isArray(cfg.cloud_categories) ? cfg.cloud_categories : ['offline', 'output', 'archive'];
      $('ark-da-cat-offline').checked = cats.includes('offline');
      $('ark-da-cat-output').checked = cats.includes('output');
      $('ark-da-cat-archive').checked = cats.includes('archive');
      state.selectedExtraSourceIds = new Set(Array.isArray(cfg.extra_source_ids) ? cfg.extra_source_ids : []);
      renderArkSourcesChips();
      $('ark-da-last-badge').textContent = cfg.last_auto_key ? `最近 ${cfg.last_auto_key}` : (cfg.auto_enabled ? '已启用' : '未启用');
      $('ark-da-last-badge').className = `badge ${cfg.auto_enabled ? 'badge-ok' : 'badge-neutral'}`;
    } catch (err) {
      $('ark-da-last-badge').textContent = 'Ark 不可达';
      $('ark-da-last-badge').className = 'badge badge-danger';
    }
  }

  function collectArkDateArchiveConfig() {
    const prev = state.arkDateConfig || {};
    const cloudCats = [];
    if ($('ark-da-cat-offline').checked) cloudCats.push('offline');
    if ($('ark-da-cat-output').checked) cloudCats.push('output');
    if ($('ark-da-cat-archive').checked) cloudCats.push('archive');
    return {
      auto_enabled: $('ark-da-auto').checked,
      retention_mode: $('ark-da-mode').value === 'current_month' ? 'current_month' : 'days',
      retention_days: Math.min(365, Math.max(0, Number($('ark-da-days').value) || 0)),
      clean_empty: $('ark-da-clean-empty').checked,
      include_cloud: $('ark-da-cloud').checked,
      include_local: $('ark-da-local').checked,
      cloud_categories: cloudCats,
      local_categories: Array.isArray(prev.local_categories) ? prev.local_categories : [],
      extra_source_ids: Array.from(state.selectedExtraSourceIds),
    };
  }

  function applyArkDatePreset7() {
    $('ark-da-mode').value = 'days';
    $('ark-da-days').value = 7;
    syncArkDateRetentionUI();
    $('ark-da-clean-empty').checked = true;
    $('ark-da-cloud').checked = true;
    $('ark-da-cat-offline').checked = true;
    $('ark-da-cat-output').checked = true;
    $('ark-da-cat-archive').checked = true;
    showToast('已填入推荐 7 天缓冲预设，点击「保存」生效', 'ok');
  }

  async function saveArkDateArchiveConfig() {
    try {
      const payload = collectArkDateArchiveConfig();
      const saved = await api('/api/v1/ark-date-archive/config', { method: 'PUT', body: payload });
      state.arkDateConfig = saved || payload;
      showToast('Ark 日期折叠配置已保存', 'ok');
      await loadArkDateArchiveConfig();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  async function previewArkDateArchive() {
    const box = $('ark-da-preview-box');
    const sumEl = $('ark-da-preview-summary');
    const listEl = $('ark-da-preview-list');
    try {
      const res = await api('/api/v1/ark-date-archive/preview', { method: 'POST' });
      box.classList.remove('hidden');
      sumEl.innerHTML = `
        <span class="badge badge-ok">待折叠 ${res.move_count || 0}</span>
        <span class="badge badge-neutral">空目录 ${res.empty_count || 0}</span>
        <span class="badge badge-warn">活跃跳过 ${res.skipped_active || 0}</span>`;
      const actions = Array.isArray(res.actions) ? res.actions : [];
      listEl.innerHTML = actions.length === 0
        ? '<div class="text-muted text-xs">当前没有需要折叠的旧日期目录</div>'
        : actions.slice(0, 60).map((a) => `
          <div class="diff-item">
            <div><strong>${escapeHtml(a.action || a.kind || 'move')}</strong> · ${escapeHtml(a.date || a.src || a.source_path || '')}</div>
            ${a.dst || a.target_path ? `<div class="text-muted">→ ${escapeHtml(a.dst || a.target_path)}</div>` : ''}
          </div>`).join('');
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  async function runArkDateArchive() {
    if (!window.confirm('确认立即执行 Ark 日期折叠？（超过保留期的旧日期目录将收进历史归档，活跃任务自动跳过）')) return;
    try {
      const res = await api('/api/v1/ark-date-archive/run', { method: 'POST' });
      const box = $('ark-da-preview-box');
      box.classList.remove('hidden');
      $('ark-da-preview-summary').innerHTML = `
        <span class="badge badge-ok">已折叠 ${res.moved_count || 0}</span>
        <span class="badge badge-neutral">清理空目录 ${res.deleted_empty || 0}</span>
        <span class="badge badge-warn">跳过活跃 ${res.skipped_active || 0}</span>
        <span class="badge ${res.failed_count > 0 ? 'badge-danger' : 'badge-neutral'}">失败 ${res.failed_count || 0}</span>`;
      const errs = Array.isArray(res.errors) ? res.errors : [];
      $('ark-da-preview-list').innerHTML = errs.length > 0
        ? errs.map((e) => `<div class="diff-item is-blocked">${escapeHtml(e)}</div>`).join('')
        : '<div class="text-muted text-xs">执行完成</div>';
      showToast(`日期折叠完成：折叠 ${res.moved_count || 0} 个，清理空目录 ${res.deleted_empty || 0} 个`, res.failed_count > 0 ? 'warn' : 'ok');
      await loadArkDateArchiveConfig();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  /* ==================== Event Bindings ==================== */
  function bindEvents() {
    // Theme toggle
    $('btn-theme-toggle').addEventListener('click', toggleTheme);

    // Navigation tabs & cross-app Ark link sync
    document.querySelectorAll('.nav-item[data-tab], .mobile-nav-item[data-tab], .embed-subtab[data-tab]').forEach((btn) => {
      btn.addEventListener('click', () => switchTab(btn.dataset.tab));
    });
    ['nav-ark-link', 'mobile-ark-link'].forEach((id) => {
      const el = $(id);
      if (el) el.addEventListener('click', () => syncArkLinks());
    });

    // Rules sub-tabs
    $('rules-subtabs').addEventListener('click', (e) => {
      const btn = e.target.closest('[data-rule-tab]');
      if (btn) switchRuleTab(btn.dataset.ruleTab);
    });

    // Modal close buttons & backdrop & ESC
    document.querySelectorAll('[data-close-modal]').forEach((btn) => {
      btn.addEventListener('click', () => closeModal(btn.dataset.closeModal));
    });
    document.querySelectorAll('.modal-overlay').forEach((overlay) => {
      overlay.addEventListener('click', (e) => { if (e.target === overlay) overlay.classList.add('hidden'); });
    });
    document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closeAllModals(); });

    // Topbar plan controls
    $('plan-select').addEventListener('change', async (e) => {
      state.currentPlanId = e.target.value;
      state.currentPlan = state.plans.find((p) => p.id === state.currentPlanId) || null;
      state.review.page = 1;
      state.overview.page = 1;
      state.review.selectedIds.clear();
      state.overview.selectedIds.clear();
      syncCategorySelects();
      updatePlanControls();
      renderPlanBadges();
      renderOverviewSummary();
      if (state.activeTab === 'review') await loadReviewItems();
      else if (state.activeTab === 'overview' && state.overviewTab === 'detail') await loadOverviewItems();
      else if (state.activeTab === 'runs' && state.runs.onlyCurrentPlan) await loadRuns();
    });

    const handleRecompute = async () => {
      if (!state.currentPlanId) return;
      try {
        const plan = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/recompute`, {
          method: 'POST',
          body: { reset_manual: false },
        });
        applyPlanSummary(plan);
        showToast('已完成 0 请求方案重算（保留人工已确认项）', 'ok');
        if (state.activeTab === 'review') await loadReviewItems();
        else if (state.activeTab === 'overview' && state.overviewTab === 'detail') await loadOverviewItems();
      } catch (err) {
        showToast(err.message, 'error');
      }
    };
    $('btn-recompute-plan').addEventListener('click', handleRecompute);

    $('btn-delete-plan').addEventListener('click', async () => {
      if (!state.currentPlanId) return;
      if (!window.confirm('确认删除当前整理方案及本地快照？不会影响网盘文件。')) return;
      try {
        await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}`, { method: 'DELETE' });
        showToast('方案已删除', 'ok');
        await loadPlans();
      } catch (err) {
        showToast(err.message, 'error');
      }
    });

    // Scan Modal
    const openScanModal = async () => {
      await loadTargets();
      openModal('modal-scan');
    };
    $('btn-open-scan').addEventListener('click', openScanModal);

    // V1.6 AI Prompt & Import two-step segmented bindings
    $('btn-review-goto-ai').addEventListener('click', () => {
      switchTab('rules');
      switchRuleTab('ai');
      switchAIStep('generate');
      switchAIPromptMode(state.currentPlanId ? 'plan' : 'cid');
    });
    $('ai-step-tabs').addEventListener('click', (e) => {
      const btn = e.target.closest('[data-ai-step]');
      if (btn) switchAIStep(btn.dataset.aiStep);
    });
    $('btn-ai-next-import').addEventListener('click', () => switchAIStep('import'));
    $('ai-prompt-mode-select').addEventListener('change', (e) => {
      switchAIPromptMode(e.target.value);
    });
    $('ai-cid-target-select').addEventListener('change', (e) => {
      const opt = e.target.selectedOptions[0];
      if (opt && opt.dataset.cid) $('ai-cid-input').value = opt.dataset.cid;
    });
    $('btn-ai-gen-prompt').addEventListener('click', generateAIPrompt);
    $('btn-copy-prompt').addEventListener('click', copyAIPrompt);
    $('btn-download-prompt').addEventListener('click', downloadAIPrompt);
    $('ai-import-raw').addEventListener('input', () => {
      state.aiImportPreviewOk = false;
      $('btn-ai-import-apply').disabled = true;
    });
    ['import-apply-rules', 'import-apply-items', 'import-recompute'].forEach((id) => {
      $(id).addEventListener('change', () => {
        state.aiImportPreviewOk = false;
        $('btn-ai-import-apply').disabled = true;
      });
    });
    $('btn-ai-import-preview').addEventListener('click', () => runAIImport(true));
    $('btn-ai-import-apply').addEventListener('click', () => runAIImport(false));

    $('scan-target-select').addEventListener('change', (e) => {
      const opt = e.target.selectedOptions[0];
      if (opt && opt.dataset.cid) {
        $('scan-target-cid').value = opt.dataset.cid;
        if (opt.dataset.depth) $('scan-depth').value = opt.dataset.depth;
        if (!$('scan-name').value.trim()) $('scan-name').value = `${opt.textContent.split(' (')[0]}-整理扫描`;
      }
    });
    $('form-scan').addEventListener('submit', async (e) => {
      e.preventDefault();
      const targetKey = $('scan-target-select').value;
      const targetCid = $('scan-target-cid').value.trim();
      if (!targetKey && !targetCid) { showToast('请至少选择一个目标或输入目标 CID', 'warn'); return; }
      const body = {
        name: $('scan-name').value.trim() || `扫描-${targetCid || targetKey}`,
        target_key: targetKey,
        target_cid: targetCid,
        output_root_cid: $('scan-output-cid').value.trim(),
        recent_days: Math.min(365, Math.max(0, Number($('scan-recent-days').value) || 0)),
        depth: Math.min(10, Math.max(1, Number($('scan-depth').value) || 10)),
        force_refresh: $('scan-force-refresh').checked,
      };
      try {
        const resp = await api('/api/v1/plans/scan', { method: 'POST', body });
        closeModal('modal-scan');
        showToast('已启动扫描并生成整理方案', 'ok');
        if (resp && resp.plan_id) state.currentPlanId = resp.plan_id;
        if (resp && resp.run_id) startRunPolling(resp.run_id);
      } catch (err) {
        showToast(err.message, 'error');
      }
    });

    // Active Run Banner actions
    $('btn-banner-logs').addEventListener('click', () => {
      const id = state.activeRunId || (state.activeRun && state.activeRun.run_id);
      if (id) openRunDetail(id);
    });
    $('btn-banner-cancel').addEventListener('click', async () => {
      if (!state.activeRunId) return;
      if (!window.confirm('确认中止当前运行中的任务？')) return;
      try {
        await api(`/api/v1/runs/${encodeURIComponent(state.activeRunId)}/cancel`, { method: 'POST' });
        showToast('已发送中止指令', 'warn');
      } catch (err) {
        showToast(err.message, 'error');
      }
    });

    // Review filters & batch
    $('review-reason-tabs').addEventListener('click', (e) => {
      const tab = e.target.closest('.reason-tab');
      if (!tab) return;
      state.review.reason = tab.dataset.reason || '';
      state.review.page = 1;
      document.querySelectorAll('#review-reason-tabs .reason-tab').forEach((t) => {
        const active = t === tab;
        t.classList.toggle('active', active);
        t.setAttribute('aria-selected', String(active));
      });
      loadReviewItems();
    });
    $('review-decision-filter').addEventListener('change', (e) => { state.review.decision = e.target.value; state.review.page = 1; loadReviewItems(); });
    $('review-locked-filter').addEventListener('change', (e) => { state.review.arkLocked = e.target.value; state.review.page = 1; loadReviewItems(); });
    $('review-page-size').addEventListener('change', (e) => { state.review.pageSize = Number(e.target.value) || 50; state.review.page = 1; loadReviewItems(); });
    $('review-q').addEventListener('keydown', (e) => { if (e.key === 'Enter') { state.review.q = e.target.value; state.review.page = 1; loadReviewItems(); } });
    $('btn-review-refresh').addEventListener('click', () => { state.review.q = $('review-q').value; loadReviewItems(); });

    const togglePageSelection = (ctxName, checked) => {
      const bucket = ctxName === 'review' ? state.review : state.overview;
      bucket.items.forEach((it) => {
        if (it.ark_locked) return;
        if (checked) bucket.selectedIds.add(it.id);
        else bucket.selectedIds.delete(it.id);
      });
      renderItemList($(ctxName === 'review' ? 'review-list' : 'overview-items-list'), bucket.items, bucket.selectedIds, ctxName);
      syncBatchBar(ctxName);
    };
    $('review-check-page').addEventListener('change', (e) => togglePageSelection('review', e.target.checked));
    $('review-select-all').addEventListener('change', (e) => togglePageSelection('review', e.target.checked));
    $('btn-review-clear-sel').addEventListener('click', () => {
      state.review.selectedIds.clear();
      renderItemList($('review-list'), state.review.items, state.review.selectedIds, 'review');
      syncBatchBar('review');
    });
    document.querySelectorAll('[data-batch-decision]').forEach((btn) => {
      btn.addEventListener('click', () => submitBatchDecision('review', btn.dataset.batchDecision));
    });

    // Overview shortcuts, V1.6 segmented tabs & filters
    $('kpi-card-pending').addEventListener('click', () => switchTab('review'));
    $('btn-ov-manage-cats').addEventListener('click', () => {
      switchTab('rules');
      switchRuleTab('categories');
    });
    $('overview-seg-tabs').addEventListener('click', (e) => {
      const btn = e.target.closest('[data-ov-tab]');
      if (btn) switchOverviewTab(btn.dataset.ovTab);
    });
    $('overview-cat-grid').addEventListener('click', (e) => {
      const card = e.target.closest('[data-ov-cat]');
      if (!card) return;
      const cat = card.dataset.ovCat;
      state.overview.category = cat;
      $('overview-cat-filter').value = state.overview.category;
      state.overview.page = 1;
      renderOverviewSummary();
      switchOverviewTab('detail');
    });
    $('overview-cat-filter').addEventListener('change', (e) => { state.overview.category = e.target.value; state.overview.page = 1; renderOverviewSummary(); loadOverviewItems(); });
    $('overview-action-filter').addEventListener('change', (e) => { state.overview.actionType = e.target.value; state.overview.page = 1; loadOverviewItems(); });
    $('overview-decision-filter').addEventListener('change', (e) => { state.overview.decision = e.target.value; state.overview.page = 1; loadOverviewItems(); });
    $('overview-q').addEventListener('keydown', (e) => { if (e.key === 'Enter') { state.overview.q = e.target.value; state.overview.page = 1; loadOverviewItems(); } });
    $('btn-overview-refresh').addEventListener('click', () => { state.overview.q = $('overview-q').value; loadOverviewItems(); });
    $('overview-check-page').addEventListener('change', (e) => togglePageSelection('overview', e.target.checked));
    $('btn-overview-clear-sel').addEventListener('click', () => {
      state.overview.selectedIds.clear();
      renderItemList($('overview-items-list'), state.overview.items, state.overview.selectedIds, 'overview');
      syncBatchBar('overview');
    });
    document.querySelectorAll('[data-ov-batch]').forEach((btn) => {
      btn.addEventListener('click', () => submitBatchDecision('overview', btn.dataset.ovBatch));
    });

    // Delegated item list events
    ['review-list', 'overview-items-list'].forEach((listId) => {
      $(listId).addEventListener('change', (e) => {
        const chk = e.target.closest('[data-check-item]');
        if (!chk) return;
        const ctxName = chk.dataset.ctx;
        const bucket = ctxName === 'review' ? state.review : state.overview;
        if (chk.checked) bucket.selectedIds.add(chk.dataset.checkItem);
        else bucket.selectedIds.delete(chk.dataset.checkItem);
        syncBatchBar(ctxName);
      });
      $(listId).addEventListener('click', (e) => {
        const adoptBtn = e.target.closest('[data-ai-adopt]');
        if (adoptBtn) { adoptAISuggestion(adoptBtn.dataset.aiAdopt, adoptBtn.dataset.ctx); return; }
        const editBtn = e.target.closest('[data-item-edit]');
        if (editBtn) { openItemEditModal(editBtn.dataset.itemEdit, editBtn.dataset.ctx); return; }
        const quickBtn = e.target.closest('[data-quick-decision]');
        if (quickBtn) submitQuickDecision(quickBtn.dataset.itemId, quickBtn.dataset.quickDecision);
      });
    });

    // Item Edit Modal
    $('edit-custom-name').addEventListener('input', triggerPreviewName);
    $('edit-year-month').addEventListener('input', triggerPreviewName);
    $('form-item-edit').addEventListener('submit', async (e) => {
      e.preventDefault();
      if (!state.currentPlanId) return;
      const itemId = $('edit-item-id').value;
      const ym = $('edit-year-month').value.trim();
      const customDst = $('edit-custom-dst').value.trim();
      if (ym && !/^\d{4}(-\d{2})?$/.test(ym)) { showToast('归档年份/年月格式应为 YYYY 或 YYYY-MM', 'warn'); return; }
      if (customDst.includes('..')) { showToast('自定义目标路径禁止包含 ..', 'error'); return; }
      const body = {
        decision: $('edit-decision').value,
        category: $('edit-category').value,
        year_month: ym,
        author_or_sub: $('edit-author').value.trim(),
        custom_name: $('edit-custom-name').value.trim(),
        custom_dst_path: customDst,
      };
      try {
        const resp = await api(`/api/v1/plans/${encodeURIComponent(state.currentPlanId)}/items/${encodeURIComponent(itemId)}`, {
          method: 'PATCH',
          body,
        });
        closeModal('modal-item-edit');
        if (resp && resp.plan) applyPlanSummary(resp.plan);
        showToast('人工决策已保存（预演状态已重置）', 'ok');
        if (state.activeTab === 'review') await loadReviewItems();
        else await loadOverviewItems();
      } catch (err) {
        showToast(err.message, 'error');
      }
    });

    // Safe Execution controls
    $('btn-exec-dryrun').addEventListener('click', runDryRun);
    $('btn-exec-real').addEventListener('click', openRealExecConfirm);
    $('confirm-trash-checkbox').addEventListener('change', (e) => { $('btn-confirm-exec-submit').disabled = !e.target.checked; });
    $('btn-confirm-exec-submit').addEventListener('click', submitRealExec);

    // Runs view & V1.6 inline Trash Audit segmented tabs
    $('runs-seg-tabs').addEventListener('click', (e) => {
      const btn = e.target.closest('[data-runs-tab]');
      if (btn) switchRunsTab(btn.dataset.runsTab);
    });
    $('audit-run-select').addEventListener('change', (e) => loadInlineTrashAudit(e.target.value));
    $('btn-audit-pane-export').addEventListener('click', () => exportTrashAuditCsv(state.auditPaneRunId));
    $('runs-only-current-plan').addEventListener('change', (e) => { state.runs.onlyCurrentPlan = e.target.checked; state.runs.page = 1; loadRuns(); });
    $('btn-runs-refresh').addEventListener('click', loadRuns);
    $('runs-list').addEventListener('click', (e) => {
      const detailBtn = e.target.closest('[data-run-detail]');
      if (detailBtn) { openRunDetail(detailBtn.dataset.runDetail); return; }
      const auditBtn = e.target.closest('[data-run-audit]');
      if (auditBtn) { switchRunsTab('audit', auditBtn.dataset.runAudit); return; }
      const rbBtn = e.target.closest('[data-run-rollback]');
      if (rbBtn) triggerRollback(rbBtn.dataset.runRollback);
    });
    $('btn-audit-export-csv').addEventListener('click', () => exportTrashAuditCsv());

    // Schedules view & V1.6 Ark Date Folding segmented tabs
    $('sched-seg-tabs').addEventListener('click', (e) => {
      const btn = e.target.closest('[data-sched-tab]');
      if (btn) switchSchedTab(btn.dataset.schedTab);
    });
    $('btn-schedules-refresh').addEventListener('click', loadSchedules);
    $('btn-new-schedule').addEventListener('click', async () => { await loadTargets(); openScheduleModal(null); });
    $('sched-target-select').addEventListener('change', (e) => {
      const opt = e.target.selectedOptions[0];
      if (opt && opt.dataset.cid) {
        $('sched-target-cid').value = opt.dataset.cid;
        if (opt.dataset.depth) $('sched-depth').value = opt.dataset.depth;
      }
    });
    document.querySelectorAll('[data-cron]').forEach((chip) => {
      chip.addEventListener('click', () => { $('sched-cron').value = chip.dataset.cron; });
    });
    $('form-schedule').addEventListener('submit', async (e) => {
      e.preventDefault();
      const id = $('sched-id').value;
      const payload = {
        name: $('sched-name').value.trim(),
        enabled: $('sched-enabled').checked,
        cron_expr: $('sched-cron').value.trim(),
        target_key: $('sched-target-select').value,
        target_cid: $('sched-target-cid').value.trim(),
        output_root_cid: $('sched-output-cid').value.trim(),
        recent_days: Math.min(365, Math.max(0, Number($('sched-recent-days').value) || 0)),
        depth: Math.min(10, Math.max(1, Number($('sched-depth').value) || 10)),
        policy: $('sched-policy').value,
        max_auto_items: Math.max(1, Number($('sched-max-items').value) || 2000),
        pause_ark_scheduler: $('sched-pause-ark').checked,
      };
      try {
        if (id) {
          await api(`/api/v1/schedules/${encodeURIComponent(id)}`, { method: 'PUT', body: payload });
          showToast('定时任务已更新', 'ok');
        } else {
          await api('/api/v1/schedules', { method: 'POST', body: payload });
          showToast('定时任务已创建', 'ok');
        }
        closeModal('modal-schedule');
        await loadSchedules();
      } catch (err) {
        showToast(err.message, 'error');
      }
    });
    $('schedules-list').addEventListener('click', async (e) => {
      const toggleBtn = e.target.closest('[data-sched-toggle]');
      if (toggleBtn) {
        const s = state.schedules.find((x) => x.id === toggleBtn.dataset.schedToggle);
        if (!s) return;
        try {
          await api(`/api/v1/schedules/${encodeURIComponent(s.id)}`, { method: 'PUT', body: Object.assign({}, s, { enabled: !s.enabled }) });
          showToast(s.enabled ? '已停用定时任务' : '已启用定时任务', 'ok');
          await loadSchedules();
        } catch (err) { showToast(err.message, 'error'); }
        return;
      }
      const trigBtn = e.target.closest('[data-sched-trigger]');
      if (trigBtn) {
        try {
          const resp = await api(`/api/v1/schedules/${encodeURIComponent(trigBtn.dataset.schedTrigger)}/trigger`, { method: 'POST' });
          showToast('已手动触发定时任务', 'ok');
          if (resp && resp.run_id) startRunPolling(resp.run_id);
        } catch (err) { showToast(err.message, 'error'); }
        return;
      }
      const editBtn = e.target.closest('[data-sched-edit]');
      if (editBtn) {
        const s = state.schedules.find((x) => x.id === editBtn.dataset.schedEdit);
        if (s) { await loadTargets(); openScheduleModal(s); }
        return;
      }
      const planBtn = e.target.closest('[data-sched-plan]');
      if (planBtn) { await loadPlans(planBtn.dataset.schedPlan); switchTab('overview'); return; }
      const delBtn = e.target.closest('[data-sched-del]');
      if (delBtn) {
        if (!window.confirm('确认删除该定时归档任务？')) return;
        try {
          await api(`/api/v1/schedules/${encodeURIComponent(delBtn.dataset.schedDel)}`, { method: 'DELETE' });
          showToast('定时任务已删除', 'ok');
          await loadSchedules();
        } catch (err) { showToast(err.message, 'error'); }
      }
    });

    // Rules: categories CRUD, reset & Output SHA1 index
    $('btn-rules-reload').addEventListener('click', () => { loadRules(); loadOutputIndexStats(); });
    $('btn-rules-save').addEventListener('click', () => saveRules(false));
    $('btn-rules-save-recompute').addEventListener('click', () => saveRules(true));
    $('btn-sync-output-index').addEventListener('click', () => syncOutputIndex($('rule-default-output-cid').value));
    $('btn-ov-sync-index').addEventListener('click', () => syncOutputIndex(state.currentPlan ? state.currentPlan.output_root_cid : ''));

    // Ark Date Folding & External Sources bindings
    $('ark-da-mode').addEventListener('change', syncArkDateRetentionUI);
    $('btn-ark-sources-refresh').addEventListener('click', loadArkSources);
    $('ark-da-extra-sources').addEventListener('change', (e) => {
      const chk = e.target.closest('[data-ark-source-id]');
      if (!chk) return;
      const id = chk.dataset.arkSourceId;
      if (chk.checked) state.selectedExtraSourceIds.add(id);
      else state.selectedExtraSourceIds.delete(id);
    });
    $('btn-ark-da-preset7').addEventListener('click', applyArkDatePreset7);
    $('btn-ark-da-save').addEventListener('click', saveArkDateArchiveConfig);
    $('btn-ark-da-preview').addEventListener('click', previewArkDateArchive);
    $('btn-ark-da-run').addEventListener('click', runArkDateArchive);

    // V1.5 Custom Targets Manager bindings
    document.querySelectorAll('[data-manage-targets]').forEach((btn) => {
      btn.addEventListener('click', () => openTargetsModal(btn.dataset.manageTargets));
    });
    $('form-target-create').addEventListener('submit', createCustomTarget);
    $('targets-manager-list').addEventListener('click', (e) => {
      const delBtn = e.target.closest('[data-target-del]');
      if (delBtn) deleteCustomTarget(delBtn.dataset.targetDel);
    });
    $('btn-add-category').addEventListener('click', () => openCategoryModal(-1));
    $('btn-add-sub-rule').addEventListener('click', () => appendSubRuleRow('', ''));
    $('btn-reset-categories').addEventListener('click', async () => {
      if (!window.confirm('确认恢复为默认预置分类模板？（不影响已配置的 AI 语义辅助参数）')) return;
      try {
        const res = await api('/api/v1/rules/reset-categories', { method: 'POST' });
        state.rules = res;
        state.categoriesDraft = Array.isArray(res.categories) ? JSON.parse(JSON.stringify(res.categories)) : [];
        renderCategoriesList();
        syncCategorySelects();
        renderOverviewSummary();
        showToast('已恢复默认分类模板', 'ok');
      } catch (err) {
        showToast(err.message, 'error');
      }
    });

    $('categories-list').addEventListener('click', (e) => {
      const toggleBtn = e.target.closest('[data-cat-toggle]');
      if (toggleBtn) {
        const idx = Number(toggleBtn.dataset.catToggle);
        if (state.categoriesDraft[idx]) {
          state.categoriesDraft[idx].enabled = state.categoriesDraft[idx].enabled === false;
          renderCategoriesList();
        }
        return;
      }
      const editBtn = e.target.closest('[data-cat-edit]');
      if (editBtn) { openCategoryModal(Number(editBtn.dataset.catEdit)); return; }
      const delBtn = e.target.closest('[data-cat-del]');
      if (delBtn) {
        const idx = Number(delBtn.dataset.catDel);
        const target = state.categoriesDraft[idx];
        if (!target) return;
        const fallbackCount = state.categoriesDraft.filter((c) => c.mode === 'fallback').length;
        if (target.mode === 'fallback' && fallbackCount <= 1) {
          showToast('至少需要保留一个兜底待确认 (fallback) 分类', 'warn');
          return;
        }
        state.categoriesDraft.splice(idx, 1);
        renderCategoriesList();
        showToast('已从草稿移除分类，请点击「保存规则」生效', 'warn');
      }
    });

    $('form-category').addEventListener('submit', (e) => {
      e.preventDefault();
      const name = $('cat-name').value.trim();
      const targetPath = $('cat-target-path').value.trim();
      if (!name || !targetPath) { showToast('分类名称与目标目录不能为空', 'warn'); return; }
      if (targetPath.includes('..')) { showToast('目标目录前缀禁止包含 ..', 'error'); return; }

      const subRules = [];
      document.querySelectorAll('#cat-sub-rules-list .author-rule-row').forEach((row) => {
        const folder = row.querySelector('[data-sr-folder]').value.trim();
        const keywords = splitTokens(row.querySelector('[data-sr-keywords]').value);
        if (folder && keywords.length > 0) subRules.push({ folder, keywords });
      });

      const entry = {
        id: $('cat-edit-id').value || `cat_custom_${Date.now()}`,
        name,
        target_path: targetPath,
        mode: $('cat-mode').value,
        default_action: $('cat-default-action').value,
        priority: Math.min(999, Math.max(1, Number($('cat-priority').value) || 60)),
        enabled: $('cat-enabled').checked,
        builtin: $('cat-edit-builtin').value === 'true',
        keywords: splitTokens($('cat-keywords').value),
        extensions: splitTokens($('cat-extensions').value),
        sub_rules: subRules,
      };
      const idx = Number($('cat-edit-index').value);
      if (idx >= 0 && idx < state.categoriesDraft.length) state.categoriesDraft[idx] = entry;
      else state.categoriesDraft.push(entry);

      closeModal('modal-category');
      renderCategoriesList();
      showToast('分类已暂存，请点击「保存规则」落盘', 'ok');
    });

    // Auth modal
    const openAuth = () => { $('auth-token-input').value = getToken(); openModal('modal-auth'); };
    $('btn-sidebar-auth').addEventListener('click', openAuth);
    $('btn-topbar-auth').addEventListener('click', openAuth);
    $('btn-auth-clear').addEventListener('click', () => { setToken(''); $('auth-token-input').value = ''; showToast('已清除本地访问令牌', 'warn'); });
    $('form-auth').addEventListener('submit', async (e) => {
      e.preventDefault();
      setToken($('auth-token-input').value.trim());
      closeModal('modal-auth');
      await initData();
      showToast('访问令牌已更新', 'ok');
    });

    document.addEventListener('visibilitychange', () => {
      if (!document.hidden) {
        loadStatus();
        if (state.activeRunId) pollActiveRun();
      }
    });
  }

  async function initData() {
    await Promise.all([loadStatus(), loadRules(), loadOutputIndexStats()]);
    await loadPlans();
  }

  async function boot() {
    initTheme();
    if (document.documentElement.classList.contains('is-embedded')) {
      window.addEventListener('message', (e) => {
        if (e.origin !== window.location.origin || !e.data || typeof e.data !== 'object') return;
        if (e.data.type === 'ark-theme' && (e.data.theme === 'light' || e.data.theme === 'dark')) {
          applyTheme(e.data.theme);
        } else if (e.data.type === 'ark-archiver-activate') {
          loadStatus();
        } else if (e.data.type === 'ark-archiver-open-scan') {
          const btn = $('btn-open-scan');
          if (btn) btn.click();
        }
      });
    }
    bindEvents();
    await initData();
    state.statusTimer = window.setInterval(() => {
      if (!document.hidden) loadStatus();
    }, 12000);
  }

  document.addEventListener('DOMContentLoaded', boot);
})();
