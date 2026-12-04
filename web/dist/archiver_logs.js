/* Ark Main Console — Live Archiver Logs Tab inside "工作日志" */
(() => {
  'use strict';

  const MODE_ZH = { scan: '目录扫描', dry_run: '安全预演', exec: '正式归档', rollback: '安全回滚' };
  const STATUS_ZH = { queued: '排队中', running: '执行中', done: '已完成', failed: '失败', cancelled: '已中止' };
  let expandedRunId = '';
  let pollTimer = null;

  function escHtml(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function fmtTs(ts) {
    if (!ts) return '-';
    try {
      const d = new Date(Number(ts) * 1000);
      return d.toLocaleString('zh-CN', { hour12: false });
    } catch { return String(ts); }
  }

  function mountArchiverLogTab() {
    const viewLogs = document.getElementById('view-logs');
    if (!viewLogs || document.getElementById('log-archiver-pane')) return;

    const subTabs = viewLogs.querySelector('.sub-tabs');
    if (subTabs) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'sub-tab';
      btn.dataset.sub = 'log-archiver-pane';
      btn.textContent = '整理与归档日志';
      btn.addEventListener('click', () => {
        if (typeof window.switchSubTab === 'function') {
          window.switchSubTab('logs', 'log-archiver-pane', btn);
        }
        loadArchiverLogs();
      });
      const barkBtn = subTabs.querySelector('[data-sub="log-bark-pane"]');
      if (barkBtn) subTabs.insertBefore(btn, barkBtn);
      else subTabs.appendChild(btn);
    }

    const pane = document.createElement('div');
    pane.id = 'log-archiver-pane';
    pane.className = 'sub-pane';
    pane.innerHTML = `
      <div id="archiver-live-card" class="panel" style="display:none;margin-bottom:14px;">
        <div class="panel-header">
          <h2 class="panel-title">
            <span id="archiver-live-badge" class="badge badge-info">运行中</span>
            <span id="archiver-live-stage">处理中...</span>
          </h2>
          <span id="archiver-live-meta" class="field-help mono-num"></span>
        </div>
        <div class="panel-body">
          <div class="progress-track" style="height:7px;margin-bottom:10px;">
            <div id="archiver-live-bar" class="progress-fill" style="width:12%"></div>
          </div>
          <pre id="archiver-live-console" class="wb-log-pre" style="max-height:220px;border-radius:8px;border:1px solid var(--border);"></pre>
        </div>
      </div>
      <div class="panel">
        <div class="panel-body-flush">
          <div class="table-wrap">
            <table>
              <thead><tr><th>时间</th><th>任务类型</th><th>状态</th><th>当前阶段 / 进度</th><th>操作</th></tr></thead>
              <tbody id="archiver-runs-list"><tr><td colspan="5" class="field-help">加载中...</td></tr></tbody>
            </table>
          </div>
        </div>
      </div>`;
    viewLogs.appendChild(pane);
  }

  async function loadArchiverLogs() {
    const tbody = document.getElementById('archiver-runs-list');
    const liveCard = document.getElementById('archiver-live-card');
    if (!tbody) return;
    try {
      const r = await fetch('/archiver/api/v1/runs?page=1&page_size=20');
      if (!r.ok) {
        if (liveCard) liveCard.style.display = 'none';
        tbody.innerHTML = '<tr><td colspan="5" class="field-help">整理与归档中心暂未就绪或需要访问令牌</td></tr>';
        return;
      }
      const data = await r.json();
      const items = Array.isArray(data.items) ? data.items : [];
      const active = items.find((x) => x.status === 'running' || x.status === 'queued');

      if (active && liveCard) {
        let detail = active;
        try {
          const dr = await fetch(`/archiver/api/v1/runs/${encodeURIComponent(active.run_id)}`);
          if (dr.ok) detail = await dr.json();
        } catch {}
        liveCard.style.display = '';
        document.getElementById('archiver-live-badge').textContent = `${MODE_ZH[detail.mode] || detail.mode} · ${STATUS_ZH[detail.status] || detail.status}`;
        document.getElementById('archiver-live-stage').textContent = detail.stage_label || '处理中...';
        const pct = detail.progress_total > 0 ? Math.min(100, Math.round((detail.progress_cur / detail.progress_total) * 100)) : 12;
        document.getElementById('archiver-live-meta').textContent = `进度 ${detail.progress_cur || 0}/${detail.progress_total || 0} (${pct}%)`;
        document.getElementById('archiver-live-bar').style.width = `${pct}%`;
        const pre = document.getElementById('archiver-live-console');
        const logs = Array.isArray(detail.logs) ? detail.logs : [];
        pre.textContent = logs.length ? logs.slice(-50).join('\n') : (detail.stage_label || '等待输出步骤日志...');
        pre.scrollTop = pre.scrollHeight;
      } else if (liveCard) {
        liveCard.style.display = 'none';
      }

      if (!items.length) {
        tbody.innerHTML = '<tr><td colspan="5" class="field-help">暂无整理与归档执行记录</td></tr>';
        return;
      }
      tbody.innerHTML = items.map((x) => {
        const cls = x.status === 'done' ? 'badge-ok' : x.status === 'failed' ? 'badge-err' : (x.status === 'running' || x.status === 'queued') ? 'badge-info' : 'badge-warn';
        const prog = x.progress_total > 0 ? `（${x.progress_cur || 0}/${x.progress_total}）` : '';
        const isExp = expandedRunId === x.run_id;
        const logs = Array.isArray(x.logs) ? x.logs : [];
        const errs = Array.isArray(x.errors) ? x.errors : [];
        const detailRow = isExp ? `
          <tr>
            <td colspan="5" style="padding:10px 14px;background:var(--surface-elevated);">
              <pre class="wb-log-pre" style="max-height:240px;border:1px solid var(--border);border-radius:8px;">${escHtml(logs.length ? logs.join('\n') : '暂无详细步骤日志')}</pre>
              ${errs.length ? `<pre class="wb-log-pre" style="margin-top:8px;color:var(--err);border:1px solid var(--err);border-radius:8px;">${escHtml(errs.join('\n'))}</pre>` : ''}
            </td>
          </tr>` : '';
        return `
          <tr>
            <td class="mono-num">${fmtTs(x.started_at || x.updated_at)}</td>
            <td><strong>${escHtml(MODE_ZH[x.mode] || x.mode)}</strong></td>
            <td><span class="badge ${cls}">${escHtml(STATUS_ZH[x.status] || x.status)}</span></td>
            <td>${escHtml((x.stage_label || '-') + prog)}</td>
            <td><button type="button" class="btn btn-secondary btn-sm" data-ark-run-toggle="${escHtml(x.run_id)}">${isExp ? '收起日志' : '查看步骤'}</button></td>
          </tr>${detailRow}`;
      }).join('');
    } catch {
      if (liveCard) liveCard.style.display = 'none';
      tbody.innerHTML = '<tr><td colspan="5" class="field-help">无法连接整理与归档中心日志接口</td></tr>';
    }
  }

  document.addEventListener('DOMContentLoaded', () => {
    mountArchiverLogTab();

    const viewLogs = document.getElementById('view-logs');
    if (viewLogs) {
      viewLogs.addEventListener('click', (e) => {
        const tbtn = e.target && e.target.closest ? e.target.closest('[data-ark-run-toggle]') : null;
        if (tbtn) {
          const rid = tbtn.getAttribute('data-ark-run-toggle') || '';
          expandedRunId = expandedRunId === rid ? '' : rid;
          loadArchiverLogs();
        }
      });
    }

    if (typeof window.loadLogs === 'function') {
      const origLoadLogs = window.loadLogs;
      window.loadLogs = async function wrappedLoadLogs() {
        await origLoadLogs();
        await loadArchiverLogs();
      };
    }
    if (typeof window.clearCurrentLogs === 'function') {
      const origClear = window.clearCurrentLogs;
      window.clearCurrentLogs = async function wrappedClear(btn) {
        if (document.getElementById('log-archiver-pane')?.classList.contains('active')) {
          if (typeof window.showToast === 'function') window.showToast('整理与归档日志属于审计记录，不支持一键清空');
          return;
        }
        return origClear(btn);
      };
    }

    pollTimer = window.setInterval(() => {
      if (document.hidden) return;
      const view = document.getElementById('view-logs');
      if (view && view.classList.contains('active')) {
        loadArchiverLogs();
      }
    }, 3000);
  });
})();
