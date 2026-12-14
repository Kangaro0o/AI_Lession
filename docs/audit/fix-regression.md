# 《光源》互动课堂 · 修复后全量回归报告（FINAL-REG3）

- 验证日期：2026-12-14
- 收口更新：2026-12-14 依据 V-FIX-R 独立验证（§9）；§3 保留 FINAL-REG3 原始记录，§4 状态表与 §1/§5/§6/§7 结论已按收口结果更新
- 工作树：`/Users/kelvin/.janus/work/goals/rmxm2derd`（detached HEAD，含全部未提交修复）
- 验证方式：干净构建 + `go vet` / `go test` / `go test -race` + 真实服务 curl + headless Chrome 158 CDP 实走课堂主流程
- 限制：本报告只写本文件；未修改源码、测试、配置、前端或既有文档，未 `git commit`
- 临时产物：`/tmp/final-reg3/`（构建二进制、数据目录、导出目录、CDP 脚本与原始输出）；收口复验另见 `/tmp/vfixr-verify/`

## 1. 结论

**可提交（60 条已收口）**：60 条缺陷中，除 M-13 按用户裁定保留（局域网无鉴权，登记为已知风险，不计未修复）外，其余 59 条均已修复关闭——**已修复 59、不适用/已知风险 1、未修复 0**。原 10 条确定阻塞项全部有修复与实测证据；3 条口径依赖 P1 已按现行口径落地或文档同步；全量构建、vet、test、test -race 均通过；主流程未发现跨模块阻断回归。FIX-R（M-36/M-46/M-51/M-07 提示与自动退出文案）与 DOC-R（4 处文档同步 + 保存上限）已由 V-FIX-R 独立验证通过，结论为“可以提交”（§9）。

收口后：
- M-36（任务四时学生新进入/刷新空白）、M-46（1024×768 教师页 6px 纵向滚动）、M-51（`/teacher/` 尾斜杠 404）、M-07（保存上限 20 及 dropped 提示）均已修复，独立证据见 §4.4 与 §9。
- §5 原 4 处文档/文案不一致已由 DOC-R 同步，V-FIX-R 核对与实现一致，无残留。
- M-52 不同 `-data` 目录双开属既有设计残余，不作为本次缺陷。
- 剩余风险仅为环境/既有设计项（Windows 实机、真机触摸、真实慢速下载等，见 §6.2/§6.3），不阻断提交。

## 2. 构建与自动化测试

| 检查 | 命令 | 结果 |
| --- | --- | --- |
| 构建 | `CGO_ENABLED=0 go build -trimpath -o /tmp/final-reg3/classroom ./cmd/classroom` | 成功（`BUILD_OK`），二进制可启动 |
| 静态检查 | `go vet ./...` | 通过（无输出，`VET_OK`） |
| 全量测试 | `go test -count=1 ./...` | `EXIT=0`，7 个有测试的包全部 `ok`；`internal/server 5.375s`、`internal/state 1.650s`、`internal/store 2.547s`、`cmd/classroom 0.739s` |
| 竞态测试 | `go test -count=1 -race ./...` | `EXIT=0`，全部包 `ok`；`internal/server 7.094s`、`internal/state 3.157s`、`internal/store 3.597s` |

原始输出：`/tmp/final-reg3/test-count1.out`、`/tmp/final-reg3/race-count1.out`。

关键定向测试（单独 `-v` 运行，全部 PASS）：
`TestRestartKeepsArchivedRounds`、`TestPersistFailureRollsBack`、`TestPickEmptyDeviceCannotBypassClaim`、`TestSaveLimitReportsDropped`、`TestStartClearsFinished`、`TestBeginFinishRejectsLaterSubmits`、`TestPersistFailureIsReportedNotSwallowed`、`TestFinishDuringConcurrentSubmitsIsConsistent`、`TestFinishIsIdempotent`、`TestScreenshotsAreOnlyReadFromDisk`、`TestSaveShotRejectsBadIndex`、`TestCastClearDropsLiveFrameAndDisk`、`TestCastAskAfterDoesNotRestartStoppedCamera`、`TestPickEmptyDeviceAndSaveLimitAPI`、`TestExportTxtLabelsEscapesAndIncludesPicks`、`TestExportZipHasLengthAndFailsCleanly`、`TestWaitDownloadsWaitsForActiveDownload`、`TestCastInfoPhotoWallCountRecentAndClear`。

## 3. 主流程回归记录（真实服务 + Chrome/CDP）

服务：`/tmp/final-reg3/classroom -port 8399 -data /tmp/final-reg3/run/data -photos /tmp/final-reg3/run/photos -no-open -no-https -no-single-check -no-auto-exit`
Chrome：`--headless=new --remote-debugging-port=9333`，教师页 1920×1080、学生页 1024×768；辨光/造光/投屏另按需改视口。
原始输出：`/tmp/final-reg3/flow1.out`～`flow10.out`、`server3.log`。

> 下表为 FINAL-REG3 收口前的原始记录，未改写。其中第 32/33/39 项记录的 M-36/M-46/M-51 为收口前状态；FIX-R 修复后的独立复验见 §9。

