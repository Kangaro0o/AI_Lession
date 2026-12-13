# 前端缺陷审计（页面与交互）

- 审计对象：当前工作树（detached HEAD `d0db0d9`），**按工作树当前内容审计，包含未提交改动** `web/assets/task3.html`（+1365/-626）与 `web/assets/teacher.js`（task3 iframe 加 `?role=teacher`）。
- 范围：`web/teacher.html` + `assets/teacher.js`、`web/student.html` + `assets/student.js`、`web/cast.html`、`web/diag.html`、`web/task1-mock.html`、`web/assets/style.css`、`task1.html`、`task2.html`、`task3.html`、`task4.html`、`earth.html`。
- 不在本报告：后端内部实现、业务需求偏差（分别由后端审计和需求审计负责）。与既有报告重叠的条目在证据中标注，未合并编号。
- 未修改任何源码、测试、配置、HTML/JS/CSS；未 commit。本文件是唯一新增内容。

## 一、验证方法与页面加载

构建与启动（生成文件都在 `/tmp`）：

```sh
mkdir -p /tmp/audit-a2/data /tmp/audit-a2/photos
go build -o /tmp/audit-a2/classroom ./cmd/classroom
/tmp/audit-a2/classroom -port 8213 -data /tmp/audit-a2/data \
  -photos /tmp/audit-a2/photos -no-open -no-https -no-single-check
```

浏览器：Chrome 158.0.8127.108 headless（`--headless=new --disable-gpu`，1920×1080，通过 CDP 驱动），另用 `curl` 核对状态码。`-no-https` 下未实测 HTTPS 投屏链路；HTTP 无摄像头场景用 `navigator.mediaDevices = undefined` 模拟（与局域网 http 打开时 Chrome 的行为一致）。

页面/资源状态（`curl`）：

| URL | 状态 | 备注 |
| --- | --- | --- |
| `/teacher`、`/`（学生）、`/cast` | 200 | 正常 |
| `/assets/task1.html`、`task2.html`、`task3.html`、`task4.html`、`earth.html` | 200 | 正常 |
| `/diag.html`、`/task1-mock.html` | 200 | 页面本身可加载，但内部引用 404 |
| `/assets/organs.js` | **404** | 被 `task1-mock.html` 引用 |
| `/assets/task1-3d.html` | **404** | 被 `diag.html` 引用 |
| `/assets/hero.png`、`night.mp4`、`think_fig*.jpg`、`task3_setup.jpg`、task3 新增 5 张 PNG、`/qr.svg`、`/cast.apk` | 200 | 无图片路径 404 |

控制台汇总（正常主流程页面）：

- `teacher`、学生、`task1`、`task3`、`task4`、`cast`：无 JS 异常；只有 earth 页在 WebGL 不可用时抛错（见 F-18），以及 three.js 的 deprecated 警告（`earth.html:50`）。
- `diag.html`：`assets/task1-3d.html` 404 ×2（见 F-19）。
- `task1-mock.html`：`assets/organs.js` 404 + `TypeError: Cannot read properties of undefined (reading 'forEach')`（见 F-29）。
- 学生/教师提交、暂停、批注、切任务、组号、多组对比、造光拖拽等主流程均已实际操作；造光完整连接（4 个夹头吸附、埋线、3 秒后发热）可完成。

## 二、缺陷清单

### P1

#### F-01 教师大屏刷新/重开后回到首页，任务页签、暂停、下课入口全部不可见

- 严重度：**P1**
- 状态：已确认（与 blackbox X-01 同一现象）
- 文件:行：`web/assets/teacher.js:532-540`（`bootDone` 只处理 `started && !view`），`teacher.js:214-227`（`showHome`）
- 触发条件：课堂已开始且处于某个任务（如任务三，`started=true, view="task3"`），刷新 `/teacher` 或重开浏览器。
- 现象：页面停在首页 `body class="teacher hide-ans home"`，`.t-head` 计算样式 `display:none`，任务页签、暂停/继续、下课、投屏全部不可见；`window.__T.view=null`，服务端仍是 `view=task3, started=true, paused=false`。唯一可点的是“开始上课”。
- 影响：教师刷新一次就丢失全部课堂控制；误点“开始上课”还会 `POST /api/pause {paused:true}` 并 `view=null`，把学生打回导入页并锁住。
- 证据：CDP 打开教师页后读取 `body.className`、`getComputedStyle(.t-head).display`、`window.__T.view`，分别为 `teacher hide-ans home`、`none`、`null`；同时 `/api/state` 返回 `view:"task3"`。截图：首页形态、无顶栏。
- 复现：① 教师端进入任务三；② F5 刷新；③ 观察顶栏消失，只能看到“开始上课”。

#### F-02 学生切换组号后，上一组的作答和摆法原样保留，可按新组号提交

- 严重度：**P1**
- 状态：已确认
- 文件:行：`web/assets/student.js:104-154`（`syncGroup` 只改 `group`，未重置/重载课件），`student.js:251-270`（`showTask` 只在 iframe 为 `about:blank` 时加载）
- 触发条件：学生在任务二/三已分类或拖动，尚未提交，然后用右上角组号下拉改成另一组。
- 现象：`group` 变成新组号，iframe 没有重载；`__APP__.getLayout().map` 仍是上一组的答案，提交按钮仍可点。服务端 `picked` 同时保留旧组和新组（同一 `dev`），教师底部两组都显示为“已选”。
- 影响：A 组的答案会被当作 B 组提交，教师端、导出记录归组错误；旧组还会占着组号，其他平板无法选用。
- 证据：CDP 实测：第 3 组 `map={sun:'yes',...}`；把 `#groupSel` 改为 4 并派发 `change`，1.8s 后 `ic_group=4`，`map` 完全不变，提交按钮 `disabled=false`；`/api/state.picked` 同时有 `3`、`4`，`dev` 相同。
- 复现：教师发任务二 → 学生选第 3 组 → 把太阳拖进“是光源” → 组号下拉改第 4 组 → 观察画面和答案未变、提交仍可用。

