/* 学生端逻辑（光源 · 互动课堂）
   组号选择 / 老师发任务后显示对应课件 iframe / 提交任务到大屏 / 暂停遮罩 / 老师批注 / 下课结束页
   —— 课本页面的答题内容都在各自的 iframe（assets/task1~4.html?mini=1）里，
      本文件只负责课堂流程和跟服务端（/api/*）的通讯。 */
(function () {
  'use strict';

  var $ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };

  /* 旧版 Android WebView（Chromium < 84）不支持 flex gap：探测后给 <html> 加标记，
     style.css 用相邻外边距兜底顶栏/操作栏的间距。 */
  (function () {
    try {
      var box = document.createElement('div');
      box.style.cssText = 'position:absolute;left:-9999px;top:0;visibility:hidden;display:flex;gap:1px;';
      var a = document.createElement('span'), b = document.createElement('span');
      a.style.cssText = b.style.cssText = 'width:1px;height:1px;flex:0 0 auto;';
      box.appendChild(a); box.appendChild(b);
      (document.body || document.documentElement).appendChild(box);
      var ok = Math.abs(b.getBoundingClientRect().left - a.getBoundingClientRect().left) > 1;
      if (box.parentNode) box.parentNode.removeChild(box);
      if (!ok) document.documentElement.className += (document.documentElement.className ? ' ' : '') + 'no-flex-gap';
    } catch (e) {}
  })();

  var GROUP_MAX = 15;                          // 15 个小组
  var TASKS = ['task1', 'task3', 'task4'];

  /* ---------- 运行时状态 ---------- */
  var group = '';                              // 本机选的组号
  var started = false;                         // 老师点过「开始上课」没有
  var paused = true;                           // 老师是否「暂停任务」（服务端初始就是 true）
  var accepting = true;                        // 老师是否还允许上传
  var view = '';                               // 老师说现在做的是哪一题（'' = 还没有任务）
  var groupConfirmed = false;                  // 服务端已经确认过本机选的组号
  var pickPending = false;                     // 选组请求在途：先别让学生提交
  var pickSeq = 0;                             // 选组请求序号：过期响应直接丢弃
  var lastVersion = -1;                        // 已应用的最新状态版本，旧响应不再回写
  var locked = { task1: false, task3: false, task4: false };   // 本题已提交 → 锁定
  var busy = { task1: false, task3: false, task4: false };     // 正在提交中
  var submittedAt = { task1: 0, task3: 0, task4: 0 };              // 本机提交成功的时间（防抖用）
  var appOk = { task1: false, task3: false, task4: false };    // 课件 iframe 的 __APP__ 是否已就绪
  var taskPage = 0;                            // 服务端下发的辨光页码（0 = 未进入/未知）
  var lastSentPage = 0;                        // 上一次下发给辨光 iframe 的页码
  var t1Prog = null;                           // 辨光当前分类页进度 {page, done, total}（F-3）
  var t1ServerLayout = null;                   // 服务端本组 task1 提交记录的 layout（刷新恢复/提交兜底）
  var t1ServerAnswer = null;                   // 服务端本组 task1 提交记录的 answer（提交兜底）
  var t1ServerGroup = '';                      // 上述缓存对应的组号
  var t1RestoredDoc = null;                    // 已处理过刷新恢复的 iframe document（重载即换新对象）
  var stateLoaded = false;                     // 是否已收到过服务端状态
  var finishedShown = false;
  var LAST_SIG = '__init__';                   // 界面状态签名，变了才重绘

  var num = function (t) { return t.slice(4); };            // 'task3' → '3'
  var btnOf = function (t) { return document.querySelector('button[data-act="submit"][data-task="' + t + '"]'); };
  var frameOf = function (t) { return document.getElementById('stage' + num(t)); };
  var APP_OF = function (t) {
    var f = frameOf(t);
    if (!f) return null;
    try { return f.contentWindow ? f.contentWindow.__APP__ : null; } catch (e) { return null; }
  };

  /* 各任务提示语的初始文案：老师重开时恢复成它（不引入新文案） */
  var DEFAULT_HINT = {};
  TASKS.forEach(function (t) {
    var h = document.getElementById('hint' + num(t));
    if (h) DEFAULT_HINT[t] = h.textContent;
  });

  /* ============================================================
     一、组号：下拉 + 15 个组号按钮 + 这台平板的设备号
     ============================================================ */
  var sel = $('#groupSel');
  (function () {
    var h = '<option value="">— 选择组号 —</option>';
    for (var i = 1; i <= GROUP_MAX; i++) h += '<option value="' + i + '">第 ' + i + ' 组</option>';
    sel.innerHTML = h;
  })();

  /* 课次号：老师每点一次「下课」服务端就 +1。
     平板记着自己"是在第几节课选的组号"，下次进来一对比，
     课次变了就把组号作废、要求重新选（不依赖下课那一刻平板是否在线）。 */
  var MY_CLASS = '';
  try { MY_CLASS = localStorage.getItem('ic_class') || ''; } catch (e) {}
  try {
    var lastGroup = localStorage.getItem('ic_group');
    if (lastGroup) sel.value = lastGroup;
  } catch (e) {}

  /* 这台平板的身份标识（存在本机，用来防止两台平板选到同一个组号） */
  var DEV_ID = (function () {
    try {
      var d = localStorage.getItem('ic_dev');
      if (!d) {
        d = 'd' + Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
        localStorage.setItem('ic_dev', d);
      }
      return d;
    } catch (e) {
      return 'd' + Math.random().toString(36).slice(2, 10);
    }
  })();

  /* 15 个组号按钮网格 */
  var pickGrid = $('#pickGrid');
  (function () {
    var h = '';
    for (var i = 1; i <= GROUP_MAX; i++) h += '<button class="pick-g" type="button" data-g="' + i + '">' + i + '</button>';
    if (pickGrid) pickGrid.innerHTML = h;
  })();

  function setGridDisabled(on) {
    $$('.pick-g', pickGrid || document).forEach(function (b) { b.disabled = !!on; });
  }

  if (pickGrid) {
    pickGrid.addEventListener('click', function (ev) {
      var b = ev.target && ev.target.closest ? ev.target.closest('.pick-g') : null;
      if (!b || b.disabled) return;
      if (finishedShown) return;
      sel.value = b.dataset.g;
      syncGroup();
    });
  }
  sel.addEventListener('change', function () { syncGroup(); });

  function apiPost(url, body) {
    return fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body || {})
    }).then(function (r) { return r.json(); });
  }

  /* 告诉服务端"这组就位了"；两台平板抢同一个组号时，后到的会被拒绝。
     换组时先释放旧组、重置课件清空作答，再发新组 pick；请求按序号串行，
     过期响应直接丢弃，网络失败自动指数退避重试（M-21/M-28/M-29）。 */
  function syncGroup() {
    var prev = group;
    var want = sel.value;
    var seq = ++pickSeq;
    pickPending = true;

    if (!want) {
      if (prev) apiPost('/api/kick', { group: prev }).catch(function () {});
      group = '';
      groupConfirmed = false;
      pickPending = false;
      try { localStorage.removeItem('ic_group'); } catch (e) {}
      resetForGroupChange();
      setStatus('请先选好你的组号');
      LAST_SIG = '';
      render();
      updateButtons();
      return;
    }

    var changing = !!(prev && prev !== want);
    var backup = changing ? captureLayouts() : null;   // 组号被抢时回退用
    if (changing) resetForGroupChange();               // 旧组未提交答案不能带进新组

    group = want;
    groupConfirmed = false;
    try {
      localStorage.setItem('ic_group', group);
      localStorage.setItem('ic_class', MY_CLASS);     // 记住"这是第几节课选的"
    } catch (e) {}

    setGridDisabled(true);
    LAST_SIG = '';
    render();                                          // 先显示新组的空白课件
    updateButtons();                                   // 选组在途时禁用提交
    setStatus('正在连接大屏…');
    netBar(false);

    var released = !changing;
    var attempts = 0;

    function ok() {
      if (seq !== pickSeq) return;
      pickPending = false;
      setGridDisabled(false);
      netBar(false);
      setStatus('已选择第 ' + group + ' 组，做完点「提交任务」。', true);
      LAST_SIG = '';
      render();
      updateButtons();
      pollState();
      toast('已选择第 ' + group + ' 组', 'ok');
    }

    function taken() {
      if (seq !== pickSeq) return;
      pickPending = false;
      setGridDisabled(false);
      toast('这一组已经有别的平板选了', 'bad');
      if (prev) {
        group = prev;
        sel.value = prev;
        try { localStorage.setItem('ic_group', prev); } catch (e) {}
        setStatus('已选择第 ' + prev + ' 组，做完点「提交任务」。', true);
        restoreLayouts(backup);
      } else {
        group = '';
        sel.value = '';
        try { localStorage.removeItem('ic_group'); } catch (e) {}
        resetForGroupChange();
        setStatus('请先选好你的组号');
      }
      LAST_SIG = '';
      render();
      updateButtons();
    }

    function retryOrFail() {
      if (seq !== pickSeq) return;
      attempts++;
      if (attempts <= 4) {
        netBar(true);
        setStatus('网络不稳，正在自动重试连接大屏…');
        toast('还没连上大屏，正在自动重试…', 'bad');
        setTimeout(function () { if (seq === pickSeq) attempt(); },
          Math.min(500 * Math.pow(2, attempts - 1), 4000));
        return;
      }
      // 重试用尽：服务端没有登记本组，本地也必须回到未选组状态，
      // 否则会出现界面“已选第 N 组”、服务端 picked 为空、还能提交的情况（M-29 残留）。
      pickPending = false;
      setGridDisabled(false);
      netBar(true);
      group = '';
      groupConfirmed = false;
      sel.value = '';
      try { localStorage.removeItem('ic_group'); } catch (e) {}
      resetForGroupChange();
      LAST_SIG = '';
      setStatus('选组失败，请重试');
      toast('选组失败，请重试', 'bad');
      render();                                            // group 为空 → 回到选组遮罩
      updateButtons();
    }

    function attempt() {
      if (seq !== pickSeq) return;
      var pre;
      if (released) {
        pre = Promise.resolve();
      } else {
        released = true;
        pre = apiPost('/api/kick', { group: prev }).catch(function () {});
      }
      pre.then(function () {
        if (seq !== pickSeq) return null;
        return fetch('/api/pick', {                    // 告诉大屏"这组就位了"
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ group: group, dev: DEV_ID })
        }).then(function (r) { return r.json(); });
      }).then(function (res) {
        if (seq !== pickSeq) return;                   // 过期响应
        if (res && res.ok) { ok(); return; }
        if (res && res.error === 'taken') { taken(); return; }
        retryOrFail();
      }).catch(function () {
        if (seq !== pickSeq) return;
        retryOrFail();
      });
    }

    attempt();
  }

  function checkClass(serverClass) {
    if (serverClass === undefined || serverClass === null) return;
    var s = String(serverClass);
    if (MY_CLASS === s) return;
    var had = (MY_CLASS !== '');
    MY_CLASS = s;
    try { localStorage.setItem('ic_class', s); } catch (e) {}
    if (!had) return;                                // 首帧课次晚到：只补齐，不清理 ic_group（M-39）
    try { localStorage.removeItem('ic_group'); } catch (e) {}   // 换课了，上次选的组号作废
    if (group) {
      group = '';
      sel.value = '';
      LAST_SIG = '';
      resetAllLocks();
      toast('新的一节课开始了，请重新选择组号', 'bad');
      render();
    }
  }

  /* ============================================================
     二、小工具：提示条 / 状态 / 网络提示
     ============================================================ */
  var toastTimer = null;
  function toast(msg, kind, ms) {
    var t = $('#toast');
    if (!t) return;
    t.textContent = msg;
    t.className = 'toast show' + (kind ? ' ' + kind : '');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { t.className = 'toast'; }, ms || 2200);
  }

  function netBar(on) {
    var el = $('#netBar');
    if (el) el.classList.toggle('show', !!on);
  }

  function setStatus(t, ok) {
    var el = $('#status');
    if (!el) return;                                 // 左下角状态条已按老师要求删除，这里直接跳过
    el.innerHTML = t;
    el.className = 'status' + (ok ? ' ok' : '');
  }

  function nowTime() {
    var d = new Date();
    var p = function (n) { return (n < 10 ? '0' : '') + n; };
    return p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds());
  }

  /* ============================================================
     三、遮罩：① 选组号  ② 请等老师发布任务
     ============================================================ */
  function fitMask() {
    var bar = document.querySelector('.topbar');
    var mask = $('#waitMask');
    if (bar && mask) mask.style.top = Math.round(bar.offsetHeight) + 'px';
  }

  function showWait() {
    unloadIntro();
    var ico = $('#waitIco'), title = $('#waitTitle'), sub = $('#waitSub');
    var grid = $('#pickGrid'), tip = $('#pickTip');
    // 任务四（溯光）只在教师大屏上呈现。学生刷新/断线重连/新进入时若正处在
    // 任务四，不能停在“选择组号/等发布任务”的空白等待页，要给出明确说明（M-36）。
    var task4Only = started && view === 'task4';

    if (!group) {                                    // ① 刚进来：先选组号
      if (task4Only) {
        if (ico) ico.textContent = '🌌';
        if (title) title.textContent = '老师正在使用任务四（溯光）';
        if (sub) sub.textContent = '本机不显示，请稍候；可以先选好组号，老师切回其他任务就会自动进入。';
      } else {
        if (ico) ico.textContent = '👋';
        if (title) title.textContent = '选择你们的组号';
        // 老师已经把任务发出来了，但你们还没选组号 → 提醒一句（提示条固定写规矩）
        if (sub) sub.textContent = (started && view) ? '老师已发布任务，先点一下你们组是几号' : '点一下你们组是几号';
      }
      if (grid) grid.style.display = '';
      setGridDisabled(false);
      if (tip) tip.textContent = '一个组号只能一台平板，一台平板也只选一个组号';

    } else if (task4Only) {                          // ② 老师正在用任务四：学生端不呈现
      if (ico) ico.textContent = '🌌';
      if (title) title.textContent = '老师正在使用任务四（溯光）';
      if (sub) sub.textContent = '本机不显示，请稍候。老师切回其他任务后会自动进入。';
      if (grid) grid.style.display = 'none';
      if (tip) tip.textContent = '';

    } else {                                         // ③ 选好了，但老师还没发任务
      if (ico) ico.textContent = '⏳';
      if (title) title.textContent = '请等老师发布任务';
      if (sub) sub.textContent = '第 ' + group + ' 组已经就位，老师把任务发出来，这里就会自动出现。';
      if (grid) grid.style.display = 'none';
      if (tip) tip.textContent = '';
    }
    fitMask();
    var mask = $('#waitMask');
    if (mask) mask.classList.add('show');
    // 任务区真的收起（不只是被盖住）；课件卸载前先留下作答快照（M-40）
    TASKS.forEach(unloadTask);
    $$('.tab').forEach(function (x) { x.classList.remove('active'); });
    $$('.task').forEach(function (s) { s.classList.remove('active'); });
  }

  function hideWait() {
    var mask = $('#waitMask');
    if (mask) mask.classList.remove('show');
  }

  /* ============================================================
     三·五、iframe 生命周期：卸载前用 __APP__.getLayout() 留快照，
     重新加载后再 applyLayout 还原，未提交作答不丢（M-26/M-40）。
     ============================================================ */
  var layouts = {};                // task -> 最近一次未提交的作答/摆法
  var restoreTimers = {};

  function snapshotTask(t) {
    var f = frameOf(t);
    if (!f) return;
    var src = f.getAttribute('src') || '';
    if (!src || src === 'about:blank') return;
    var app = APP_OF(t);
    if (!app || typeof app.getLayout !== 'function') return;
    try {
      var l = app.getLayout();
      if (l && typeof l === 'object') layouts[t] = l;
    } catch (e) {}
  }

  function unloadTask(t) {
    var f = frameOf(t);
    if (!f) return;
    var src = f.getAttribute('src') || '';
    if (!src || src === 'about:blank') return;
    snapshotTask(t);
    f.src = 'about:blank';
  }

  function clearSnapshots() {
    layouts = {};
    TASKS.forEach(function (t) {
      if (restoreTimers[t]) { clearInterval(restoreTimers[t]); delete restoreTimers[t]; }
    });
  }

  function restoreTask(t) {
    var l = layouts[t];
    if (l === undefined) return;
    if (restoreTimers[t]) { clearInterval(restoreTimers[t]); delete restoreTimers[t]; }
    var n = 0;
    function go() {
      var app = APP_OF(t);
      if (app && app.ready !== false && typeof app.applyLayout === 'function') {
        try { app.applyLayout(l); } catch (e) {}
        if (t === 'task1') {
          var f = frameOf('task1');
          try { if (f) t1RestoredDoc = f.contentDocument; } catch (e) {}
        }
        delete layouts[t];
        if (restoreTimers[t]) { clearInterval(restoreTimers[t]); delete restoreTimers[t]; }
        return true;
      }
      return false;
    }
    if (go()) return;
    restoreTimers[t] = setInterval(function () {
      if (go() || ++n > 80) {
        clearInterval(restoreTimers[t]);
        delete restoreTimers[t];
      }
    }, 200);
  }

  function captureLayouts() {
    var backup = {};
    TASKS.forEach(function (t) {
      var f = frameOf(t);
      if (!f) return;
      var src = f.getAttribute('src') || '';
      if (!src || src === 'about:blank') return;
      var app = APP_OF(t);
      if (app && typeof app.getLayout === 'function') {
        try { backup[t] = app.getLayout(); } catch (e) {}
      }
    });
    return backup;
  }

  function restoreLayouts(backup) {
    if (!backup) return;
    Object.keys(backup).forEach(function (t) { layouts[t] = backup[t]; restoreTask(t); });
  }

  /* 换组：清掉旧组的所有作答/锁定/保存计数，并卸载当前课件 */
  function resetForGroupChange() {
    clearSnapshots();
    t1ServerLayout = null;
    t1ServerAnswer = null;
    t1ServerGroup = '';
    t1RestoredDoc = null;
    TASKS.forEach(function (t) {
      var f = frameOf(t);
      if (f && f.getAttribute('src') && f.getAttribute('src') !== 'about:blank') {
        f.setAttribute('src', 'about:blank');
      }
    });
    unloadIntro();
    resetAllLocks();
    lastSentPage = 0;
    saveCount = {};
    LAST_SIG = '';
  }

  /* 记录服务端本组 task1 提交（仅取本组；别的组数据一律不用） */
  function updateTask1ServerRecord(subs) {
    t1ServerLayout = null;
    t1ServerAnswer = null;
    t1ServerGroup = '';
    if (!group || !subs || typeof subs !== 'object') return;
    var rec = subs['task1#' + group];
    if (!rec || typeof rec !== 'object') return;
    var lay = rec.layout;
    var ans = rec.answer;
    if (lay && typeof lay === 'object' && !Array.isArray(lay)) t1ServerLayout = lay;
    if (ans && typeof ans === 'object' && !Array.isArray(ans)) t1ServerAnswer = ans;
    t1ServerGroup = group;
  }

  /* 刷新/重进后从服务端本组 task1 记录恢复第 2/4 页分类：每个 iframe document 只下发一次。
     本地未提交快照（layouts.task1，来自切换任务）优先，由 restoreTask 还原并标记本 document；
     服务端无记录时不发消息，iframe 从空开始。 */
  function maybeRestoreTask1() {
    if (view !== 'task1') return;
    var f = frameOf('task1');
    if (!f) return;
    var src = f.getAttribute('src') || '';
    if (!src || src === 'about:blank') return;
    if (layouts.task1 !== undefined) return;
    if (!stateLoaded) return;
    var app = APP_OF('task1');
    if (!app || app.ready === false || typeof app.applyLayout !== 'function') return;
    var doc = null;
    try { doc = f.contentDocument; } catch (e) {}
    if (!doc || t1RestoredDoc === doc) return;
    t1RestoredDoc = doc;
    if (t1ServerGroup === group && t1ServerLayout) {
      try {
        f.contentWindow.postMessage({ type: 'task1-restore', layout: t1ServerLayout }, '*');
      } catch (e) {}
    }
  }

  /* 显示老师指定的那一题：只有这一题的 iframe 露出来 */
  function showTask(t) {
    // 任务四（溯光）学生端不呈现：不切换 section、不加载 iframe、页签不点亮，
    // 保持切到任务四之前的显示（上一任务视图或等待页）。
    if (t === 'task4') return;
    hideWait();
    unloadIntro();
    $$('.tab').forEach(function (x) { x.classList.toggle('active', x.dataset.tab === t); });
    $$('.task').forEach(function (s) { s.classList.toggle('active', s.id === t); });
    /* 只让当前这一题的课件加载并渲染，其余卸掉：平板上几个 3D 同时跑会卡。
       卸载前快照、重新加载后还原，老师切走再切回不丢未提交作答。 */
    TASKS.forEach(function (x) {
      var f = frameOf(x);
      if (!f) return;
      if (x === t) {
        var want = f.getAttribute('data-src') || ('assets/' + x + '.html?mini=1');
        if (!f.getAttribute('src') || f.getAttribute('src') === 'about:blank') {
          f.src = want;
          restoreTask(x);                    // 有快照就等 __APP__ 就绪后还原
        }
      } else {
        unloadTask(x);                       // 内含快照
      }
    });
  }

  /* 导入：老师已上课、还没发布任务 → 平板上同步看地球（和大屏是同一个可转动的 3D 地球） */
  function unloadIntro() {
    var fi = document.getElementById('stageIntro');
    if (fi && fi.getAttribute('src') && fi.getAttribute('src') !== 'about:blank') fi.src = 'about:blank';
  }

  function showIntro() {
    hideWait();
    $$('.tab').forEach(function (x) { x.classList.toggle('active', x.dataset.tab === 'intro'); });
    $$('.task').forEach(function (s) { s.classList.toggle('active', s.id === 'introSec'); });
    TASKS.forEach(unloadTask);            // 只让地球在跑，四个任务卸载但保留作答快照
    var fi = document.getElementById('stageIntro');
    if (fi && (!fi.getAttribute('src') || fi.getAttribute('src') === 'about:blank')) {
      fi.src = fi.getAttribute('data-src');
    }
  }

  /* 按现在的状态决定屏幕上该显示什么 */
  function render() {
    if (finishedShown) return;
    // 任务四学生端不呈现：显示专用说明遮罩，而不是留下空白/上一任务视图（M-36）
    if (!group || !started || view === 'task4') { showWait(); return; }
    if (!view) { showIntro(); return; }
    showTask(view);
  }

  /* 辨光翻页同步：学生端只可见第 2、4 页；0/1/3 不下发（学生停留在当前页）。
     iframe 还是 about:blank 时跳过，等它 load 后补发。 */
  function taskPageVisible(p) { return p === 2 || p === 4; }

  /* 辨光分类进度：按当前协议页（2=是不是光源、4=自然/人造）读 iframe 内
     S2.map / S3.map 的已分类数量（视图数据来自 __APP__.getLayout()，条目数来自
     getCatalog()）。不依赖服务端改动。 */
  function t1SameProgress(a, b) {
    if (!a || !b) return a === b;
    return a.page === b.page && a.done === b.done && a.total === b.total;
  }

  function task1ProgressFromApp() {
    if (view !== 'task1') return null;
    var app = APP_OF('task1');
    if (!app || app.ready === false) return null;
    var page = 0;
    if (typeof app.getPage === 'function') {
      try { page = Number(app.getPage()) || 0; } catch (e) {}
    }
    if (page !== 2 && page !== 4) {                // 兼容未提供 getPage 的课件：按可见页判断
      try {
        var f = frameOf('task1');
        var doc = f && f.contentDocument;
        if (doc) {
          if (doc.querySelector('#page3.on')) page = 4;
          else if (doc.querySelector('#page2.on')) page = 2;
        }
      } catch (e) {}
    }
    if (page !== 2 && page !== 4) return null;
    var total = 0;
    try {
      var cat = typeof app.getCatalog === 'function' ? app.getCatalog() : null;
      var list = cat && (page === 4 ? cat.p4 : cat.p2);
      if (list && list.length) total = list.length;
    } catch (e) {}
    if (!total) total = 8;
    var map = null;
    try {
      var lay = typeof app.getLayout === 'function' ? app.getLayout() : null;
      if (lay) map = page === 4 ? lay.map3 : lay.map;
    } catch (e) {}
    var done = 0;
    if (map && typeof map === 'object') {
      for (var k in map) {
        if (Object.prototype.hasOwnProperty.call(map, k) && map[k] != null && map[k] !== '') done++;
      }
    }
    if (done > total) done = total;
    return { page: page, done: done, total: total };
  }

  function syncTask1Progress() {
    var next = task1ProgressFromApp();
    var changed = !t1SameProgress(t1Prog, next);
    t1Prog = next;
    return changed;
  }

  function pushTaskPage(force) {
    if (view !== 'task1' || !taskPageVisible(taskPage)) return;
    var f = frameOf('task1');
    if (!f || !f.contentWindow) return;
    var src = f.getAttribute('src') || '';
    if (!src || src === 'about:blank') return;
    if (!force && taskPage === lastSentPage) return;
    try {
      f.contentWindow.postMessage({ type: 'task1-page', page: taskPage }, '*');
      lastSentPage = taskPage;
    } catch (e) {}
  }

  /* 老师在大屏上切换任务时：学生自己点不动顶栏，只能跟着走 */
  var tabBox = $('#taskTabs');
  if (tabBox) {
    tabBox.addEventListener('click', function (e) {
      e.preventDefault();                            // 顶栏只做展示，点了也没反应
    }, true);
  }

  window.addEventListener('resize', fitMask);
  window.addEventListener('orientationchange', fitMask);
  fitMask();

  /* ============================================================
     四、暂停 / 锁定
     ============================================================ */
  function applyPause() {
    TASKS.forEach(function (t) {
      var box = document.getElementById('stageBox' + num(t));
      if (box) box.classList.toggle('paused', paused);
      var cover = document.getElementById('pause' + num(t));
      if (cover) cover.classList.toggle('show', paused);
    });
    updateButtons();
  }

  /* 本题已提交 → 锁定：iframe 不能再动，提交按钮不能再点 */
  function lockTask(t) {
    locked[t] = true;
    if (!submittedAt[t]) submittedAt[t] = Date.now();
    var box = document.getElementById('stageBox' + num(t));
    if (box) box.classList.add('locked');
    var btn = btnOf(t);
    if (btn) {
      btn.disabled = true;
      if (t === 'task1') {                     // 辨光：保持「提交任务」，切浅蓝表示已提交
        btn.classList.remove('sent', 't1-ready');
        btn.classList.add('t1-sent');
        btn.textContent = '提交任务';
        btn.title = '';
      } else {
        btn.classList.remove('t1-ready', 't1-sent');
        btn.classList.add('sent');
        btn.textContent = '已上传大屏 ✅';
      }
    }
    if (t === 'task1') notifyTask1Submitted();
    var hint = document.getElementById('hint' + num(t));
    if (hint) hint.textContent = '本题已提交，老师的大屏上能看到你们组的答案了。';
    updateButtons();
  }

  /* 把辨光「已提交/重开」状态同步给 iframe 里的页内提交按钮 */
  function notifyTask1Submitted() {
    var f = frameOf('task1');
    if (!f || !f.contentWindow) return;
    var src = f.getAttribute('src') || '';
    if (!src || src === 'about:blank') return;
    try {
      f.contentWindow.postMessage({ type: 'task1-submitted', on: !!locked.task1 }, '*');
    } catch (e) {}
  }

  /* 老师清空记录 / 点「继续任务」重新开始 → 本题放开，可以再做一次 */
  function unlockTask(t) {
    locked[t] = false;
    submittedAt[t] = 0;
    var box = document.getElementById('stageBox' + num(t));
    if (box) box.classList.remove('locked');
    var btn = btnOf(t);
    if (btn) {
      btn.classList.remove('sent', 't1-sent');
      if (t === 'task1') btn.classList.add('t1-ready');
      btn.textContent = '提交任务';
      btn.title = '';
    }
    if (t === 'task1') notifyTask1Submitted();
    var hint = document.getElementById('hint' + num(t));
    if (hint) hint.textContent = DEFAULT_HINT[t] || '';   // 重开时恢复本题默认提示语
    updateButtons();
  }

  function resetAllLocks() {
    TASKS.forEach(function (t) { unlockTask(t); });
  }

  /* 所有按钮的 disabled 状态 / 文字统一在这里算：
     优先级 已提交 > 正在提交 > 课件没加载完 > 正常 */
  function updateButtons() {
    TASKS.forEach(restoreButton);
    // 保存按钮同样要跟着组号/暂停/开课状态走；正在保存时由 saveOnce 自己管
    var save = document.querySelector('button[data-act="save"][data-task="task3"]');
    if (save && save.textContent !== '保存中…') {
      save.disabled = finishedShown || paused || !started || pickPending || !group;
    }
  }

  /* iframe 里的 __APP__ 还没出现（课件还在加载）之前不让点提交 —— 否则会交上去一份空答案。
     每 0.4 秒看一次，出现后自动把按钮放开。 */
  function watchApp() {
    if (finishedShown) return;
    var changed = false;
    TASKS.forEach(function (t) {
      var app = APP_OF(t);
      var ok = !!(app && app.ready !== false);
      if (ok !== !!appOk[t]) { appOk[t] = ok; changed = true; }
    });
    if (syncTask1Progress()) changed = true;   // 分类数变化（含还原/翻页）也会同步按钮态
    maybeRestoreTask1();                       // iframe 就绪后按服务端记录恢复辨光分类
    if (changed) updateButtons();
    setTimeout(watchApp, 400);
  }


  /* ============================================================
     五、提交任务：从 iframe 的 __APP__ 里取答案 + 截图 + 排版
     ============================================================ */
  /* 任务页统一暴露 window.__APP__：
       snapshot()  → 截图 dataURL（没有就返回 ''）
       getAnswer() → 这一题学生做出来的答案（对象，随便什么结构）
       getLayout() → 排版/摆位，方便老师在大屏上还原（没有就返回 []） */
  function collect(t) {
    var app = APP_OF(t);
    var out = { ready: false, answer: {}, shot: '', layout: [] };
    if (!app) return out;                                    // 课件还没加载出来（或还没实现接口）

    out.ready = (app.ready !== false);                       // 明确说没就绪才算没就绪
    if (typeof app.snapshot === 'function') {
      try { out.shot = String(app.snapshot() || ''); } catch (e) { out.shot = ''; }
    }
    if (typeof app.getAnswer === 'function') {
      try { out.answer = app.getAnswer(); } catch (e) { out.answer = null; }
    }
    if (typeof app.getLayout === 'function') {
      try { out.layout = app.getLayout() || []; } catch (e) { out.layout = []; }
    }
    // 服务端要的是对象/数组：课件没给或者给坏了，一律退回 {} / []
    if (out.answer === null || typeof out.answer !== 'object') out.answer = {};
    // layout 可能是数组（任务一：零件位置表），也可能是对象（任务二/三/四：{page,items,strokes}），
    // 老师端 applyLayout() 要原样吃回去，所以对象不能强转成 []，只有取不到时才退回空数组。
    if (out.layout === null || typeof out.layout !== 'object') out.layout = [];
    return out;
  }

  /* 分类 map 里已放入非空值的条目数 */
  function filledEntries(map) {
    var n = 0;
    if (map && typeof map === 'object') {
      for (var k in map) {
        if (Object.prototype.hasOwnProperty.call(map, k) && map[k] != null && map[k] !== '') n++;
      }
    }
    return n;
  }

  function plainCopy(obj) {
    var out = {};
    if (obj && typeof obj === 'object') {
      for (var k in obj) {
        if (Object.prototype.hasOwnProperty.call(obj, k)) out[k] = obj[k];
      }
    }
    return out;
  }

  /* 辨光提交兜底合并：iframe 恢复失败（或尚未恢复）时本地某页 map 为空，
     不能用全 null 覆盖服务端已有记录。仅当本地整页为空时用本组服务端旧值补齐；
     已提交的一页在提交前已要求 8 幅非空，不会被旧值覆盖。 */
  function preserveTask1Payload(t1Answer, t1Layout) {
    var ans = (t1Answer && typeof t1Answer === 'object' && !Array.isArray(t1Answer)) ? t1Answer : {};
    var lay = (t1Layout && typeof t1Layout === 'object' && !Array.isArray(t1Layout)) ? t1Layout : {};
    var recLay = (t1ServerGroup === group) ? t1ServerLayout : null;
    var recAns = (t1ServerGroup === group) ? t1ServerAnswer : null;

    if (recLay) {
      ['map', 'map3'].forEach(function (k) {
        if (!lay[k] || typeof lay[k] !== 'object' || Array.isArray(lay[k])) {
          if (recLay[k] && typeof recLay[k] === 'object') lay[k] = plainCopy(recLay[k]);
        } else if (filledEntries(lay[k]) === 0 && filledEntries(recLay[k]) > 0) {
          lay[k] = plainCopy(recLay[k]);
        }
      });
    }
    if (recAns) {
      ['picks', 'classes'].forEach(function (k) {
        if (!ans[k] || typeof ans[k] !== 'object' || Array.isArray(ans[k])) {
          if (recAns[k] && typeof recAns[k] === 'object') ans[k] = plainCopy(recAns[k]);
        } else if (filledEntries(ans[k]) === 0 && filledEntries(recAns[k]) > 0) {
          ans[k] = plainCopy(recAns[k]);
        }
      });
    }
    // 由最终 layout 反推答分类，保证 answer.picks/classes 与 layout.map/map3 一致
    if (lay.map && typeof lay.map === 'object' && (!ans.picks || filledEntries(ans.picks) === 0)) {
      var picks = {};
      for (var id in lay.map) {
        if (!Object.prototype.hasOwnProperty.call(lay.map, id)) continue;
        var v = lay.map[id];
        picks[id] = (v == null || v === '') ? null : (v === 'yes' ? '光源' : '不是光源');
      }
      if (filledEntries(picks) > 0) ans.picks = picks;
    }
    if (lay.map3 && typeof lay.map3 === 'object' && (!ans.classes || filledEntries(ans.classes) === 0)) {
      var classes = {};
      for (var id3 in lay.map3) {
        if (!Object.prototype.hasOwnProperty.call(lay.map3, id3)) continue;
        var w = lay.map3[id3];
        classes[id3] = (w == null || w === '') ? null : (w === 'nat' ? '自然光源' : '人造光源');
      }
      if (filledEntries(classes) > 0) ans.classes = classes;
    }
    return { answer: ans, layout: lay };
  }


  function restoreButton(t) {
    var btn = btnOf(t);
    if (!btn) return;
    if (locked[t]) {                                        // 已提交：辨光浅蓝 +「提交任务」，其余绿色「已上传」
      if (t === 'task1') {
        btn.classList.remove('sent', 't1-ready');
        btn.classList.add('t1-sent');
        btn.textContent = '提交任务';
        btn.title = '';
      } else {
        btn.classList.remove('t1-ready', 't1-sent');
        btn.classList.add('sent');
        btn.textContent = '已上传大屏 ✅';
      }
      btn.disabled = true;
      return;
    }
    btn.classList.remove('sent', 't1-sent');
    if (t === 'task1') btn.classList.add('t1-ready');       // 辨光提交前为绿色
    if (busy[t]) {                                          // 正在提交：先别点第二下
      btn.textContent = '正在提交…';
      btn.title = '';
      btn.disabled = true;
      return;
    }
    if (t === 'task1' && appOk[t]) {                        // 辨光：未把 8 幅全部分入分类框 → 禁用并提示还差几幅
      var total = t1Prog ? t1Prog.total : 8;
      var missing = t1Prog ? (total - t1Prog.done) : total;
      if (missing > 0) {
        btn.textContent = '提交任务（还差 ' + missing + ' 幅）';
        btn.title = '还差 ' + missing + ' 幅：还有图片没有放入分类框，全部放入后才能提交';
        btn.disabled = true;
        return;
      }
    }
    btn.textContent = appOk[t] ? '提交任务' : '课件加载中…';   // 课件还没就绪 → 先别交空卷
    btn.title = '';
    // 没选到组（还在选组/选组失败）也不能提交：服务端没有登记的组不能交卷（M-29）
    btn.disabled = finishedShown || paused || !started || !appOk[t] || pickPending || !group;
  }


  /* 任务三：每点一次「保存一次」，就把现在的画面和摆法存一份，老师端能逐个翻看 */
  var saveCount = {};
  function saveOnce() {
    if (finishedShown) return;
    if (pickPending) { toast('正在连接大屏，稍等一下', 'bad'); return; }
    if (!group) { toast('请先选择组号', 'bad'); return; }
    var t = 'task3';
    if (view !== t) return;
    if (paused) { toast('老师已暂停，请听讲', 'bad'); return; }
    var d = collect(t);
    if (!d.ready) { toast('课件还在加载，稍等一下再保存', 'bad'); return; }
    var btn = document.querySelector('button[data-act="save"][data-task="' + t + '"]');
    if (btn) { btn.disabled = true; btn.textContent = '保存中…'; }
    fetch('/api/save', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ group: group, task: t, shot: d.shot, layout: d.layout, time: nowTime() })
    }).then(function (r) { return r.json(); }).then(function (res) {
      if (btn) { btn.disabled = false; }
      if (res && res.ok) {
        saveCount[t] = res.count || ((saveCount[t] || 0) + 1);
        if (btn) btn.textContent = '保存一次（已存 ' + saveCount[t] + ' 次）';
        if (res.dropped) {
          // 服务端只保留最近若干次快照；达到上限时明确告诉学生早期快照已被丢弃（M-07）
          var capMsg = '已达保存上限，最早的快照已被丢弃';
          if (res.limit) capMsg += '（最多保留 ' + res.limit + ' 次）';
          toast(capMsg, 'bad', 4200);
        } else {
          toast('已保存第 ' + saveCount[t] + ' 次', 'ok');
        }
      } else {
        if (btn) btn.textContent = '保存一次';
        toast('保存没成功，请再点一次', 'bad');
      }
    }).catch(function () {
      if (btn) { btn.disabled = false; btn.textContent = '保存一次'; }
      toast('网络不太好，请再点一次保存', 'bad');
    });
  }

  function submitTask(t) {
    if (finishedShown) return;
    if (!group) { toast('请先选择组号', 'bad'); render(); return; }
    if (!started || view !== t) { toast('老师还没发布这一题', 'bad'); return; }
    if (paused) { toast('老师已暂停，请听讲', 'bad'); return; }
    if (locked[t]) { toast('本题已经提交过了', 'bad'); return; }
    if (busy[t]) return;                                     // 正在提交，别重复点
    if (t === 'task1') {                                     // 8 幅全部分类后才能提交（F-3）
      syncTask1Progress();
      if (!t1Prog || t1Prog.done < t1Prog.total) {
        var miss = t1Prog ? (t1Prog.total - t1Prog.done) : 8;
        toast('还有 ' + miss + ' 幅图片没有分类，全部放入分类框后再提交', 'bad');
        updateButtons();
        return;
      }
    }

    busy[t] = true;
    var btn = btnOf(t);
    if (btn) { btn.disabled = true; btn.textContent = '正在提交…'; }

    send(t, 0, 0);                                           // readyRetry, netRetry
  }

  /* 取数据 → POST /api/submit。取不到数据就等一会儿再试（课件有 3D，可能还在加载）；
     网络断了静默重试，最多 2 次，不弹死框、不卡死界面。 */
  function send(t, readyTry, netTry) {
    if (finishedShown) { busy[t] = false; return; }
    var d = collect(t);
    if (!d.ready && readyTry < 3) {
      setTimeout(function () { send(t, readyTry + 1, netTry); }, 900);
      return;
    }
    if (!d.ready) {                                          // 课件一直没就绪：宁可让学生等一下，也不交空卷
      busy[t] = false;
      updateButtons();
      toast('课件还在加载，请等画完再提交', 'bad');
      return;
    }


    var payloadAnswer = d.answer, payloadLayout = d.layout;
    if (t === 'task1') {
      var merged = preserveTask1Payload(d.answer, d.layout);
      payloadAnswer = merged.answer;
      payloadLayout = merged.layout;
    }

    var body = {
      group: group,
      task: t,
      answer: payloadAnswer,
      shot: d.shot,
      layout: payloadLayout,
      time: nowTime()
    };

    fetch('/api/submit', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    }).then(function (r) { return r.json(); }).then(function (res) {
      busy[t] = false;
      netBar(false);
      if (res && res.ok) {
        onSubmitted(t, res.time);
        return;
      }
      var err = res && res.error;
      if (err === 'not_current') {                           // 老师已经切到别的任务了
        restoreButton(t);
        toast('老师已经切换到别的任务了', 'bad');
        pollState();
        return;
      }
      if (err === 'not_started') {
        restoreButton(t);
        toast('老师还没开始上课', 'bad');
        return;
      }
      restoreButton(t);
      toast('提交没成功，请再点一次', 'bad');
    }).catch(function () {
      // 网络失败：静默重试，别让学生看到报错
      if (netTry < 2) {
        netBar(true);
        setTimeout(function () { send(t, 3, netTry + 1); }, 1200 + netTry * 900);
        return;
      }
      busy[t] = false;
      restoreButton(t);
      toast('网络不太好，请再点一次提交', 'bad');
    });
  }

  function onSubmitted(t, serverTime) {
    submittedAt[t] = Date.now();
    lockTask(t);                                             // 锁定 + 按钮态（task1 不加绿色 .sent）
    if (t !== 'task1') toast('已上传大屏 ✅', 'ok');          // 辨光无真实上传，不弹该反馈
    pollState();                                             // 顺手把最新课堂状态拉一次
  }

  /* 提交按钮（四个任务各一个） */
  $$('button[data-act="save"]').forEach(function (b) {
    b.addEventListener('click', function (e) { e.preventDefault(); saveOnce(); });
  });
  $$('button[data-act="submit"]').forEach(function (b) {
    b.addEventListener('click', function () {
      if (b.disabled) return;
      submitTask(b.dataset.task);
    });
  });

  /* 辨光课件第 4 页（mini）里的页内「提交任务」按钮（旧兼容）：
     只接受 task1 自己的 iframe 发来的消息，其余来源或非辨光环节一律忽略；
     进 submitTask 后仍走 group/started/view/paused/locked/busy 的原有检查，重复消息不会重复提交。 */
  window.addEventListener('message', function (e) {
    var d = e.data;
    if (!d || d.type !== 'task1-submit') return;
    var f = frameOf('task1');
    if (!f || e.source !== f.contentWindow) return;
    if (e.origin && e.origin !== location.origin) return;
    if (view !== 'task1') return;
    submitTask('task1');
  });

  /* 辨光 iframe 每次分类/翻页后主动上报进度：放下或拖回一幅图后立刻刷新外层按钮态（F-3）。 */
  window.addEventListener('message', function (e) {
    var d = e.data;
    if (!d || d.type !== 'task1-progress') return;
    var f = frameOf('task1');
    if (!f || e.source !== f.contentWindow) return;
    if (e.origin && e.origin !== location.origin) return;
    syncTask1Progress();
    updateButtons();
  });

  /* ============================================================
     六、轮询课堂状态（老师切任务 / 暂停 / 继续 / 下课 都靠它）
     ============================================================ */
  var pollTimer = null;
  var netFail = 0;

  function schedulePoll(ms) {
    clearTimeout(pollTimer);
    pollTimer = setTimeout(pollState, ms);
  }

  function pollState() {
    if (finishedShown) return;
    // 无论 WebSocket 是否显示已连接都定期走 HTTP 拉状态：
    // 旧 WebView / 中间网络可能建连成功但丢失后续推送（半开连接），
    // 只靠 WS 会让平板永远停在旧状态（不显示暂停遮罩、不跟老师切任务）。
    fetch('/api/state', { cache: 'no-store' })
      .then(function (r) { return r.json(); })
      .then(function (st) {
        st = st || {};
        netFail = 0;
        netBar(false);
        handleState(st);
        try { applyAnnotFromState(st); } catch (e) {}     // 批注也随 HTTP 轮询兜底同步
        schedulePoll(wsOk ? 5000 : 2000);                  // WS 正常时 5 秒低频兜底，否则最多 2 秒跟上
      })
      .catch(function () {
        // 网络失败：不报错、不卡死，过一会儿自己再试（间隔慢慢拉长，最多 6 秒）
        netFail++;
        netBar(true);
        schedulePoll(Math.min(2000 * netFail, 6000));
      });
  }

  function handleState(st) {
    // 迟到的旧状态（版本更小）直接丢弃：不能把刚选的组号清掉（M-30）
    if (typeof st.version === 'number') {
      if (st.version < lastVersion) return;
      lastVersion = st.version;
    }
    if (st.finished) { showFinished(); return; }              // 老师已下课
    checkClass(st.classId);

    /* 老师点「全部退回重选」/退回本组：服务端 picked 里没有本组了。
       等本组至少被服务端确认过一次再判断，避免刚选组时的旧状态误伤。 */
    if (group) {
      var mine = st.picked && st.picked[group];
      if (mine) groupConfirmed = true;
      else if (groupConfirmed && st.started && !finishedShown) {
        groupConfirmed = false;
        group = '';
        sel.value = '';
        try { localStorage.removeItem('ic_group'); } catch (e) {}
        LAST_SIG = '';
        resetAllLocks();
        toast('老师让你们重新选择组号', 'bad');
        render();
      }
    }

    started = !!st.started;
    paused = (st.paused !== false);
    accepting = (st.accepting !== false);
    var v = (typeof st.view === 'string' && TASKS.indexOf(st.view) >= 0) ? st.view : '';
    view = started ? v : '';                                 // 没开始上课就当还没有任务
    // 旧版服务端没有 taskPage 字段 → 按 0 处理，不报错；0/3 不下发
    taskPage = (typeof st.taskPage === 'number') ? st.taskPage : 0;

    stateLoaded = true;
    updateTask1ServerRecord(st.submissions);
    syncSubmissions(st);
    applyPause();

    var sig = view + '|' + group + '|' + (started ? 1 : 0) + '|' + (paused ? 1 : 0);
    if (sig !== LAST_SIG) {
      LAST_SIG = sig;
      render();
    }
    pushTaskPage(false);                                     // 页码变了 → 下发；0/3 或未加载则跳过
    maybeRestoreTask1();
    updateButtons();
  }

  /* 辨光提交记录里 map3（第 4 页自然/人造）还没有任何分类 → 只是第 2 页提交的。
     教师把课件翻到第 4 页后，学生仍可继续分类并在第 4 页提交（同轮覆盖语义不变），
     否则第 2 页交过的组会在第 4 页被锁定、pointer-events 失效而完全无法操作。 */
  function submissionIsPage2Only(rec) {
    var lay = rec && rec.layout;
    var m = lay && typeof lay === 'object' ? lay.map3 : null;
    if (!m || typeof m !== 'object') return true;
    for (var k in m) {
      if (Object.prototype.hasOwnProperty.call(m, k) && m[k] != null && m[k] !== '') return false;
    }
    return true;
  }

  /* 本组哪些题已经交过（刷新页面、换平板回来时也能对上） */
  function syncSubmissions(st) {
    if (!group) return;
    var subs = (st && st.submissions) || {};
    TASKS.forEach(function (t) {
      var rec = subs[t + '#' + group];
      var continueOnP4 = !!(t === 'task1' && taskPage === 4 && rec && submissionIsPage2Only(rec));
      if (rec) {
        if (continueOnP4) {
          if (locked[t]) { t1Prog = null; unlockTask(t); }  // 第 2 页已提交，第 4 页放开来继续做
        } else if (!locked[t]) {
          lockTask(t);                                     // 服务端有记录 → 锁定本题
        }
      } else if (locked[t]) {
        // 记录没了（老师点「继续任务」清空重来）→ 放开来重做。
        // 刚提交完的那几秒不动，避免轮询回来的旧数据把刚锁上的又解开。
        if (!submittedAt[t] || Date.now() - submittedAt[t] > 4000) unlockTask(t);
      }
    });
  }

  /* ============================================================
     七、老师点「下课」→ 结束页
     ============================================================ */
  function showFinished() {
    if (finishedShown) return;
    finishedShown = true;
    clearTimeout(pollTimer);
    stopWsTimers();
    if (ws) { var oldWs = ws; ws = null; wsOk = false; try { oldWs.close(); } catch (e) {} }
    try { localStorage.removeItem('ic_group'); } catch (e) {}   // 下次要重新选组号
    try { localStorage.removeItem('ic_class'); } catch (e) {}   // 连课次一起清，下次进来必重选
    netBar(false);
    document.body.innerHTML =
      '<div style="display:flex;height:100vh;align-items:center;justify-content:center;'
      + 'flex-direction:column;background:#0b0f16;color:#8FA8C8;text-align:center;padding:24px;'
      + 'font:22px/2.1 system-ui,-apple-system,sans-serif">'
      + '<div style="font-size:40px;font-weight:800;color:#7EE0B8">本节课已结束，谢谢大家</div>'
      + '<div style="margin-top:6px">可以关闭这个页面了。</div>'
      + '<div style="font-size:18px;color:#5C6B85;margin-top:12px">'
      + '下节课请重新扫描大屏上的二维码进入。</div></div>';
  }

  /* ============================================================
     八、老师的批注：只显示，学生自己画不了；按 0~1 相对坐标绘制，
        窗口尺寸变了自动重绘，所以平板转屏也不会错位。
     ============================================================ */
  var annotSeq = 0;
  var annotStrokes = [];

  function paintAnnot() {
    var cv = document.getElementById('stuAnnot');
    if (!cv) return;
    // 没有笔画时隐藏整屏透明 canvas，避免常驻一个全屏合成层
    cv.style.visibility = annotStrokes.length ? 'visible' : 'hidden';
    var dpr = Math.min(window.devicePixelRatio || 1, 2);
    var w = Math.floor(window.innerWidth * dpr);
    var h = Math.floor(window.innerHeight * dpr);
    if (cv.width !== w || cv.height !== h) {
      cv.width = w;
      cv.height = h;
      cv.style.width = window.innerWidth + 'px';
      cv.style.height = window.innerHeight + 'px';
    }
    var ctx = cv.getContext('2d');
    if (!ctx) return;
    ctx.clearRect(0, 0, cv.width, cv.height);
    annotStrokes.forEach(function (st) {
      var pts = st && st.pts ? st.pts : [];
      if (!pts.length) return;
      ctx.beginPath();
      ctx.lineWidth = (st.width || 4) * dpr;
      ctx.strokeStyle = st.color || '#ff3b30';
      ctx.lineCap = 'round';
      ctx.lineJoin = 'round';
      pts.forEach(function (p, i) {
        var x = p[0] * cv.width;
        var y = p[1] * cv.height;
        if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
      });
      if (pts.length === 1) {                                // 单击留下的点
        ctx.arc(pts[0][0] * cv.width, pts[0][1] * cv.height, ctx.lineWidth / 2, 0, 6.3);
        ctx.fillStyle = ctx.strokeStyle;
        ctx.fill();
      } else {
        ctx.stroke();
      }
    });
  }

  /* 长轮询：有新笔画服务端立刻回来，没有就等一会儿。
     断了就等 1 秒再来，不刷屏、不卡界面。 */
  function annotLoop() {
    if (finishedShown) return;
    if (wsOk) { setTimeout(annotLoop, 1000); return; }     // 批注已由 WS 全量状态推送
    fetch('/api/annotAsk?after=' + annotSeq + '&locked=' + (paused ? 1 : 0), { cache: 'no-store' })
      .then(function (r) { return r.json(); })
      .then(function (res) {
        if (res && typeof res.seq === 'number') annotSeq = res.seq;
        if (res && res.strokes) { annotStrokes = res.strokes; paintAnnot(); }
        if (res && typeof res.paused === 'boolean') {         // 老师暂停时立刻盖遮罩
          paused = res.paused;
          applyPause();
        }
        setTimeout(annotLoop, 250);
      })
      .catch(function () {
        setTimeout(annotLoop, 1200);                          // 断网了，慢慢再试
      });
  }

  /* ============================================================
     八点五、WebSocket 推送：课堂状态和批注即时到达；
            连接失败时上面原有的轮询/长轮询继续工作。
     ============================================================ */
  var ws = null, wsOk = false, wsRetry = 0;
  var wsLastMsg = 0, wsPingTimer = null, wsWatchTimer = null;

  function stopWsTimers() {
    if (wsPingTimer) { clearInterval(wsPingTimer); wsPingTimer = null; }
    if (wsWatchTimer) { clearInterval(wsWatchTimer); wsWatchTimer = null; }
  }

  function startWsTimers() {
    stopWsTimers();
    wsPingTimer = setInterval(function () {
      if (ws && ws.readyState === 1) {
        try { ws.send('ping'); } catch (e) {}
      }
    }, 10000);
    // 超过 25 秒没收到任何 state/pong：视为半开连接，主动断开并回退 HTTP 轮询
    wsWatchTimer = setInterval(function () {
      if (!wsOk || !ws) return;
      if (Date.now() - wsLastMsg <= 25000) return;
      var dead = ws;
      ws = null;
      wsOk = false;
      stopWsTimers();
      try { dead.close(); } catch (e) {}
      wsRetry++;
      if (!finishedShown) pollState();
      setTimeout(connectWS, 2000);
    }, 1000);
  }

  function applyAnnotFromState(st) {
    if (!st) return;
    if (typeof st.annotSeq === 'number' && st.annotSeq !== annotSeq) {
      annotSeq = st.annotSeq;
      annotStrokes = (st.annot || []).map(function (s) {
        return { color: s.color, width: s.width, pts: s.pts };
      });
      paintAnnot();
    }
  }

  function connectWS() {
    if (finishedShown) return;
    var proto = location.protocol === 'https:' ? 'wss://' : 'ws://';
    var sock;
    try { sock = new WebSocket(proto + location.host + '/ws'); }
    catch (e) { setTimeout(connectWS, 2000); return; }
    ws = sock;
    sock.onopen = function () {
      if (ws !== sock) return;
      wsOk = true;
      wsRetry = 0;
      wsLastMsg = Date.now();
      netBar(false);
      startWsTimers();
      pollState();                         // 建连后立即 HTTP 拉一次最新状态，不依赖首条推送
    };
    sock.onmessage = function (ev) {
      if (ws !== sock) return;
      wsLastMsg = Date.now();
      var m = null;
      try { m = JSON.parse(ev.data); } catch (e) { return; }
      if (!m || m.type === 'pong') return;
      if (m.type === 'state' && m.state) {
        netBar(false);                     // 连接已恢复：收起断线提示条
        try { handleState(m.state); } catch (e) {}
        try { applyAnnotFromState(m.state); } catch (e) {}
      }
    };
    sock.onclose = function () {
      if (ws !== sock) return;
      wsOk = false; ws = null; wsRetry++;
      stopWsTimers();
      if (!finishedShown) pollState();     // 断开后立即用 HTTP 同步一次
      setTimeout(connectWS, Math.min(1000 * Math.pow(2, Math.min(wsRetry, 4)), 10000));
    };
    sock.onerror = function () { try { sock.close(); } catch (e) {} };
  }

  window.addEventListener('resize', paintAnnot);
  window.addEventListener('orientationchange', paintAnnot);

  /* ============================================================
     九、启动
     ============================================================ */
  paintAnnot();
  annotLoop();
  connectWS();
  updateButtons();
  watchApp();                                             // 盯着四个课件 iframe：就绪了才放开提交按钮
  // 辨光 iframe 首次进入/刷新/重载后补发一次当前页与提交态（消息可能早于文档就绪）
  (function () {
    var f = frameOf('task1');
    if (f) f.addEventListener('load', function () {
      pushTaskPage(true);
      notifyTask1Submitted();
      maybeRestoreTask1();
    });
  })();
  render();

  setStatus('请先选好你的组号');

  if (sel.value) {
    syncGroup();          // 上一次选过这一组的平板，刷新后自动接着用（服务端会核对设备号）
  } else {
    pollState();          // 还没选组号，也要知道老师有没有开始，好给出合适的提示
  }
})();