| # | 真实操作 | 实际观察 | 判定 |
| --- | --- | --- | --- |
| 1 | 教师页初始 → 点“开始上课” | 服务端 `started=true, paused=true, view=null`；`body` 从 `teacher hide-ans home` 变为 `teacher hide-ans`，顶栏 `display:flex` | 通过 |
| 2 | 平板选第 3 组 | `/api/state.picked={"3":{dev:...}}`，`ic_group=3`，等待遮罩收起，toast“已选择第 3 组” | 通过 |
| 3 | 第 7 组已被另一设备占用，平板改选 7 | toast“这一组已经有别的平板选了”，下拉与 `ic_group` 回到 3；服务端仍只有 7 | 通过（M-21 冲突回退） |
| 4 | 拦截 `/api/pick` 使网络失败，学生选 8 | 约 10 秒后 `sel=''`、`ic_group=null`、等待遮罩 `show`、标题“选择你们的组号”、toast“选组失败，请重试”，服务端 `picked={}` | 通过（M-29 重试耗尽清理） |
| 5 | 恢复网络后改选 4 | `picked={"4":...}`，本地 `ic_group=4` | 通过 |
| 6 | 教师切“任务二” | 服务端 `view=task1, taskPage=1`；学生 `task1` section `active`，iframe 为 `assets/task1.html?mini=1`，初始 `page2` | 通过 |
| 7 | 教师 iframe 内“下一步” 1→2→3→4 | 服务端 `taskPage` 依次 2/3/4；学生依次 `page2`/停留 `page2`（第 3 页不下发）/`page3`（协议页 4） | 通过（含第 3 页守卫） |
| 8 | 辨光分类为空时点“提交任务” | toast“先把图片分到两边，至少分类一张再提交”，网络监听 `POST /api/submit` 次数 0，服务端无 `task1#4` | 通过（M-54 防空卷） |
| 9 | 通过 `__APP__.applyLayout` 放入 3 张图后再提交 | 恰 1 个 `POST /api/submit`；服务端记录 `picks/classes`；按钮 `disabled=true`、class `btn t1-sent`、文字仍“提交任务”；hint1“本题已提交，老师的大屏上能看到你们组的答案了。” | 通过（AC-23/AC-4） |
| 10 | 教师点第 4 组回放 | `#ansBanner1` 显示，文案“正在看第 4 组（任务二）”，iframe `body.className=review` | 通过 |
| 11 | 教师批注（DPR=2，画一笔） | 画布 backing 3840×2160、CSS 1920×1080、`getBoundingClientRect()` 1920×1080；笔画归一化坐标首点 `[0.5,0.5]`（对应 CSS 960,540），`/api/annot` 计数 +1 | 通过（M-22） |
| 12 | 教师“暂停任务” | 服务端 `paused=true`；学生 `#pause1` 加 `show`，提交按钮 disabled | 通过 |
| 13 | 教师“继续任务” | 服务端 `paused=false`、`round` 1→2、`rounds["1"]` 归档当前提交、当前 `submissions` 清空 | 通过（既有 D-10 行为） |
| 14 | 教师“全部退回重选” | 服务端 `picked={}`；学生 `ic_group=null`、等待遮罩 `show`、toast“老师让你们重新选择组号” | 通过 |
| 15 | 教师刷新/重开（课堂中） | 自动回到 `view=task1`，顶栏可见，按钮文案“返回课堂”；点“返回课堂”只恢复任务，不 POST start/pause，服务端 `view=task1`、`paused` 不变 | 通过（M-20 + FIX-W2） |
| 16 | 课堂中点“首页”再点“返回课堂” | 首页时 `view=null`（既有行为），按钮仍“返回课堂”；返回后 `view=task1`、`paused` 不变；回首页时 `#stage1 src=about:blank` | 通过（M-40） |
| 17 | 教师切“任务三” | 学生 task3 iframe 加载，`__APP__.ready=true`，快照长度 129,783 字节；学生端“保存一次/提交任务”按钮存在；师生两端 `#prepBtn.hidden=false`，弹层 4 条步骤 + “通电时千万不要触摸钢丝！” | 通过（M-42/M-56/M-58） |
| 18 | 造光只吸附 4 个夹头、导线中段未拖 | `getAnswer()` `complete=false, buried=[false,false]`，状态“把红色导线埋进沙盘” | 通过（M-31） |
| 19 | 将两条红线中段拖入沙盘（`midDragged=true`，mid≈0.5,0.7） | `getAnswer()` `complete=true, buried=[true,true], steelOnSand=true`；3.5 秒后 `heated=true`，状态“钢丝被烫红了！” | 通过（M-31/AC-23） |
| 20 | 学生“保存一次” → “提交任务” | `/api/saves` 1 条且 `has=true`；提交后服务端有 `task3#4`，answer 含完整连接/埋线/点亮状态；按钮 `btn sent` 禁用 | 通过（M-58） |
| 21 | 手机 HTTP 打开 `/cast`（`http://192.168.2.8:8399/cast`） | `isSecureContext=false`、`navigator.mediaDevices` 不存在；`#photoBox` computed `display:block`，`#btnCam` 162×52；副标题保留拍照上传说明 | 通过（M-23） |
| 22 | 上传一张投屏照片后打开投屏层 | `castCount=已收到 1 张投屏照片`、`#castGrid img` 1 张、`#castEmpty display=none`；未开 HTTPS 时二维码 `data-target=http://127.0.0.1:8399/cast.apk`，说明“没开 HTTPS：扫码下载…” | 通过（M-24/M-33） |
| 23 | `POST /api/castAsk {action:"start"}` → 读 `?after=0` → `stop` → 读 `?after=stop.n` | 先返回 `action=start`；停止后长轮询 2002ms 超时返回 `action=""`，不会把已停止的摄像头重新拉起 | 通过（M-09） |
| 24 | `POST /api/cast/clear` 后再看投屏层 | `castCount=还没有投屏内容`、`#castGrid img=0`、`#castEmpty display=block`；`/api/castInfo count=0,recent=[]` | 通过（M-19/M-33） |
| 25 | 教师“下课”填学校/班级/教师/目录并保存 | 服务端 `finished=true, started=false`；导出目录生成 `提交记录.txt/json`、`photos/`；再次 `/api/finish` 返回同一目录、同 count/photos | 通过（M-04/M-10） |
| 26 | 导出 txt | 第 1 轮 `第 4 组 任务二 ... 是光源：太阳、月亮；不是光源：镜子；自然光源：太阳、月亮`；第 2 轮 `第 5 组 任务二`、`第 4 组 任务三` | 通过（M-50/M-57） |
| 27 | `GET /api/export.zip` / `HEAD` | `Content-Length: 10302`，GET 字节数 10302，`unzip -t` 输出 `No errors detected` | 通过（M-10） |
| 28 | 下课自动退出（独立实例 8398，默认自动退出） | 下课后 59s 仍存活；71s 时进程已退出，日志“本节课已结束，数据已导出，互动课堂已关闭。”；导出文件完整 | 通过（M-10，实际 60s+收尾，非 9s） |
| 29 | 重启恢复（同 data 目录） | 重启前 `round=2, rounds=["1"], current=[]`；SIGTERM 重启后仍 `round=2, rounds=["1"]`，`rounds["1"]` 含 `task1#6`；`started=false, paused=true, picked={}` | 通过（M-01） |
| 30 | 同 data 目录再启动第二个实例（`-port 8399 -no-open`） | 3 秒退出，输出“已经在运行”，并因 `-no-open` 打印“不打开浏览器” | 通过（M-17/M-53） |
| 31 | 同端口不同 data 目录再启动 | 绑定失败退出：“端口被占用…” | 通过 |
| 32 | 课堂中 `view=task4`，学生新进入并选 4 | 学生 `wait-mask show`、无 active task、`#stage4=about:blank`、页签无 active | **未修复（M-36）** |
| 33 | 教师 1024×768 | `documentElement.scrollHeight=774`、`clientHeight=768`，仍有 6px 纵向滚动；1920×1080 无滚动 | **未修复（M-46）** |
| 34 | 重复点击当前“任务二”页签（已在第 2 页） | `t1Page=2`、标题“给这些发光的物体分分类”、`sec1` class 与 `taskPage=2` 均不变 | 通过（M-25） |
| 35 | 切任务离开再切回辨光 | 学生 iframe 切走时卸载；切回后未提交的 `map.moon='yes'` 被还原 | 通过（M-26） |
| 36 | 向教师窗口直接 `postMessage({type:'task1-page',page:4})` | `__T.t1Page` 与 `/api/state.taskPage` 均保持 1，伪造消息未生效 | 通过（M-38） |
| 37 | 学生已选 4 组并放入答案后改选 6 组 | 服务端 `picked` 只剩 6；新 iframe `getLayout().map` 全部为 null（旧答案不随组号带走） | 通过（M-21） |
| 38 | 投屏照片清空后再次上传/清空、投屏层轮询 | 上传后 1 张、清空后 0 张，UI 与服务端一致 | 通过（M-33） |
| 39 | `GET /teacher/`、`/cast/`、`/assets/task2.html` | `/teacher/ 404`、`/cast/ 200`、`/assets/task2.html 404`（文件已删除） | M-51 未修复；M-44 已修复 |
| 40 | 地球页（本机 headless 无 WebGL） | `#loading` class `fallback`，显示“这台设备暂时无法显示 3D 地球…”；`window.__EARTH__` 不存在，不再永久“正在生成地球…” | 通过（M-34/M-49） |
| 41 | 诊断页 `/diag.html` | “3D 支持: 不支持 x”，但“课件下载: HTTP 200 / 大小 3.02 MB”，请求为 `assets/earth.html`，无 `task1-3d.html` 404 | 通过（M-35） |
| 42 | 预览页 `/task1-mock.html` | `#grid` 8 个子节点，页面正常；除 `favicon.ico` 外无 4xx | 通过（M-45） |
| 43 | 两组无截图提交后教师多选查看 | 弹层标题“已选 2 组 · 任务二”，`#groupPopBody .shot-na` 2 个占位，无裂图 | 通过（M-37） |

