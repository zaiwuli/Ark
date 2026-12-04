/* Ark Archiver Live UX & iOS PWA Safe Confirm + Real-Time Step Log Console */
(() => {
  'use strict';

  const BASE_PATH = window.location.pathname.startsWith('/archiver') ? '/archiver' : '';
  const TOKEN_KEY = 'archiver_access_token';
  let defaultOutputCID = '';
  let activeDetailRunId = '';
  let confirmResolver = null;
  let bypassNativeConfirm = false;

  const $ = (id) => document.getElementById(id);

  function apiUrl(path) {
    if (!path) return BASE_PATH || '/';
    if (/^https?:\/\//i.test(path)) return path;
    return `${BASE_PATH}${path.startsWith('/') ? path : '/' + path}`;
  }

  function escapeHtml(str) {
    return String(str == null ? '' : str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function getToken() {
    try { return window.localStorage.getItem(TOKEN_KEY) || ''; } catch { return ''; }
  }

  async function apiJson(path, options = {}) {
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
    const text = await resp.text();
    let data = null;
    if (text) {
      try { data = JSON.parse(text); } catch { data = null; }
    }
    if (!resp.ok) {
      const msg = (data && data.error && (data.error.message || data.error)) || (data && data.message) || `HTTP ${resp.status}`;
      throw new Error(msg);
    }
    return data || {};
  }

  function injectStylesAndDom() {
    if (!$('live-ux-style')) {
      const st = document.createElement('style');
      st.id = 'live-ux-style';
      st.textContent = `
.run-banner-log {
  margin: 2px 0 0;
  padding: 8px 10px;
  max-height: 156px;
  overflow-y: auto;
  border-radius: var(--radius-md, 8px);
  background: var(--surface-console, #070B14);
  color: var(--surface-console-text, #CBD5E1);
  border: 1px solid var(--color-border-subtle, rgba(148,163,184,0.18));
  font-family: var(--font-mono, ui-monospace, monospace);
  font-size: 11.5px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-all;
}
#modal-confirm .modal { max-width: 420px; }
`;
      document.head.appendChild(st);
    }

    const banner = $('active-run-banner');
    if (banner && !$('run-banner-live-log')) {
      const pre = document.createElement('pre');
      pre.id = 'run-banner-live-log';
      pre.className = 'run-banner-log hidden';
      pre.setAttribute('aria-live', 'polite');
      banner.appendChild(pre);
    }

    if (!$('modal-confirm')) {
      const wrap = document.createElement('div');
      wrap.id = 'modal-confirm';
      wrap.className = 'modal-overlay modal-top hidden';
      wrap.setAttribute('role', 'dialog');
      wrap.setAttribute('aria-modal', 'true');
      wrap.innerHTML = `
        <div class="modal">
          <div class="modal-header">
            <h3 id="confirm-modal-title" class="modal-title">请确认操作</h3>
            <button type="button" id="confirm-modal-close" class="btn btn-ghost btn-xs btn-icon-only" aria-label="关闭">✕</button>
          </div>
          <div class="modal-body">
            <p id="confirm-modal-msg" style="margin:0;white-space:pre-line;line-height:1.6;"></p>
          </div>
          <div class="modal-footer">
            <button type="button" id="confirm-modal-cancel" class="btn btn-ghost">取消</button>
            <button type="button" id="confirm-modal-ok" class="btn btn-primary">确认</button>
          </div>
        </div>`;
      document.body.appendChild(wrap);
    }
  }

  function showConfirmModal(title, message, okText = '确认', danger = false) {
    injectStylesAndDom();
    const overlay = $('modal-confirm');
    if (confirmResolver) {
      const prev = confirmResolver;
      confirmResolver = null;
      prev(false);
    }
    $('confirm-modal-title').textContent = title || '请确认操作';
    $('confirm-modal-msg').textContent = message || '';
    const okBtn = $('confirm-modal-ok');
    okBtn.textContent = okText || '确认';
    okBtn.className = `btn ${danger ? 'btn-danger' : 'btn-primary'}`;
    overlay.classList.remove('hidden');

    return new Promise((resolve) => {
      const finish = (val) => {
        if (!confirmResolver) return;
        confirmResolver = null;
        overlay.classList.add('hidden');
        resolve(val);
      };
      confirmResolver = finish;
      okBtn.onclick = () => finish(true);
      $('confirm-modal-cancel').onclick = () => finish(false);
      $('confirm-modal-close').onclick = () => finish(false);
      overlay.onclick = (e) => { if (e.target === overlay) finish(false); };
    });
  }

  function showMiniToast(message, type = 'ok') {
    const box = $('toast-container');
    if (!box) return;
    const el = document.createElement('div');
    el.className = `toast ${type}`;
    el.textContent = message;
    box.appendChild(el);
    window.setTimeout(() => el.remove(), 3800);
  }

  function updateLiveBannerLog(run) {
    if (!run || typeof run !== 'object') return;
    injectStylesAndDom();
    const liveLogEl = $('run-banner-live-log');
    if (liveLogEl) {
      const logs = Array.isArray(run.logs) ? run.logs : [];
      const isRunning = run.status === 'running' || run.status === 'queued';
      if (logs.length > 0) {
        liveLogEl.textContent = logs.slice(-40).join('\n');
        liveLogEl.classList.remove('hidden');
        liveLogEl.scrollTop = liveLogEl.scrollHeight;
      } else if (isRunning) {
        liveLogEl.textContent = run.stage_label || '正在处理中...';
        liveLogEl.classList.remove('hidden');
      } else {
        liveLogEl.classList.add('hidden');
      }
    }
    const detailModal = $('modal-run-detail');
    if (detailModal && !detailModal.classList.contains('hidden') && activeDetailRunId && activeDetailRunId === run.run_id) {
      const logsEl = $('run-detail-logs');
      if (logsEl && Array.isArray(run.logs) && run.logs.length > 0) {
        logsEl.textContent = run.logs.join('\n');
        logsEl.scrollTop = logsEl.scrollHeight;
      }
    }
  }

  function patchScheduleOutputLabels() {
    const input = $('sched-output-cid');
    if (input) {
      input.placeholder = defaultOutputCID
        ? `留空继承规则默认 (${defaultOutputCID})`
        : '留空表示原地整理';
    }
    const grid = $('schedules-list');
    if (!grid) return;
    grid.querySelectorAll('.schedule-meta strong').forEach((el) => {
      if (el.textContent && el.textContent.includes('默认/原地')) {
        const replacement = defaultOutputCID
          ? `继承规则默认 (${defaultOutputCID})`
          : '原地整理';
        el.textContent = el.textContent.replace('默认/原地', replacement);
      }
    });
  }

  async function refreshDefaultOutputCID() {
    try {
      const r = await apiJson('/api/v1/rules');
      defaultOutputCID = (r && r.default_output_root_cid) ? String(r.default_output_root_cid).trim() : '';
      patchScheduleOutputLabels();
    } catch {}
  }

  // Observe fetch responses transparently to sync live run logs & rules default_output_root_cid
  const origFetch = window.fetch.bind(window);
  window.fetch = async function patchedFetch(input, init) {
    const resp = await origFetch(input, init);
    try {
      const url = typeof input === 'string' ? input : (input && input.url) || '';
      if (resp.ok && /\/api\/v1\/runs\/[^/?#]+$/.test(url)) {
        const cloned = resp.clone();
        cloned.json().then((run) => {
          if (run && run.run_id) {
            if ($('modal-run-detail') && !$('modal-run-detail').classList.contains('hidden')) {
              activeDetailRunId = run.run_id;
            }
            updateLiveBannerLog(run);
          }
        }).catch(() => {});
      } else if (resp.ok && /\/api\/v1\/rules(?:\?|$)/.test(url)) {
        const cloned = resp.clone();
        cloned.json().then((r) => {
          if (r && 'default_output_root_cid' in r) {
            defaultOutputCID = String(r.default_output_root_cid || '').trim();
            patchScheduleOutputLabels();
          }
        }).catch(() => {});
      } else if (resp.ok && /\/api\/v1\/schedules(?:\?|$)/.test(url)) {
        window.setTimeout(() => {
          if (!defaultOutputCID) refreshDefaultOutputCID();
          else patchScheduleOutputLabels();
        }, 60);
      }
    } catch {}
    return resp;
  };

  // Bypass native window.confirm only during verified re-dispatch after custom modal confirmation
  const origConfirm = window.confirm.bind(window);
  window.confirm = function patchedConfirm(msg) {
    if (bypassNativeConfirm) return true;
    return origConfirm(msg);
  };

  async function handleDatePreview() {
    const btn = $('btn-ark-da-preview');
    const box = $('ark-da-preview-box');
    const sumEl = $('ark-da-preview-summary');
    const listEl = $('ark-da-preview-list');
    if (btn) { btn.disabled = true; btn.textContent = '预览中...'; }
    if (box) box.classList.remove('hidden');
    if (sumEl) sumEl.innerHTML = '<span class="badge badge-info">正在扫描待折叠的日期目录...</span>';
    if (listEl) listEl.innerHTML = '<div class="text-muted text-xs">正在读取云端与本地目录结构，请稍候...</div>';
    try {
      const res = await apiJson('/api/v1/ark-date-archive/preview', { method: 'POST' });
      if (sumEl) {
        sumEl.innerHTML = `
          <span class="badge badge-ok">待折叠 ${res.move_count || 0}</span>
          <span class="badge badge-neutral">空目录 ${res.empty_count || 0}</span>
          <span class="badge badge-warn">活跃跳过 ${res.skipped_active || 0}</span>`;
      }
      const actions = Array.isArray(res.actions) ? res.actions : [];
      if (listEl) {
        listEl.innerHTML = actions.length === 0
          ? '<div class="text-muted text-xs">当前没有需要折叠的旧日期目录</div>'
          : actions.slice(0, 60).map((a) => `
            <div class="diff-item">
              <div><strong>${escapeHtml(a.action === 'delete_empty' ? '清理空目录' : '折叠归档')}</strong> · ${escapeHtml(a.source_path || a.src || a.date || '')}</div>
              ${a.dst || a.target_path ? `<div class="text-muted">→ ${escapeHtml(a.dst || a.target_path)}</div>` : ''}
            </div>`).join('');
      }
    } catch (err) {
      if (sumEl) sumEl.innerHTML = '<span class="badge badge-danger">预览失败</span>';
      if (listEl) listEl.innerHTML = `<div class="diff-item is-blocked">${escapeHtml(err.message)}</div>`;
      showMiniToast(err.message, 'error');
    } finally {
      if (btn) { btn.disabled = false; btn.textContent = '预览'; }
    }
  }

  async function handleDateRun() {
    const ok = await showConfirmModal(
      '确认立即执行日期折叠',
      '将把昨日及更早的日期目录归并到「归档区/历史归档」，并清理符合条件的空目录（进行中的任务目录会自动跳过）。',
      '立即折叠',
      false
    );
    if (!ok) return;

    const btn = $('btn-ark-da-run');
    const box = $('ark-da-preview-box');
    const sumEl = $('ark-da-preview-summary');
    const listEl = $('ark-da-preview-list');
    if (btn) { btn.disabled = true; btn.textContent = '折叠中...'; }
    if (box) box.classList.remove('hidden');
    if (sumEl) sumEl.innerHTML = '<span class="badge badge-info">正在执行日期折叠...</span>';
    if (listEl) listEl.innerHTML = '<div class="text-muted text-xs">正在扫描并移动旧日期目录，请稍候（执行明细也会同步写入工作日志）...</div>';
    try {
      const res = await apiJson('/api/v1/ark-date-archive/run', { method: 'POST' });
      if (sumEl) {
        sumEl.innerHTML = `
          <span class="badge badge-ok">已折叠 ${res.moved_count || 0}</span>
          <span class="badge badge-neutral">清理空目录 ${res.deleted_empty || 0}</span>
          <span class="badge badge-warn">跳过活跃 ${res.skipped_active || 0}</span>
          <span class="badge ${res.failed_count > 0 ? 'badge-danger' : 'badge-neutral'}">失败 ${res.failed_count || 0}</span>`;
      }
      const logs = Array.isArray(res.logs) ? res.logs : [];
      const errs = Array.isArray(res.errors) ? res.errors : [];
      if (listEl) {
        if (logs.length > 0) {
          listEl.innerHTML = `<pre class="run-banner-log" style="max-height:220px;">${escapeHtml(logs.join('\n'))}</pre>`;
        } else if (errs.length > 0) {
          listEl.innerHTML = errs.map((e) => `<div class="diff-item is-blocked">${escapeHtml(e)}</div>`).join('');
        } else {
          listEl.innerHTML = '<div class="text-muted text-xs">执行完成（当前没有需要折叠的旧日期目录）</div>';
        }
      }
      showMiniToast(`日期折叠完成：折叠 ${res.moved_count || 0} 个，清理空目录 ${res.deleted_empty || 0} 个`, res.failed_count > 0 ? 'warn' : 'ok');
    } catch (err) {
      if (sumEl) sumEl.innerHTML = '<span class="badge badge-danger">执行失败</span>';
      if (listEl) listEl.innerHTML = `<div class="diff-item is-blocked">${escapeHtml(err.message)}</div>`;
      showMiniToast(err.message, 'error');
    } finally {
      if (btn) { btn.disabled = false; btn.textContent = '立即折叠'; }
    }
  }

  function bindCaptureInterceptors() {
    const runBtn = $('btn-ark-da-run');
    if (runBtn) {
      runBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopImmediatePropagation();
        handleDateRun();
      }, true);
    }
    const prevBtn = $('btn-ark-da-preview');
    if (prevBtn) {
      prevBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopImmediatePropagation();
        handleDatePreview();
      }, true);
    }

    // Intercept other destructive buttons that rely on window.confirm (blocked in iOS PWA iframes)
    const confirmSpecs = [
      { sel: '#btn-delete-plan', title: '删除整理方案', msg: '确认删除当前整理方案及本地快照？不会影响网盘文件。', ok: '确认删除', danger: true },
      { sel: '#btn-banner-cancel', title: '中止任务', msg: '确认中止当前运行中的任务？', ok: '确认中止', danger: true },
      { sel: '#btn-reset-categories', title: '恢复默认模板', msg: '确认恢复为默认预置分类模板？（不影响已配置的 AI 语义辅助参数）', ok: '确认恢复', danger: false },
      { sel: '[data-sched-del]', title: '删除定时任务', msg: '确认删除该定时归档任务？', ok: '确认删除', danger: true },
      { sel: '[data-rollback-run]', title: '确认安全回滚', msg: '确认对该批次执行安全回滚？（仅回滚移动与改名记录，绝不触碰 115 回收站）', ok: '执行回滚', danger: true },
      { sel: '[data-target-del]', title: '删除常用目录', msg: '确认删除该自定义常用目录？（仅移除快捷入口，不影响网盘文件）', ok: '确认删除', danger: true },
    ];
    document.addEventListener('click', (e) => {
      if (bypassNativeConfirm) return;
      for (const spec of confirmSpecs) {
        const target = e.target && e.target.closest ? e.target.closest(spec.sel) : null;
        if (!target || target.disabled) continue;
        e.preventDefault();
        e.stopImmediatePropagation();
        showConfirmModal(spec.title, spec.msg, spec.ok, spec.danger).then((ok) => {
          if (!ok) return;
          bypassNativeConfirm = true;
          try { target.click(); } finally { bypassNativeConfirm = false; }
        });
        return;
      }
    }, true);
  }

  document.addEventListener('DOMContentLoaded', () => {
    injectStylesAndDom();
    bindCaptureInterceptors();
    refreshDefaultOutputCID();
  });
})();
