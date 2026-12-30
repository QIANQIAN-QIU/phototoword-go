const MIN_HEIGHT = 2.74;
const MAX_HEIGHT = 13.72;
const MAX_WIDTH = 14.75;

const api = () => window.go.main.App;
const $ = (id) => document.getElementById(id);
const els = {};

const lastInputs = { w: null, h: null, m: null };
let state = null;
let preview = { pages: [], info: '未加载图片' };
let busy = false;
let thumbToken = 0;
const thumbCache = new Map();
let resizeTimer = null;

document.querySelector('#app').innerHTML = `
  <div class="page">
    <header class="topbar">
      <div class="brand">
        <div class="brand-icon">照</div>
        <div>
          <h1>照片排版神器</h1>
          <p>自动排版照片并导出 Word / PDF · 双面打印时在照片背面标注文件名</p>
        </div>
      </div>
      <div class="status-pill" id="badge">未加载图片</div>
    </header>

    <main class="layout">
      <section class="left-col">
        <div class="panel">
          <div class="panel-head">
            <h2>输入 / 输出</h2>
            <span class="hint">选择图片文件夹后点击「加载图片」，自动套用上次保存的排版配置</span>
          </div>
          <div class="form">
            <label>
              <span>图片文件夹</span>
              <div class="input-row">
                <input id="folderInput" type="text" readonly placeholder="选择图片文件夹…" autocomplete="off" />
                <button class="ghost-btn" id="pickFolderBtn" type="button">选择文件夹</button>
                <button class="primary-btn inline" id="loadBtn" type="button">加载图片</button>
              </div>
            </label>
            <label>
              <span>输出文件</span>
              <div class="input-row">
                <input id="outputInput" type="text" placeholder="output.docx" autocomplete="off" />
                <button class="ghost-btn" id="pickOutputBtn" type="button">另存为</button>
                <button class="ghost-btn" id="syncOutputBtn" type="button">同步到文件夹</button>
              </div>
            </label>
          </div>
        </div>

        <div class="panel">
          <div class="panel-head">
            <h2>排版设置</h2>
            <span class="hint">高度直接以厘米为单位（2.74 ~ 13.72 cm）</span>
          </div>
          <div class="form">
            <div class="settings-row">
              <label class="field-inline">
                <span>最大宽度</span>
                <div class="unit-input">
                  <input id="widthInput" type="text" autocomplete="off" />
                  <em>cm</em>
                  <button class="ghost-btn" id="applyWidthBtn" type="button">应用</button>
                </div>
              </label>
              <label class="field-inline">
                <span>高度</span>
                <div class="unit-input">
                  <input id="heightInput" type="text" autocomplete="off" />
                  <em>cm</em>
                  <button class="ghost-btn" id="applyHeightBtn" type="button">应用</button>
                </div>
              </label>
              <label class="field-inline">
                <span>页边距</span>
                <div class="unit-input">
                  <input id="marginInput" type="text" autocomplete="off" />
                  <em>mm</em>
                  <button class="ghost-btn" id="applyMarginBtn" type="button">应用</button>
                </div>
              </label>
            </div>
            <div class="check-row">
              <label class="check"><input type="checkbox" id="rotateCheck" /><span>允许自动旋转</span></label>
              <label class="check"><input type="checkbox" id="duplexCheck" /><span>双面打印（照片背面印文件名）</span></label>
              <label class="check"><input type="checkbox" id="mirrorCheck" /><span>背面左右镜像</span></label>
            </div>
          </div>
        </div>

        <div class="panel">
          <div class="panel-head">
            <h2>图片列表 <span class="count" id="itemCount">0</span></h2>
            <span class="hint">点击行选择图片，点铅笔编辑单张</span>
          </div>
          <div class="image-table">
            <div class="table-head">
              <span class="col-idx">#</span>
              <span class="col-name">文件名</span>
              <span class="col-num">宽度 (cm)</span>
              <span class="col-num">高度 (cm)</span>
              <span class="col-orig">原始尺寸 (px)</span>
              <span class="col-edit"></span>
            </div>
            <div class="image-rows" id="imageRows"></div>
            <div class="empty" id="listEmpty">
              <div class="empty-icon">🖼</div>
              <div>还没有加载图片</div>
              <div class="hint">点击「加载图片」开始</div>
            </div>
          </div>
          <div class="toolbar">
            <button class="ghost-btn" id="bumpHeightUpBtn" type="button">高度 +0.5</button>
            <button class="ghost-btn" id="bumpHeightDownBtn" type="button">高度 −0.5</button>
            <button class="ghost-btn" id="bumpWidthUpBtn" type="button">宽度 +0.5</button>
            <button class="ghost-btn" id="bumpWidthDownBtn" type="button">宽度 −0.5</button>
            <span class="spacer"></span>
            <button class="ghost-btn" id="refreshBtn" type="button">刷新布局</button>
            <button class="ghost-btn" id="recognizeBtn" type="button">识别高度</button>
            <button class="ghost-btn" id="writeBackBtn" type="button">写回文件名</button>
          </div>
        </div>

        <div class="panel action-card">
          <div class="panel-head">
            <h2>导出</h2>
            <span class="tag push-tag">Word / PDF</span>
          </div>
          <div class="action-row">
            <button class="primary-btn inline" id="exportWordBtn" type="button">导出 Word</button>
            <button class="secondary-btn inline" id="exportPdfBtn" type="button">导出 PDF</button>
            <span class="spacer"></span>
            <button class="ghost-btn" id="openWordBtn" type="button">打开 Word</button>
            <button class="ghost-btn" id="openPdfBtn" type="button">打开 PDF</button>
            <button class="ghost-btn" id="saveConfigBtn" type="button">保存排版配置</button>
            <button class="ghost-btn" id="exitBtn" type="button">退出</button>
          </div>
          <div class="result" id="exportResult"></div>
        </div>
      </section>

      <section class="panel preview-panel">
        <div class="panel-head">
          <h2>实时预览</h2>
          <div class="preview-controls">
            <span class="hint" id="previewInfo">未加载图片</span>
            <label class="switch">
              <input type="checkbox" id="showBackCheck" />
              <span class="switch-track"><span class="switch-thumb"></span></span>
              <span class="switch-label">显示背面</span>
            </label>
          </div>
        </div>
        <div class="preview-list" id="previewList"></div>
      </section>
    </main>

    <footer class="footer status-bar">
      <span class="status-dot" id="statusDot"></span>
      <span class="status-text" id="statusText">就绪 · 选择图片文件夹开始</span>
      <span class="spacer"></span>
      <div class="progress"><div class="progress-fill" id="progressFill"></div></div>
      <span class="footer-hint">双面打印请选「长边翻转」</span>
    </footer>
  </div>

  <div class="modal-mask" id="modalMask">
    <div class="modal" id="modalBox"></div>
  </div>
`;