## 4. 60 条缺陷逐条状态

状态口径：**已修复**=当前工作树有代码/实测证据；**部分修复**=主影响已消除但仍有残余；**未修复**=当前仍可复现；**不适用/已知风险**=口径变更、用户裁定或文档调整。

### 4.1 十条确定阻塞项（P1）

| 编号 | 状态 | 证据 |
| --- | --- | --- |
| M-01 重启丢归档轮次 | 已修复 | 实测重启前后均 `round=2, rounds=["1"]`，归档 `task1#6` 保留；`TestRestartKeepsArchivedRounds` PASS |
| M-02 持久化失败静默 | 已修复 | 写失败返回 `200 {ok:false,error:"persist"}` 并写日志；内存回滚；`TestPersistFailureIsReportedNotSwallowed` / `TestPersistFailureRollsBack` PASS |
| M-03 下课期间提交被吞 | 已修复 | `BeginFinish` 先关课堂再取快照；`TestFinishDuringConcurrentSubmitsIsConsistent` 8 轮并发，被确认的提交必在导出中，否则返回 `not_started` |
| M-09 投屏停止失效/摄像头自启 | 已修复 | 长轮询 `?after=` 停止后 2s 超时返回空 action；前端 `starting` 互斥；`TestCastAskAfterDoesNotRestartStoppedCamera` PASS；实测 start→stop→idle 无重启 |
| M-20 教师刷新丢控制 | 已修复 | 课堂中刷新自动回到 `view=task1`、顶栏可见、按钮“返回课堂”；点击不暂停/不重启；实测通过 |
| M-21 换组沿用旧答案 | 已修复 | 实测 4→6 后 `picked` 只剩 6，`getLayout().map` 全 null；冲突 7 时回退原组；旧组被 kick |
| M-22 高 DPI 批注错位 | 已修复 | DPR=2 实测 backing 3840×2160、CSS/rect 1920×1080，落点归一化 `[0.5,0.5]` 正确 |
| M-23 HTTP 投屏回退区隐藏 | 已修复 | LAN HTTP 实测 `secure=false/mediaDevices=false`，`#photoBox display:block`、`#btnCam` 162×52 |
| M-24 投屏二维码指向学生页 | 已修复 | 实测未开 HTTPS 时 QR `t=` 指向 `/cast.apk` 并提示下载 APK；HTTPS 分支代码改为 `https://<ip>:<port>/cast` |
| M-31 造光埋线被夹头自动满足 | 已修复 | 仅夹头吸附：`complete=false, buried=[false,false]`；拖中段入盘后 `complete=true, buried=[true,true]`，3.5s 发红 |