#### F-03 手机投屏点“停止”后 0.5~1.5 秒内自动重新打开摄像头

- 严重度：**P1**
- 状态：已确认（后端同因见 backend B-09）
- 文件:行：`web/cast.html:298-315`（`askLoop` 每 500ms 轮询，`action==='start' && !stream` 就 `start()`），`cast.html:317-318`、`339-341`（手动停止/切后台停止）
- 触发条件：教师在大屏点“投屏”（后端 `castAsk` 保持 `action:"start"`），手机页面投屏中，用户按“停止”或切换后台。
- 现象：`stop()` 关掉本地流后，下一轮 `askLoop` 看到服务端仍是 `action:"start"` 且 `stream` 为空，立即再次 `getUserMedia` 并恢复投屏；除非教师关闭投屏层（才会发 `action:"stop"`）。
- 影响：学生无法主动停止摄像头，隐私/耗电问题；切后台自动停止同样会被拉起。
- 证据：用 `HTMLMediaElement.prototype.play` 桩 + mock `getUserMedia` 实测：开始后 `gumCalls=1`、`liveBox.show`；点 `#btnStop` 后 200ms 状态为“已停止投屏”、`liveBox=""`；1.6s 后 `gumCalls=2`、`liveBox="show"`、状态恢复“正在投屏…”。
- 复现：教师开投屏 → 手机点停止 → 不做其他操作，观察摄像头指示灯/画面 1~2 秒内重新亮起。

#### F-04 高 DPI（Windows 125%/150%、Mac Retina）下教师批注画布变成 2 倍尺寸，笔迹位置偏移

- 严重度：**P1**
- 状态：已确认
- 文件:行：`web/assets/teacher.js:626-632`（按 `devicePixelRatio` 放大 canvas 属性），`web/assets/style.css:858`（`.annot-canvas` 只有 `position:fixed;inset:0`，没有 CSS 宽高；学生端 `student.js:741-746` 有 `style.width/height`，教师端没有）
- 触发条件：`devicePixelRatio > 1` 的教师机（macOS Retina、Windows 显示缩放 125%/150%）打开批注。
- 现象：窗口 1920×1080、DPR=2 时 canvas 属性变为 3840×2160，`getBoundingClientRect()` 也是 3840×2160；画布在 CSS 像素里比视口大一倍，只有左上区域可见。实际用鼠标从 (960,540) 画到 (1200,540)，画布像素落在 x=1596~2404，笔迹出现在指针右上方约 1.6 倍处，右半屏幕画不上。
- 影响：批注基本不可用（位置错位、只能画左上四分之一）。
- 证据：CDP `Emulation.setDeviceMetricsOverride{deviceScaleFactor:2}` + 手动 `resize` 后读取：`inner=1920×1080`、`canvas.width/height=3840×2160`、`canvas rect=3840×2160`；绘制后扫描透明像素 bbox `[1596,1076,2404,1230]`。DPR=1 时 rect 与视口一致，笔迹正常。
- 复现：Chrome 开发者工具把 DPR 设为 2（或 Retina/150% 缩放）→ 教师端点批注 → 在屏幕右侧画线，观察笔迹落在别处/看不见。

#### F-05 用 HTTP 打开投屏页时，“拍照/选图上传”回退区被 CSS 隐藏，页面却提示“可以用下面的办法”

- 严重度：**P1**
- 状态：已确认（与 blackbox X-04 同一问题）
- 文件:行：`web/cast.html:90`（`#photoBox{display:none;}`），`cast.html:175-185`（`!CAN` 时执行 `$('photoBox').style.display = ''`）
- 触发条件：手机上用 `http://<教师机IP>:<端口>/cast` 打开（浏览器不提供 `navigator.mediaDevices`）。
- 现象：`style.display=''` 只是移除内联样式，CSS 的 `display:none` 仍生效；实测 `#photoBox` 计算样式 `none`，`#btnCam` 的 rect 为 0×0。页面副标题却写着“可以用下面的办法拍照上传”，下载 App 的警告文字也被一起藏住。
- 影响：README 承诺的 HTTP “拍一张传一张”完全不可用；用户看到的是无任何可用按钮的投屏页。
- 证据：注入 `navigator.mediaDevices=undefined` 后加载 `/cast`：`liveBtns=none`、`photoBox=none`、`#btnCam` 0×0、`#sub`=“这个地址下浏览器不给用摄像头…可以用下面的办法拍照上传”。
- 复现：手机浏览器打开 http 投屏地址（非 localhost）→ 页面没有拍照/选图按钮。

#### F-06 教师投屏层的二维码编码的是学生答题页 URL，不是投屏页/APK

- 严重度：**P1**
- 状态：已确认（与 blackbox X-02 同一问题）
- 文件:行：`web/teacher.html:120`（`<img class="cast-qr" id="castQr" src="/qr.svg">`），`web/teacher.html:121`、`web/teacher.html:125-129`（文案要求“扫码装 App / 打开 HTTPS 投屏”）；`/qr.svg` 默认编码 `StudentURL`（`internal/server/server.go:205-220`）
- 触发条件：教师点“投屏”，用手机扫二维码。
- 现象：扫出来是学生答题页，不是 `https://<IP>:8443/cast` 或 `/cast.apk`；按页面文字无法安装投屏 App，也无法打开 HTTPS 摄像头页。
- 影响：投屏入口按提示操作走不通；只能用页面上的 IP 手输或另找 APK 地址。
- 证据：DOM `#castQr.src="/qr.svg"`；服务端默认 QR 文本为 `StudentURL`；同 URL 生成的二维码与学生页一致、与 HTTPS cast/APK 二维码不同（既有报告已做字节比对）。
- 复现：教师点投屏 → 手机扫码 → 打开的是学生选组页。

### P2