[
  'badge', 'folderInput', 'pickFolderBtn', 'loadBtn', 'outputInput', 'pickOutputBtn', 'syncOutputBtn',
  'widthInput', 'applyWidthBtn', 'heightInput', 'applyHeightBtn', 'marginInput', 'applyMarginBtn',
  'rotateCheck', 'duplexCheck', 'mirrorCheck', 'itemCount', 'imageRows', 'listEmpty',
  'bumpHeightUpBtn', 'bumpHeightDownBtn', 'bumpWidthUpBtn', 'bumpWidthDownBtn',
  'refreshBtn', 'recognizeBtn', 'writeBackBtn', 'exportWordBtn', 'exportPdfBtn',
  'openWordBtn', 'openPdfBtn', 'saveConfigBtn', 'exitBtn', 'exportResult',
  'previewInfo', 'showBackCheck', 'previewList', 'statusDot', 'statusText', 'progressFill',
  'modalMask', 'modalBox',
].forEach((id) => { els[id] = $(id); });

// ------------------------------------------------------------------ 工具函数

function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>"']/g, (c) => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;',
  }[c]));
}

function fmt2(v) {
  return Number(v || 0).toFixed(2);
}

function fmtTrim(v) {
  return String(Number(Number(v || 0).toFixed(2)));
}

function setStatus(message, ok) {
  if (!message) return;
  els.statusText.textContent = message;
  els.statusText.className = 'status-text ' + (ok ? 'ok' : 'fail');
  els.statusDot.className = 'status-dot ' + (ok ? 'ok' : 'fail');
}

