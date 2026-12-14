/* 《光源》教师大屏逻辑：轮询 /api/state，四任务 iframe，点组号还原 / 多选看截图，批注、投屏、作业、下课 */
(function () {
  'use strict';
  var $ = function (s) { return document.querySelector(s); };
  var GROUP_MAX = 15;
  var TASKS = ['task1', 'task3', 'task4'];
  var TNAME = { task1: '任务二', task3: '任务三', task4: '任务四' };

  var S = {
    st: null,
    view: null,
    picked: [],
    lastSig: '',
    annotOn: false,
    erase: false,
    strokes: [],
    cur: null,
    castTimer: null,
    t1Page: 1,       // 辨光 iframe 当前协议页号（1–4），标题行灯泡据此切换行为
    autoUrl: '',     // 服务端自动选出的学生地址
    qrCands: [],     // /api/info 返回的全部候选局域网地址
    qrPort: 8100,
    qrAlt: 0         // 手动切换到的候选地址下标
  };

  function post(url, body) {
    return fetch(url, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body || {})
    }).then(function (r) { return r.json(); }).catch(function () { return { ok: false }; });
  }

  function toast(msg) {
    var t = $('#toast');
    if (!t) return;
    t.textContent = msg;
    t.classList.add('show');
    clearTimeout(toast._t);
    toast._t = setTimeout(function () { t.classList.remove('show'); }, 1800);
  }

  /* ---------------- 任务切换 ---------------- */
  function frameOf(task) { return $('#stage' + task.slice(4)); }
  function secOf(task) { return $('#sec' + task.slice(4)); }

  function ensureLoaded(task) {
    var f = frameOf(task);
    if (!f) return null;
    if (!f.getAttribute('src') || f.getAttribute('src') === 'about:blank') {
      // 任务三：教师大屏要显示右上角的“活动准备及注意事项”灯泡
      f.src = 'assets/' + task + '.html' + (task === 'task3' ? '?role=teacher' : '');
      f.addEventListener('load', function () {
        var ld = $('#load' + task.slice(4));
        if (ld) ld.classList.add('hide');
      });
    }
    return f;
  }

  function appOf(task) {
    var f = frameOf(task);
    if (!f) return null;
    try { return f.contentWindow.__APP__ || null; } catch (e) { return null; }
  }

  function withApp(task, fn) {
    ensureLoaded(task);
    var n = 0;
    function go() {
      var a = appOf(task);
      if (a && a.ready) { try { fn(a); } catch (e) {} return true; }
      return false;
    }
    if (go()) return;
    var iv = setInterval(function () {
      if (go() || ++n > 60) clearInterval(iv);
    }, 250);
  }

  function showTask(task) {
    if (TASKS.indexOf(task) < 0) return;
    S.view = task;
    // 离开辨光时收起概念卡，避免跨任务残留
    if (task !== 'task1') hideConcept();
    // 辨光：进入时默认在第 1 页（教师演示），顶部的「已提交 N 组」到第 2 页（学生分类）才显示；
    // 标题行灯泡在第 2、3、4 页显示（t1-concept），第 3 页控制思考页文本框
    if (task === 'task1') {
      S.t1Page = 1;
      var sec1t = $('#sec1');
      if (sec1t) {
        sec1t.classList.remove('t1-p2');
        sec1t.classList.remove('t1-concept');
      }
      hideConcept();
    }
    document.body.classList.remove('home');
    clearPicked();
    TASKS.forEach(function (t) {
      var sec = secOf(t);
      if (sec) sec.classList.toggle('on', t === task);
      var b = $('#ansBanner' + t.slice(4));
      if (b && t !== task) b.classList.remove('show');
    });
    unloadIntro();
    if ($('#tEmpty')) $('#tEmpty').style.display = 'none';
    TASKS.forEach(function (t) {          // 只让当前任务的课件在跑，其余卸载，免得几个 3D 同时渲染把大屏拖卡
      if (t === task) return;
      var f = frameOf(t);
      if (f && f.getAttribute('src') && f.getAttribute('src') !== 'about:blank') {
        f.setAttribute('src', 'about:blank');
        var ld = $('#load' + t.slice(4));
        if (ld) ld.classList.remove('hide');
      }
    });
    ensureLoaded(task);
    markTab(task);
    post('/api/view', { view: task });
  }

  /* ---------------- 辨光第 2/3/4 页：标题行右端的 💡 ----------------
     第 2、4 页点一下在屏幕中间显示「光源的概念」；
     第 3 页（思考页）点一下开/收 iframe 内的「都会发热，需要能量」文本框，
     按钮位置与第 2/4 页完全相同（同一个 #conceptBtn，同一标题行）。
     卡片放在辨光区里，离开辨光或翻回第 1 页就自动不显示。 */
  function hideConcept() {
    var card = $('#conceptCard'), btn = $('#conceptBtn');
    if (card) card.classList.remove('show');
    if (btn) btn.classList.remove('on');
  }

  function initConcept() {
    var sec1c = $('#sec1'), h2c = sec1c && sec1c.querySelector('h2');
    if (!h2c || $('#conceptBtn')) return;
    var btn = document.createElement('button');
    btn.type = 'button'; btn.id = 'conceptBtn'; btn.className = 'concept-btn';
    btn.setAttribute('aria-label', '灯泡');
    btn.textContent = '💡';
    h2c.appendChild(btn);

    var card = document.createElement('div');
    card.id = 'conceptCard'; card.className = 'concept-card';
    card.innerHTML = '能<b>自行</b>发光且<b>正在</b>发光的物体称为光源。';
    sec1c.appendChild(card);               // 放在辨光区里：离开辨光或翻回第 1 页就自动不显示

    btn.addEventListener('click', function () {
      if (S.t1Page === 3) {
        // 思考页：灯泡只管 iframe 内的文本框，按钮高亮跟随文本框开合
        withApp('task1', function (a) {
          if (!a.toggleThinkCard) return;
          var open = a.toggleThinkCard();
          btn.classList.toggle('on', !!open);
        });
        return;
      }
      var on = card.classList.toggle('show');
      btn.classList.toggle('on', on);
    });
    card.addEventListener('click', hideConcept);   // 点一下文本框就收起
  }

  /* ---------------- 导入：观察地球 ---------------- */
  function unloadIntro() {
    var si = $('#secIntro');
    if (si) si.classList.remove('on');
    var fi = $('#stageIntro');
    if (fi && fi.getAttribute('src') && fi.getAttribute('src') !== 'about:blank') {
      fi.setAttribute('src', 'about:blank');
      var ld = $('#loadIntro');
      if (ld) ld.classList.remove('hide');
    }
  }

  function showIntro() {
    S.view = null;
    hideConcept();
    document.body.classList.remove('home');
    clearPicked();
    TASKS.forEach(function (t) {
      var sec = secOf(t);
      if (sec) sec.classList.remove('on');
      var f = frameOf(t);
      if (f && f.getAttribute('src') && f.getAttribute('src') !== 'about:blank') {
        f.setAttribute('src', 'about:blank');
        var ld = $('#load' + t.slice(4));
        if (ld) ld.classList.remove('hide');
      }
      var b = $('#ansBanner' + t.slice(4));
      if (b) b.classList.remove('show');
    });
    var si = $('#secIntro');
    if (si) si.classList.add('on');
    post('/api/view', { view: null });        // 学生端：已上课但当前页为空 = 停在导入，平板同步看地球
    if ($('#tEmpty')) $('#tEmpty').style.display = 'none';
    Array.prototype.forEach.call(document.querySelectorAll('.t-tab[data-view]'), function (b) {
      b.classList.remove('active');
    });
    var hb = $('#homeBtn');
    if (hb) hb.classList.remove('active');
    var ib = $('#introBtn');
    if (ib) ib.classList.add('active');
    var f = $('#stageIntro');
    if (f && f.getAttribute('src') === 'about:blank') {
      // 换一个新 iframe：about:blank 残留会让它变成不透明源
      var nf = document.createElement('iframe');
      nf.id = 'stageIntro';
      nf.title = '地球昼夜';
      f.parentNode.replaceChild(nf, f);
      f = nf;
    }
    if (f && !f.getAttribute('src')) {
      var ld = $('#loadIntro');
      if (ld) ld.classList.remove('hide');
      f.onload = function () { if (ld) ld.classList.add('hide'); };
      f.src = 'assets/earth.html';
    }
  }

  function showHome() {
    S.view = null;
    hideConcept();
    clearPicked();
    document.body.classList.add('home');
    TASKS.forEach(function (t) {
      var sec = secOf(t);
      if (sec) sec.classList.remove('on');
    });
    unloadIntro();
    if ($('#tEmpty')) $('#tEmpty').style.display = 'flex';
    markTab(null);
    post('/api/view', { view: null });
  }

  function markTab(task) {
    Array.prototype.forEach.call(document.querySelectorAll('.t-tab[data-view]'), function (b) {
      b.classList.toggle('active', b.getAttribute('data-view') === task);
    });
    var hb = $('#homeBtn');
    if (hb) hb.classList.toggle('active', !task);
    var ib = $('#introBtn');
    if (ib) ib.classList.remove('active');
  }

  /* ---------------- 组号 ---------------- */
  function subOf(task, g) {
    var st = S.st;
    if (!st || !st.submissions) return null;
    return st.submissions[task + '#' + g] || null;
  }

  function groupState(task, g) {
    if (task && subOf(task, g)) return 'done';
    if (S.st && S.st.picked && S.st.picked[g]) return 'picked';
    return '';
  }

  function buildChips(box, withClick) {
    if (!box) return;
    var task = S.view;
    box.innerHTML = '';
    for (var g = 1; g <= GROUP_MAX; g++) {
      var c = document.createElement('button');
      c.className = 'gchip ' + groupState(task, g);
      c.textContent = g;
      if (S.picked.indexOf(g) >= 0) c.classList.add('sel');
      if (withClick) {
        (function (gg) {
          c.addEventListener('click', function () { onChip(gg); });
        })(g);
      }
      box.appendChild(c);
    }
  }

  function renderGroups(force) {
    var st = S.st || {};
    var sig = (S.view || '-') + '|' + S.picked.join(',') + '|' +
      Object.keys(st.picked || {}).join(',') + '|' +
      Object.keys(st.submissions || {}).join(',');
    if (!force && sig === renderGroups._sig) return;
    renderGroups._sig = sig;
    buildChips($('#homeGroups'), true);
    buildChips($('#groupBar'), true);
  }

  function onChip(g) {
    var task = S.view;
    if (!task) { toast('先点上面选一个任务'); return; }
    var rec = subOf(task, g);
    if (!rec) {
      toast('第 ' + g + ' 组还没有提交');
      return;
    }
    var i = S.picked.indexOf(g);
    if (i >= 0) S.picked.splice(i, 1);
    else {
      S.picked.push(g);
      if (S.picked.length > 4) S.picked.shift();
    }
    renderGroups();

    if (S.picked.length === 1) {
      closePop();
      showLayout(task, S.picked[0], rec);
    } else if (S.picked.length > 1) {
      hideBanner(task);
      leaveReview(task);
      showShots(task);
    } else {
      closePop();
      hideBanner(task);
      leaveReview(task);
    }
  }

  /* 退出 iframe 回放态：辨光用 exitReview（清摆法、保留当前页），其余任务沿用 reset */
  function leaveReview(task) {
    withApp(task, function (a) {
      if (a.exitReview) a.exitReview();
      else if (a.reset) a.reset();
    });
  }

  function showLayout(task, g, rec) {
    // 第二个参数 true = 单组回放态：任务二 iframe 内隐藏池图区、两个分类框占满
    withApp(task, function (a) { if (a.applyLayout) a.applyLayout(rec.layout || {}, true); });
    var b = $('#ansBanner' + task.slice(4));
    if (b) {
      var t = $('#ansTxt' + task.slice(4));
      if (t) t.textContent = '正在看第 ' + g + ' 组（' + TNAME[task] + '）';
      b.classList.add('show');
    }
    loadSaves(task, g);
  }

  /* ---------- 这一组保存过的作业：点一个就铺满大屏 ---------- */
  function loadSaves(task, g) {
    var bar = $('#savesBar');
    if (!bar) return;
    bar.innerHTML = '';
    bar.classList.remove('show');
    fetch('/api/saves?t=' + task + '&g=' + g, { cache: 'no-store' })
      .then(function (r) { return r.json(); })
      .then(function (d) {
        var items = (d && d.items) || [];
        if (!items.length || S.picked.length !== 1) return;
        var cap = document.createElement('span');
        cap.className = 'saves-cap';
        cap.textContent = '第 ' + g + ' 组保存的作业：';
        bar.appendChild(cap);
        items.forEach(function (it, idx) {
          if (!it.has) return;
          var btn = document.createElement('button');
          btn.className = 'saves-chip';
          btn.textContent = '第 ' + (idx + 1) + ' 次' + (it.time ? ' · ' + it.time : '');
          btn.addEventListener('click', function () { showShot(task, g, idx); });
          bar.appendChild(btn);
        });
        if (bar.children.length > 1) bar.classList.add('show');
      }).catch(function () {});
  }

  function showShot(task, g, i) {
    var ov = $('#shotView'), img = $('#shotViewImg');
    if (!ov || !img) return;
    img.src = '/api/saveShot?t=' + task + '&g=' + g + '&i=' + i + '&_=' + Date.now();
    ov.classList.add('show');
  }

  function hideBanner(task) {
    var b = $('#ansBanner' + task.slice(4));
    if (b) b.classList.remove('show');
  }

  function clearPicked() {
    S.picked = [];
    // 辨光 iframe 已加载时退出回放态；appOf 不会为此加载未进入的任务
    var a1 = appOf('task1');
    if (a1 && a1.exitReview) {
      try { a1.exitReview(); } catch (e) {}
    }
    closePop();
    var bar = $('#savesBar');
    if (bar) { bar.classList.remove('show'); bar.innerHTML = ''; }
    var ov = $('#shotView');
    if (ov) ov.classList.remove('show');
    TASKS.forEach(function (t) { hideBanner(t); });
    renderGroups();
  }

  function showShots(task) {
    var box = $('#groupPopBody');
    var pop = $('#groupPop');
    if (!box || !pop) return;
    var groups = S.picked.slice().sort(function (a, b) { return a - b; });
    $('#groupPopTitle').textContent = '已选 ' + S.picked.length + ' 组 · ' + TNAME[task] + '（看提交时的画面）';
    box.innerHTML = '';
    var grid = document.createElement('div');
    grid.className = 'shot-grid';
    groups.forEach(function (g) {
      var cell = document.createElement('div');
      cell.className = 'shot-cell';
      var b = document.createElement('b');
      b.textContent = '第 ' + g + ' 组';
      var img = document.createElement('img');
      img.src = '/api/shot?t=' + task + '&g=' + g + '&_=' + Date.now();
      img.alt = '第 ' + g + ' 组';
      cell.appendChild(b);
      cell.appendChild(img);
      grid.appendChild(cell);
    });
    box.appendChild(grid);
    pop.classList.add('show');

    // 辨光：顶部加逐图对比矩阵（图片名称/缩略图由 iframe 的 __APP__.getCatalog() 提供）
    if (task === 'task1') {
      withApp(task, function (a) {
        if (!a.getCatalog) return;
        if (S.view !== task || S.picked.length < 2) return;
        var cat = a.getCatalog();
        if (!cat) return;
        var m = buildCompareMatrix(task, cat, groups);
        if (m && box.firstChild) box.insertBefore(m, box.firstChild);
        else if (m) box.appendChild(m);
      });
    }
  }

  /* 逐图对比矩阵：行 = 8 幅图，列 = 已选各组；同图跨组归类不一致的行红描边 + 分歧徽标 */
  function buildCompareMatrix(task, cat, groups) {
    var BLOCKS = [
      { key: 'map', title: '是 / 不是光源', items: cat.p2 || [], label: function (v) {
          return v === 'yes' ? '光源' : v === 'no' ? '不是光源' : '未分类';
        } },
      { key: 'map3', title: '自然光源 / 人造光源', items: cat.p4 || [], label: function (v) {
          return v === 'nat' ? '自然光源' : v === 'man' ? '人造光源' : '未分类';
        } }
    ];
    var recs = groups.map(function (g) { return subOf(task, g); });
    var wrap = document.createElement('div');
    wrap.className = 'cmp-matrix';
    var cols = '190px repeat(' + groups.length + ',minmax(84px,1fr)) 76px';

    BLOCKS.forEach(function (blk) {
      var block = document.createElement('div');
      block.className = 'cmp-block';
      var t = document.createElement('div');
      t.className = 'cmp-block-title';
      t.textContent = blk.title;
      block.appendChild(t);
      var table = document.createElement('div');
      table.className = 'cmp-table';

      var head = document.createElement('div');
      head.className = 'cmp-row head';
      head.style.gridTemplateColumns = cols;
      head.appendChild(cellDiv('cmp-pic', '图片'));
      groups.forEach(function (g) { head.appendChild(cellDiv('', '第 ' + g + ' 组')); });
      head.appendChild(cellDiv('cmp-flag', ''));
      table.appendChild(head);

      blk.items.forEach(function (item) {
        var row = document.createElement('div');
        row.className = 'cmp-row';
        row.style.gridTemplateColumns = cols;

        var pic = document.createElement('div');
        pic.className = 'cmp-pic';
        if (item.img) {
          var im = document.createElement('img');
          im.src = item.img; im.alt = item.nm || '';
          pic.appendChild(im);
        }
        var nm = document.createElement('span');
        nm.textContent = item.nm || item.id;
        pic.appendChild(nm);
        row.appendChild(pic);

        var vals = [];
        recs.forEach(function (rec) {
          var layout = rec && rec.layout;
          var dim = layout && layout[blk.key];
          var c = document.createElement('div');
          if (!dim || typeof dim !== 'object') {
            c.className = 'cmp-cell na';
            c.textContent = '未提交';
          } else {
            var v = dim[item.id];
            if (v == null) {
              c.className = 'cmp-cell na';
              c.textContent = '未分类';
            } else {
              c.className = 'cmp-cell';
              c.textContent = blk.label(v);
              vals.push(String(v));
            }
          }
          row.appendChild(c);
        });

        var distinct = {};
        vals.forEach(function (v) { distinct[v] = 1; });
        var diverge = Object.keys(distinct).length > 1;
        var flag = cellDiv('cmp-flag', '');
        if (diverge) {
          row.classList.add('diverge');
          var badge = document.createElement('span');
          badge.className = 'cmp-badge';
          badge.textContent = '分歧';
          flag.appendChild(badge);
        }
        row.appendChild(flag);
        table.appendChild(row);
      });

      block.appendChild(table);
      wrap.appendChild(block);
    });
    return wrap;
  }

  function cellDiv(cls, txt) {
    var d = document.createElement('div');
    if (cls) d.className = cls;
    if (txt) d.textContent = txt;
    return d;
  }

  function closePop() {
    var p = $('#groupPop');
    if (p) p.classList.remove('show');
    var body = $('#groupPopBody');
    if (body) body.innerHTML = '';
  }

  /* ---------------- 状态渲染 ---------------- */
  /* 二维码跟着网络地址走：换热点/改 IP 后大屏不刷新也能扫到新地址 */
  function paintQR(full) {
    var src = '/qr.svg?t=' + encodeURIComponent(full);
    Array.prototype.forEach.call(document.querySelectorAll('#qrBig, .qr-icon img'), function (img) {
      img.src = src;
    });
    var cap = $('#qrBigUrl');
    if (cap) cap.textContent = full;
  }

  function syncQR(studentUrl) {
    if (!studentUrl || studentUrl === S.autoUrl) return;
    S.autoUrl = studentUrl;
    S.qrAlt = 0;
    paintQR(studentUrl.replace(/\/?$/, '/'));
    loadQRCandidates();
  }

  /* 多网卡（有线 + 热点、虚拟网卡）时自动选路仍可能选错，让老师手动换一个 */
  function loadQRCandidates() {
    fetch('/api/info').then(function (r) { return r.json(); }).then(function (d) {
      if (!d || !d.ips) return;
      var port = d.port || 8100;
      S.qrPort = port;
      S.qrCands = d.ips.filter(function (x) { return x && x !== '127.0.0.1' && x !== '0.0.0.0'; });
      if (S.qrCands.length > 1) {
        S.qrAlt = Math.max(0, S.qrCands.indexOf((S.autoUrl || '').replace(/^http:\/\//, '').replace(/:\d+\/?$/, '')));
      }
      var btn = $('#qr-alt-btn');
      if (btn) btn.style.display = S.qrCands.length > 1 ? '' : 'none';
    }).catch(function () {});
  }

  function nextQRAddress() {
    if (S.qrCands.length < 2) { toast('只有一个可用地址'); return; }
    S.qrAlt = (S.qrAlt + 1) % S.qrCands.length;
    paintQR('http://' + S.qrCands[S.qrAlt] + ':' + S.qrPort + '/');
  }

  var bootDone = false;      // 刷新/重开程序后：课停在导入 → 大屏自动回到导入页
  function render(st) {
    S.st = st;
    if (!bootDone) {
      bootDone = true;
      if (st.started && !st.view && !st.finished && document.body.classList.contains('home')) {
        setTimeout(showIntro, 0);     // 等这一次渲染走完再切，免得把导入页的高亮冲掉
      }
    }
    S.lastSubs = Object.keys(st.submissions || {}).length;
    var pickedN = st.picked ? Object.keys(st.picked).length : 0;
    var doneN = 0;
    Object.keys(st.submissions || {}).forEach(function (k) {
      if (st.view && k.indexOf(st.view + '#') === 0) doneN++;
    });
    if ($('#live')) $('#live').textContent = '已选 ' + pickedN + ' 组 · ' + (st.paused ? '已暂停' : '作答中');

    var url = $('#studentUrl');
    if (url) url.textContent = st.studentUrl || '';
    syncQR(st.studentUrl || '');

    TASKS.forEach(function (t) {
      var c = $('#cnt' + t.slice(4));
      if (!c) return;
      var n = 0;
      Object.keys(st.submissions || {}).forEach(function (k) {
        if (k.indexOf(t + '#') === 0) n++;
      });
      c.textContent = '已提交 ' + n + ' 组';
    });

    var ab = $('#acceptBtn');
    if (ab) ab.textContent = st.paused ? '继续任务' : '暂停任务';

    renderGroups();

    if (st.finished) {
      document.body.innerHTML = '<div style="display:flex;height:100vh;align-items:center;justify-content:center;' +
        'flex-direction:column;background:#0b0f16;color:#8FA8C8;font:20px/1.8 system-ui">' +
        '<div style="font-size:34px;color:#7EE0B8;margin-bottom:12px">本节课已结束</div>' +
        '<div>数据已导出，程序会自动关闭</div></div>';
    }
  }

  function poll() {
    if (wsOk) { setTimeout(poll, 5000); return; }   // WebSocket 正常时只留低频兜底
    S.pollN = (S.pollN || 0) + 1;
    var finished = false;
    function again(ms) { if (finished) return; finished = true; setTimeout(poll, ms); }
    var ctl = null;
    try { ctl = new AbortController(); } catch (e) {}
    var guard = setTimeout(function () {
      try { if (ctl) ctl.abort(); } catch (e) {}
      again(600);                       // 请求卡住也要继续轮询，不能停
    }, 4000);
    fetch('/api/state', { cache: 'no-store', signal: ctl ? ctl.signal : undefined })
      .then(function (r) { return r.json(); })
      .then(function (st) {
        if (st && typeof st === 'object') {
          try { render(st); } catch (e) { console.error('[渲染失败]', e && e.message); }
        }
        try { syncAnnot(st); } catch (e) {}
      }).catch(function () {})
      .then(function () { clearTimeout(guard); again(1500); });
  }

  /* ---------------- WebSocket 推送（连不上自动回退到上面的轮询） ---------------- */
  var ws = null, wsOk = false, wsRetry = 0;

  function applyPush(st) {
    if (!st || typeof st !== 'object') return;
    try { render(st); } catch (e) { console.error('[渲染失败]', e && e.message); }
    try { syncAnnot(st); } catch (e) {}
  }

  function connectWS() {
    var proto = location.protocol === 'https:' ? 'wss://' : 'ws://';
    try { ws = new WebSocket(proto + location.host + '/ws'); }
    catch (e) { setTimeout(connectWS, 2000); return; }
    ws.onopen = function () { wsOk = true; wsRetry = 0; };
    ws.onmessage = function (ev) {
      var m = null;
      try { m = JSON.parse(ev.data); } catch (e) { return; }
      if (m && m.type === 'state' && m.state) applyPush(m.state);
    };
    ws.onclose = function () {
      wsOk = false; ws = null; wsRetry++;
      setTimeout(connectWS, Math.min(1000 * Math.pow(2, Math.min(wsRetry, 4)), 10000));
    };
    ws.onerror = function () { try { if (ws) ws.close(); } catch (e) {} };
  }

  /* ---------------- 批注 ---------------- */
  var ACV, ACTX, ADPR = 1;

  function sizeAnnot() {
    ADPR = Math.min(window.devicePixelRatio || 1, 2);
    ACV.width = Math.floor(window.innerWidth * ADPR);
    ACV.height = Math.floor(window.innerHeight * ADPR);
    // CSS 显示尺寸必须等于视口，否则高 DPI 下画布被放大，批注位置会偏移
    ACV.style.width = window.innerWidth + 'px';
    ACV.style.height = window.innerHeight + 'px';
    ACTX.setTransform(ADPR, 0, 0, ADPR, 0, 0);
    redraw();
  }

  function redraw() {
    if (!ACTX) return;
    ACTX.clearRect(0, 0, window.innerWidth, window.innerHeight);
    S.strokes.forEach(function (s) {
      if (!s.pts || s.pts.length < 1) return;
      ACTX.strokeStyle = s.color || '#ff3b30';
      ACTX.lineWidth = s.width || 4;
      ACTX.lineCap = 'round';
      ACTX.lineJoin = 'round';
      ACTX.beginPath();
      if (s.pts.length === 1) {
        ACTX.arc(s.pts[0][0] * window.innerWidth, s.pts[0][1] * window.innerHeight, (s.width || 4) / 2, 0, Math.PI * 2);
        ACTX.fillStyle = s.color || '#ff3b30';
        ACTX.fill();
      } else {
        s.pts.forEach(function (p, i) {
          var x = p[0] * window.innerWidth, y = p[1] * window.innerHeight;
          if (i === 0) ACTX.moveTo(x, y); else ACTX.lineTo(x, y);
        });
        ACTX.stroke();
      }
    });
  }

  function rel(ev) {
    return [ev.clientX / window.innerWidth, ev.clientY / window.innerHeight];
  }

  function eraseAt(x, y) {
    var hit = -1;
    S.strokes.forEach(function (s, i) {
      (s.pts || []).forEach(function (p) {
        if (Math.hypot(p[0] - x, p[1] - y) < 0.035) hit = i;
      });
    });
    if (hit >= 0) {
      S.strokes.splice(hit, 1);
      redraw();
      reupload();
    }
  }

  function reupload() {
    post('/api/annot', { op: 'clear' }).then(function () {
      S.strokes.forEach(function (s) { post('/api/annot', { op: 'add', stroke: s }); });
    });
  }

  function initAnnot() {
    ACV = $('#annotCanvas');
    ACTX = ACV.getContext('2d');
    sizeAnnot();
    window.addEventListener('resize', sizeAnnot);

    var btn = $('#annotBtn'), tools = $('#annotTools');
    var dragging = false, moved = false, sx = 0, sy = 0;

    // 批注小圆贴在顶栏「暂停/继续任务」按钮右侧；教师拖动过之后就留在拖到的位置
    var host = $('#acceptBtn');
    function placeAnnotBtn() {
      if (!host || btn.getAttribute('data-dragged') === '1') return;
      var hr = host.getBoundingClientRect();
      if (hr.width === 0) return;            // 还在首页时顶栏不显示，等进入课堂后再量
      btn.style.left = Math.round(hr.right + 6) + 'px';
      btn.style.top = Math.round(hr.top + (hr.height - (btn.offsetHeight || 30)) / 2) + 'px';
    }
    placeAnnotBtn();
    window.addEventListener('resize', placeAnnotBtn);
    // 进入课堂、切换任务时顶栏或按钮文字变了，重新贴一次
    if (window.MutationObserver) {
      new MutationObserver(placeAnnotBtn).observe(document.body, { attributes: true, attributeFilter: ['class'] });
    }

    btn.addEventListener('pointerdown', function (e) {
      dragging = true; moved = false; sx = e.clientX; sy = e.clientY;
      try { btn.setPointerCapture(e.pointerId); } catch (err) {}
    });
    btn.addEventListener('pointermove', function (e) {
      if (!dragging) return;
      var dx = e.clientX - sx, dy = e.clientY - sy;
      if (Math.abs(dx) + Math.abs(dy) > 6) moved = true;
      if (moved) {
        // 拖动后圆心跟着指针走
        var half = btn.offsetWidth / 2;
        btn.setAttribute('data-dragged', '1');
        btn.style.left = (e.clientX - half) + 'px';
        btn.style.top = (e.clientY - half) + 'px';
      }
    });
    btn.addEventListener('pointerup', function () {
      dragging = false;
      if (!moved) toggleAnnot();
    });

    ACV.addEventListener('pointerdown', function (e) {
      if (!S.annotOn) return;
      if (S.erase) {
        var r = rel(e);
        eraseAt(r[0], r[1]);
        return;
      }
      S.cur = { color: '#ff3b30', width: 5, pts: [rel(e)] };
      S.strokes.push(S.cur);
      redraw();
    });
    ACV.addEventListener('pointermove', function (e) {
      if (!S.cur || !S.annotOn) return;
      S.cur.pts.push(rel(e));
      redraw();
    });
    ACV.addEventListener('pointerup', function () {
      if (S.cur && S.cur.pts.length >= 2) post('/api/annot', { op: 'add', stroke: S.cur });
      S.cur = null;
    });
    ACV.addEventListener('pointerleave', function () {
      if (S.cur && S.cur.pts.length >= 2) post('/api/annot', { op: 'add', stroke: S.cur });
      S.cur = null;
    });

    Array.prototype.forEach.call(tools.querySelectorAll('[data-annot]'), function (b) {
      b.addEventListener('click', function () {
        var act = b.getAttribute('data-annot');
        if (act === 'undo') {
          S.strokes.pop(); redraw(); post('/api/annot', { op: 'undo' });
        } else if (act === 'clear') {
          S.strokes = []; redraw(); post('/api/annot', { op: 'clear' });
        } else if (act === 'erase') {
          S.erase = !S.erase;
          b.classList.toggle('on', S.erase);
          ACV.classList.toggle('drawing', S.annotOn && S.erase);
          toast(S.erase ? '橡皮擦：点哪擦哪' : '回到画笔');
        } else if (act === 'close') {
          if (S.annotOn) toggleAnnot();
        }
      });
    });
  }

  function toggleAnnot() {
    S.annotOn = !S.annotOn;
    var cv = $('#annotCanvas'), tools = $('#annotTools'), btn = $('#annotBtn');
    if (S.annotOn) {
      cv.classList.add('on');
      cv.classList.add('drawing');
      // 工具条贴在批注按钮旁（按钮在顶栏「继续任务」后面）：优先放按钮上方，上方放不下就放下方；左右不出屏
      var br = btn.getBoundingClientRect(), vw = document.documentElement.clientWidth, vh = document.documentElement.clientHeight;
      tools.style.left = '0px'; tools.style.top = '0px'; tools.style.right = 'auto'; tools.style.bottom = 'auto';
      tools.classList.add('show');
      var tr = tools.getBoundingClientRect();
      var left = Math.max(8, Math.min(br.left, vw - tr.width - 8));
      var top = br.top - tr.height - 10;
      if (top < 8) top = Math.min(br.bottom + 10, vh - tr.height - 8);
      tools.style.left = Math.round(left) + 'px';
      tools.style.top = Math.round(Math.max(8, top)) + 'px';
      btn.classList.add('on');
    } else {
      cv.classList.remove('on', 'drawing');
      tools.classList.remove('show');
      btn.classList.remove('on');
    }
  }

  function syncAnnot(st) {
    if (!st) return;
    if (typeof st.annotSeq === 'number' && st.annotSeq !== syncAnnot._seq) {
      syncAnnot._seq = st.annotSeq;
      S.strokes = (st.annot || []).map(function (s) { return { color: s.color, width: s.width, pts: s.pts }; });
      redraw();
    }
  }

  /* ---------------- 投屏 ---------------- */
  function openCast() {
    $('#castLayer').classList.add('show');
    pollCast();
  }

  function closeCast(stop) {
    $('#castLayer').classList.remove('show');
    var img = $('#castLiveImg');
    if (img) img.removeAttribute('src');
    if (stop) post('/api/castAsk', { action: 'stop' });
    if (S.castTimer) { clearTimeout(S.castTimer); S.castTimer = null; }
  }

  function pollCast() {
    if (!$('#castLayer').classList.contains('show')) return;
    fetch('/api/castInfo', { cache: 'no-store' }).then(function (r) { return r.json(); })
      .then(function (d) {
        var online = !!(d && d.online);
        var status = $('#castStatus'), txt = $('#castStatusTxt');
        if (status) status.className = 'cast-status ' + (online ? 'on' : 'off');
        if (txt) txt.textContent = online ? '手机已连接' : '正在检测手机连接…';
        $('#castLive').classList.toggle('show', online);
        $('#castGuide').classList.toggle('hide', online);
        if (online) {
          var img = $('#castLiveImg');
          if (img && !img.getAttribute('src')) img.src = '/cast/stream?t=' + Date.now();
        }
        var addr = $('#castAddr'), httpsEl = $('#castHttps');
        if (addr && d) addr.textContent = (d.http || '').replace('http://', '');
        if (httpsEl && d) httpsEl.textContent = (d.https || '').replace('https://', '') || '（本机不支持）';
      }).catch(function () {});
    S.castTimer = setTimeout(pollCast, 1200);
  }

  function initCast() {
    $('#castBtn').addEventListener('click', function () { openCast(); post('/api/castAsk', { action: 'start' }); });
    $('#castClose').addEventListener('click', function () { closeCast(true); });
    $('#castBack').addEventListener('click', function () { closeCast(true); });
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') closeCast(true);
    });
    var rot = 0;
    $('#castRotate').addEventListener('click', function () {
      rot = (rot + 90) % 360;
      var img = $('#castLiveImg');
      if (img) img.style.transform = 'rotate(' + rot + 'deg) scale(' + (rot % 180 ? 0.62 : 1) + ')';
    });
  }

  /* ---------------- 作业 / 下课 ---------------- */
  function openDlg(id) {
    var d = $('#' + id);
    if (d) d.classList.add('show');
  }
  function closeDlg(id) {
    var d = $('#' + id);
    if (d) d.classList.remove('show');
  }

  function initDlgs() {
    Array.prototype.forEach.call(document.querySelectorAll('[data-dlg-close]'), function (b) {
      b.addEventListener('click', function () { closeDlg(b.getAttribute('data-dlg-close')); });
    });

    $('#finishBtn').addEventListener('click', function () {
      fetch('/api/finishInfo').then(function (r) { return r.json(); }).then(function (d) {
        $('#finDir').value = (d && d.defaultDir) || '';
        var ci = (d && d.classInfo) || {};
        $('#finSchool').value = ci.school || '';
        $('#finClass').value = ci.className || '';
        $('#finTeacher').value = ci.teacher || '';
        openDlg('finishDlg');
      }).catch(function () { openDlg('finishDlg'); });
    });
    $('#finishSave').addEventListener('click', function () {
      var tip = $('#finishTip');
      tip.className = 'dlg-tip';
      tip.textContent = '正在导出…';
      post('/api/finish', {
        school: $('#finSchool').value,
        className: $('#finClass').value,
        teacher: $('#finTeacher').value,
        dir: $('#finDir').value
      }).then(function (r) {
        if (r && r.ok) {
          tip.textContent = '已保存到：' + (r.target || '桌面') + '（程序 9 秒后关闭）';
        } else {
          tip.className = 'dlg-tip bad';
          tip.textContent = '导出失败：' + ((r && r.error) || '未知错误');
        }
      });
    });
  }

  /* ---------------- 初始化 ---------------- */
  function init() {
    var svc = $('#shotViewClose');
    if (svc) svc.addEventListener('click', function () { $('#shotView').classList.remove('show'); });
    var sv = $('#shotView');
    if (sv) sv.addEventListener('click', function (e) { if (e.target === sv) sv.classList.remove('show'); });

    $('#startLessonBtn').addEventListener('click', function () {
      post('/api/start', { started: true }).then(function () {
        return post('/api/pause', { paused: true });      // 发布后先锁住，老师点「继续任务」才放行
      }).then(function () { showIntro(); });        // 开始上课 → 先进入「导入」
    });
    $('#homeBtn').addEventListener('click', showHome);
    $('#introBtn').addEventListener('click', showIntro);
    Array.prototype.forEach.call(document.querySelectorAll('.t-tab[data-view]'), function (b) {
      b.addEventListener('click', function () { showTask(b.getAttribute('data-view')); });
    });
    $('#acceptBtn').addEventListener('click', function () {
      var paused = !(S.st && S.st.paused);
      post('/api/pause', { paused: paused }).then(function () {
        toast(paused ? '已暂停，学生端锁住了' : '继续任务，学生可以作答');
        if (!paused) clearPicked();
      });
    });
    $('#kickAllBtn').addEventListener('click', function () {
      post('/api/kick', {}).then(function () { toast('已全部退回重选'); });
    });
    ['#homeQrBtn', '#headQrBtn'].forEach(function (sel) {
      var b = $(sel);
      if (b) b.addEventListener('click', function () { $('#qrLayer').classList.add('show'); });
    });
    $('#qrLayer').addEventListener('click', function () { $('#qrLayer').classList.remove('show'); });
    var alt = $('#qr-alt-btn');
    if (alt) alt.addEventListener('click', function (e) { e.stopPropagation(); nextQRAddress(); });
    $('#groupPopClose').addEventListener('click', function () { clearPicked(); });
    Array.prototype.forEach.call(document.querySelectorAll('.ans-back'), function (b) {
      b.addEventListener('click', function () { clearPicked(); });
    });

    initAnnot();
    initConcept();
    initCast();
    initDlgs();
    renderGroups();
    poll();
    connectWS();
  }

  window.__T = S;   // 调试用

  /* 辨光（task1）内页切换：第 2 页、第 3 页是学生分类，顶部引导句跟着换；回第 1 页恢复 */
  var T1_H2 = { 1: '如何让字亮起来？', 2: '给这些发光的物体分分类', 3: '思考：观察两幅图，它们的光源是什么，有什么特点？', 4: '给下面的图片分分类' };
  window.addEventListener('message', function (ev) {
    var d = ev.data;
    if (!d || d.type !== 'task1-page' || !T1_H2[d.page]) return;
    var prevPage = S.t1Page;
    S.t1Page = d.page;
    var sec1 = document.getElementById('sec1');       // 「已提交 N 组」徽标：第 2 页起显示
    if (sec1) {
      sec1.classList.toggle('t1-p2', d.page >= 2);
      // 灯泡按钮：第 2、3、4 页都在标题行右端（第 3 页只管思考页文本框）
      sec1.classList.toggle('t1-concept', d.page >= 2);
    }
    // 第 1、3 页收起「光源的概念」卡片；离开第 3 页时思考页文本框已由 iframe 收起，按钮高亮一并复位
    if (d.page !== 2 && d.page !== 4) hideConcept();
    else if (prevPage === 3) hideConcept();
    var h = document.querySelector('#sec1 h2');
    if (!h || !h.firstChild || h.firstChild.nodeType !== 3) return;
    h.firstChild.nodeValue = T1_H2[d.page];
    // 翻页上报服务端，学生端据此同步（失败只警告，不重试，靠下次状态广播纠偏）
    post('/api/page', { page: d.page }).then(function (r) {
      if (!r || !r.ok) console.warn('[task1-page] 上报失败', r);
    });
  });

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