#### F-07 重复点击当前任务页签，教师端标题/徽标/灯泡被重置，但 iframe 和服务端仍停在原页

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/assets/teacher.js:76-91`（`showTask('task1')` 无条件 `S.t1Page=1` 并移除 `t1-p2/t1-concept`，但不调用 iframe 的 `goPage`）
- 触发条件：教师在任务二第 2/3/4 页时再点一次“任务二”页签。
- 现象：`S.t1Page` 从 2 变回 1，`#sec1` 的 `t1-p2`/`t1-concept` 被移除，徽标和 💡 按钮消失；iframe 仍停在 `page2`，服务端 `taskPage` 仍是 2，标题文本仍是第 2 页的“给这些发光的物体分分类”。
- 影响：讲评时误点页签会丢失徽标和灯泡入口，教师看到的标题/控件与课件实际页、学生同步页不一致，需要再用 iframe 箭头翻一次才能恢复。
- 证据：重击前 `S.t1Page=2, iframe=page2, taskPage=2, badge=block`；重击后 `S.t1Page=1, iframe=page2, taskPage=2, badge=none, concept=none`。
- 复现：教师进入任务二 → 点 iframe 内“→”到第 2 页 → 再点顶部“任务二”。

#### F-08 教师切换任务会卸载学生当前 iframe，未提交的作答被清空

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/assets/student.js:251-270`（`showTask` 把其它任务 iframe 设为 `about:blank`），`student.js:293-298`（`render` 跟随教师 `view`）
- 触发条件：学生已在任务二/三做了部分分类或拖拽但没有提交；教师切到另一个任务（任务四除外）再切回来。
- 现象：切走时 iframe 变 `about:blank`，切回时重新加载 `assets/task1.html?mini=1`，页面默认回到第 2 页且 `map` 全为 `null`。
- 影响：学生未提交的课堂操作丢失，且没有任何提示；若教师只是临时切任务展示，学生需重做。
- 证据：学生 `map` 已填 8 项 → 教师点任务三（iframe `about:blank`）→ 教师点回任务二 → `__APP__.getLayout().map` 全部为 `null`，页面为 `page2`。
- 复现：学生分好类但不提交 → 教师切任务三 → 切回任务二 → 观察分类清空。

#### F-09 “第 N 组保存的作业”响应乱序：当前看第 6 组，作业条却在第 6 组下面追加第 5 组的保存

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/assets/teacher.js:332-356`（`loadSaves` 返回后只检查 `S.picked.length===1`，不校验 `S.picked[0] === g`，也不取消旧请求）
- 触发条件：教师点第 5 组（`/api/saves?g=5` 响应较慢）→ 取消选中 → 再点第 6 组；或慢网络下快速切换单组。
- 现象：第 6 组的保存列表先出现，2.5s 后第 5 组的请求返回，把“第 5 组保存的作业”追加到同一条 `savesBar` 里；点第 5 组的“第 N 次”按钮时大屏显示的是第 5 组截图，但横幅仍写“正在看第 6 组”。
- 影响：教师可能把第 5 组的作业当成第 6 组讲评，属于讲评内容错组。
- 证据：实测 `#ansTxt3="正在看第 6 组（任务三）"`，延迟 2.5s 后 `savesBar.innerText` 为“第 6 组保存的作业…第 5 组保存的作业…”，`saves-chip` 同时含两组记录。
- 复现：给第 5、6 组各造一次保存 → 开发者工具把 `/api/saves?...g=5` 延迟 2.5s → 教师快速点 5、取消、点 6 → 等延迟响应。

#### F-10 选组请求并发：快速改下拉可让同一台平板同时占两个组号

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/assets/student.js:104-154`（`setGridDisabled` 只禁按钮，不禁 `#groupSel`；每次 `syncGroup` 都发 `/api/pick`，没有取消/序列化）
- 触发条件：网络有延迟时先点一个组号按钮，在请求返回前用右上角下拉选另一个组号。
- 现象：两个 `/api/pick` 都成功，`/api/state.picked` 同时出现两个组，`dev` 相同；界面 toast 显示最后选的组。教师端两个组都显示“已选”，但只有一个平板。
- 影响：另一台平板无法使用被占的“幽灵组”；教师无法判断哪个组真正在线。
- 证据：CDP 把网络延迟设为 2500ms，点第 10 组后立即 `sel.value='11'` 并派发 `change`；结果 `picked` 同时含 `10`、`11`，`dev` 相同，`localGroup=11`。
- 复现：弱网（开发者工具 throttling）→ 点组号按钮 → 立即用下拉改组号。

#### F-11 选组请求失败仍提示“已选择第 N 组”，之后也不会重试

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/assets/student.js:125-153`（`/api/pick` 的 `.catch` 里 `netBar(true); ok();`，`ok()` 弹成功 toast；`pollState` 只拉状态，不重发 `pick`）
- 触发条件：点组号时网络瞬断/服务端 5xx，`fetch('/api/pick')` 失败。
- 现象：本地 `ic_group` 写入，界面进入“已选组/任务页”，toast 为“已选择第 9 组”，但服务端 `picked` 为空。恢复网络后轮询也不会补发选组，教师端看不到这组已就位；如果别人再选同一组，服务端仍会接受。
- 影响：选组状态前后端不一致，可能导致同组冲突、教师点名遗漏。
- 证据：CDP `Network.emulateNetworkConditions{offline:true}` 下点第 9 组：toast=“已选择第 9 组”、`ic_group=9`、`/api/state.picked={}`；恢复在线 3s 后 `picked` 仍为空。
- 复现：断网 → 点组号 → 观察成功提示 → 恢复网络 → 教师端该组仍未选。

#### F-12 迟到的旧 `/api/state` 响应会把学生误判为“老师让你们重新选择组号”

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/assets/student.js:632-649`（`pollState` 无请求序号），`student.js:651-690`（`handleState` 不比较 `st.version`；`groupConfirmed && st.started` 且旧状态里没有本组时直接清组）
- 触发条件：页面加载时首次 `/api/state` 较慢（弱网），学生在响应回来之前选组；`syncGroup` 成功后又会立即 `pollState()`，于是同时存在“选组前的旧请求”和“选组后的新请求/WS 推送”。
- 现象：旧响应最后到达，里面 `picked` 还是空；`groupConfirmed` 已为 true，代码执行“老师让你们重新选择组号”：清空 `group`、`ic_group`，回到选组遮罩，而服务端 `picked` 仍保留该组。
- 影响：学生被无故踢回选组，重新选又可能撞上自己占用的组；弱网教室更容易发生。
- 证据：注入 6s 延迟的首次 `/api/state` + 无 WebSocket 环境，选第 14 组后等待延迟响应，toast 变为“老师让你们重新选择组号”，页面回到 `wait-mask show`，而 `/api/state.picked` 仍有 `14`。
- 复现：开发者工具延迟 `/api/state` 6s 并禁用 WS（或断网后恢复）→ 立即选组 → 等旧响应到达。