function setProgress(percent) {
  const p = Math.max(0, Math.min(100, Number(percent) || 0));
  els.progressFill.style.width = p + '%';
}

function showResult(el, success, message) {
  el.textContent = message || '';
  el.className = 'result ' + (success ? 'ok' : 'fail');
}

async function invoke(method, ...args) {
  try {
    return await api()[method](...args);
  } catch (err) {
    setStatus('操作失败：' + (err && err.message ? err.message : err), false);
    return null;
  }
}

function setBusy(b) {
  busy = b;
  const noItems = !state || !(state.items || []).length;
  els.loadBtn.disabled = b;
  els.exportWordBtn.disabled = b || noItems;
  els.exportPdfBtn.disabled = b || noItems;
  els.saveConfigBtn.disabled = b || noItems;
}

// ------------------------------------------------------------------ 状态渲染

function renderBadge() {
  const items = state.items || [];
  if (!items.length) {
    els.badge.textContent = '未加载图片';
    els.badge.className = 'status-pill';
    return;
  }
  if (state.duplex) {
    els.badge.textContent = `${state.pages} 张正页 + ${state.pages} 张背面`;
  } else {
    els.badge.textContent = `${items.length} 张 / ${state.pages} 页`;
  }
  els.badge.className = 'status-pill running';
}

function renderItems() {
  const items = state.items || [];
  els.itemCount.textContent = String(items.length);
  els.listEmpty.style.display = items.length ? 'none' : 'block';
  els.imageRows.style.display = items.length ? 'block' : 'none';
  els.imageRows.innerHTML = items.map((it) => `
    <div class="image-row ${it.selected ? 'selected' : ''}" data-index="${it.index}">
      <span class="col-idx">${it.index + 1}</span>
      <span class="col-name" title="${escapeHtml(it.name)}">${escapeHtml(it.name)}</span>
      <span class="col-num">${fmt2(it.width)}</span>
      <span class="col-num strong">${fmt2(it.height)}</span>
      <span class="col-orig">${it.orig_w} × ${it.orig_h}</span>
      <span class="col-edit"><button class="icon-btn" type="button" title="编辑这一张" data-edit="${it.index}">✎</button></span>
    </div>`).join('');
}

function renderState() {
  if (!state) return;
  els.folderInput.value = state.folder || '';
  els.outputInput.value = state.output || '';

  // 输入框只在后端数值变化时更新，避免覆盖用户正在输入的内容
  const w = fmtTrim(state.width_input);
  const h = fmt2(state.height_input);
  const m = Number(state.margin_input || 0).toFixed(1);
  if (w !== lastInputs.w) { els.widthInput.value = w; lastInputs.w = w; }
  if (h !== lastInputs.h) { els.heightInput.value = h; lastInputs.h = h; }
  if (m !== lastInputs.m) { els.marginInput.value = m; lastInputs.m = m; }

  els.rotateCheck.checked = !!state.allow_rotation;
  els.duplexCheck.checked = !!state.duplex;
  els.mirrorCheck.checked = !!state.mirror;
  els.mirrorCheck.disabled = !state.duplex;
  els.showBackCheck.checked = !!state.show_back;
  els.showBackCheck.disabled = !state.duplex;

  renderBadge();
  renderItems();
  setBusy(busy);
}

async function handleResult(res, opts = {}) {
  if (!res) return null;
  if (res.state) {
    state = res.state;
    renderState();
  }
  if (res.message) setStatus(res.message, res.success);
  if (opts.resultEl) showResult(opts.resultEl, res.success, res.message);
  if (res.state && opts.refreshPreview !== false) {
    await refreshPreview();
  }
  return res;
}

// ------------------------------------------------------------------ 实时预览

function computePageWidth() {
  const w = els.previewList.clientWidth - 10;
  return Math.max(280, Math.min(560, w));
}

async function refreshPreview() {
  try {
    preview = await api().GetPreview();
  } catch (err) {
    preview = { pages: [], info: '未加载图片' };
  }
  renderPreview();
}

