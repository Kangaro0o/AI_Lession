/* 学生端逻辑（光源 · 互动课堂）
   组号选择 / 老师发任务后显示对应课件 iframe / 提交任务到大屏 / 暂停遮罩 / 老师批注 / 下课结束页
   —— 课本页面的答题内容都在各自的 iframe（assets/task1~4.html?mini=1）里，
      本文件只负责课堂流程和跟服务端（/api/*）的通讯。 */
(function () {
  'use strict';

  var $ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };

  var GROUP_MAX = 15;                          // 15 个小组
  var TASKS = ['task1', 'task3', 'task4'];

  /* ---------- 运行时状态 ---------- */
  var group = '';                              // 本机选的组号
  var started = false;                         // 老师点过「开始上课」没有
  var paused = true;                           // 老师是否「暂停任务」（服务端初始就是 true）
  var accepting = true;                        // 老师是否还允许上传
  var view = '';                               // 老师说现在做的是哪一题（'' = 还没有任务）
  var groupConfirmed = false;                  // 服务端已经确认过本机选的组号
  var locked = { task1: false, task3: false, task4: false };   // 本题已提交 → 锁定
  var busy = { task1: false, task3: false, task4: false };     // 正在提交中
  var submittedAt = { task1: 0, task3: 0, task4: 0 };              // 本机提交成功的时间（防抖用）
  var appOk = { task1: false, task3: false, task4: false };    // 课件 iframe 的 __APP__ 是否已就绪
  var taskPage = 0;                            // 服务端下发的辨光页码（0 = 未进入/未知）
  var lastSentPage = 0;                        // 上一次下发给辨光 iframe 的页码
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

  /* 告诉服务端"这组就位了"；两台平板抢同一个组号时，后到的会被拒绝 */
  function syncGroup() {
    group = sel.value;
    groupConfirmed = false;
    if (!group) {
      setStatus('请先选好你的组号');
      LAST_SIG = '';
      render();
      return;
    }
    try {
      localStorage.setItem('ic_group', group);
      localStorage.setItem('ic_class', MY_CLASS);     // 记住"这是第几节课选的"
    } catch (e) {}

    setGridDisabled(true);

    function ok() {
      setGridDisabled(false);
      setStatus('已选择第 ' + group + ' 组，做完点「提交任务」。', true);
      LAST_SIG = '';
      render();
      pollState();
      toast('已选择第 ' + group + ' 组', 'ok');
    }

    fetch('api/pick', {                            // 告诉大屏"这组就位了"
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ group: group, dev: DEV_ID })
    }).then(function (r) { return r.json(); }).then(function (res) {
      if (res && res.ok) { ok(); return; }
      if (res && res.error === 'taken') {
        // 这一组已经被别的平板选走了 → 让学生换一组
        toast('这一组已经有别的平板选了', 'bad');
        setGridDisabled(false);
        try { localStorage.removeItem('ic_group'); } catch (e) {}
        group = '';
        sel.value = '';
        LAST_SIG = '';
        setStatus('请先选好你的组号');
        render();
        return;
      }
      ok();                                          // 其它情况（比如老师还没开始）不拦着
    }).catch(function () {
      // 网络问题不拦着，界面照常走，轮询会自己重试
      setGridDisabled(false);
      netBar(true);
      ok();
    });
  }

  function checkClass(serverClass) {
    if (serverClass === undefined || serverClass === null) return;
    var s = String(serverClass);
    if (MY_CLASS === s) return;
    var had = (MY_CLASS !== '');
    MY_CLASS = s;
    try {
      localStorage.setItem('ic_class', s);
      localStorage.removeItem('ic_group');           // 换课了，上次选的组号作废
    } catch (e) {}
    if (had && group) {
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
  function toast(msg, kind) {
    var t = $('#toast');
    if (!t) return;
    t.textContent = msg;
    t.className = 'toast show' + (kind ? ' ' + kind : '');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { t.className = 'toast'; }, 2200);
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

    if (!group) {                                    // ① 刚进来：先选组号
      if (ico) ico.textContent = '👋';
      if (title) title.textContent = '选择你们的组号';
      // 老师已经把任务发出来了，但你们还没选组号 → 提醒一句（提示条固定写规矩）
      if (sub) sub.textContent = (started && view) ? '老师已发布任务，先点一下你们组是几号' : '点一下你们组是几号';
      if (grid) grid.style.display = '';
      setGridDisabled(false);
      if (tip) tip.textContent = '一个组号只能一台平板';

    } else {                                         // ② 选好了，但老师还没发任务
      if (ico) ico.textContent = '⏳';
      if (title) title.textContent = '请等老师发布任务';
      if (sub) sub.textContent = '第 ' + group + ' 组已经就位，老师把任务发出来，这里就会自动出现。';
      if (grid) grid.style.display = 'none';
      if (tip) tip.textContent = '';
    }
    fitMask();
    var mask = $('#waitMask');
    if (mask) mask.classList.add('show');
    // 任务区真的收起（不只是被盖住）
    $$('.tab').forEach(function (x) { x.classList.remove('active'); });
    $$('.task').forEach(function (s) { s.classList.remove('active'); });
  }

  function hideWait() {
    var mask = $('#waitMask');
    if (mask) mask.classList.remove('show');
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
    /* 只让当前这一题的课件加载并渲染，其余卸掉：平板上几个 3D 同时跑会卡 */
    TASKS.forEach(function (x) {
      var f = frameOf(x);
      if (!f) return;
      if (x === t) {
        var want = f.getAttribute('data-src') || ('assets/' + x + '.html?mini=1');
        if (!f.getAttribute('src') || f.getAttribute('src') === 'about:blank') f.src = want;
      } else if (f.getAttribute('src') && f.getAttribute('src') !== 'about:blank') {
        f.src = 'about:blank';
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
    TASKS.forEach(function (x) {          // 只让地球在跑，四个任务的课件全部卸掉
      var f = frameOf(x);
      if (f && f.getAttribute('src') && f.getAttribute('src') !== 'about:blank') f.src = 'about:blank';
    });
    var fi = document.getElementById('stageIntro');
    if (fi && (!fi.getAttribute('src') || fi.getAttribute('src') === 'about:blank')) {
      fi.src = fi.getAttribute('data-src');
    }
  }

  /* 按现在的状态决定屏幕上该显示什么 */
  function render() {
    if (finishedShown) return;
    if (!group || !started) { showWait(); return; }
    if (!view) { showIntro(); return; }
    showTask(view);
  }

  /* 辨光翻页同步：学生端只可见第 2、4 页；0/1/3 不下发（学生停留在当前页）。
     iframe 还是 about:blank 时跳过，等它 load 后补发。 */
  function taskPageVisible(p) { return p === 2 || p === 4; }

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


  function restoreButton(t) {
    var btn = btnOf(t);
    if (!btn) return;
    if (locked[t]) {                                        // 已提交：辨光浅蓝 +「提交任务」，其余绿色「已上传」
      if (t === 'task1') {
        btn.classList.remove('sent', 't1-ready');
        btn.classList.add('t1-sent');
        btn.textContent = '提交任务';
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
      btn.disabled = true;
      return;
    }
    btn.textContent = appOk[t] ? '提交任务' : '课件加载中…';   // 课件还没就绪 → 先别交空卷
    btn.disabled = finishedShown || paused || !started || !appOk[t];
  }


  /* 任务三：每点一次「保存一次」，就把现在的画面和摆法存一份，老师端能逐个翻看 */
  var saveCount = {};
  function saveOnce() {
    if (finishedShown) return;
    if (!group) { toast('请先选择组号', 'bad'); return; }
    var t = 'task3';
    if (view !== t) return;
    if (paused) { toast('老师已暂停，请听讲', 'bad'); return; }
    var d = collect(t);
    if (!d.ready) { toast('课件还在加载，稍等一下再保存', 'bad'); return; }
    var btn = document.querySelector('button[data-act="save"][data-task="' + t + '"]');
    if (btn) { btn.disabled = true; btn.textContent = '保存中…'; }
    fetch('api/save', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ group: group, task: t, shot: d.shot, layout: d.layout, time: nowTime() })
    }).then(function (r) { return r.json(); }).then(function (res) {
      if (btn) { btn.disabled = false; }
      if (res && res.ok) {
        saveCount[t] = res.count || ((saveCount[t] || 0) + 1);
        if (btn) btn.textContent = '保存一次（已存 ' + saveCount[t] + ' 次）';
        toast('已保存第 ' + saveCount[t] + ' 次', 'ok');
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


    var body = {
      group: group,
      task: t,
      answer: d.answer,
      shot: d.shot,
      layout: d.layout,
      time: nowTime()
    };

    fetch('api/submit', {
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

  /* 辨光课件第 4 页（mini）里的页内「提交任务」按钮：
     只接受 task1 自己的 iframe 发来的消息，其余来源或非辨光环节一律忽略；
     进 submitTask 后仍走 group/started/view/paused/locked/busy 的原有检查，重复消息不会重复提交。 */
  window.addEventListener('message', function (e) {
    var d = e.data;
    if (!d || d.type !== 'task1-submit') return;
    var f = frameOf('task1');
    if (!f || e.source !== f.contentWindow) return;
    if (view !== 'task1') return;
    submitTask('task1');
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
    if (wsOk) { schedulePoll(5000); return; }             // WebSocket 正常时只留低频兜底
    fetch('api/state', { cache: 'no-store' })
      .then(function (r) { return r.json(); })
      .then(function (st) {
        netFail = 0;
        netBar(false);
        handleState(st || {});
        schedulePoll(2000);                                  // 老师切任务后，平板最多 2 秒就跟上
      })
      .catch(function () {
        // 网络失败：不报错、不卡死，过一会儿自己再试（间隔慢慢拉长，最多 6 秒）
        netFail++;
        netBar(true);
        schedulePoll(Math.min(2000 * netFail, 6000));
      });
  }

  function handleState(st) {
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

    syncSubmissions(st);
    applyPause();

    var sig = view + '|' + group + '|' + (started ? 1 : 0) + '|' + (paused ? 1 : 0);
    if (sig !== LAST_SIG) {
      LAST_SIG = sig;
      render();
    }
    pushTaskPage(false);                                     // 页码变了 → 下发；0/3 或未加载则跳过
    updateButtons();
  }

  /* 本组哪些题已经交过（刷新页面、换平板回来时也能对上） */
  function syncSubmissions(st) {
    if (!group) return;
    var subs = (st && st.submissions) || {};
    TASKS.forEach(function (t) {
      var rec = subs[t + '#' + group];
      if (rec) {
        if (!locked[t]) lockTask(t);                         // 服务端有记录 → 锁定本题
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
      + '下一节课开始后会自动刷新进入。</div></div>';

    // 云服务器常驻：老师点「开始新一课」后自动刷新，不用学生重新扫码。
    (function waitNext() {
      setTimeout(function () {
        fetch('api/state', { cache: 'no-store' })
          .then(function (r) { return r.json(); })
          .then(function (st) { if (st && !st.finished) location.reload(); else waitNext(); })
          .catch(waitNext);
      }, 5000);
    })();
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
    fetch('api/annotAsk?after=' + annotSeq + '&locked=' + (paused ? 1 : 0), { cache: 'no-store' })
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
    // 支持反向代理前缀（例如 /classroom/）：WebSocket 跟页面同前缀。
    var wsPath = location.pathname.replace(/[^/]*$/, '') + 'ws';
    try { ws = new WebSocket(proto + location.host + wsPath); }
    catch (e) { setTimeout(connectWS, 2000); return; }
    ws.onopen = function () { wsOk = true; wsRetry = 0; netBar(false); };
    ws.onmessage = function (ev) {
      var m = null;
      try { m = JSON.parse(ev.data); } catch (e) { return; }
      if (m && m.type === 'state' && m.state) {
        netBar(false);                       // 连接已恢复：收起断线提示条
        try { handleState(m.state); } catch (e) {}
        try { applyAnnotFromState(m.state); } catch (e) {}
      }
    };
    ws.onclose = function () {
      wsOk = false; ws = null; wsRetry++;
      setTimeout(connectWS, Math.min(1000 * Math.pow(2, Math.min(wsRetry, 4)), 10000));
    };
    ws.onerror = function () { try { if (ws) ws.close(); } catch (e) {} };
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
    if (f) f.addEventListener('load', function () { pushTaskPage(true); notifyTask1Submitted(); });
  })();
  render();

  setStatus('请先选好你的组号');

  if (sel.value) {
    syncGroup();          // 上一次选过这一组的平板，刷新后自动接着用（服务端会核对设备号）
  } else {
    pollState();          // 还没选组号，也要知道老师有没有开始，好给出合适的提示
  }
})();