#### F-13 造光“把红线埋进沙盘”判定被夹头端点自动满足，不拖导线中段也能完成并发热

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/assets/task3.html:517`（`BURIED_MIN=0.02`），`task3.html:728-747`（`trayCoverRect` 包含钢丝所在的沙面；`coverageRatio` 对整条导线采样），`task3.html:1071-1073`、`1082-1084`
- 触发条件：只把 4 个鳄鱼夹分别吸附到电池盒两端和钢丝两端，不动两根红色导线的中段。
- 现象：`buried=[true,true]`、`complete=true`，状态直接显示“连接完成，钢丝正在发热…”，3 秒后“钢丝被烫红了！”。导线的端点夹在沙盘内的钢丝上，采样点落在 `trayCoverRect` 里，41 个采样点中只要 1 个（2.4%）就达到 2% 阈值。
- 影响：活动核心的“埋线”操作可被跳过，与页面提示“拖动红色导线中段埋进沙盘”不符，判定失去教学意义。
- 证据：实测未移动 `wires[].mid`（仍为 `{x:.14,y:.46}`/`{x:.86,y:.46}`），4 个夹头吸附后 `getAnswer()` 返回 `buried:[true,true], complete:true`，3.4s 后 `heated:true`。
- 复现：打开造光页 → 只拖 4 个夹头到电池/钢丝 → 观察状态直接进入“连接完成/钢丝被烫红了”。

#### F-14 投屏开始阶段 `askLoop` 每 500ms 重复调用 `getUserMedia`，同时创建多条摄像头流

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/cast.html:194-217`（`start()` 无“启动中”标志），`cast.html:298-315`（每 500ms 判断 `action==='start' && !stream` 就再 `start()`；`stream` 要等 `getUserMedia` resolve 后才赋值）
- 触发条件：教师点投屏后，手机 `getUserMedia` 权限弹窗/启动耗时超过 500ms（手机常见）。
- 现象：在流的 Promise 返回前，轮询会再次进入 `start()`；实测 2.6s 内有 2 个 `getUserMedia` 同时 pending，可能弹出多个权限请求、创建多条流，旧流无人停止。
- 影响：手机相机被重复打开、耗电/发热，可能留下未释放的流。
- 证据：mock `getUserMedia` 延迟 4s，教师 `castAsk start` 后读取 `window.__gumCalls=2`、`__gumPending=2`。
- 复现：手机首次投屏时慢一点允许权限，观察权限弹窗/相机指示灯异常，或统计 `getUserMedia` 调用。

#### F-15（疑似）`video.play()` 失败时已获取的摄像头流没有停止，停止按钮也不可用

- 严重度：**P2（疑似）**
- 状态：疑似（代码路径确定，真机是否触发取决于 `play()` 失败场景）
- 文件:行：`web/cast.html:196-199`（先 `stream=s; video.srcObject=s; return video.play();`），`cast.html:211-217`（catch 只改文案，不 `stream.getTracks().stop()`、不 `stream=null`，也不恢复停止按钮）
- 触发条件：`getUserMedia` 成功但 `video.play()` 拒绝（浏览器策略、视频元素异常、部分 WebView）。
- 现象：状态显示“相机启动失败”，但 `stream` 仍持有轨道，相机指示灯继续亮；`#btnStop` 仍是 disabled，用户无法关闭，下一次开始还会再申请一条流。
- 影响：摄像头无法释放，隐私/耗电。
- 证据：用空 `MediaStream` + 正常 `getUserMedia` 复现 catch 路径：`liveBox` 未显示、`btnStop.disabled=true`、`gumCalls=1`；代码确认 catch 未停止轨道。验证方法：在 Android WebView/禁用自动播放策略下实际投屏，观察相机指示灯与 `stream` 状态。
- 复现：强制 `video.play()` reject（或使用不支持该流的 WebView）→ 开始投屏 → 看错误提示后摄像头是否仍亮、停止按钮是否可点。

#### F-16 教师投屏引导页的照片墙、计数、“未连接”提示是死界面，永远不会更新

- 严重度：**P2**
- 状态：已确认（与 requirements R-07 同一问题）
- 文件:行：`web/teacher.html:122`（`#castCount` 固定文字）、`teacher.html:133-136`（`#castGrid`/`#castEmpty`）、`teacher.html:142-146`（`#castLiveTip`/`#castNotConn`）；`web/assets/teacher.js:819-838`（`pollCast` 只更新状态条/`castLiveImg`，从不写这些元素）
- 触发条件：手机用 HTTP 浏览器拍照/选图上传到 `/api/cast`，或打开教师投屏层。
- 现象：`#castGrid` 子节点始终为 0，`#castEmpty` 一直显示，`#castCount` 始终“还没有投屏内容”；`#castLiveTip` opacity=0、`#castNotConn` display:none。
- 影响：教师无法在大屏看到手机浏览器拍的照片；页面文案承诺的照片墙/连接提示不存在。
- 证据：上传一张图片到 `/api/cast`（`ok:true`）后打开投屏层并等待 1.8s：`castGrid.children.length=0`、`castCount="还没有投屏内容"`、`castEmpty` display `block`、`liveTip` opacity `0`、`notConn` `none`。
- 复现：POST `/api/cast` 上传图片 → 教师点投屏 → 观察照片墙仍为空。

#### F-17 双击“保存并下课”会导出两份，课次号一次加 2