function renderPreview() {
  const pages = preview.pages || [];
  els.previewInfo.textContent = preview.info || '未加载图片';
  if (!state || !(state.items || []).length || !pages.length) {
    els.previewList.innerHTML = `
      <div class="empty">
        <div class="empty-icon">🖼</div>
        <div>加载图片后，这里实时显示排版效果</div>
        <div class="hint">打开「双面打印」可预览背面名称页</div>
      </div>`;
    return;
  }

  const scrollTop = els.previewList.scrollTop;
  const pageW = computePageWidth();
  const pageH = pageW * 297 / 210;
  const marginX = state.margin_cm / 21 * 100;
  const marginY = state.margin_cm / 29.7 * 100;

  const html = pages.map((page) => {
    const caption = page.kind === 'front' ? `第 ${page.front_no} 页` : `第 ${page.front_no} 页 · 背面`;
    const contentHtml = page.kind === 'front'
      ? `<div class="page-content" style="left:${marginX.toFixed(4)}%;top:${marginY.toFixed(4)}%;width:${(100 - marginX * 2).toFixed(4)}%;height:${(100 - marginY * 2).toFixed(4)}%;"></div>`
      : '';
    const itemsHtml = (page.items || []).map((it) => {
      const left = (it.x / 21 * 100).toFixed(4) + '%';
      const top = (it.y / 29.7 * 100).toFixed(4) + '%';
      const width = (it.w / 21 * 100).toFixed(4) + '%';
      const height = (it.h / 29.7 * 100).toFixed(4) + '%';
      if (page.kind === 'front') {
        const key = `${it.path}|${it.thumb_w}|${it.thumb_h}|${it.rotated ? 1 : 0}`;
        const src = thumbCache.get(key) || '';
        return `<img class="page-img ${it.selected ? 'selected' : ''}" data-index="${it.index}" ` +
          `data-thumb-key="${escapeHtml(key)}" data-path="${escapeHtml(it.path)}" ` +
          `data-tw="${it.thumb_w}" data-th="${it.thumb_h}" data-rot="${it.rotated ? 1 : 0}" ` +
          `${src ? `src="${src}"` : ''} style="left:${left};top:${top};width:${width};height:${height};" draggable="false" />`;
      }
      const fontPx = (it.font_pt / 72 * 2.54) * (pageW / 21);
      return `<div class="back-box ${it.selected ? 'selected' : ''}" data-index="${it.index}" ` +
        `style="left:${left};top:${top};width:${width};height:${height};font-size:${fontPx.toFixed(2)}px;">${escapeHtml(it.text)}</div>`;
    }).join('');
    return `
      <div class="preview-block">
        <div class="preview-caption">${caption}</div>
        <div class="preview-page ${page.kind}" style="width:${pageW}px;height:${pageH.toFixed(2)}px;">${contentHtml}${itemsHtml}</div>
      </div>`;
  }).join('');

  els.previewList.innerHTML = html;
  els.previewList.scrollTop = scrollTop;
  loadMissingThumbs();
}

async function loadMissingThumbs() {
  const imgs = Array.from(els.previewList.querySelectorAll('img.page-img'));
  const missing = new Map();
  for (const img of imgs) {
    const key = img.dataset.thumbKey;
    if (thumbCache.has(key)) {
      if (!img.getAttribute('src')) img.src = thumbCache.get(key);
      continue;
    }
    if (!missing.has(key)) {
      missing.set(key, {
        path: img.dataset.path,
        tw: Number(img.dataset.tw),
        th: Number(img.dataset.th),
        rot: img.dataset.rot === '1',
      });
    }
  }
  if (!missing.size) return;

  const token = ++thumbToken;
  await Promise.all(Array.from(missing.entries()).map(async ([key, info]) => {
    try {
      const data = await api().GetThumb(info.path, info.tw, info.th, info.rot);
      if (data) thumbCache.set(key, data);
    } catch (_) { /* 忽略单张缩略图失败 */ }
  }));
  if (token !== thumbToken) return;

  for (const img of Array.from(els.previewList.querySelectorAll('img.page-img'))) {
    const data = thumbCache.get(img.dataset.thumbKey);
    if (data && img.getAttribute('src') !== data) img.src = data;
  }
}

// ------------------------------------------------------------------ 弹窗

function openModal() {
  els.modalMask.classList.add('open');
}

function closeModal() {
  els.modalMask.classList.remove('open');
  els.modalBox.innerHTML = '';
}

