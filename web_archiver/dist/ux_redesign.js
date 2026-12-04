/* Ark Archiver UX Simplification:
 * 1. Deduplicate Target Select + Manual CID across Scan / Schedule / AI Sampling
 * 2. Explicit 3-way Output Destination (Follow Global Default / In-Place / Custom)
 * 3. Centralized Default Output & Favorite Directories card in Rules
 * 4. Collapsible Advanced Options + Plain-Chinese helper hints
 */
(() => {
  'use strict';

  const IN_PLACE_SENTINEL = '__IN_PLACE__';
  const MANUAL_SENTINEL = '__MANUAL__';
  const BASE_PATH = window.location.pathname.startsWith('/archiver') ? '/archiver' : '';
  const TOKEN_KEY = 'archiver_access_token';

  let cachedTargets = [];
  let cachedDefaultOutCID = '';

  const $ = (id) => document.getElementById(id);

  function apiUrl(path) {
    if (!path) return BASE_PATH || '/';
    if (/^https?:\/\//i.test(path)) return path;
    return `${BASE_PATH}${path.startsWith('/') ? path : '/' + path}`;
  }

  function getToken() {
    try { return window.localStorage.getItem(TOKEN_KEY) || ''; } catch { return ''; }
  }

  async function apiGet(path) {
    const headers = {};
    const token = getToken();
    if (token) headers.Authorization = `Bearer ${token}`;
    const resp = await window.fetch(apiUrl(path), { headers });
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    return resp.json();
  }

  function targetNameByCID(cid) {
    if (!cid) return '';
    const hit = cachedTargets.find((t) => String(t.cid || '').trim() === String(cid).trim());
    return hit ? (hit.name || hit.target_key || cid) : '';
  }

  function formatDefaultOutLabel() {
    if (!cachedDefaultOutCID) return '跟随全局默认（当前未设，即原地整理）';
    const name = targetNameByCID(cachedDefaultOutCID);
    return name
      ? `跟随全局默认（${name} · ${cachedDefaultOutCID}）`
      : `跟随全局默认（CID: ${cachedDefaultOutCID}）`;
  }

  /* ==================== 1. Clean Target Selectors (No Duplicate CID) ==================== */
  const TARGET_PAIRS = [
    { selectId: 'scan-target-select', inputId: 'scan-target-cid', label: '扫描目标目录' },
    { selectId: 'sched-target-select', inputId: 'sched-target-cid', label: '定时整理目标目录' },
    { selectId: 'ai-cid-target-select', inputId: 'ai-cid-input', label: '采样目标目录' },
  ];

  function cleanTargetOptions(sel) {
    if (!sel) return;
    Array.from(sel.options).forEach((opt) => {
      if (opt.value === '') {
        opt.textContent = '手动输入其他 CID…';
        return;
      }
      const cleaned = opt.textContent.replace(/\s*\(CID:\s*[^)]*\)\s*$/i, '').trim();
      if (cleaned) opt.textContent = cleaned;
    });
    const emptyOpt = Array.from(sel.options).find((o) => o.value === '');
    if (emptyOpt && sel.options.length > 1) {
      sel.appendChild(emptyOpt);
    }
  }

  function syncTargetPair(pair) {
    const sel = $(pair.selectId);
    const inp = $(pair.inputId);
    if (!sel || !inp) return;
    const fieldWrap = inp.closest('.field');
    const selectedVal = sel.value;

    const badgeId = `${pair.selectId}-cid-hint`;
    let badge = $(badgeId);
    if (!badge) {
      badge = document.createElement('div');
      badge.id = badgeId;
      badge.className = 'ux-cid-badge';
      const parentField = sel.closest('.field');
      if (parentField) parentField.appendChild(badge);
    }

    if (selectedVal) {
      if (fieldWrap) fieldWrap.classList.add('ux-hidden');
      const cid = inp.value.trim();
      badge.textContent = cid ? `当前目录 CID：${cid}` : '';
      badge.classList.toggle('ux-hidden', !cid);
    } else {
      if (fieldWrap) fieldWrap.classList.remove('ux-hidden');
      badge.classList.add('ux-hidden');
    }
  }

  function initTargetPairs() {
    TARGET_PAIRS.forEach((pair) => {
      const sel = $(pair.selectId);
      const inp = $(pair.inputId);
      if (!sel || !inp) return;
      const lbl = document.querySelector(`label[for="${pair.selectId}"]`);
      if (lbl) lbl.textContent = pair.label;
      const inpLbl = document.querySelector(`label[for="${pair.inputId}"]`);
      if (inpLbl) inpLbl.textContent = '手动填写目录 CID';

      sel.addEventListener('change', () => {
        window.setTimeout(() => syncTargetPair(pair), 10);
      });
      cleanTargetOptions(sel);
      syncTargetPair(pair);
    });
  }

  /* ==================== 2. Three-Way Output Mode Selector ==================== */
  const OUTPUT_PAIRS = [
    { inputId: 'scan-output-cid', modeId: 'scan-output-mode', quickId: 'scan-output-quick' },
    { inputId: 'sched-output-cid', modeId: 'sched-output-mode', quickId: 'sched-output-quick' },
  ];

  function populateQuickOutputSelect(qSel) {
    if (!qSel) return;
    const prev = qSel.value;
    const opts = ['<option value="">-- 从已有目录快捷选择，或在下方手填 CID --</option>'];
    cachedTargets.forEach((t) => {
      if (!t.cid) return;
      opts.push(`<option value="${String(t.cid).replace(/"/g, '&quot;')}">${(t.name || t.target_key || t.cid).replace(/</g, '&lt;')}</option>`);
    });
    qSel.innerHTML = opts.join('');
    if (prev && Array.from(qSel.options).some((o) => o.value === prev)) qSel.value = prev;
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
        populateQuickOutputSelect(quickSel);
        if (inp.value && Array.from(quickSel.options).some((o) => o.value === inp.value)) {
          quickSel.value = inp.value;
        }
      }
    }
  }

  function initOutputModeSelectors() {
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
        <option value="follow_default">${formatDefaultOutLabel()}</option>
        <option value="in_place">在源目录原地整理（不移动出源目录）</option>
        <option value="custom">指定其他输出目录…</option>
      `;

      const customWrap = document.createElement('div');
      customWrap.id = `${pair.modeId}-custom-wrap`;
      customWrap.className = 'ux-hidden';
      customWrap.style.cssText = 'display:flex;flex-direction:column;gap:8px;margin-top:8px;';

      const quickSel = document.createElement('select');
      quickSel.id = pair.quickId;
      quickSel.className = 'select';
      populateQuickOutputSelect(quickSel);
      quickSel.addEventListener('change', () => {
        if (quickSel.value) inp.value = quickSel.value;
      });

      inp.placeholder = '输入目标输出目录的 115 CID';
      field.insertBefore(modeSel, inp);
      customWrap.appendChild(quickSel);
      customWrap.appendChild(inp);
      field.appendChild(customWrap);

      modeSel.addEventListener('change', () => syncOutputModeUI(pair, false));
      syncOutputModeUI(pair, true);
    });
  }

  /* ==================== 3. Centralized Default Directory Card in Rules ==================== */
  function upgradeRulesDefaultDirCard() {
    const strip = document.querySelector('#rules-pane-categories .output-lib-strip');
    const defInput = $('rule-default-output-cid');
    if (!strip || !defInput || $('ux-default-out-select')) return;

    const head = document.createElement('div');
    head.className = 'ux-dir-card-head';
    head.innerHTML = `
      <div>
        <div class="ux-dir-card-title">默认成品库与常用目录</div>
        <div class="ux-dir-card-sub">集中设置全局默认输出位置与常用扫描目录；新建扫描和定时任务默认继承这里的配置。</div>
      </div>
      <button type="button" id="ux-btn-manage-targets" class="btn btn-secondary btn-sm">管理常用目录</button>
    `;

    const defField = defInput.closest('.field');
    const defLbl = defField ? defField.querySelector('label') : null;
    if (defLbl) defLbl.textContent = '默认成品输出目录';

    const quickSel = document.createElement('select');
    quickSel.id = 'ux-default-out-select';
    quickSel.className = 'select';
    quickSel.innerHTML = '<option value="">-- 原地整理（不设默认成品库）--</option><option value="__MANUAL__">手动输入目录 CID…</option>';

    const manualWrap = document.createElement('div');
    manualWrap.id = 'ux-default-out-manual';
    manualWrap.style.marginTop = '8px';
    defInput.placeholder = '输入 115 目录 CID（留空表示默认原地整理）';

    const hint = document.createElement('div');
    hint.className = 'field-hint';
    hint.textContent = '选好后记得点右上角「保存」；已开启“跟随全局默认”的定时任务会自动同步。';

    if (defField) {
      defField.insertBefore(quickSel, defInput);
      manualWrap.appendChild(defInput);
      defField.appendChild(manualWrap);
      defField.appendChild(hint);
    }

    const bodyGrid = document.createElement('div');
    bodyGrid.className = 'ux-dir-body';
    const sideCol = document.createElement('div');
    sideCol.className = 'ux-dir-side';
    const checkBox = strip.querySelector('.check-box-control');
    const actionsBox = strip.querySelector('.output-lib-actions');
    if (defField) bodyGrid.appendChild(defField);
    if (checkBox) sideCol.appendChild(checkBox);
    if (actionsBox) sideCol.appendChild(actionsBox);
    bodyGrid.appendChild(sideCol);
    strip.innerHTML = '';
    strip.appendChild(head);
    strip.appendChild(bodyGrid);

    const manageBtn = $('ux-btn-manage-targets');
    if (manageBtn) {
      manageBtn.addEventListener('click', () => {
        const proxyBtn = document.querySelector('[data-manage-targets]');
        if (proxyBtn) proxyBtn.click();
      });
    }

    quickSel.addEventListener('change', () => {
      const v = quickSel.value;
      if (v === '') {
        defInput.value = '';
        manualWrap.classList.add('ux-hidden');
      } else if (v === MANUAL_SENTINEL) {
        manualWrap.classList.remove('ux-hidden');
        defInput.focus();
      } else {
        defInput.value = v;
        manualWrap.classList.add('ux-hidden');
      }
    });
  }

  function syncRulesDefaultDirSelect() {
    const qSel = $('ux-default-out-select');
    const defInput = $('rule-default-output-cid');
    const manualWrap = $('ux-default-out-manual');
    if (!qSel || !defInput) return;

    const cur = defInput.value.trim();
    const opts = ['<option value="">不设默认成品库（默认在源目录原地整理）</option>'];
    let matched = false;
    cachedTargets.forEach((t) => {
      if (!t.cid) return;
      const cid = String(t.cid).trim();
      if (cid === cur) matched = true;
      opts.push(`<option value="${cid.replace(/"/g, '&quot;')}">${(t.name || t.target_key || cid).replace(/</g, '&lt;')}（CID: ${cid}）</option>`);
    });
    opts.push('<option value="__MANUAL__">手动输入其他 CID…</option>');
    qSel.innerHTML = opts.join('');

    if (!cur) {
      qSel.value = '';
      if (manualWrap) manualWrap.classList.add('ux-hidden');
    } else if (matched) {
      qSel.value = cur;
      if (manualWrap) manualWrap.classList.add('ux-hidden');
    } else {
      qSel.value = MANUAL_SENTINEL;
      if (manualWrap) manualWrap.classList.remove('ux-hidden');
    }
  }

  /* ==================== 4. Collapsible Advanced Options & Plain-Chinese Hints ==================== */
  function addFieldHint(inputId, text) {
    const el = $(inputId);
    if (!el) return;
    const field = el.closest('.field');
    if (!field || field.querySelector(`[data-ux-hint="${inputId}"]`)) return;
    const div = document.createElement('div');
    div.className = 'field-hint';
    div.dataset.uxHint = inputId;
    div.textContent = text;
    field.appendChild(div);
  }

  function collapseAdvancedModalOptions() {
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
        const body = det.querySelector('.ux-adv-body');
        body.appendChild(recentField);
        body.appendChild(depthRow);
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
        const grid1 = document.createElement('div');
        grid1.className = 'form-grid-2';
        grid1.appendChild(depthField);
        grid1.appendChild(recentField);
        body.appendChild(grid1);
        body.appendChild(maxField);
        if (pauseToggle) body.appendChild(pauseToggle);
        schedForm.insertBefore(det, footer);
      }
    }

    // Make any .form-grid-2 that now has only 1 child span full width cleanly
    ['form-scan', 'form-schedule'].forEach((fid) => {
      const form = $(fid);
      if (!form) return;
      form.querySelectorAll('.form-grid-2').forEach((g) => {
        if (g.children.length <= 1) g.classList.add('ux-grid-single');
      });
    });

    const cronLbl = document.querySelector('label[for="sched-cron"]');
    if (cronLbl) cronLbl.textContent = '定时触发时间（点下方快捷选项或手填 Cron）';
    addFieldHint('sched-depth', '递归扫描的子目录层数，默认 10 层。');
    addFieldHint('scan-depth', '递归扫描的子目录层数，默认 10 层。');
    addFieldHint('rule-small-dirs', '仅对路径包含这些关键词的目录启用小视频过滤；留空则对所有目录生效。');

    addFieldHint('sched-max-items', '安全保护：单次待执行条目超过此数量时自动暂停，防止误操作大批量搬乱文件。');
    addFieldHint('scan-recent-days', '填 0 表示扫描全部；例如填 7 只扫描最近 7 天的日期目录，速度更快。');
    addFieldHint('sched-recent-days', '填 0 表示全量扫描；日常增量建议填 3~7 天。');
    addFieldHint('rule-delete-year', '早于此年份的老旧资源将直接归入“待删除”分类，等待确认清理。');
    addFieldHint('rule-strip-prefixes', '区分大小写，每行填一条（如 www.98T.la@）；开头的常见网址和 Emoji 已内置自动清除。');
    addFieldHint('rule-small-video', '小于该体积（MB）的视频将归入待清理；设为 0 表示不按体积过滤。');
    addFieldHint('rule-ad-max-mb', '仅当文件命中广告词且体积小于此上限时才判定为广告，避免误伤大体积正片。');
    addFieldHint('rule-dedup-policy', '发现内容（SHA1）完全相同的重复文件时，优先保留哪一份。');
  }

  function patchScheduleInPlaceLabel() {
    const grid = $('schedules-list');
    if (!grid) return;
    grid.querySelectorAll('.schedule-meta strong').forEach((el) => {
      if (el.textContent && el.textContent.includes(IN_PLACE_SENTINEL)) {
        el.textContent = el.textContent.replace(IN_PLACE_SENTINEL, '原地整理（独立指定）');
      }
    });
  }

  async function refreshMetadata() {
    try {
      const [tData, rData] = await Promise.all([
        apiGet('/api/v1/targets').catch(() => null),
        apiGet('/api/v1/rules').catch(() => null),
      ]);
      if (tData && Array.isArray(tData.items)) cachedTargets = tData.items;
      if (rData && 'default_output_root_cid' in rData) {
        cachedDefaultOutCID = String(rData.default_output_root_cid || '').trim();
      }
      TARGET_PAIRS.forEach((p) => {
        cleanTargetOptions($(p.selectId));
        syncTargetPair(p);
      });
      OUTPUT_PAIRS.forEach((p) => syncOutputModeUI(p, true));
      syncRulesDefaultDirSelect();
      patchScheduleInPlaceLabel();
    } catch {}
  }

  const origFetch = window.fetch.bind(window);
  window.fetch = async function uxFetch(input, init) {
    const resp = await origFetch(input, init);
    try {
      const url = typeof input === 'string' ? input : (input && input.url) || '';
      if (resp.ok && /\/api\/v1\/targets(?:\?|$)/.test(url)) {
        const cloned = resp.clone();
        cloned.json().then((d) => {
          if (d && Array.isArray(d.items)) {
            cachedTargets = d.items;
            window.setTimeout(() => {
              TARGET_PAIRS.forEach((p) => { cleanTargetOptions($(p.selectId)); syncTargetPair(p); });
              OUTPUT_PAIRS.forEach((p) => syncOutputModeUI(p, false));
              syncRulesDefaultDirSelect();
            }, 30);
          }
        }).catch(() => {});
      } else if (resp.ok && /\/api\/v1\/rules(?:\?|$)/.test(url)) {
        const cloned = resp.clone();
        cloned.json().then((r) => {
          if (r && 'default_output_root_cid' in r) {
            cachedDefaultOutCID = String(r.default_output_root_cid || '').trim();
            window.setTimeout(() => {
              OUTPUT_PAIRS.forEach((p) => syncOutputModeUI(p, false));
              syncRulesDefaultDirSelect();
            }, 30);
          }
        }).catch(() => {});
      } else if (resp.ok && /\/api\/v1\/schedules(?:\?|$)/.test(url)) {
        window.setTimeout(patchScheduleInPlaceLabel, 60);
      }
    } catch {}
    return resp;
  };

  document.addEventListener('DOMContentLoaded', () => {
    initTargetPairs();
    initOutputModeSelectors();
    upgradeRulesDefaultDirCard();
    collapseAdvancedModalOptions();
    refreshMetadata();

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
})();