- 严重度：**P2**
- 状态：已确认（后端幂等缺口同时见 backend B-04）
- 文件:行：`web/assets/teacher.js:880-897`（`#finishSave` 点击后不禁用按钮/无 in-flight 标志）
- 触发条件：教师双击“保存并下课”，或慢响应时重复点。
- 现象：两个 `/api/finish` 都成功导出，生成 `光源-20261214-0133` 与 `光源-20261214-0133-2` 两个完整目录；`classId` 从 1 连续加到 3。
- 影响：重复文件夹、课次号跳号；教师可能把两份导出发给不同人，或误以为导出失败又点一次。
- 证据：`document.getElementById('finishSave').click();click();` 后导出目录出现两份、内容相同；重启后 `/api/state.classId=3`（只上过一节课）。
- 复现：填好下课表单 → 双击“保存并下课” → 查看导出目录和课次号。

#### F-18 WebGL 不可用时 `earth.html` 直接抛错，界面永久停在“正在生成地球…”

- 严重度：**P2**
- 状态：已确认（WebGL 关闭/被禁用环境；教学一体机/老显卡可能遇到）
- 文件:行：`web/assets/earth.html:67`（`new THREE.WebGLRenderer` 无 try/catch），`earth.html:24-27`、`48`（加载遮罩只在纹理完成时隐藏），`earth.html:298-303`
- 触发条件：浏览器禁用 WebGL、显卡驱动被 blocklist、无 GPU 的远程桌面/虚拟机。
- 现象：控制台连续报 `THREE.WebGLRenderer: A WebGL context could not be created`，未捕获异常 `Error: Error creating WebGL context`；`#loading` 一直显示“正在生成地球…”，教师/学生看不到任何降级提示或静态图。
- 影响：任务一（寻光）完全空白，教师无法判断是网络/设备问题。
- 证据：Chrome `--disable-gpu` 下打开任务一：控制台 7 条 WebGL 错误 + `earth.html:67` uncaught error；截图遮罩仍在。项目自带 `diag.html` 正是为这类设备准备的，但 earth 本身没有降级。
- 复现：Chrome 启动参数 `--disable-gpu` 或 `chrome://flags` 禁用 WebGL → 教师点任务一。

#### F-19 诊断页 `diag.html` 引用不存在的 `assets/task1-3d.html`，3D 自检永远失败

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/diag.html:65`（`fetch('assets/task1-3d.html')`）、`diag.html:96`（iframe src 同上）；仓库/嵌入资源中没有该文件（`curl` 404）
- 触发条件：按页面用途打开 `/diag.html` 做设备 3D 检测。
- 现象：日志显示“课件下载: HTTP 404 / 大小 0.00 MB”，随后 iframe 也 404，`__APP__` 永远不出现，40 秒后结论“课件 40 秒都没加载出来”。即使设备 WebGL 正常，也无法通过检测。
- 影响：教师无法用诊断页判断设备是否适合 3D；会误判为设备性能问题。
- 证据：CDP 打开 `/diag.html`：`net404` 两次 `assets/task1-3d.html`；日志第 1 段为“课件下载: HTTP 404”；`frames=1` 的 iframe 无法就绪。
- 复现：打开 `/diag.html` 观察日志/结论。

#### F-20 教师在任务四（溯光）时，学生刷新/新进入会卡在“请等老师发布任务”，且没有任何内容

- 严重度：**P2**
- 状态：已确认
- 文件:行：`web/assets/student.js:251-255`（`showTask('task4')` 直接 `return`，既不切 section 也不 `hideWait()`），`student.js:293-298`（`render` 在 `view=task4` 时只调用 `showTask`）
- 触发条件：教师已切到任务四且已开始上课；学生刷新页面、断线重连后重新加载，或新平板选组进入。
- 现象：学生端显示“请等老师发布任务 / 第 4 组已经就位，老师把任务发出来…”，没有任何任务内容；`stage4` 仍 `about:blank`，所有 `.task` 都没有 `active`。实际上教师已经发布了任务四。
- 影响：学生误以为课堂没开始；任务四虽不在学生端呈现，但也不应显示错误的“未发布”提示。若教师整节课停在任务四，学生刷新后一直空白。
- 证据：服务端 `view=task4, started=true`；带 `ic_group=4` 刷新学生页后：`waitMask="wait-mask show"`、`waitTitle="请等老师发布任务"`、`stage4="about:blank"`、四个 task 全部无 `active`。教师切回任务一后 2s 内自动恢复。
- 复现：教师切任务四 → 学生刷新 → 观察等待遮罩。

### P3

#### F-21 无截图提交（或截图保存失败）时，教师多组查看显示破图（`/api/shot` 404）

- 严重度：**P3**
- 状态：已确认
- 文件:行：`web/assets/teacher.js:400-405`（无条件 `img.src='/api/shot?...'`），`teacher.js:386-408`；服务端对无截图记录返回 404 JSON
- 触发条件：提交时 `shot` 为空（课件快照失败、接口直接提交），或服务端保存截图失败但记录保留（后端另有问题）。
- 现象：多选组号弹层里对应 `<img>` 404，显示浏览器破图；单组横幅仍正常。
- 影响：教师看不到该组画面，且无法区分“没交截图”和“加载失败”。
- 证据：对 `task1#6` 用空 `shot` 提交后，在教师多选弹层抓包到 `GET /api/shot?t=task1&g=6` 404；`shot-grid` 仍有该 cell。
- 复现：`POST /api/submit` 不带 `shot` → 教师多选该组 → 图裂。

#### F-22 `postMessage` 未校验来源/`targetOrigin`，任意窗口可驱动翻页与提示