### 4.2 三条口径依赖 P1

| 编号 | 状态 | 证据 |
| --- | --- | --- |
| M-50 导出把辨光标“任务一” | 已修复（口径=课堂页签） | 实测 txt 写“任务二”；`TaskLabel("task1")=="任务二"`；`TestExportTxtLabelsEscapesAndIncludesPicks` PASS；README/FEATURES 已同步 |
| M-54 页内提交按钮/8-of-8 | 已修复（口径变更：只留外层按钮+防空卷） | `grep -c submitTaskBtn web/assets/task1.html` = 0；实测空卷点击 0 个 POST，有内容恰 1 个 POST；PRD AC-13 与 task1 说明已改为现口径 |
| M-55 task3 改版与 PRD 冲突 | 已修复（口径/文档同步） | 文档改为 2026-12-14 浅色单电池盒+埋线+四条件；实测 task3 背景 `rgb(253,254,251)` 浅色、`getLayout().v=4`、pieces 为 battery/tray/steel/clips/wires；`applyLayout` 增加 v1 兼容分支 |

### 4.3 M-13

| 编号 | 状态 | 证据 |
| --- | --- | --- |
| M-13 跨源可读状态并触发下课/选组 | **不适用 / 已知风险（用户裁定不修）** | 实测 `/api/state` 仍返回 `Access-Control-Allow-Origin: *`；`Content-Type: text/plain` 的 `POST /api/pick` 仍返回 `ok:true`。按用户裁定保持局域网无鉴权现状，README 已登记为已知风险，不构成回归 |

### 4.4 其余 46 条逐条状态

