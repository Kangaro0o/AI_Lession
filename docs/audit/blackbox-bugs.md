# 黑盒端到端测试：按真实课堂流程找缺陷（A3-blackbox）

- 审计对象：当前工作树 `/Users/kelvin/.janus/work/goals/rmxm2derd`，基线 detached HEAD `d0db0d9`；工作树另带未提交改动 `web/assets/task3.html`、`web/assets/teacher.js`（其他子任务/用户改动），本次二进制按**工作树当前内容**构建，结论对应当前内容，不一定等于提交 `d0db0d9`。
- 构建与运行：`go build -o /tmp/audit-a3/classroom ./cmd/classroom`（Go 1.27.2 darwin/arm64）。服务均以独立 `-data`/`-photos` 目录、`-no-open`、`-no-single-check`、`-no-auto-exit` 启动在 8320–8330，HTTPS 用 8455；仅单实例/端口顺延用例按文档默认行为启动。
- 浏览器：Google Chrome 158 headless，经本机缓存的 Playwright 1.x（`channel:'chrome'`）驱动；接口用 curl 与 Python 3.9 `urllib` 驱动。所有临时数据/脚本在 `/tmp/audit-a3/`，测试后已清理。
- 判定依据：README.md、docs/FEATURES.md、docs/*PRD*.md、docs/*测试计划*.md。内部源码只用于构造请求和解释现象，不作为预期行为的来源。

## 结论摘要

- 核心课堂主流程可用：开始上课 → 选组（含同组第二台平板拒绝）→ 切任务 → 暂停/继续 → 提交与截图 → 点评 → 批注 → 全部退回 → 下课导出 → 自动退出；API 并发、坏 JSON、超大请求、路径穿越等未打挂服务。
- **无 P0**；发现 **3 个 P1、4 个 P2、4 个 P3**，另有 1 个未能在不干扰其他实例的情况下实测的疑似问题。
- 阻塞发布的问题：X-01（教师刷新后课堂控制消失）、X-02（投屏二维码指向错误页面）、X-03（重启丢失已归档轮次）。
- 可以接受但需记录的风险：投屏内存帧/磁盘孤儿清理不彻底（X-06/X-07），导出记录任务编号错误（X-05）。

## 缺陷清单

### X-01 教师大屏刷新/重开后回到首页，任务页签、暂停/继续、下课入口全部不可见；再点“开始上课”会把学生打回导入并暂停

- 严重度：**P1（常见操作出错，课堂被打断）**
- 关联：`/teacher`、`web/assets/teacher.js` 的 `render()`/`bootDone`
- 复现步骤：
  1. `classroom -port 8327 -data /tmp/a/data -photos /tmp/a/photos -no-open -no-https -no-single-check -no-auto-exit`
  2. 打开 `/teacher`，点“开始上课”，点“任务二”，点“继续任务”让课堂进入作答。
  3. 学生页选组后已跟随到任务二。
  4. 教师在浏览器按 F5 刷新 `/teacher`（或关掉标签页重新打开 `/teacher`）。
- 实际结果：页面回到首页 `body class="teacher hide-ans home"`；`.t-head` 计算样式 `display:none`，任务页签、`#homeBtn`、`#finishBtn` 全部不可见；`window.__T.view` 为 `null`，但服务端 `view` 仍是 `task3`、`paused:false`、`started:true`。此时页面唯一可点的课堂操作是“开始上课”；点它会 `POST /api/start` + `POST /api/pause{paused:true}`，服务端变为 `view:null, paused:true`，学生被退回导入页并锁住。
- 预期结果：刷新/重开教师页应恢复当前课堂（至少恢复当前任务视图与任务页签、暂停/继续、下课入口），不应把学生打回导入。依据：docs/FEATURES.md「教师大屏」要求切任务、暂停/继续、全部退回、下课随时可操作；README 说明课堂由教师大屏推进、浏览器只是入口。
- 证据：
  - 刷新后 DOM：`body class: teacher hide-ans home`、`start visible: true`、`task2 tab visible: false`、`homeBtn visible: false`、`t-head display: none`。
  - 刷新后点“开始上课”：`state before: {"view":"task3","started":true,"paused":false,...}` → `after: view=null paused=true started=true`。
  - 在 `started=true, view=task1` 时直接打开 `/teacher`，`#finishBtn` 也不可见（Playwright 点击超时 `element is not visible`）。

### X-02 教师“投屏”层的二维码编码的是学生答题页 URL，不是 HTTPS 投屏页或 APK；按页面文字扫码无法安装 App/打开投屏

- 严重度：**P1（投屏这一常用入口按说明操作走不通）**
- 关联：`/teacher` 投屏层 `#castQr`、`/qr.svg`、`#castHint`/`#castQrCap` 文案
- 复现步骤：
  1. 以 HTTPS 启动：`classroom -port 8324 -https-port 8455 -data /tmp/a2/data -photos /tmp/a2/photos -no-open -no-single-check -no-auto-exit`
  2. 打开 `/teacher`，点“投屏”，读取 `#castQr` 的 `src`（固定为 `/qr.svg`）。
  3. 下载并比较四份二维码：
     ```sh
     B=http://127.0.0.1:8324
     curl -s "$B/qr.svg" -o /tmp/q0.svg
     curl -s "$B/qr.svg?t=http://192.168.2.8:8324/" -o /tmp/q1.svg
     curl -s "$B/qr.svg?t=https://192.168.2.8:8455/cast" -o /tmp/q2.svg
     curl -s "$B/qr.svg?t=http://192.168.2.8:8324/cast.apk" -o /tmp/q3.svg
     md5 -q /tmp/q0.svg /tmp/q1.svg /tmp/q2.svg /tmp/q3.svg
     cmp -s /tmp/q0.svg /tmp/q1.svg && echo 'default == student'
     ```
- 实际结果：默认二维码与“学生答题页 URL”的二维码字节完全相同（MD5 均为 `5de3fe55…`），与 HTTPS 投屏页、APK 的二维码都不同。投屏层文案却写着“手机扫下面那个码，装上「课堂投屏手机」…”“这个码：安卓扫码装「课堂投屏手机」”。
- 预期结果：README「手机投屏：在教师页点“投屏”，用手机扫页面上的二维码；手机浏览器打开的是 HTTPS 地址」；二维码至少应指向 `https://<IP>:<https端口>/cast`，或明确指向 `/cast.apk`（若一个码同时承担安装和连接，需文案与内容自洽）。
- 证据：`default == QR(student URL)`；`default != QR(https cast)`；`default != QR(apk)`；`<img class="cast-qr" id="castQr" src="/qr.svg">`。

### X-03 重启后已归档轮次（rounds）全部丢失，当前轮次被重置为 1，导出缺数据

- 严重度：**P1（静默数据丢失）**
- 关联：`/api/pause`（继续任务归档）、重启恢复、`/api/state.rounds`、`/api/finish` 导出
- 复现步骤：
  1. 启动独立数据目录服务：`classroom -port 8329 -data /tmp/a9/data -photos /tmp/a9/photos -no-open -no-https -no-single-check -no-auto-exit`；`POST /api/start {}`，`POST /api/pause {"paused":false}`，`POST /api/view {"view":"task1"}`。
  2. `POST /api/submit` 第 1 组 → `{"yes":["round1"]}`。
  3. `POST /api/pause {"paused":true}` 再 `{"paused":false}`（归档第 1 轮并清空当前提交）。
  4. `POST /api/submit` 第 2 组 → `{"yes":["round2"]}`。
  5. 记录 `GET /api/state`，然后 `SIGTERM` 停止，使用同一 `-data`/`-photos` 重启。
  6. `GET /api/state`，再 `POST /api/finish` 导出。
- 实际结果：重启前 `round:2, rounds:{"1":{"task1#1":…round1}}, submissions:["task1#2"]`；重启后 `round:1, rounds:{}, submissions:["task1#2"]`。导出文本只有“第 1 轮 第 2 组 … round2”，第 1 轮的 round1 提交完全消失，且剩余提交被重新标成第 1 轮。
- 预期结果：docs/FEATURES.md「数据与持久化」写明“每次状态变更同步落库；重启后保留提交…”。归档轮次属于已提交数据，应随数据库恢复；至少要保留轮次编号，不能静默丢弃并重编号。
- 证据：`before restart: round 2 rounds {"1": …round1…} subs ['task1#2']` → `after restart: round 1 rounds {} subs ['task1#2']`；导出 `提交记录.json` 仅含 `"1": {"task1#2": …}`。

### X-04 用 HTTP 打开投屏页时，“拍照/选图上传”回退区被 CSS 隐藏，页面却提示“可以用下面的办法拍照上传”

- 严重度：**P2（HTTPS 不可用时的降级路径不可用）**
- 关联：`http://<教师机IP>:<端口>/cast`（非安全上下文）、`web/cast.html` 的 `photoBox`
- 复现步骤：
  1. 以 `-no-https` 启动服务：`classroom -port 8326 -data /tmp/a4/data -photos /tmp/a4/photos -no-open -no-https -no-single-check -no-auto-exit`（用局域网 IP 的 HTTP 地址，确保 `window.isSecureContext === false`）。
  2. 手机/浏览器打开 `http://192.168.2.8:8326/cast`。
- 实际结果：`navigator.mediaDevices` 不存在，页面把 `#liveBtns` 隐藏并设置 `#photoBox.style.display = ''`；但样式表 `#photoBox{display:none}` 仍生效，计算样式为 `none`。页面副标题显示“可以用下面的办法拍照上传”，实际看不到“拍照/选图片”按钮和 App/HTTPS 引导（`#warnHttp` 的父容器被隐藏）。
- 预期结果：README「手机投屏说明」写明 HTTP 页面只能拍照/选图上传，不能开摄像头；docs/FEATURES.md 也列出 `/api/cast` 浏览器拍照/选图上传。该降级 UI 应在 `!CAN` 时可见可用。
- 证据：`{secure:false, mediaDevices:false, photoBoxInline:"", photoBoxComputed:"none", warnComputed:"block", sub:"这个地址下浏览器不给用摄像头…可以用下面的办法拍照上传。"}`。

### X-05 导出的 `提交记录.txt` 把“任务二（辨光，task1）”标成“任务一（寻光）”

- 严重度：**P2（导出记录与课堂界面不一致，教师会读错）**
- 关联：`POST /api/finish` → `提交记录.txt`；`TaskLabel`
- 复现步骤：
  1. 教师页点“任务二”（`data-view="task1"`），学生正常提交一次（或 `POST /api/submit {"task":"task1",…}`）。
  2. `POST /api/finish {"school":"实验小学","className":"四(2)班","teacher":"王老师","dir":"/tmp/audit-a3/out5"}`。
  3. 打开导出的 `提交记录.txt`。
- 实际结果：真实浏览器提交（任务二）导出为：`第 1 组   任务一   00:47:00`；多次 API 提交的 task1 也全部写“任务一”。task3 写“任务三”正确。
- 预期结果：课堂界面与 PRD 的编号是：任务一=寻光（intro）、任务二=辨光（task1）、任务三=造光（task3）、任务四=溯光（task4）。依据 docs/教学页面修改建议2-PRD.md F-1 的映射与 `teacher.html`/`student.html` 页签（`data-view="task1"` 文案为“任务二”）；导出记录应使用同一编号。
- 证据：`out5/…/提交记录.txt`：`第 1 组   任务一   00:47:00`；`out1/…/提交记录.txt` 中 task1 条目均为“任务一”，task3 条目为“任务三”。

### X-06 下课导出、清空后，最后一帧手机投屏画面仍留在内存中，`/cast/stream` 继续返回旧画面

- 严重度：**P2（“导出后清空投屏缓存”未落实，存在隐私窗口）**
- 关联：`POST /api/finish`、`/cast/stream`、`/api/castInfo`、`/api/cast/clear`
- 复现步骤：
  1. 启动服务，发送一帧 ≥300B、以 `FF D8` 开头的画面：
     ```sh
     printf '\xff\xd8' > /tmp/f.bin; head -c 500 /dev/zero >> /tmp/f.bin
     curl -s -X POST --data-binary @/tmp/f.bin http://127.0.0.1:8326/api/castFrame
     ```
  2. 访问 `/cast/stream` 确认有画面。
  3. `curl -s -X POST -H 'Content-Type: application/json' -d '{"school":"","className":"","teacher":"","dir":"/tmp/a6/out"}' http://127.0.0.1:8326/api/finish`。
  4. 立刻再访问 `/api/castInfo` 与 `/cast/stream`。
- 实际结果：finish 后 1.06s，`/api/castInfo` 仍为 `connected:true, online:true, size:502`；`/cast/stream` 仍返回 `--frame…Content-Length: 502`，内容就是下课前的最后一帧。正常自动退出时窗口约 9 秒；`-no-auto-exit` 时会一直可回放。
- 预期结果：README「数据与隐私」与 docs/FEATURES.md 均写明导出完成后清空“投屏缓存”。清空后新的 `/cast/stream` 不应再返回旧画面，`castInfo` 不应仍显示在线。
- 证据：`finish` 后 `castInfo {"connected":true,"online":true,"size":502}`；`curl --max-time 2 /cast/stream` 首段为 `--frame\r\nContent-Type: image/jpeg\r\nContent-Length: 502…\xff\xd8…`。

### X-07 投屏照片在服务重启后成为磁盘孤儿，之后下课导出也不会清掉

- 严重度：**P2（旧手机照片长期留在 data/cast，清空承诺不成立）**
- 关联：`POST /api/cast`、重启后的 `cast.Store`、`POST /api/finish` 清空
- 复现步骤：
  1. `POST /api/cast {"data":"data:image/png;base64,…"}`，确认 `data/cast/c<ts>.png` 存在。
  2. 停止服务并用同一 `-data` 重启。
  3. `GET /api/castInfo` 与 `/cast/latest`。
  4. `POST /api/finish {...}`。
- 实际结果：重启后 `castInfo` 为 `seq:0,size:0`，`/cast/latest` 404（内存列表没有重新加载）；但 `data/cast/` 中旧文件仍在。finish 只删除内存列表里的文件，旧文件未被删除：`cast dir after finish: 1 files`。同进程上传后再 finish 能正常清掉（对照组：上传后 finish 从 2 个文件变 1 个，剩下的正是重启前遗留的那个）。
- 预期结果：README 写明 `data/cast/` 保存最近 40 张照片，且“导出完成后清空…投屏缓存”。重启不应让已保存照片变成不可见孤儿，更不应让 finish 清空不到它们。
- 证据：重启后 `castInfo {"seq":0,"size":0}`、`/cast/latest` 404；finish 后 `data4/cast/c1797180617313.png` 仍存在。

### X-08 `-no-open` 在“已有实例”分支被忽略，仍会打开浏览器

- 严重度：**P3（开发/无人值守场景的小瑕疵）**
- 关联：单实例检测分支、`-no-open`
- 复现步骤：已有课堂实例运行在 8100 时，执行 `classroom -data /tmp/f/data -photos /tmp/f/photos -no-open -no-https`。
- 实际结果：控制台打印“已为你打开大屏页面”，并调用 `OpenBrowser`；`-no-open` 没有生效。3 秒后进程退出。
- 预期结果：README 命令行参数写明 `-no-open 启动后不自动打开浏览器`；该分支应同样遵守。
- 证据：日志：
  `《光源》互动课堂已经在运行了…` / `已为你打开大屏页面，本窗口 3 秒后自动关闭。`（命令带了 `-no-open`）。

### X-09 `/api/pick` 对空 `dev` 不拦截，可被用来覆盖已占用的组号

- 严重度：**P3（正常前端不会触发；接口边界不一致）**
- 关联：`POST /api/pick`
- 复现步骤：
  1. `POST /api/pick {"group":"1","dev":"devA"}` → ok。
  2. `POST /api/pick {"group":"1","dev":"devB"}` → `taken`。
  3. `POST /api/pick {"group":"1","dev":""}` → ok，并覆盖 `picked["1"].dev`。
  4. `POST /api/pick {"group":"1","dev":"devC"}` → ok（因为上一步已把 dev 置空）。
- 实际结果：空 dev 请求成功并成为该组当前设备，随后任意新设备可再抢占。
- 预期结果：docs/FEATURES.md「一个组只能一台平板：`picked[group].dev` 不同即 `taken`」。缺少设备标识的请求至少应按冲突/坏请求处理，而不是清空占用。
- 证据：`pick-same-group-empty-dev status=200 {"ok":true,"group":"1"}`；`pick-same-group-devC-after-empty status=200 {"ok":true,"group":"1"}`。

### X-10 下课后再调用 `/api/start`，`finished` 仍为 true，接口返回 ok 但课堂无法重新开始

- 严重度：**P3（只在使用 `-no-auto-exit` 保持进程时出现）**
- 关联：`POST /api/start`、`finished`
- 复现步骤：完成一次 `/api/finish`（进程带 `-no-auto-exit` 仍在跑），再 `POST /api/start {}`，然后 `GET /api/state`。
- 实际结果：响应 `{"ok":true,"started":true}`，但状态仍是 `{"finished":true,"started":true,"paused":true}`；学生端/教师端继续显示“本节课已结束”，无法进入下一堂课。
- 预期结果：`/api/start` 返回 ok 应让课堂可用，或在 `finished` 状态下拒绝并提示需重启；“ok + 仍 finished”自相矛盾。依据 docs/FEATURES.md「开始上课」语义。
- 证据：`start after finished: {"ok":true,"started":true,"version":14}` → `{"finished":true,"started":true,"paused":true,...}`。

### X-11 `/teacher/`、`/student/` 尾斜杠返回 404，而 `/cast/` 正常

- 严重度：**P3（手输地址的小瑕疵）**
- 关联：静态路由
- 复现步骤：`curl -o /dev/null -w '%{http_code}' http://<host>:<port>/teacher/`（及 `/student/`、`/cast/`）。
- 实际结果：`/teacher/` 404、`/student/` 404、`/cast/` 200；`/teacher`、`/` 正常。
- 预期结果：同一页面的尾斜杠变体应一致地重定向或返回页面；`/cast/` 已做了兼容，说明其余入口遗漏。
- 证据：`/teacher/ 404`、`/student/ 404`、`/cast/ 200`、`/teacher 200`。

### X-12（疑似，未实测）单实例检测只探测 8100–8110，用 `-port` 启动的实例可能检测不到，两个实例可同时运行

- 严重度：**P3（疑似）**
- 关联：启动检测、`-port`
- 未实测原因：测试机上 8100 已被其他审计实例占用，无法在不干扰他人的情况下清空 8100–8110 来复现。
- 从外部观察到的现象：所有以 `-port 8320/8321/…` 启动的实例，正常启动（不加 `-no-single-check`）时都被 8100 上的实例拦截，说明检测固定扫描 8100–8110；`-port` 参数并不参与检测范围。
- 验证方法：确保 8100–8110 无课堂实例 → 实例 A 用 `-port 8320` 启动 → 实例 B 不加 `-no-single-check`、同样 `-port 8320` 启动。如果 B 进入端口占用/正常启动而不是“已经在运行”，则确认；再让 B 换 `-port 8321`，若两者同时运行且共用同一 `-data`，可进一步验证数据互相覆盖。
- 预期结果：README「双击后提示已经在运行」「两个版本不能同时开」；单实例检测应覆盖用户实际使用的端口。

## 需求歧义与观察（未计入缺陷）

1. **保存作业上限 12 次且静默丢弃最早记录**：对同一 `(task,group)` 连续 `/api/save` 13 次，`count` 停在 12，`/api/saves` 的 `i` 重排为 0..11，最早 `t0` 消失。文档只写“列出次数”，未说明上限；可能是产品选择，但界面没有提示，建议确认。
2. **保存作业跨重启、跨新课堂保留**：`/api/save` 一次 → 重启 → `/api/start` 新课堂 → `/api/saves?t=task3&g=1` 仍返回上一节课的记录。docs/FEATURES.md「重启后保留…作业」可支持该行为，但“开始上课”只清提交/批注，保存作业会混入下一节课，建议明确。
3. **暂停期间服务端仍接受提交**：`paused:true` 时直接 `POST /api/submit` 仍成功，暂停只靠学生页按钮禁用/遮罩。未找到文档要求服务端拒绝暂停期提交；若要求防绕过，应补服务端校验。
4. **下课成功提示不可见**：点“保存并下课”后，教师页在 WebSocket 推送的第一帧就整体替换为“本节课已结束”，`#finishDlg`/`#finishTip` 立即被移除，教师看不到“已保存到：具体目录”。导出本身成功（目录与文件已核对），只是自定义保存路径的回执不可读。
5. **学生端不呈现任务四（溯光）**：教师切到任务四时学生保持上一任务显示。这是 docs/教学页面修改建议2-PRD.md §3.1 的明确设计（`showTask('task4')` 跳过），不是缺陷。
6. **`/diag.html`、`/task1-mock.html` 的 404 与 JS 报错**：README「已知限制」已说明原包缺 `assets/task1-3d.html`、`assets/organs.js`；本次实测 `diag.html` 404×2、`task1-mock.html` 404 + `Cannot read properties of undefined (reading 'forEach')`，与已知限制一致，不计缺陷。
7. **导出文本只列 `answer.yes`**：辨光真实答案（picks/classes/explore）在 txt 中为空列，但完整数据在 `提交记录.json`。docs/FEATURES.md 明确 txt“答案里的 yes 选项”，属既定格式；仅提示教师如需辨光明细要看 JSON。

## 测试覆盖清单

### 已测并实际运行

| 区域 | 覆盖内容 | 结论 |
| --- | --- | --- |
| 构建/启动 | `go build`；默认端口 8100 被占时顺延到 8101；显式 `-port` 被占时的报错；单实例检测 3 秒退出；`-data`/`-photos` 创建 | 顺延与报错正常；单实例路径忽略 `-no-open`（X-08） |
| `/api/info`、`/api/state` | 字段、studentUrl/groupMax/site、shot 剥离、初始状态 | 正常 |
| 开始/暂停/继续 | `started/paused/accepting` 变化；继续时归档并清空、轮次 +1；暂停遮罩 | 正常（归档持久化见 X-03） |
| 选组 | `"01"→"1"`、`0/16/-1/abc/1.5/全角` 400、空 400、同组不同 dev `taken`、同 dev 刷新 ok、8 并发抢 1 组（1 成功 7 taken）、单组/全部 kick | 正常；空 dev 可抢占（X-09） |
| 提交 | 未开始 `not_started`；旧任务 `not_current`；同轮覆盖最新生效；空组号 `未编号`；非法任务/组号 400；`view:null` 时任意合法任务可交 | 与文档一致 |
| 截图 | data URL 写入 photos；`/api/shot` 200/404；覆盖不带 shot 删除旧图；坏图/超 8 MiB/坏 base64/非 data URL 均 400 且照片数不变 | 正常 |
| 保存作业 | 13 次 save 截断为 12；`/api/saves` 列表；`/api/saveShot` 200/404/-1/99；无 shot 的 `has:false`；`"01"` 归一化 | 正常（12 次上限见歧义） |
| 批注 | add/undo/clear；<2 点不增加笔数但 seq 前进；长轮询 10.12s 超时；seq 变化立即返回；暂停状态变化立即唤醒；学生 canvas 实际绘制 6744 像素、clear 后 0 | 正常 |
| 投屏 HTTP/HTTPS | castAsk start/bad action；castFrame 300B 下限/8MiB+1→413/非 JPEG→400；stream multipart 帧；cast/latest；cast 上传/清空；HTTPS `/cast` 200、`/` 302、`/teacher` 404、`/api/state` 404、证书 SAN 含 127.0.0.1 与局域网 IP、私钥 0600；HTTPS 帧与 stream | 协议正常；清空不彻底（X-06/X-07）；HTTP 回退 UI 隐藏（X-04）；二维码错误（X-02） |
| 下课/导出 | finishInfo 默认目录；指定目录导出目录名/`photos/`/txt/json；空课堂“本次没有收到提交”；默认桌面导出；导出失败（/System、文件路径）不丢数据；导出后 submissions/saves/annot/picked/rounds/photos 清空、classId+1、约 10s 自动退出；`/api/export.zip`（finish 前后、重启后）；多轮导出；文件名清洗（`../../etc` → `光源-etc-…`） | 导出/清空/退出正常；轮次重启丢失（X-03）；task1 标签错误（X-05） |
| 重启恢复 | 当前 submissions、截图、saves、homework、classInfo、classId、photos 保留；started/paused/view/taskPage/picked/annot 重置；finish 后 classId 持久 | 当前数据正常；rounds 丢失（X-03） |
| 异常输入 | 坏 JSON、`[]`、空 body、33 MiB body → 400；非法 task/group → 400；静态 `..`、URL 编码穿越 → 404；GET/PUT/DELETE 错方法 → 405 JSON；OPTIONS → 204 CORS；请求后服务仍可读 | 正常，无 5xx/崩溃 |
| 静态/媒体 | teacher/student/cast/task1/task3/task4/earth 页面；JS/CSS/图片 MIME；视频 Range 206（0-99、-50）、越界 416；APK 200 `application/vnd.android.package-archive` + attachment + Range；QR SVG；HTML no-cache/资源 max-age | 正常；`/teacher/` 404（X-11） |
| 并发 | 15 组并发 submit（15×200、15 条）；同组 10 并发 submit（10×200、1 条、1 张确定性截图、最后写入生效）；100 并发 state（100×200）；60 个 submit/state/pick 混合（全 200）；8 并发 pick（1 成功） | 正常，无 5xx、无锁死 |
| 浏览器主流程 | 教师+学生+第二台平板：15 个组号、同组冲突 toast、开始上课、任务二、暂停遮罩/按钮禁用、继续、学生提交（真实答案）、教师“已提交 1 组”、点组号回放横幅、批注绘制/撤回、暂停、全部退回、重新选组、下课结束页 | 主流程通过；教师刷新见 X-01 |
| 浏览器刷新/翻页 | 学生刷新保持组号与任务；教师刷新（X-01）；辨光第 1→2→3→4 页同步：教师 2/4 学生跟随，教师 3 学生停留 2 | 学生刷新/翻页通过 |
| WebSocket | `/ws` 首帧全量状态；pause/view 后连续推送 version 10→11→12；关闭正常 | 正常 |

### 未覆盖 / 无法验证

- 真机安卓 APK 安装与摄像头、真机 HTTPS 浏览器投屏（仅协议/页面级验证；无物理手机）。
- HTTPS 端口 8443–8453 的自动顺延（测试机该区间被其他实例占用，改用 8455）。
- 全部 8100–8110 被占用时的失败路径；`-port` 固定端口下的单实例检测（X-12 疑似，未实测）。
- Windows/macOS 打包产物、SmartScreen/Gatekeeper、防火墙提示；中文“桌面”/OneDrive 桌面候选（仅验证 `$HOME/Desktop`）。
- 真实 15 台平板同时在线、弱网/断网重连退避、WS 断开后长轮询兜底的完整时序（只验证了长轮询本身）。
- 造光（task3）拖拽连线、辨光拖动分类等课件内部交互（只验证 iframe 加载、通过真实提交取得默认答案、页面翻页同步）。
- 学生端任务三/任务四的可见操作（PRD 明确 task4 不呈现、task3 外层按钮隐藏）。
- 进程崩溃/断电等非优雅退出时的 SQLite 一致性；`SIGTERM` 优雅停止已测。
- 多网卡/多 IP 时二维码选哪个 IP；二维码内容的独立解码（用同 URL 生成的 SVG 字节一致性代替解码）。
- `/api/control`、`/api/clear` 的前端使用路径（接口存在，未作为课堂流程主路径测试）。
- 下课导出到中文桌面/OneDrive 的 Windows 实机路径。

## 并发、异常输入、导出后清空与重启恢复的明确结论

- **并发**：15 组提交、同组 10 次覆盖、100 次 state 读、60 个混合写/读/选组均返回 200，无 5xx、无死锁；同组并发最终只保留 1 条记录和 1 张确定性截图，符合“同轮覆盖”。并发选同一组 8 个请求只有 1 个成功。
- **异常输入**：坏 JSON/数组/空 body/33 MiB body 均 400；非法任务/组号 400；8 MiB+1 图片 400 且不落盘；8 MiB+1 投屏帧 413；静态与编码路径穿越 404；错方法 405。所有异常后服务仍正常响应。
- **导出后清空**：submissions/saves/annot/picked/rounds、`photos/`、被内存跟踪的投屏文件均清空，classId+1，约 10 秒后进程退出；**未清空**最后一帧内存画面（X-06）和重启前遗留的投屏照片（X-07）。
- **重启恢复**：当前轮提交、截图、保存作业、作业文字、班级信息、classId 恢复；课堂控制（started/paused/view/taskPage/picked/annot）按文档重置；**已归档轮次丢失且轮次号重排**（X-03）。

## 按区域统计

| 区域 | P0 | P1 | P2 | P3 | 合计 |
| --- | --- | --- | --- | --- | --- |
| 教师端页面/状态恢复 | 0 | 1 | 0 | 0 | 1 |
| 投屏/HTTPS | 0 | 1 | 2 | 0 | 3 |
| 下课/导出 | 0 | 1 | 1 | 0 | 2 |
| 启动/单实例 | 0 | 0 | 0 | 1（+1 疑似） | 1（+1） |
| API 边界（选组/开始） | 0 | 0 | 0 | 2 | 2 |
| 静态路由 | 0 | 0 | 0 | 1 | 1 |
| **合计** | **0** | **3** | **4** | **4（+1 疑似）** | **11（+1）** |

## 发布建议

- 当前不建议作为最终交付：X-01、X-02、X-03 属于课堂常用路径或数据完整性问题，建议修复后复验。
- 复验范围：教师页刷新/重开（X-01）；投屏二维码与 HTTP 回退页（X-02/X-04）；暂停/继续→重启→导出（X-03）；导出 txt 任务编号（X-05）；下课清空投屏（X-06/X-07）。
- 可接受风险（需产品确认）：12 次保存上限、保存作业跨课堂、暂停期服务端提交、下课回执不可见、尾斜杠路由。