- 严重度：**P3**
- 状态：已确认（代码检查；当前页面没有第三方嵌入，实际可利用面低）
- 文件:行：`web/assets/teacher.js:950-971`（只判断 `data.type==='task1-page'`，无 `ev.source`/`ev.origin` 校验，随后 `S.t1Page` 与 `POST /api/page`），`web/assets/task1.html:575`（`parent.postMessage(...,'*')`），`web/student.html:110-116`（同样无 source 检查），`student.js:612-619` 对 `task1-submit` 有 source 检查（这点是正确的）
- 触发条件：教师页中存在/将来接入任意 iframe，或用户在控制台/扩展注入消息；该 iframe 发送 `{type:'task1-page',page:4}`。
- 现象：教师端会直接切到第 4 页状态、改标题并上报 `/api/page`，学生端随之同步；不校验消息来自哪个 frame。
- 影响：低（目前只有同源课件 iframe）；但后续嵌入外部内容/广告/诊断页时会变成可被驱动课堂状态的入口。
- 证据：代码路径；`task1.html` 以 `'*'` 发送；教师端 handler 无来源判断。验证方法：教师页控制台 `window.postMessage({type:'task1-page',page:4},'*')`，观察 `__T.t1Page=4` 与服务端 `taskPage=4`。
- 复现：任意脚本/iframe 向教师窗口 post 上述消息。

#### F-23 首帧 classId 晚于选组时，`checkClass` 清掉 `ic_group` 但保留内存组号，刷新后要求重选

- 严重度：**P3**
- 状态：已确认（代码路径 + 无 WS/延迟状态模拟；正常 WS 快速首帧下不易触发）
- 文件:行：`web/assets/student.js:156-174`（`MY_CLASS !== s` 时无条件 `localStorage.removeItem('ic_group')`；`had` 为 false 时又不重置内存 `group`），`student.js:104-116`（选组时写入 `ic_class = MY_CLASS`，此时可能仍是空串）
- 触发条件：WebSocket 不可用/很慢，首帧 `/api/state` 在用户选组之后才到（或 `syncGroup` 后立即 `pollState` 先返回）。
- 现象：选组 600ms 后 `ic_group` 已被清空、`ic_class` 变为当前课次，但界面仍显示该组且任务已打开；刷新后 `sel.value` 为空，服务端 `picked` 仍保留该组，学生需重新选（同一 `dev` 可重选，但提示/体验混乱）。
- 影响：弱网/WS 失败时刷新丢组；若学生改选其它组，还会留下两个 picked（见 F-10/F-02）。
- 证据：禁用 `WebSocket` 并把首次 `/api/state` 延迟 3.5s，选第 14 组后 600ms 读取 `localStorage`：`ic_group=null, ic_class="3"`，而 `#groupSel` 界面仍为 14；随后旧状态到达触发 F-12 的误退回。
- 复现：禁用 WS + 延迟 `/api/state` → 快速选组 → 刷新。

#### F-24 回首页/等待遮罩时隐藏 iframe 但未卸载，课件继续运行

- 严重度：**P3**
- 状态：已确认
- 文件:行：`web/assets/teacher.js:214-227`（`showHome` 只移除 `sec.on`，不把任务 iframe 置 `about:blank`；对比 `showTask` 的卸载逻辑 `teacher.js:102-110`），`web/assets/student.js:216-243`（`showWait` 不卸载任务 iframe）
- 触发条件：教师从任务页点“首页”；学生被“全部退回重选”或断开组号后显示等待遮罩。
- 现象：`#stage1` 的 `src` 仍为 `assets/task1.html`；学生隐藏的任务 iframe 继续跑计时器/动画/3D。教师从首页直接回到同一任务时，旧状态还会沿用（与切任务会重载不一致）。
- 影响：大屏/平板额外 CPU/GPU 占用，老设备上更明显；状态语义不一致（首页返回不重置、切任务返回重置）。
- 证据：教师任务二 → 点首页：`#stage1.src` 仍为 `assets/task1.html`，`body.className` 为 `teacher hide-ans home`；学生端等待态代码同样未卸载。
- 复现：教师从任务二点首页 → 查看 iframe src。

#### F-25 反复切换任务时 `ensureLoaded` 每次追加一个 `load` 监听器

- 严重度：**P3**
- 状态：已确认（代码检查）
- 文件:行：`web/assets/teacher.js:42-54`（每次 `src` 为 `about:blank` 时重新赋值并 `addEventListener('load',...)`，旧监听器未移除）
- 触发条件：教师多次“任务二 ↔ 任务三 ↔ 任务四”切换。
- 现象：同一个 `<iframe>` 上累积多个 `load` handler，每次加载重复执行隐藏 loading 的相同逻辑；监听器随切换次数增长。
- 影响：内存/事件处理轻微增长，功能上不明显；属于资源泄漏。
- 证据：代码路径；iframe 元素始终复用（`frameOf` 不替换），只删除 `src`。
- 复现：连续切换 10 次任务，用 DevTools `getEventListeners($('#stage1'))` 观察 `load` 数量增加。

#### F-26（疑似）造光 `ready=true` 早于外链图片加载完成，过早提交的截图可能缺器材

- 严重度：**P3（疑似）**
- 状态：疑似
- 文件:行：`web/assets/task3.html:1513-1520`（脚本末尾直接 `ready:true`），`task3.html:1341-1347`（`snapshot` 的 `drawImg` 对 `!img.complete || !naturalWidth` 的图片直接跳过）
- 触发条件：平板在 task3 图片（sand_tray/battery/clips 等 PNG，共数 MB）下载完成前就点提交（提交按钮只等 `__APP__.ready`，见 `student.js:408-417`、`452-477`）。
- 现象：快照里只有背景/导线/状态文字，没有沙盘、电池、夹头；`getLayout` 仍完整，但教师看到的提交画面不完整。
- 影响：教师讲评时看到空白器材；真机弱网/首次缓存时可能发生。
- 证据：代码路径；图片加载监听只用于重新 `measure()`，没有推迟 `ready`。验证方法：开发者工具把网络设为 Slow 3G，加载造光页后立即提交，解码 data URL 检查像素/体积。
- 复现：清缓存 + 限速 → 进入造光 → 立即提交。

#### F-27（疑似）辨光拖动只处理 `pointercancel`，丢失指针捕获时影子图会卡住