| 编号 | 级别 | 状态 | 证据 |
| --- | --- | --- | --- |
| M-04 并发/重复下课非幂等 | P2 | 已修复 | 6 个并发 finish 同一目录、`classId=2`；重复点击返回同一结果；实测二次 finish 同目录同 count/photos |
| M-05 截图覆盖失败删旧图 | P2 | 已修复 | 写临时文件后 rename，失败保留旧图；`TestSaveDataURLNamedFailureKeepsOldFile` PASS |
| M-06 空 dev 绕过组占用 | P2 | 已修复 | 实测 `pick{group:3}` 与其他人抢同组均返回 `taken`；`TestPickEmptyDeviceCannotBypassClaim` PASS |
| M-07 每组每任务仅留 12 次保存 | P2 | 已修复 | 上限提为 20；第 21 次 `/api/save` 返回 `dropped:true,droppedTotal=1`，`/api/saves` 带 `limit=20/dropped=1`；V-FIX-R 独立复现：学生端第 20 次 toast“已保存第 20 次”(ok)，第 21 次 toast“已达保存上限，最早的快照已被丢弃（最多保留 20 次）”(bad)，教师列表标题“最多保留 20 次，较早的 1 次已丢弃”；FEATURES 已写上限 |
| M-08 下课后 start 不清 finished | P3 | 已修复 | 实测 finish 后 `POST /api/start` → `finished:false, started:true`；`TestStartClearsFinished` PASS |
| M-10 export.zip 无入口/自动退出截断 | P3 | 已修复（口径调整） | 实测 zip 带 `Content-Length`、`unzip -t` 无错；自动退出实测 71s，且等待下载；README 明示“教师页无下载入口”，不再承诺界面入口 |
| M-11 截图 base64 长期驻内存 | P2 | 已修复 | 带截图提交后 `/api/state` 无 `data:image`，`shotPath` 不入视图，图片从磁盘读取；`TestScreenshotsAreOnlyReadFromDisk` PASS |
| M-12 Windows 虚拟网卡抢首选 IP | P2 | 已修复（单测/代码；Windows 未实机） | `LANIPs` 以默认路由为首选并排除 utun/vEthernet/Hyper-V/WSL 等；`TestLANIPs...` 3 项 PASS；无 Windows 实机复测 |
| M-14 saveShot 非整数 i 落第 0 张 | P3 | 已修复 | 实测 `i=abc` 返回 400 `bad i`；`TestSaveShotRejectsBadIndex` PASS |
| M-15 QR 文本无限制/缓存无上限 | P3 | 已修复 | 实测 3000 字符 `t` 返回 400 `t too long`；缓存上限 256，`TestCacheEvictsBeyondLimit` PASS |
| M-16 IP 变化复用旧证书 | P3 | 已修复 | `EnsureCert` 校验 SAN，不覆盖则重签；`TestEnsureCertRegeneratesWhenIPChanges` PASS |
| M-17 单实例探测/绑定竞态 | P3 | 已修复 | data 目录 `O_EXCL` 锁；同 data 第二实例 3s 退出；`TestInstanceLockIsExclusiveAndCleansStale` PASS |
| M-18 导出 txt 可注入换行 | P3 | 已修复 | `cleanText` 清理 CR/LF/控制字符；`TestExportTxtLabelsEscapesAndIncludesPicks` 注入伪造行未被写出 |
| M-19 投屏清空不彻底 | P2 | 已修复 | 实测 clear 后 `count=0/recent=[]`，`/cast/stream` 不再回放（2s 内 0 字节）；`TestCastClearDropsLiveFrameAndDisk` PASS |
| M-25 重复点当前页签重置 | P2 | 已修复 | 实测重复点“任务二”后 `t1Page=2`、标题/徽标/`taskPage=2` 不变 |
| M-26 切任务丢未提交作答 | P2 | 已修复 | 实测切走再切回 `map.moon='yes'` 还原；卸载前 `getLayout` 快照 |
| M-27 保存作业响应乱序串组 | P2 | 已修复 | 代码用 `AbortController` + 请求序号 + 校验 `S.picked[0]===g`；V-FIX-W 已测常路径；未再做两组延迟压测 |
| M-28 选组并发占两组 | P2 | 已修复 | 代码 `pickSeq` 丢弃过期响应、先 kick 旧组；服务端 `Pick` 同 dev 只保留新组；强制乱序释放 pick 后最终仅 1 组（11）。极端乱序残余见 §6 |
| M-29 选组失败仍提示成功 | P2 | 已修复 | 实测重试耗尽后本地组号/localStorage 清空、回选组遮罩、toast 失败；恢复网络可正常重选 |
| M-30 迟到旧状态误判重选组 | P2 | 已修复 | `handleState` 以 `version` 丢弃旧响应；刷新/轮询不倒退；V-FIX-W 实测通过 |
| M-32 play() 失败流未停止 | P2 | 已修复 | cast.html catch 中 `getTracks().stop()`、`stream=null`、恢复开始/停止按钮；代码检查 + V-FIX-W |
| M-33 投屏照片墙死界面 | P2 | 已修复 | 实测上传后 `castCount/照片墙/空态` 正确；清空后归零；`TestCastInfoPhotoWallCountRecentAndClear` PASS |
| M-34 WebGL 不可用地球永久加载 | P2 | 已修复 | 实测无 WebGL 时 `#loading.fallback` 显示降级文案，`__EARTH__` 不存在，不再卡“正在生成” |
| M-35 诊断页引用不存在 3D 文件 | P2 | 已修复 | 实测 diag 请求 `assets/earth.html` 200，无 `task1-3d.html`，日志“课件下载: HTTP 200” |
| M-36 任务四时学生刷新卡等待页 | P3 | 已修复 | V-FIX-R：`view=task4, started=true` 时新进入/选组/刷新均显示“老师正在使用任务四（溯光）/本机不显示，请稍候”，`activeTasks=[]`、`stage1/stage4=about:blank` 但页面有明确文字；教师切 task1 后 `waitShown=false`、task1 active、`stage1=assets/task1.html?mini=1`；再切 task4 又回提示并卸载 iframe |
| M-37 无截图提交显示破图 | P3 | 已修复 | 实测两组无截图提交后多选弹层有 2 个 `.shot-na`“无截图”占位，无裂图 |
| M-38 postMessage 无来源校验 | P3 | 已修复 | 实测向教师窗口伪造 `task1-page` 消息被忽略；发送端 `targetOrigin=location.origin`，教师/学生接收端校验 `source` 与 `origin` |
| M-39 首帧 classId 晚到清组号 | P3 | 已修复 | `checkClass` 首帧 `had=false` 只补齐不清 `ic_group`；V-FIX-W 实测延迟首帧通过 |
| M-40 回首页不卸载 iframe | P3 | 已修复 | 实测回首页 `#stage1 src=about:blank`、`#tEmpty display=flex`；学生等待遮罩同样 `unloadTask` |
| M-41 反复切任务累积 load 监听 | P3 | 已修复 | `ensureLoaded` 使用 `{once:true}`，不再累积 |
| M-42 task3 ready 早于器材图 | P3 | 已修复 | 实测 `ready=true` 且快照 129,783 字节（缺陷时约 38,303）；器材图 `load/error` 后置 ready，8s 兜底 |
| M-43 拖动丢指针捕获影子卡住 | P3 | 已修复 | 新增 `lostpointercapture`/`pointerleave` 收尾，click 忽略窗延长到 400ms |
| M-44 未引用的旧 task2.html | P3 | 已修复 | 文件已删除，`GET /assets/task2.html` 404；文档改为“已删除，辨光以 task1.html 为准” |
| M-45 task1-mock 引用不存在 organs.js | P3 | 已修复 | 实测 `#grid` 8 个节点，页面正常；改为内联 SVG 数据，无 `organs.js` 请求 |
| M-46 1024×768 教师页 6px 滚动 | P3 | 已修复 | V-FIX-R：教师页 1024×768 实测 `scrollHeight/clientHeight=768/768`（delta=0）；1366×768=768/768、1920×1080=1080/1080 无回归；`style.css:966` 1200px 断点 `.t1stage` 由 `100vh-248px` 改 `100vh-254px` |
| M-47 抓帧 videoWidth=0 不自恢复 | P3 | 已修复 | 新增看门狗与 `grabTimer`，`videoWidth=0` 时继续 `tick()`，`sending` 超 5s 解锁 |
| M-48 开始状态被轮询覆盖 | P3 | 已修复 | `setOnline` 在 `stream || starting` 时直接返回；启动中不再被 500ms 轮询改写 |
| M-49 纹理失败遮罩不消失 | P3 | 已修复 | 三个纹理 `loader.load` 均带 error 回调，失败走 `done(false)` 进入同一 `.fallback` 降级；M-34 实测同一路径可见 |
| M-51 `/teacher/` 尾斜杠 404 | P3 | 已修复 | V-FIX-R：`curl` 不跟随得到 `HTTP/1.1 308`、`Location: /teacher`；`curl -L` 最终 200 含 `id=homeBtn`；浏览器访问 `/teacher/` 后 `pathname=/teacher`、`window.__T` 与 homeBtn 存在。因页面用相对资源路径，采用 308 而非直出 200；`server_test.go` 已覆盖 |
| M-52 单实例固定探测 8100-8110 | P3 | 已修复 | 端口范围跟随 `-port`，data 目录锁跨端口生效；同 data 实测被拦。不同 `-port` + 不同 `-data` 的双开属既有设计残余，不作为本次缺陷（见 §6.2） |
| M-53 `-no-open` 在已有实例分支被忽略 | P3 | 已修复 | 实测第二实例 `-no-open` 输出“不打开浏览器”并 3s 退出，未拉起浏览器 |
| M-56 活动准备仅教师可见 | P2 | 已修复 | 实测教师与学生 task3 两端 `#prepBtn.hidden=false`，弹层 4 条步骤 + 红字警示逐字存在 |
| M-57 导出 txt 不含辨光作答 | P2 | 已修复 | 实测 txt 追加“是光源/不是光源/自然光源/人造光源”摘要；`TestExportTxtLabelsEscapesAndIncludesPicks` PASS |
| M-58 造光/溯光无保存/提交入口 | P2 | 已修复 | 实测学生任务三“保存一次”可点并成功落一条 save，“提交任务”可提交；溯光仍按设计不呈现。DOC-R 已同步 `docs/FEATURES.md:16`（任务三按钮可见可用，仅 task4 隐藏） |
| M-59 闪电/篝火白底角标 | P3 | 已修复 | `task1.html` 对 lightning/bonfire 加 `clip-path:inset(0 round 8%/10%)`；V-FIX-C 实测四角近白像素 0（篝火 1 个火焰亮部） |
| M-60 FEATURES 大面积过时 | P3 | 已修复 | 任务编号、四页辨光、hint1 第 4 页、`.t1-sent`、`/api/page`、task2 删除、diag/mock 均已同步；§5 原 4 处由 DOC-R 同步，V-FIX-R 核对一致，8 份文档未标注旧口径扫描为 0 |