function openEditModal(index) {
  const item = (state.items || []).find((it) => it.index === index);
  if (!item) return;
  els.modalBox.innerHTML = `
    <h3>${escapeHtml(item.name)}</h3>
    <div class="modal-sub">原始尺寸 ${item.orig_w} × ${item.orig_h} px</div>
    <div class="form">
      <label>
        <span>宽度 (cm)</span>
        <input id="editWidthInput" type="text" value="${fmt2(item.width)}" autocomplete="off" />
      </label>
      <label>
        <span>高度 (cm)</span>
        <input id="editHeightInput" type="text" value="${fmt2(item.height)}" autocomplete="off" />
      </label>
      <div class="hint">宽度 1.00 ~ ${fmt2(MAX_WIDTH)} cm，高度 ${fmt2(MIN_HEIGHT)} ~ ${fmt2(MAX_HEIGHT)} cm</div>
    </div>
    <div class="modal-actions">
      <button class="ghost-btn" id="modalCancelBtn" type="button">取消</button>
      <button class="primary-btn inline" id="modalOkBtn" type="button">确定</button>
    </div>`;
  openModal();
  $('modalCancelBtn').addEventListener('click', closeModal);
  $('modalOkBtn').addEventListener('click', async () => {
    const w = $('editWidthInput').value;
    const h = $('editHeightInput').value;
    closeModal();
    const res = await invoke('EditItem', index, w, h);
    await handleResult(res);
  });
  $('editHeightInput').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') $('modalOkBtn').click();
  });
}

function openConfirmModal(title, message, onYes) {
  els.modalBox.innerHTML = `
    <h3>${escapeHtml(title)}</h3>
    <div class="modal-sub">${escapeHtml(message)}</div>
    <div class="modal-actions">
      <button class="ghost-btn" id="modalCancelBtn" type="button">取消</button>
      <button class="primary-btn inline" id="modalOkBtn" type="button">继续</button>
    </div>`;
  openModal();
  $('modalCancelBtn').addEventListener('click', closeModal);
  $('modalOkBtn').addEventListener('click', () => {
    closeModal();
    onYes();
  });
}

// ------------------------------------------------------------------ 业务动作

async function selectItem(index) {
  const res = await invoke('SelectItem', index);
  await handleResult(res);
}

async function applyField(method, inputEl) {
  const res = await invoke(method, inputEl.value);
  await handleResult(res);
}

async function onWriteBack() {
  const res = await invoke('WriteBackNames', false);
  if (!res) return;
  if (res.confirm) {
    openConfirmModal('写回文件名', res.confirm_message, async () => {
      const done = await invoke('WriteBackNames', true);
      await handleResult(done);
    });
    return;
  }
  await handleResult(res);
}

async function syncOutputField() {
  try {
    const res = await api().SetOutput(els.outputInput.value.trim());
    if (res && res.state) state = res.state;
  } catch (_) { /* 忽略 */ }
}

async function doExport(kind) {
  if (busy) return;
  if (!state || !(state.items || []).length) return;
  await syncOutputField();
  setBusy(true);
  setProgress(0);
  showResult(els.exportResult, true, '');
  setStatus(kind === 'pdf' ? '正在导出 PDF…' : '正在导出 Word…', true);
  try {
    const res = await api().Export(kind);
    if (res && res.state) {
      state = res.state;
      renderState();
    }
    if (res) {
      setStatus(res.message, res.success);
      showResult(els.exportResult, res.success, res.message);
    }
    if (!res || !res.success) setProgress(0);
  } catch (err) {
    const message = '导出失败：' + (err && err.message ? err.message : err);
    setStatus(message, false);
    showResult(els.exportResult, false, message);
    setProgress(0);
  } finally {
    setBusy(false);
  }
}

async function openOutput(kind) {
  await syncOutputField();
  const res = await invoke('OpenOutput', kind);
  await handleResult(res, { refreshPreview: false });
}

// ------------------------------------------------------------------ 事件绑定

els.pickFolderBtn.addEventListener('click', async () => {
  const res = await invoke('PickFolder');
  await handleResult(res);
});

els.loadBtn.addEventListener('click', async () => {
  setProgress(0);
  const res = await invoke('LoadImages');
  await handleResult(res);
});

els.pickOutputBtn.addEventListener('click', async () => {
  await syncOutputField();
  const res = await invoke('PickOutput');
  await handleResult(res, { refreshPreview: false });
});