- 严重度：**P3（疑似）**
- 状态：疑似
- 文件:行：`web/assets/task1.html:637-697`（`setPointerCapture`，只有 `pointerup`/`pointercancel` 收尾；无 `lostpointercapture`），`task1.html:687`（`_ignoreClickUntil` 仅 120ms）
- 触发条件：系统强制收回指针捕获（来电、手势导航、浏览器失焦）或触屏 click 延迟超过 120ms。
- 现象：`ghost` 影子图留在页面上、`start` 不清空，后续拖动/点击行为异常；或拖拽结束后 120ms 才到达的 click 再次切换选中状态。
- 影响：边缘手势/系统打断后课件需刷新；正常鼠标/单指拖动实测正常。
- 证据：代码路径；实测 8 个分类项拖放、池↔框移动均成功，未触发捕获丢失。
- 复现：拖动中按 Home/切后台/来电，返回后观察影子图是否残留。

#### F-28 `task2.html` 是未被引用的旧版辨光页，内容与现行任务二分叉

- 严重度：**P3**
- 状态：已确认
- 文件:行：`web/assets/task2.html`（整体；`task2.html:277-286` 的 8 个物品、`task2.html:317-325` 的实验选择题与 task1 不同）
- 触发条件：直接访问 `/assets/task2.html`；教师/学生页面都不引用它（`TASKS` 只含 task1/task3/task4）。
- 现象：可加载 200，但呈现另一套题目/答案结构，与现行辨光（task1）不一致；没有 `getCatalog/toggleThinkCard`，也不是当前 `__APP__` 契约的完整实现。
- 影响：维护/排查时容易误改旧页；若有人分享该 URL，学生看到与课堂不同的内容。
- 证据：`grep` 无引用；`curl` 200；与 task1 的 DATA/问题对比。
- 复现：访问 `/assets/task2.html`。

#### F-29 `task1-mock.html` 引用的 `assets/organs.js` 不存在，页面初始化即抛错、空白

- 严重度：**P3**
- 状态：已确认
- 文件:行：`web/task1-mock.html:54`（`<script src="assets/organs.js"></script>`），`task1-mock.html:58`（`window.ORGANS.forEach`）
- 触发条件：打开 `/task1-mock.html`。
- 现象：`organs.js` 404，随后 `TypeError: Cannot read properties of undefined (reading 'forEach')`，`#grid` 子节点 0，页面只剩标题和“已选 0 个”。
- 影响：预览/测试页不可用（当前不是主流程入口）。
- 证据：CDP：`net404 assets/organs.js`；exception 于 `task1-mock.html:58`；`grid.children.length=0`。
- 复现：打开 `/task1-mock.html`。

#### F-30 1024×768 下教师页出现 6px 纵向滚动

- 严重度：**P3**
- 状态：已确认
- 文件:行：`web/assets/style.css:394-399`（`.t1stage` `height:calc(100vh-262px); min-height:400px`），`style.css:958-961`（1200px 断点 `calc(100vh-248px)`），`.t-body` padding `style.css:329`
- 触发条件：教师机 1024×768。
- 现象：`documentElement.scrollHeight=774`、`clientHeight=768`，出现 6px 纵向滚动；无横向溢出。1920/1366 无滚动，学生/投屏/课件页在 390/768/1024/1366 下均无横向溢出。
- 影响：轻微，滚动条可能造成底部 dock 贴边；不影响操作。
- 证据：CDP 各尺寸测量表（见验证方法）；1024 时 `docSH=774`。
- 复现：1024×768 打开教师页。

#### F-31（疑似）投屏抓帧在 `video.videoWidth===0` 时直接 return，抓帧循环不会自我恢复

- 严重度：**P3（疑似）**
- 状态：疑似
- 文件:行：`web/cast.html:232-236`（`tick` 只安排一次 `grab`），`cast.html:246-247`（`if (!stream || sending || !video.videoWidth) return;` 不重新 `tick`）
- 触发条件：`start()`/切换摄像头后 `videoWidth` 仍为 0（元数据未就绪、摄像头返回空帧），或某次 `fetch('/api/castFrame')` 永久挂起导致 `sending` 长期为 true。
- 现象：摄像头已打开、状态显示“正在投屏”，但之后没有帧被发送，服务端 `seq` 不增长；只能停止/重开。
- 影响：投屏黑屏/静止，边缘时序。
- 证据：代码路径；空 `MediaStream` 测试时 `grab` 不产生帧。验证方法：真机开始投屏后观察 `/api/castInfo.seq` 是否长期为 0，或切前后摄像头复现。
- 复现：弱设备/首次切换摄像头后等待画面是否一直不动。

#### F-32 投屏开始时的“正在打开摄像头…”状态被 500ms 轮询覆盖成“已连上教室电脑…”

- 严重度：**P3**
- 状态：已确认
- 文件:行：`web/cast.html:195`（`say('正在打开摄像头…')`），`cast.html:291-295`（`setOnline` 在 `stream` 为空时会改写状态），`cast.html:311`（`askLoop` 每轮 `setOnline(true)`）
- 触发条件：`getUserMedia` 尚未 resolve 时轮询返回。
- 现象：用户看不到“正在打开摄像头…”/权限提示，状态在 500ms 后变回“已连上教室电脑 —— 老师在大屏点…”，误以为没有响应。
- 影响：用户可能重复点开始/以为投屏未触发。
- 证据：mock 延迟 4s 的 `getUserMedia`，2.6s 时 status 为“已连上教室电脑…”，尽管已有 2 个 pending 请求。
- 复现：慢速授权时观察状态文字。

#### F-33（疑似）地球纹理加载失败时加载遮罩永不消失

- 严重度：**P3（疑似）**
- 状态：疑似
- 文件:行：`web/assets/earth.html:296-303`（`done()` 只在 3 个纹理都成功回调时执行；`loader.load` 无 error 回调），`earth.html:311-313`
- 触发条件：内存不足/纹理解码失败/WebGL 纹理上传失败。
- 现象：即使 WebGL 正常，`#loading` 会一直显示“正在生成地球…”，星球不出现。
- 影响：任务一空白；与 F-18 不同，这条是纹理错误路径。
- 证据：代码路径；data URI 纹理为内嵌，正常环境未触发。验证方法：拦截 `texImage2D` 或限制 GPU 内存，观察 `#loading`。
- 复现：低内存设备/强制纹理上传失败。