## 5. 文档与实现一致性核对

已核对为**一致**：
- task3 新口径：浅色主题、单电池盒（三节预装）、沙盘/钢丝/4 夹头/2 红导线、四条件判定、`getLayout v4`、双端活动准备灯泡。实测背景 `rgb(253,254,251)`、`v=4`、pieces 正确（`docs/页面调整方案-PRD.md` F-14/F-15、AC-22～AC-26）。
- 辨光外层按钮 + 防空卷：`task1.html` 无 `submitTaskBtn`；空卷点击不发请求；有内容恰 1 个 POST；提交后浅蓝禁用、无“已上传大屏”。（`教学页面修改建议2-PRD.md` AC-23、《页面调整方案》AC-13）
- 导出编号：task1=任务二、task3=任务三、task4=任务四，实测 txt 与 README/FEATURES 一致。
- `task2.html` 已删除：文件不存在、HTTP 404，PRD/测试计划均写明“已删除，辨光以 task1.html 为准”。
- `diag.html` 改测 `earth.html`、`task1-mock.html` 内联数据，README/FEATURES 已同步。

**收口后状态（DOC-R + V-FIX-R）**：FINAL-REG3 列出的 4 处不一致均已同步，无残留。
1. `docs/FEATURES.md:16`：已改为任务三“保存一次/提交任务”可见可用，仅 `#task4 .task-actions` 隐藏（与 `style.css` 现行规则一致）；旧“按钮区按 CSS 隐藏”口径已标注作废。
2. `docs/FEATURES.md:121`：已按 `export.go` 的 `task1Summary` 写清 `picks/classes` 可读摘要（旧格式仅渲染 `yes`、无 `picks/classes` 时摘要列为空）。
3. `README.md:77/169` 与 `web/assets/teacher.js:1030`：已统一为“约 60 秒后自动退出（等待导出下载完成后退出）”，与 `cmd/classroom/main.go:146` 的 `time.Sleep(60*time.Second)` + `WaitDownloads` 一致；`web/` 内无“9 秒”残留。
4. `docs/页面调整方案-PRD.md:154`：埋线已写只采样中段 `t∈[0.18,0.82]`、覆盖率阈值 8%（`BURIED_MIN=0.08`），吸夹头端点不算，`≥2%` 已标注为修订前口径。