els.syncOutputBtn.addEventListener('click', async () => {
  const res = await invoke('SyncOutput');
  await handleResult(res, { refreshPreview: false });
});

els.outputInput.addEventListener('change', syncOutputField);

els.applyWidthBtn.addEventListener('click', () => applyField('ApplyWidth', els.widthInput));
els.applyHeightBtn.addEventListener('click', () => applyField('ApplyHeight', els.heightInput));
els.applyMarginBtn.addEventListener('click', () => applyField('ApplyMargin', els.marginInput));

els.widthInput.addEventListener('keydown', (e) => { if (e.key === 'Enter') els.applyWidthBtn.click(); });
els.heightInput.addEventListener('keydown', (e) => { if (e.key === 'Enter') els.applyHeightBtn.click(); });
els.marginInput.addEventListener('keydown', (e) => { if (e.key === 'Enter') els.applyMarginBtn.click(); });

els.rotateCheck.addEventListener('change', async () => {
  const res = await invoke('SetOption', 'allow_rotation', els.rotateCheck.checked);
  await handleResult(res);
});

els.duplexCheck.addEventListener('change', async () => {
  const res = await invoke('SetOption', 'duplex', els.duplexCheck.checked);
  await handleResult(res);
});

els.mirrorCheck.addEventListener('change', async () => {
  const res = await invoke('SetOption', 'mirror', els.mirrorCheck.checked);
  await handleResult(res);
});

els.showBackCheck.addEventListener('change', async () => {
  const res = await invoke('SetOption', 'show_back', els.showBackCheck.checked);
  await handleResult(res);
});

els.imageRows.addEventListener('click', async (event) => {
  const editBtn = event.target.closest('[data-edit]');
  if (editBtn) {
    event.stopPropagation();
    openEditModal(Number(editBtn.dataset.edit));
    return;
  }
  const row = event.target.closest('.image-row');
  if (!row) return;
  await selectItem(Number(row.dataset.index));
});

els.previewList.addEventListener('click', async (event) => {
  const el = event.target.closest('[data-index]');
  if (!el) return;
  const idx = Number(el.dataset.index);
  if (!Number.isFinite(idx) || idx < 0) return;
  await selectItem(idx);
});

els.bumpHeightUpBtn.addEventListener('click', async () => {
  await handleResult(await invoke('BumpHeight', 0.5));
});

els.bumpHeightDownBtn.addEventListener('click', async () => {
  await handleResult(await invoke('BumpHeight', -0.5));
});

els.bumpWidthUpBtn.addEventListener('click', async () => {
  await handleResult(await invoke('BumpWidth', 0.5));
});

els.bumpWidthDownBtn.addEventListener('click', async () => {
  await handleResult(await invoke('BumpWidth', -0.5));
});

els.refreshBtn.addEventListener('click', async () => {
  await handleResult(await invoke('RefreshLayout'));
});

els.recognizeBtn.addEventListener('click', async () => {
  await handleResult(await invoke('RecognizeHeights'));
});

els.writeBackBtn.addEventListener('click', onWriteBack);

els.exportWordBtn.addEventListener('click', () => doExport('docx'));
els.exportPdfBtn.addEventListener('click', () => doExport('pdf'));
els.openWordBtn.addEventListener('click', () => openOutput('docx'));
els.openPdfBtn.addEventListener('click', () => openOutput('pdf'));

els.saveConfigBtn.addEventListener('click', async () => {
  const res = await invoke('SaveConfig');
  await handleResult(res, { refreshPreview: false });
});

els.exitBtn.addEventListener('click', () => {
  try { api().CloseWindow(); } catch (_) { /* 忽略 */ }
});

els.modalMask.addEventListener('click', (event) => {
  if (event.target === els.modalMask) closeModal();
});

// ------------------------------------------------------------------ 初始化

async function init() {
  try {
    state = await api().GetState();
  } catch (err) {
    setStatus('无法连接后端：' + (err && err.message ? err.message : err), false);
    return;
  }
  renderState();
  await refreshPreview();

  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn('export:progress', (percent) => setProgress(percent));
  }
  window.addEventListener('resize', () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      if (state && (state.items || []).length) renderPreview();
    }, 120);
  });
}

init();