## 三、任务三新版角色与活动准备说明（覆盖说明，未计入缺陷）

- `assets/task3.html?role=teacher`：`#prepBtn` 可见（`hidden=false`，计算 `display:flex`），点击后 4 条步骤、标题“活动准备及注意事项”、红字“⚠ 通电时千万不要触摸钢丝！”均显示。
- `assets/task3.html?mini=1`（学生）：`IS_TEACHER=false`，`#prepBtn.hidden=true`、`#prepMask.hidden=true`。这与 `docs/页面调整方案-PRD.md` 裁定“平板端也必须可用”相冲突，属于需求/产品裁定（requirements R-03），本报告不重复计缺陷；从代码行为看角色判断本身按注释工作。
- 实测造光互动：4 个夹头拖到电池左右/钢丝两端会自动吸附（`snapped=true`），拖到吸附半径内生效；完整提交/还原 `getLayout/applyLayout` 正常；`snapshot()` 约 130KB。

## 四、已检查未发现问题的部分（避免重复排查）

- **XSS**：教师/学生/投屏的动态提交内容、班级信息、批注、保存作业列表、`toast`、截图 alt 等均通过 `textContent`/DOM API 写入；`student.js:197` 的 `setStatus` 虽用 `innerHTML`，但传入的是固定文案或内部组号（1–15）。未找到可利用的提交内容注入路径。
- **组号 localStorage 清理**：教师“全部退回”（kick）后学生清 `ic_group` 并回到选组；教师“下课”后清 `ic_group`/`ic_class`（`student.js:711-726`）；正常课次变化会清组并提示（`student.js:156-174`）。仅 F-23 的时序边缘。
- **图片/视频路径**：task1 图片为内嵌 data URI；task3 新增 5 张 PNG、hero、think_fig、task3_setup、night.mp4、QR、APK 均 200；未发现图片 404（缺失的是 JS/HTML，见 F-19/F-29）。
- **布局**：1920/1366/1024 教师页，1366/1024/768/390 学生页，390/768 投屏页，1920/1024/768/390 的 task1/task3 页均无横向溢出；1024×768 教师页 6px 纵向滚动见 F-30；学生 390 宽顶栏偏挤属已知 R-12，未重复计。
- **task4**：`night.mp4` readyState=4、duration≈98.6s、无控制台错误；右上灯泡/下方灯泡/作业卡代码检查无阻断问题。
- **主流程实测通过**：开始上课→选组→任务二翻页（教师页 2/3/4 消息同步）→学生拖动分类（sun→yes、candle→no）→提交→教师组号回放/多组对比矩阵→批注绘制/同步→暂停/继续→全部退回→造光完整连接/发热。
- **iframe 重复加载**：除 F-25 的监听器累积外，未发现同一条消息被重复处理导致重复提交（`task1-submit` 有 `e.source` + `busy/locked` 保护）。

## 五、按页面统计

| 页面/文件 | P1 | P2 | P3 | 合计 | 编号 |
| --- | --- | --- | --- | --- | --- |
| 教师端 `teacher.html` / `teacher.js` | 3 | 4 | 3 | 10 | F-01、F-04、F-06；F-07、F-09、F-16、F-17；F-21、F-24、F-25 |
| 学生端 `student.html` / `student.js` | 1 | 5 | 1 | 7 | F-02；F-08、F-10、F-11、F-12、F-20；F-23 |
| 投屏 `cast.html` | 2 | 2 | 2 | 6 | F-03、F-05；F-14、F-15；F-31、F-32 |
| 地球 `earth.html` | 0 | 1 | 1 | 2 | F-18；F-33 |
| 辨光 `task1.html` | 0 | 0 | 1 | 1 | F-27 |
| 造光 `task3.html` | 0 | 1 | 1 | 2 | F-13；F-26 |
| 溯光 `task4.html` | 0 | 0 | 0 | 0 | — |
| 诊断 `diag.html` | 0 | 1 | 0 | 1 | F-19 |
| 预览 `task1-mock.html` | 0 | 0 | 1 | 1 | F-29 |
| 旧版 `task2.html` | 0 | 0 | 1 | 1 | F-28 |
| 样式 `style.css`（主页面） | 0 | 0 | 1 | 1 | F-30 |
| 跨页（postMessage） | 0 | 0 | 1 | 1 | F-22 |
| **合计** | **6** | **14** | **13** | **33** | |

其中标注“疑似”的条目：F-15、F-26、F-27、F-31、F-33（共 5 条）。

## 六、最严重的 5 条

1. **F-01 教师刷新后课堂控制全部不可见**（P1，必修）：教师 F5 一次就失去任务页签/暂停/下课，误点“开始上课”还会锁住学生。
2. **F-02 学生换组后保留上一组答案并可按新组提交**（P1，必修）：答案归组错误，旧组还会占用组号。
3. **F-03 手机投屏“停止”无效，摄像头自动重启**（P1，必修）：隐私/耗电问题，学生无法主动停投。
4. **F-05 HTTP 投屏页的拍照/选图回退区被隐藏**（P1，必修）：README 承诺的降级方案完全不可用，手机页面无任何可用操作。
5. **F-04 高 DPI 教师批注画布错位**（P1，常见设备）：Retina/125%·150% 缩放下批注只能画在左上区域且位置偏移。

> F-06（投屏二维码指向学生页）同为 P1，排在第 6；它与 F-05 一起构成投屏入口的两条主要故障路径。

## 七、清理说明

- 审计用的服务已停止；`go build` 产物、SQLite、导出目录、截屏和 CDP 脚本都只在 `/tmp/audit-a2`，未写入仓库。
- 仓库内只新增本文件；未改动 `web/`、`internal/`、测试、配置，未 commit。工作树原有的未提交 `task3.html`/`teacher.js` 及未跟踪图片保持原样。