另：`docs/页面调整方案-PRD.md:123` 只写 `applyLayout` 兼容 v3；实现还兼容 v1（已提交版旧造光），属文档未覆盖的增量能力，不算冲突。DOC-R 全量扫描 8 份文档，未标注的“9 秒/12 次/≥2%/按钮隐藏”旧口径为 0；`docs/页面布局优化-PRD.md:53` 的 T8 回退叙事保留为明确标注的历史记录，非现行口径。

## 6. 未修复项与剩余风险

### 6.1 未修复项

**无（0 条）**。FINAL-REG3 时的 3 条 P3（M-36/M-46/M-51）已由 FIX-R 修复并经 V-FIX-R 独立复验；M-07 前端提示与 M-60 文档残留已收口。详见 §4.4 与 §9。

### 6.2 部分修复/已知限制

- **M-52（P3，既有设计残余）**：同 data 目录/默认双击场景由锁拦截；不同 `-port` + 不同 `-data` 的两个实例仍可同时运行，与修复前一致，属既有设计，不作为本次缺陷。
- **M-12（P2）**：Windows 虚拟网卡选择逻辑已改并有单测，但本机无 Windows 实机，未复测真实 Hyper-V/WSL/VPN 环境。
- **M-16（P3）**：证书 SAN 变化重签有单测，未做真实 DHCP 换网/IP 切换端到端。
- **M-13（P2）**：按用户裁定保持无鉴权；CORS `*` 与 `text/plain` POST 仍可被局域网内任意网页利用，登记为已知风险（本次唯一不修项）。
- **既有行为非本次回归**：暂停期间直接调用 `/api/submit` 仍成功（D-8，仅靠前端暂停遮罩）；教师点“继续任务”会把本轮提交归档并清空（D-10，文档已写明）；进入“首页”仍会 `POST /api/view` 置空（返回课堂可恢复）。

### 6.3 未验证/环境限制

- 自动退出“有下载在途”分支：FINAL-REG3 只验证无下载时 71s 退出；FIX-R/V-FIX-R 只核对文案与 `WaitDownloads` 代码路径，未在真实慢速 ZIP 下载过程中端到端复测。
- Windows 实机：LAN IP 选择、路径/控制台自动退出等未在 Windows 复测（M-12 等）。
- 手机真机/平板触摸：只用 headless Chrome 桌面视口与 DPR 模拟；未在真实 Android/iPad 触摸环境复测（含 M-36 选组、造光拖动中段）。
- 低高度小屏：V-FIX-R 记录 1200px 宽以下、高度低于约 654px 时教师页仍有纵向滚动（`.t1stage min-height:400` 既有下限），不在本次验收尺寸（1024×768）内。
- `/teacher/` 308 依赖客户端跟随重定向；极旧客户端可能停在 308。
- cast.html 的 `play()` 拒绝路径：代码与 V-FIX-W mock 证据，未在真实浏览器策略拒绝下重放。
- 造光埋线是使用 `__APP__.applyLayout` 注入 `midDragged` 布局验证判定；未用真实手指/鼠标拖动中段完成一次完整交互。

## 7. 发布判断

- **阻断问题：0 条**。原 10 条确定阻塞（M-01/02/03/09/20/21/22/23/24/31）全部通过；3 条口径依赖 P1（M-50/54/55）已按现行口径修复；全量 vet/test/test -race 通过；主流程 43 项实测无阻断回归；FIX-R/V-FIX-R 与 DOC-R 收口后，60 条为 **59 已修复 / 1 不适用-已知风险（M-13）/ 0 未修复**。
- **可提交**。依据 V-FIX-R 独立验证结论“可以提交”（§9），无需再同步文档或修改代码。
- 接受以下剩余风险：
  - M-13 局域网无鉴权（用户已裁定接受）；
  - M-52 不同 `-data` 目录双开为既有设计残余，不作为本次缺陷；
  - Windows 实机、真机触摸、真实慢速下载等环境项未复测（§6.3）。
- 结论口径：按“除 M-13 用户裁定外 60 条全部关闭”，本次回归结论为**可提交**。

## 8. 证据索引

| 内容 | 路径 |
| --- | --- |
| 构建产物 | `/tmp/final-reg3/classroom` |
| 测试/竞态原始输出 | `/tmp/final-reg3/test-count1.out`、`/tmp/final-reg3/race-count1.out` |
| 主流程 CDP 输出 | `/tmp/final-reg3/flow1.out`～`flow10.out` |
| 服务日志 | `/tmp/final-reg3/run/server3.log`、`/tmp/final-reg3/auto/server.log` |
| 实测导出（含 txt） | `/tmp/final-reg3/run/ui-export/`、`/tmp/final-reg3/auto/export/` |
| 重启前后状态 | `/tmp/final-reg3/run/before-restart.txt`、`after-restart.txt` |
| CDP/Node 脚本 | `/tmp/final-reg3/cdp.mjs`、`flow1.mjs`～`flow10.mjs` |

## 9. 收口补充验证（V-FIX-R，2026-12-14）

FIX-R 修复 M-36/M-46/M-51/M-07 与自动退出文案，DOC-R 同步文档；V-FIX-R 独立构建、使用独立临时目录与独立 Chrome 实例复验，判定“通过／可以提交”，未修改文件、未 commit。逐项独立证据：

| 项 | V-FIX-R 独立复现证据 |
| --- | --- |
| M-36 | `view=task4, started=true` 新进入无组号：`waitMask` 带 `show`，标题“老师正在使用任务四（溯光）”、副文案“本机不显示，请稍候…”，`activeTasks=[]`，`stage1/stage4=about:blank`，页面有可见文字；选组 3 与刷新后仍显示同一提示、grid 隐藏；教师切 task1 后 `waitShown=false`、task1 active、`stage1=assets/task1.html?mini=1`；再切 task4 又回提示并卸载 iframe。 |
| M-46 | 教师页 1024×768 实测 `scrollHeight/clientHeight=768/768`（delta=0）；1366×768=768/768；1920×1080=1080/1080，均无纵向滚动。 |
| M-51 | `curl` 不跟随：`HTTP/1.1 308`、`Location: /teacher`；`curl -L` 最终 `/teacher` 200 含 `id=homeBtn`；浏览器访问 `/teacher/` 最终 `pathname=/teacher`、`window.__T` 与 homeBtn 存在、CSS 背景 `rgb(8,9,10)`。 |
| M-07 | 经 `/api/save` 填到 19 次；学生端第 20 次 toast“已保存第 20 次”(ok)，第 21 次 toast“已达保存上限，最早的快照已被丢弃（最多保留 20 次）”(bad)，按钮“保存一次（已存 20 次）”；`/api/saves` 返回 `n=20 limit=20 dropped=1`；教师端列表标题“最多保留 20 次，较早的 1 次已丢弃”。 |
| 自动退出文案 | 拦截 finish 响应后教师页实测“已保存到：…（约 60 秒后自动退出，正在下载的导出文件会等下载完成）”；`main.go:146` 为 `time.Sleep(60*time.Second)` 后 `WaitDownloads`。 |
| 自动化 | `go vet ./...` 退出码 0（无输出）；`go test -count=1 ./...` 退出码 0，7 个有测试包全 ok；`go test -count=1 -race ./...` 退出码 0，全部 ok；定向 `TestStaticRoutesMIMEAndRange`、`TestSaveLimitReportsDropped`、`TestPickEmptyDeviceAndSaveLimitAPI`、`TestExportTxtLabelsEscapesAndIncludesPicks` PASS。 |
| 文档 | DOC-R 4 处已同步：`docs/FEATURES.md:16`、`docs/FEATURES.md:121`、`README.md:77/169` + `web/assets/teacher.js`、`docs/页面调整方案-PRD.md:154`；V-FIX-R 逐项核对与实现一致，8 份文档未标注旧口径扫描为 0。 |

结论：FIX-R 与 DOC-R 均通过独立验证；60 条收口为 **59 已修复 / 1 不适用-已知风险（M-13）/ 0 未修复**，可提交。

原始报告：`/Users/kelvin/.janus/data/goals/rmxm2derd/outputs/V-FIX-R/V-FIX-R-a1-report.md`；独立验证临时产物 `/tmp/vfixr-verify/`。

FINAL-REG3 未修改任何源码、测试、配置、前端或既有文档，未执行 `git commit`；本轮 REG-UPDATE 仅更新本报告，未改代码或其他文档，未 `git commit`。
