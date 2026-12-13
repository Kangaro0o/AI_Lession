# 《光源》互动课堂最终缺陷登记表（A5-merge）

- 汇总基线：工作树 detached HEAD `d0db0d9`，含未提交改动 `web/assets/task3.html`（重写，+1367/-627）、`web/assets/teacher.js`（task3 iframe 加 `?role=teacher`，第 47 行）及 7 张未跟踪 PNG。
- 输入报告：`docs/audit/backend-bugs.md`（B-01~B-19）、`frontend-bugs.md`（F-01~F-33）、`blackbox-bugs.md`（X-01~X-12）、`requirements-gaps.md`（R-01~R-12）。
- 独立验证：`outputs/V1-backend`、`outputs/V2-frontend`、`outputs/V3-blackbox` 三份报告。V1：19/19 成立，0 误报；V2：33/33 成立，0 误报，F-15/F-27/F-33 仅代码路径；V3：12/12 成立，0 误报，X-12 由疑似转代码确认。
- 本文只做汇总与去重，不重做审计。已抽查源码行号、未提交 diff 与关键事实（`TaskLabel`、`/qr.svg` 默认值、`cast.Clear`、`save` 12 条截断、`showTask('task4')` 等）；未重新运行课堂流程，运行证据引用原审计与独立验证。

## 0. 结论摘要

- 去重后共 **60 条**最终缺陷：**P0 0 条、P1 13 条、P2 21 条、P3 26 条**。
- 当前**不建议发布/交付**。明确的 P1 阻塞项为：M-01（重启丢归档轮次）、M-02（持久化失败静默）、M-03（下课期间提交被吞）、M-09（投屏停止失效/摄像头自启）、M-20（教师刷新丢控制）、M-21（学生换组沿用旧答案）、M-22（高 DPI 批注错位）、M-23（HTTP 投屏回退 UI 不可用）、M-24（投屏二维码指向学生页）、M-31（造光埋线判定被夹头端点自动满足）。
- 另有 3 条 P1 依赖产品口径，口径未定前同样不能按现行文档验收：M-50（导出任务编号）、M-54（辨光页内提交按钮与 8/8 判定）、M-55（未提交 task3 改版与 PRD 冲突）。
- 无 P0。若产品把“任何已提交数据的静默丢失”一律定为 P0，M-01（B-01/X-03）应升 P0；V1/V3 按“仅重启触发、当前轮保留、课堂可继续”维持 P1。

## 1. 合并口径

### 1.1 严重度（统一）

| 级别 | 定义 |
| --- | --- |
| P0 | 阻断上课、高概率数据丢失，或安全可直接利用（无前置条件） |
| P1 | 常见课堂操作出错，或常见故障下数据丢失 |
| P2 | 边缘场景、特定环境或异常客户端下出错 |
| P3 | 小瑕疵，影响局部或需额外条件 |

### 1.2 确认状态（分开标注）

| 状态 | 含义 |
| --- | --- |
| 确认 | 至少一路实际运行复现（接口/浏览器/双进程/导出文件等）；多数有原审计与独立验证两路证据 |
| 仅代码确认 | 代码路径与机理确定，但真实触发条件未复现或未在目标环境实测 |
| 需求对照确认 | 文档承诺与实现行为逐项核对成立；来自 A4 需求审计，未再由 V1~V3 独立复核 |

本表主登记**不保留“疑似”未确认项**。输入中的疑似项 R-11、R-12 未达到确认标准，移入 5.3 剔除清单；B-12、B-17、X-12 经 V1/V3 复核后分别以“仅代码确认/确认”保留，F-15、F-27、F-33 经 V2 复核后以“仅代码确认”保留。

### 1.3 去重规则

按根因合并，跨报告同一根因只留一条，来源编号全部列出。共 12 组、26 条原始条目合并为 12 条，净减少 14 条（详见 5.2）。相邻但根因不同的项不互相合并（如 X-02 与 X-04、X-03 与 X-05 各自独立成条），但它们各自与同根因的其它报告项合并（X-02↔F-06、X-04↔F-05、X-03↔B-01、X-05↔R-04）。

## 2. 最终缺陷登记表

### 2.1 索引

| 编号 | 严重度 | 区域 | 摘要 | 来源 | 状态 | 证据强度 |
| --- | --- | --- | --- | --- | --- | --- |
| M-01 | P1 | 状态/持久化 | 重启丢归档轮次并重编号 | B-01、X-03 | 确认 | 运行 |
| M-02 | P1 | 状态/持久化 | 持久化失败静默，接口仍报成功 | B-02 | 确认 | 运行 |
| M-03 | P1 | 导出/下课 | 下课导出期间提交被确认后清空 | B-03 | 确认 | 运行 |
| M-04 | P2 | 导出/下课 | 并发/重复下课非幂等，多份半成品导出 | B-04、F-17 | 确认 | 运行 |
| M-05 | P2 | 媒体/内存 | 截图覆盖写失败先删旧图 | B-05 | 确认 | 运行 |
| M-06 | P2 | 状态/持久化 | `/api/pick` 空 dev 绕过组占用 | B-06、X-09 | 确认 | 运行 |
| M-07 | P2 | 状态/持久化 | 每组每任务仅留最近 12 次保存 | B-07 | 确认 | 运行 |
| M-08 | P3 | 状态/持久化 | 下课后 `/api/start` 不清 `finished` | B-08、X-10 | 确认 | 运行 |
| M-09 | P1 | 投屏 | 投屏停止无效、摄像头自启、重复申请流 | B-09、F-03、F-14 | 确认 | 运行 |
| M-10 | P3 | 导出/下课 | `/api/export.zip` 无入口且自动退出截断 | B-10、R-09 | 确认 | 运行 |
| M-11 | P2 | 媒体/内存 | 截图 base64 长期驻留内存 | B-11 | 确认 | 运行 |
| M-12 | P2 | 网络/安全/启动 | Windows 虚拟网卡可能成为首选 IP | B-12 | 仅代码确认 | 代码 |
| M-13 | P2 | 网络/安全/启动 | 跨源可读状态并触发下课/踢人/选组 | B-13 | 确认 | 运行 |
| M-14 | P3 | 媒体/内存 | `/api/saveShot` 非整数 `i` 静默落到第 0 张 | B-14 | 确认 | 运行 |
| M-15 | P3 | 静态/样式 | `/qr.svg` 文本无长度限制、缓存无上限 | B-15 | 确认 | 运行 |
| M-16 | P3 | 网络/安全/启动 | IP 变化后复用旧证书，SAN 不匹配 | B-16 | 确认 | 运行/测试补证 |
| M-17 | P3 | 网络/安全/启动 | 单实例探测与端口绑定竞态 | B-17 | 确认 | 运行 |
| M-18 | P3 | 导出/下课 | 导出 txt 未转义换行，可伪造记录 | B-18 | 确认 | 运行 |
| M-19 | P2 | 投屏 | 投屏清空不彻底：旧帧可回放、磁盘孤儿 | B-19、X-06、X-07 | 确认 | 运行 |
| M-20 | P1 | 教师端 | 教师刷新/重开丢课堂控制，误点开始打回导入 | F-01、X-01 | 确认 | 运行 |
| M-21 | P1 | 学生端 | 学生换组保留旧答案并按新组提交 | F-02 | 确认 | 运行 |
| M-22 | P1 | 教师端 | 高 DPI 批注画布 2 倍、笔迹错位 | F-04 | 确认 | 运行 |
| M-23 | P1 | 投屏 | HTTP 投屏页拍照/选图回退区被隐藏 | F-05、X-04 | 确认 | 运行 |
| M-24 | P1 | 投屏 | 投屏二维码编码学生答题页 | F-06、X-02 | 确认 | 运行 |
| M-25 | P2 | 教师端 | 重复点击当前任务页签重置标题/徽标/灯泡 | F-07 | 确认 | 运行 |
| M-26 | P2 | 学生端 | 教师切任务卸载 iframe，未提交作答丢失 | F-08 | 确认 | 运行 |
| M-27 | P2 | 教师端 | 保存作业响应乱序串组 | F-09 | 确认 | 运行 |
| M-28 | P2 | 学生端 | 选组并发可同时占两个组 | F-10 | 确认 | 运行 |
| M-29 | P2 | 学生端 | 选组失败仍提示成功且不重试 | F-11 | 确认 | 运行 |
| M-30 | P2 | 学生端 | 迟到旧状态把学生误判重选组 | F-12 | 确认 | 运行 |
| M-31 | P1 | 课件 | 造光埋线判定被夹头端点自动满足 | F-13 | 确认 | 运行 |
| M-32 | P2 | 投屏 | `play()` 失败摄像头流未停止、停止键不可用 | F-15 | 仅代码确认 | 代码 |
| M-33 | P2 | 教师端 | 投屏引导页照片墙/计数/提示死界面 | F-16、R-07 | 确认 | 运行 |
| M-34 | P2 | 课件 | WebGL 不可用时地球页永久停在生成中 | F-18 | 确认 | 运行（环境限定） |
| M-35 | P2 | 课件 | 诊断页引用不存在的 3D 课件，自检必失败 | F-19 | 确认 | 运行 |
| M-36 | P3 | 学生端 | 任务四时学生刷新卡在等待页 | F-20 | 确认 | 运行 |
| M-37 | P3 | 教师端 | 无截图提交教师多组查看破图 | F-21 | 确认 | 运行 |
| M-38 | P3 | 教师端 | `postMessage` 无来源校验 | F-22 | 确认 | 运行 |
| M-39 | P3 | 学生端 | classId 首帧晚到清 `ic_group` | F-23 | 确认 | 运行 |
| M-40 | P3 | 教师端 | 回首页/等待遮罩不卸载 iframe | F-24 | 确认 | 运行 |
| M-41 | P3 | 教师端 | 反复切任务累积 `load` 监听器 | F-25 | 确认 | 运行 |
| M-42 | P3 | 课件 | task3 `ready` 早于器材图加载，截图缺器材 | F-26 | 确认 | 运行（拦截实测） |
| M-43 | P3 | 课件 | 辨光拖动丢失指针捕获后影子图卡住 | F-27 | 仅代码确认 | 代码 |
| M-44 | P3 | 课件 | 未被引用的旧版辨光页 `task2.html` | F-28 | 确认 | 运行 |
| M-45 | P3 | 课件 | `task1-mock.html` 引用不存在的 `organs.js` | F-29 | 确认 | 运行 |
| M-46 | P3 | 静态/样式 | 1024×768 教师页 6px 纵向滚动 | F-30 | 确认 | 运行 |
| M-47 | P3 | 投屏 | `videoWidth=0` 时抓帧循环不自恢复 | F-31 | 确认 | 运行 |
| M-48 | P3 | 投屏 | 投屏启动状态被 500ms 轮询覆盖 | F-32 | 确认 | 运行 |
| M-49 | P3 | 课件 | 纹理加载失败时地球遮罩永不消失 | F-33 | 仅代码确认 | 代码 |
| M-50 | P1 | 导出/下课 | 导出 txt 把辨光标成“任务一” | X-05、R-04 | 确认 | 运行（口径待定） |
| M-51 | P3 | 静态/样式 | `/teacher/` 尾斜杠 404 | X-11 | 确认 | 运行 |
| M-52 | P3 | 网络/安全/启动 | 单实例检测固定 8100-8110，忽略 `-port` | X-12 | 仅代码确认 | 代码 |
| M-53 | P3 | 网络/安全/启动 | 已有实例分支忽略 `-no-open` | X-08 | 确认 | 运行 |
| M-54 | P1 | 课件 | 辨光页内提交按钮移除、8/8 判定失效 | R-01 | 需求对照确认 | 需求 |
| M-55 | P1 | 课件 | 未提交 task3 改版与两份 PRD 全面冲突 | R-02 | 需求对照确认 | 需求 |
| M-56 | P2 | 课件 | 活动准备灯泡改教师专属，学生看不到安全警示 | R-03 | 需求对照确认 | 需求 |
| M-57 | P2 | 导出/下课 | 导出 txt 不含辨光作答内容 | R-05 | 需求对照确认 | 需求 |
| M-58 | P2 | 学生端 | 造光/溯光无保存/提交入口，教师保存作业为空 | R-06 | 需求对照确认 | 需求 |
| M-59 | P3 | 课件 | 闪电/篝火白底角标仍在 | R-08 | 需求对照确认 | 需求 |
| M-60 | P3 | 文档/需求口径 | `FEATURES.md` 大面积过时仍被 README 引用 | R-10 | 需求对照确认 | 需求 |

### 2.2 P1 明细（13 条）

#### M-01 重启后归档轮次丢失、当前轮次重新编号（P1）

- **定位**：`internal/state/manager.go:93-110`（`ResetEphemeral` 清空 `Rounds`、`Round=1`）；`cmd/classroom/main.go` 启动时调用；`internal/server/export.go:95-101` 导出合并。
- **现象与影响**：课堂中执行过“继续任务”把提交归档到 `Rounds` 后，关闭并重启程序，`/api/state` 变为 `round:1, rounds:{}`，当前轮提交被标成第 1 轮；导出只含当前提交，已归档轮次的答案和截图永久丢失，孤儿截图随后被 `clearDir` 删除。
- **复现/证据**：V1 实测重启前 `{"round":2,"rounds":["1"],"subs":["task1#2"]}` → 重启后 `{"round":1,"rounds":{},"subs":["task1#2"]}`，导出仅“第 1 轮 / 第 2 组 … r2”，第 1 轮 g1 截图消失；V3 用 SIGTERM 同目录重启复现同样结果。A1 原始证据一致。
- **确认状态**：确认（V1、V3 独立运行复现）。
- **来源**：B-01、X-03。
- **定级说明**：P1。若按“任何已提交数据静默丢失=P0”的口径应升 P0，见 D-12。

#### M-02 持久化失败被静默忽略，接口仍返回成功（P1）

- **定位**：`internal/state/manager.go:79-89`（`commitLocked`）、`:107-109`（`ResetEphemeral`）、`:434-441`（`SaveNow`）；`internal/store/store.go:59-73`（SQLite 未设 busy timeout，错误只向上返回一级）。
- **现象与影响**：`persist.Save` 错误被 `_ =` 丢弃，版本号照常递增，HTTP 返回 `ok:true`，日志无提示；内存状态与数据库不一致，重启后回到旧数据。教师看到“已提交/已保存”反馈，但整节课可能没有落库。
- **复现/证据**：V1 用 SQLite 触发器注入写失败后 `POST /api/pick` 返回 `{"ok":true,"version":1}`，库内 `state_json` 仍为 `version:0,picked:{}`；重启后状态回到 `version:0`，服务端日志无 persist 错误。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-02。

#### M-03 下课导出期间学生仍可提交，提交被确认后又被清空（P1）

- **定位**：`internal/server/export.go:41`（取状态快照）、`:61`（写导出）、`:71-77`（清照片、`FinishReset`）；`internal/server/api.go:591`（`/api/submit` 只检查 `Started`）。
- **现象与影响**：`Started` 直到 `FinishReset` 才变 false，与 `/api/finish` 并发的提交通过校验、写入照片并返回 `{ok:true}`；但导出用更早快照，不包含它，随后 `FinishReset` 清掉内存记录、`clearDir` 删除照片。学生看到“已上传”，导出里没有。
- **复现/证据**：A1 30 份预提交 + 每 20ms 并发提交 → 7 次 `ok:true`，导出无“未编号”记录；V1 14 组预提交 + 100 次并发 → **71 次 `ok:true`**，导出 `count:14/photos:14`，txt 无“第 15 组”，迟到截图被清空。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-03。

#### M-09 投屏停止无效、摄像头自动重启、启动阶段重复申请流（P1）

- **定位**：`internal/server/api.go:180-200`（`GET /api/castAsk` 忽略 `after`，始终返回当前 action）；`internal/cast/cast.go:101-121`；`web/cast.html:298-315`（`askLoop` 每 500ms 轮询，`action==='start' && !stream` 就 `start()`）、`:317-318`/`:339-341`（停止只关本地流）、`:194-217`（`start()` 无“启动中”标志）。
- **现象与影响**：手机点“停止投屏”后，下一轮轮询看到服务端仍是 `action:"start"` 且 `stream` 为空，立即重新 `getUserMedia`，摄像头 1~2 秒内重新亮起；`getUserMedia` 未 resolve 前轮询反复进入 `start()`，同时存在多条摄像头流。学生无法主动停止，隐私/耗电；旧流可能无人释放。
- **复现/证据**：V1 `GET /api/castAsk?after=0` 与 `?after=999999` 返回完全相同 `{action:"start",n:1}`；V2 mock 摄像头：开始后 `gumCalls=1`，点停止 250ms 内状态“已停止投屏”，1.7s 后 `gumCalls=2`、画面恢复；F-14 用延迟 2.7s 的 `getUserMedia` 测得 **6 次调用、6 个 pending**。A1/A2 原始证据一致。
- **确认状态**：确认（V1、V2 运行复现）。
- **来源**：B-09、F-03、F-14。
- **定级说明**：F-03 原 P1，B-09/F-14 原 P2；同一轮询/启动根因合并，按课堂隐私影响取 P1。

#### M-20 教师刷新/重开后回到首页，课堂控制全部不可见（P1）

- **定位**：`web/assets/teacher.js:532-540`（`bootDone` 只处理 `started && !view`）、`:214-227`（`showHome`）；`web/assets/style.css` 的 `body.home .t-head{display:none}`。
- **现象与影响**：课堂已开始且处于某任务时刷新 `/teacher`，页面回到首页，`.t-head` 计算样式 `display:none`，任务页签、暂停/继续、下课、投屏全部不可见；服务端仍是 `started=true, view="task3"`。唯一可点的“开始上课”会 `POST /api/pause {paused:true}` 并 `view=null`，把学生打回导入页并锁住。
- **复现/证据**：V2/V3 CDP 均得到 `body="teacher hide-ans home"`、`.t-head display=none`、`window.__T.view=null`；点击“开始上课”后服务端变为 `view=null, paused=true`。A3 真实浏览器流程同样复现。
- **确认状态**：确认（V2、V3 运行复现）。
- **来源**：F-01、X-01。

#### M-21 学生切换组号后保留上一组作答并按新组提交（P1）

- **定位**：`web/assets/student.js:104-154`（`syncGroup` 只改 `group`，未重置/重载课件）、`:251-270`（`showTask` 只在 iframe 为 `about:blank` 时加载）。
- **现象与影响**：学生在任务二/三已拖动但未提交，用组号下拉改到另一组：`group` 变了，iframe 不重载，`getLayout().map` 仍是上一组答案，提交按钮仍可点；服务端 `picked` 同时保留旧组和新组（同一 `dev`）。A 组答案被当作 B 组提交，旧组还占着组号。
- **复现/证据**：V2 CDP：第 3 组 `map={sun:'yes',candle:'no'}`，改 4 后 1.8s `ic_group=4`、`map` 完全不变、提交按钮 `disabled=false`；`/api/state.picked` 同时含 3、4，`dev` 相同。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-02。

#### M-22 高 DPI 下教师批注画布变成 2 倍尺寸，笔迹位置偏移（P1）

- **定位**：`web/assets/teacher.js:626-632`（按 `devicePixelRatio` 放大 canvas 属性）；`web/assets/style.css:858`（`.annot-canvas` 只有 `position:fixed;inset:0`，无 CSS 宽高）；学生端 `student.js:741-746` 有 `style.width/height`，教师端没有。
- **现象与影响**：`devicePixelRatio>1`（Retina、Windows 125%/150%）时，1920×1080 视口下 canvas 属性与 `getBoundingClientRect()` 都是 3840×2160，画布比视口大一倍，只有左上区域可见；鼠标画线落点偏移，右侧画不上。批注基本不可用。
- **复现/证据**：V2 DPR=2：`inner=1920×1080`、`canvas.width/height=3840×2160`、`rect=3840×2160`；client 960→1200 的笔迹 bbox 为 **1915–2204**，DPR=1 时为 **957–1102**。A2 原报告 bbox 1596–2404 是不同绘制坐标，错位结论一致；本表采用 V2 实测数值。
- **确认状态**：确认（V2 运行复现；事实按 V2 修正）。
- **来源**：F-04。

#### M-23 HTTP 打开投屏页时拍照/选图回退区被 CSS 隐藏（P1）

- **定位**：`web/cast.html:90`（`#photoBox{display:none;}`）、`:175-185`（`!CAN` 时执行 `$('photoBox').style.display = ''`）。
- **现象与影响**：手机上用 `http://<教师机IP>:<端口>/cast` 打开时 `navigator.mediaDevices` 不存在；`style.display=''` 只移除内联样式，样式表的 `display:none` 仍生效，`#photoBox` 计算样式为 `none`、`#btnCam` 0×0。页面副标题却写“可以用下面的办法拍照上传”，降级路径完全不可用，页面没有任何可用按钮。
- **复现/证据**：V2 注入 `navigator.mediaDevices=undefined`：`#photoBox` computed `none`、`#btnCam` rect 0×0；V3 HTTP 局域网打开：`secure:false`、`mediaDevices:false`、`photoBox` inline `''` 但 computed `none`，副标题仍为“可以用下面的办法拍照上传”。A3 原始证据一致。
- **确认状态**：确认（V2、V3 运行复现）。
- **来源**：F-05、X-04。

#### M-24 教师投屏层二维码编码的是学生答题页 URL（P1）

- **定位**：`web/teacher.html:120`（`<img class="cast-qr" id="castQr" src="/qr.svg">`）、`:121`/`:125-129`（文案要求扫码装 App/打开 HTTPS 投屏）；`internal/server/server.go:205-220`（`/qr.svg` 无 `t` 时默认编码 `StudentURL`）。
- **现象与影响**：教师点“投屏”后扫码，打开的是学生选组/答题页，不是 `https://<IP>:<https端口>/cast` 或 `/cast.apk`；按页面文字无法安装投屏 App，也无法打开 HTTPS 摄像头页。投屏入口按提示操作走不通。
- **复现/证据**：V3 下载四份二维码比对：默认 `/qr.svg` 与学生页 URL 的 SVG MD5 完全相同，与 HTTPS `/cast`、`/cast.apk` 均不同；V2 同样得到 `#castQr.src="/qr.svg"`、默认 QR 与 `?t=<StudentURL>/` 一致。A2/A3 原始证据一致。
- **确认状态**：确认（V2、V3 运行复现）。
- **来源**：F-06、X-02。

#### M-31 造光“把红线埋进沙盘”判定被夹头端点自动满足（P1）

- **定位**：`web/assets/task3.html:517`（`BURIED_MIN=0.02`）、`:728-747`（`trayCoverRect` 包含钢丝所在沙面，`coverageRatio` 对整条导线采样）、`:1071-1084`。
- **现象与影响**：只把 4 个鳄鱼夹分别吸附到电池盒两端和钢丝两端，不动两根红色导线中段，`buried=[true,true]`、`complete=true`，状态直接显示“连接完成，钢丝正在发热…”，3 秒后“钢丝被烫红了！”。夹头端点落在 `trayCoverRect` 内，41 个采样点中 1 个（2.4%）就超过 2% 阈值。活动核心的“埋线”操作可被跳过，与页面提示“拖动红色导线中段埋进沙盘”不符，判定失去教学意义。
- **复现/证据**：V2 未移动 `wires[].mid`（仍为 `{x:.14,y:.46}`/`{x:.86,y:.46}`），4 个夹头吸附后 `getAnswer()` 返回 `buried:[true,true], complete:true`，2.8s 后 `heated=true`；A2 实测 3.4s 后“钢丝被烫红了！”。V2 建议 P2→P1，本次采纳。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-13。
- **注**：该缺陷位于未提交的 task3 重写版本中；即使按新交互方向，它也与页面自身的埋线提示矛盾，属于确定 bug，不只是 PRD 方向问题。

#### M-50 导出 txt 把“任务二（辨光）”标成“任务一”（P1，口径待定）

- **定位**：`internal/server/export.go:343`（`TaskLabel("task1")` 返回“任务一”）、`:144`（写 txt 时调用）。
- **现象与影响**：学生提交 task1（课堂界面“任务二/辨光”）后，导出的 `提交记录.txt` 写“任务一”；每次下课导出都错位一位，教师按“任务一/任务二”整理记录会张冠李戴。
- **复现/证据**：V3 真实提交后导出：`第 1 组   任务一   00:47:00`；`teacher.html`/`student.html` 页签与 PRD 均为 task1=任务二；但 `docs/FEATURES.md:15` 把辨光称“任务一”，存在文档编号冲突。A4 的 R-04 同结论。
- **确认状态**：确认（V3 运行复现；导出应跟哪套编号待产品确认）。
- **来源**：X-05、R-04。
- **定级说明**：每次下课必现，按“常见课堂操作出错”取 P1；若产品确认导出应沿用 FEATURES 旧内部编号，则本条转为文档口径问题而非缺陷。见 D-4。

#### M-54 辨光页内“提交任务”按钮被移除，8/8 判定一并失效（P1，待裁定）

- **定位**：`web/assets/task1.html` 第 4 页页脚（无 `#submitTaskBtn`/`updateSubmitBtn`）；`web/assets/student.js` 的 `submitTask()`（外层按钮无“分满 8 张才可交”限制）。
- **现象与影响**：PRD 承诺第 4 页分满 8 张后出现页内“提交任务”，未分满时隐藏；实际页内按钮不存在，只剩左下角外层按钮，只要课件就绪且未暂停就可点，学生一张没分也能交出空/半成品答案。提前交空卷后本题锁定，对比矩阵出现大量“未分类”，需暂停→继续（会清空本轮）或全部退回才能重做。
- **复现/证据**：A4 headless Chrome 检查 `#submitTaskBtn` 存在性为 `false`；`task1.html` 全文无 `submitTaskBtn`；外层按钮 class `btn t1-ready`。**事实修正**：本次 `git status` 仅 `M web/assets/task3.html`、`M web/assets/teacher.js`，`task1.html` 不在未提交改动中；R-01 属基线 `d0db0d9` 与 PRD 的偏差，不是本次未提交改动引入。
- **确认状态**：需求对照确认（A4 文档+浏览器实测；未经 V1~V3 独立复核）。
- **来源**：R-01。
- **定级说明**：P1（若确认改用外层按钮是用户最新决定，则需补“防空卷”口径；见 D-1）。

#### M-55 未提交 task3 改版与两份 PRD 全面冲突（P1，待裁定方向）

- **定位**：`web/assets/task3.html`（工作树未提交版本，1524 行）对照 `HEAD`；`docs/页面调整方案-PRD.md` F-13~F-15/AC-21~AC-26；`docs/教学页面修改建议2-PRD.md` F-18/AC-27。
- **现象与影响**：主题由深色 `#16304d` 系改为浅色 `#F7F8F2`；材料由“电池盒×3、电池×3、鳄鱼夹×2、钢丝×1（页面绘制）”改为“1 个装三节电池的电池盒位图 + 1 钢丝 + 2 根带 4 个夹头的导线”；点亮判定由三条件（不含埋沙）改为四条件（含钢丝放沙盘、红线埋沙 ≥2%）；材料行与 `task3_setup.jpg` 删除；活动准备弹窗写“1 分钟后立马取下”而页面 `HEAT_DELAY=3000`；`getLayout` 由 `v:1` 改为 `v:4`，新 `applyLayout` 只认 `v===3||v===4`，已提交版格式数据会被整体重置（当前无 task3 提交数据，暂无实际回放损失）。任务三无法按任何一份现行 PRD 验收。
- **复现/证据**：A4 `git show HEAD:web/assets/task3.html` 与工作树对照；headless Chrome 教师端 iframe（`?role=teacher`）实测 4 个夹头、无材料行、浅色主题；截图 `/tmp/audit_shots/teacher_task3.png`。本次抽查确认 `--bg:#F7F8F2`、`battery_holder.png`、`sand_tray.png`、`steel_wire.png`、4 个 `alligator_clip`、`BURIED_MIN`。
- **确认状态**：需求对照确认（A4 文档+浏览器+diff 对照；未提交改动）。
- **来源**：R-02。
- **定级说明**：P1（若现行 PRD 是验收依据）；若新交互是用户最新指示，则应更新 PRD，本条降为文档待补。见 D-2。

### 2.3 P2 明细（21 条）

#### M-04 并发/重复下课不是幂等操作，产生多份导出和半成品目录（P2）

- **定位**：`internal/server/export.go:20-83`（`handleFinish` 无互斥）、`:60`（`uniqueDir` 先检查后创建）；`web/assets/teacher.js:880-897`（`#finishSave` 点击后不禁用、无 in-flight 标志）。
- **现象与影响**：双击“保存并下课”或并发请求各自取快照、选目录、复制照片、清空照片目录；实测产生多份导出目录、部分目录缺 `提交记录.txt/json`、失败提示与 `classId` 跳号。
- **复现/证据**：V1 5 个并发 `/api/finish`：3 个成功各 15 张，2 个报 `no such file or directory`，留下 5 个目录（2 个仅 8 张且无记录），`classId 1→4`；V2 双击 `#finishSave` 生成 `…-0155` 与 `…-0155-2` 两个完整目录，`classId=3`。
- **确认状态**：确认（V1、V2 运行复现）。
- **来源**：B-04、F-17。

#### M-05 截图覆盖写失败会先删旧截图，旧答案截图永久丢失（P2）

- **定位**：`internal/media/media.go:72-82`（`SaveDataURLNamed` 先删同基名旧文件再写新文件）。
- **现象与影响**：同轮同任务同组重复提交时新截图写盘失败（磁盘满、配额、权限、杀毒锁），旧文件已被删除；接口返回 `400 bad shot`，内存 `Shot` 暂时仍能 200，重启后 404，导出 `photos=0`。
- **复现/证据**：V1 先提交 jpg，再建同名 `.png` 目录使新写入失败：覆盖提交返回 `bad shot`，旧 jpg 已删除；`/api/shot` 内存兜底 200，重启后 404，`finish photos=0`。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-05。

#### M-06 `/api/pick` 空 `dev` 可绕过组占用并让任意平板接管（P2）

- **定位**：`internal/state/manager.go:178-195`（冲突条件要求 `cur.Dev!="" && dev!="" && cur.Dev!=dev`）；`internal/server/api.go:337-343`。
- **现象与影响**：请求不带 `dev` 或 `dev:""` 时跳过 `taken` 并覆盖记录，清空原平板归属；随后另一台平板带自己的 `dev` 选同组也成功。正常前端始终发送 `dev`，但旧页面、脚本或 localStorage 异常可触发。
- **复现/证据**：V1 `pick{group:1,dev:pad-A}` → ok；`pick{group:1}` → ok（dev 置空）；`pick{group:1,dev:pad-B}` → ok（正常应 `taken`）。V3 同样 `devA→ok`、`devB→taken`、`dev:''→ok`、`devC→ok`。
- **确认状态**：确认（V1、V3 运行复现）。
- **来源**：B-06、X-09。
- **定级说明**：V1 取 P2，V3 取 P3；按统一口径“异常客户端/边缘场景”取 P2。

#### M-07 每组每任务只保留最近 12 次“保存一次”，更早的静默丢弃（P2）

- **定位**：`internal/state/manager.go:305`（`if len(list) > 12 { list = list[len(list)-12:] }`）。
- **现象与影响**：第 13 次及以后 `/api/save` 不报错，静默截断为最后 12 条；被丢弃记录的截图成为孤儿，导出时过滤；学生界面仍显示“已保存第 12 次”。教师“查看保存的作业”和课后导出缺少前几次保存，文档未说明上限。
- **复现/证据**：V1 同组连续 13 次保存，`/api/saves` 只剩 `T2`~`T13`，`T1` 消失，13 次响应全 `ok:true`。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-07。
- **定级说明**：P2；若 12 次不是有意产品限制，V1 认为可升 P1。见 D-6。

#### M-11 已落盘截图的 base64 仍长期留在内存（P2）

- **定位**：`internal/server/api.go:572-574`（`/api/save` 传 `Shot`）、`:633-636`（`/api/submit` 传 `Shot`）；`internal/state/manager.go:262-263`、`:303-309`（存入 `Submissions`/`Saves`）。
- **现象与影响**：`DecodeDataURL` 已把图片写入 `photos/`，但完整 `data:` 字符串仍保存在 `Submission.Shot`/`Save.Shot`，数据库保存时剥离，进程内存不释放，直到同键覆盖、`FinishReset` 或重启；`answer`、`layout`、`dev` 等客户端字符串同样长期保留。低内存教室电脑可能被拖慢或 OOM；无鉴权客户端可用大图占满内存。
- **复现/证据**：V1 15 组 6MB 提交后 RSS **15,184KB → 271,024KB**（photos 86MB）；A1 5 份 8MB 提交后 RSS 15,392KB → 130,944KB。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-11。
- **事实修正**：A1 称理论上限约 2.5GB 偏低；V1 按 4 任务×15 组×12 份×约 10.7MB 估算可达数 GB（约 7.7GB），不影响定级。

#### M-12 Windows 上 `LANIPs` 可能选中虚拟网卡地址，学生 URL/二维码不可达（P2）

- **定位**：`internal/server/net.go:94-100`；使用方 `cmd/classroom/main.go:51-52`。
- **现象与影响**：排序只对“接口名以 `en` 开头且为私有地址”给最优分 0；Windows 常见网卡名 `Ethernet/以太网/Wi-Fi/WLAN/vEthernet` 都不匹配，所有私有地址同分 1，最终取枚举顺序第一个。若 Hyper-V/WSL/VirtualBox/VPN 虚拟网卡排在前面，`ips[0]` 是不可达地址，启动横幅、学生 URL、二维码都指向错误 IP，学生连不上。
- **复现/证据**：V1 代码机理确认：`sort.SliceStable` 保持枚举顺序，Windows 网卡拿不到 score 0；本次无 Windows 实机，未实测触发。验证方法：在启用 Hyper-V/WSL/VPN 的 Windows 上运行，对比启动横幅 IP 与 `ipconfig`/`/api/info.ip`。
- **确认状态**：仅代码确认（Windows 触发未实测）。
- **来源**：B-12。
- **定级说明**：P2；若目标教室常见虚拟网卡靠前，V1 认为应升 P1。见 D-13。

#### M-13 跨源暴露：任意网页可读取课堂状态并触发下课/踢人/选组（P2）

- **定位**：`internal/server/ws.go:64-66`（`InsecureSkipVerify: true`，不校验 Origin）；`internal/server/server.go:272-276`（JSON 响应统一 `Access-Control-Allow-Origin: *`）；`internal/server/api.go:298-313`（`readJSON` 不检查 `Content-Type`）。
- **现象与影响**：教师机或学生设备上的浏览器打开任意第三方网页，该网页可 `GET /api/state` 读取答案/布局（CORS `*`）；用 `Content-Type: text/plain` 绕过预检 `POST /api/finish`，执行导出、清空课堂；`/ws` 接受任意 Origin 并推送全量状态；`/api/finish` 的 `dir` 还可把导出目录写到任意可写路径（仅受目录名清洗限制）。一次误访问恶意页面即可泄露数据、结束课堂、清空提交。
- **复现/证据**：V1 `GET /api/state` 响应含 `Access-Control-Allow-Origin: *`；`POST /api/finish` 带 `Content-Type: text/plain` 返回 `ok:true` 并执行导出；带 `Origin: http://evil.example` 的 WS 握手返回 **101** 并收到完整 state。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-13。
- **定级说明**：P2；属既有局域网无鉴权设计上的额外暴露。若产品重视课堂数据保密，V1 认为可升 P1。见 D-5。

#### M-19 投屏清空不彻底：旧帧可回放、磁盘孤儿清不掉（P2）

- **定位**：`internal/cast/cast.go:283-293`（`Clear` 只删内存 `s.files` 列出的文件，不清 `live.Frame`）；`:185`（`Stream` 无条件发送 `live.Frame`）；`:227-244`（启动不扫描 `data/cast`，文件名只在内存列表）；`:298`（`Files` 只返回内存列表）。
- **现象与影响**：下课导出/清空后，`/cast/stream` 仍返回最后一帧旧画面（正常自动退出窗口约 9 秒；`-no-auto-exit` 时一直可回放）；重启后 `data/cast/` 文件仍在，但 `/cast/latest` 404、`/api/cast/clear` 和下课 `Clear()` 都删不掉，旧照片长期累积占用磁盘。
- **复现/证据**：V1 上传后 `/cast/latest` 200；重启后 404 但文件仍在；`POST /api/cast/clear` 返回 ok 后文件仍在。V3 发送 502B `FF D8` 帧后 finish：`castInfo` 立即 `connected:true/online:true/size:502`，`/cast/stream` 返回同一旧帧；约 4 秒后 `online=false`，但 stream 仍无限返回该帧；重启后上传的 `c1797184089782.png` 在 finish 后仍存在。
- **确认状态**：确认（V1、V3 运行复现）。
- **来源**：B-19、X-06、X-07。
- **事实修正**：X-06 原报告以 finish 后 1.06s 快照证明“仍在线”；V3 复验 `online` 约 4 秒后转 false，持久泄漏点是 `/cast/stream` 继续返回旧帧。V3 建议 X-06+X-07 合并为一个“投屏清空不彻底”修复项，本次采纳。

#### M-25 重复点击当前任务页签，教师端标题/徽标/灯泡被重置（P2）

- **定位**：`web/assets/teacher.js:76-91`（`showTask('task1')` 无条件 `S.t1Page=1` 并移除 `t1-p2/t1-concept`，但不调用 iframe 的 `goPage`）。
- **现象与影响**：教师在任务二第 2/3/4 页再点一次“任务二”页签，`t1Page` 从 2 变回 1，徽标和 💡 按钮消失；iframe 仍停在 page2，服务端 `taskPage` 仍是 2，标题文本仍是第 2 页内容。教师看到的控件与课件实际页不一致。
- **复现/证据**：V2 重击前 `S.t1Page=2, iframe=page2, taskPage=2, badge=block`；重击后 `t1Page=1, iframe=page2, taskPage=2, badge=none, concept=none`。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-07。

#### M-26 教师切换任务会卸载学生当前 iframe，未提交作答被清空（P2）

- **定位**：`web/assets/student.js:251-270`（`showTask` 把其它任务 iframe 设为 `about:blank`）、`:293-298`（`render` 跟随教师 `view`）。
- **现象与影响**：学生已分类/拖动但未提交，教师切到另一任务再切回，iframe 重新加载，`map` 全为 `null`，页面回到默认页；未提交课堂操作无提示丢失。
- **复现/证据**：V2 学生 `map` 已填 8 项 → 教师点任务三（`about:blank`）→ 点回任务二 → `getLayout().map` 全部 `null`，页面为 `page2`。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-08。

#### M-27 保存作业响应乱序：当前看第 6 组，作业条追加第 5 组（P2）

- **定位**：`web/assets/teacher.js:332-356`（`loadSaves` 返回后只检查 `S.picked.length===1`，不校验 `S.picked[0]===g`，也不取消旧请求）。
- **现象与影响**：教师快速切换单组且旧请求较慢时，第 5 组的保存列表后到，被追加到第 6 组的 `savesBar`；点第 5 组按钮大屏显示第 5 组截图，但横幅仍写“正在看第 6 组”。教师可能把第 5 组作业当第 6 组讲评。
- **复现/证据**：V2 `#ansTxt3="正在看第 6 组（任务三）"`，延迟 2.5s 后 `savesBar.innerText` 同时含“第 6 组保存的作业…第 5 组保存的作业…”，两个 chip 同栏。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-09。

#### M-28 选组请求并发：快速改下拉可让同一平板同时占两个组号（P2）

- **定位**：`web/assets/student.js:104-154`（`setGridDisabled` 只禁按钮，不禁 `#groupSel`；每次 `syncGroup` 都发 `/api/pick`，没有取消/序列化）。
- **现象与影响**：网络有延迟时先点一个组号按钮，请求返回前用下拉改另一个组号，两个 `/api/pick` 都成功；`picked` 同时出现两个组，`dev` 相同。另一台平板无法使用被占的“幽灵组”，教师无法判断哪个组真正在线。
- **复现/证据**：V2 网络延迟 2500ms，点第 10 组后立即改 11：`picked` 同时含 10、11，`dev` 相同，`localGroup=11`。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-10。

#### M-29 选组请求失败仍提示“已选择第 N 组”，之后不重试（P2）

- **定位**：`web/assets/student.js:125-153`（`/api/pick` 的 `.catch` 里 `netBar(true); ok();`，`ok()` 弹成功 toast；`pollState` 只拉状态，不重发 `pick`）。
- **现象与影响**：点组号时网络瞬断/服务端 5xx，本地 `ic_group` 写入，界面进入“已选组/任务页”，toast 显示成功，但服务端 `picked` 为空；恢复网络后也不补发选组，教师看不到该组已就位，别人还能再选同组。
- **复现/证据**：V2 离线点第 9 组：toast“已选择第 9 组”、`ic_group=9`、`picked={}`；恢复在线 4s 后 `picked` 仍为空。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-11。

#### M-30 迟到的旧 `/api/state` 响应把学生误判为“重新选择组号”（P2）

- **定位**：`web/assets/student.js:632-649`（`pollState` 无请求序号）、`:651-690`（`handleState` 不比较 `st.version`；`groupConfirmed && st.started` 且旧状态没有本组时直接清组）。
- **现象与影响**：页面加载时首次 `/api/state` 较慢，学生在响应回来前选组；旧响应最后到达，`picked` 还是空，代码清空 `group`/`ic_group` 并回到选组遮罩，而服务端仍保留该组。弱网教室更容易发生，学生重新选又可能撞上自己占用的组。
- **复现/证据**：V2 注入 6s 延迟的首次 `/api/state` + 无 WebSocket，选第 14 组后旧响应到达：toast“老师让你们重新选择组号”、`wait-mask show`、`sel` 清空，`picked` 仍保留 14。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-12。

#### M-32 `video.play()` 失败时已获取的摄像头流没有停止，停止按钮也不可用（P2）

- **定位**：`web/cast.html:196-199`（先 `stream=s; video.srcObject=s; return video.play();`）、`:211-217`（catch 只改文案，不 `stream.getTracks().stop()`、不 `stream=null`、不恢复停止按钮）。
- **现象与影响**：`getUserMedia` 成功但 `video.play()` 拒绝（浏览器策略、视频元素异常、部分 WebView）时，状态显示“相机启动失败”，但 `stream` 仍持有轨道，相机指示灯继续亮；`#btnStop` 仍是 disabled，用户无法关闭，下一次开始还会再申请一条流。
- **复现/证据**：V2 强制 `play()` reject：150ms 时状态“相机启动失败”、`btnStop.disabled=true`、流轨道仍 `live`；catch 代码确无 stop/`stream=null`。mock 中 1s 后轨道变为 ended，真机相机常亮未证实。
- **确认状态**：仅代码确认（真实触发未复现）。
- **来源**：F-15。

#### M-33 教师投屏引导页的照片墙、计数、“未连接”提示是死界面（P2）

- **定位**：`web/teacher.html:122`（`#castCount` 固定文字）、`:133-136`（`#castGrid`/`#castEmpty`）、`:142-146`（`#castLiveTip`/`#castNotConn`）；`web/assets/teacher.js:819-838`（`pollCast` 只更新状态条/`castLiveImg`，从不写这些元素）。
- **现象与影响**：手机用 HTTP 浏览器拍照/选图上传到 `/api/cast` 后，教师投屏层 `#castGrid` 子节点始终为 0，`#castEmpty` 一直显示，`#castCount` 始终“还没有投屏内容”；教师无法在大屏看到手机浏览器拍的照片，页面文案承诺的照片墙/连接提示不存在。
- **复现/证据**：V2 上传一张图片到 `/api/cast`（`ok:true`）后打开投屏层等待 1.8s：`castGrid.children.length=0`、`castCount="还没有投屏内容"`、`castEmpty display:block`、`liveTip opacity:0`、`notConn none`。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-16、R-07。

#### M-34 WebGL 不可用时 `earth.html` 直接抛错，界面永久停在“正在生成地球…”（P2）

- **定位**：`web/assets/earth.html:67`（`new THREE.WebGLRenderer` 无 try/catch）、`:24-27`/`:48`（加载遮罩只在纹理完成时隐藏）、`:298-303`。
- **现象与影响**：浏览器禁用 WebGL、显卡驱动被 blocklist、无 GPU 的远程桌面/虚拟机打开任务一，控制台连续报 `THREE.WebGLRenderer: A WebGL context could not be created`，未捕获 `Error: Error creating WebGL context`；`#loading` 一直显示“正在生成地球…”，没有降级提示或静态图，任务一空白。
- **复现/证据**：V2 Chrome `--disable-gpu` 打开任务一：7 条 WebGL 错误 + `earth.html:67` uncaught error；`#loading` opacity=1/display=flex。A2 同样复现。
- **确认状态**：确认（V2 运行复现；仅禁用 WebGL/无 GPU 环境）。
- **来源**：F-18。

#### M-35 诊断页 `diag.html` 引用不存在的 `assets/task1-3d.html`，3D 自检永远失败（P2）

- **定位**：`web/diag.html:65`（`fetch('assets/task1-3d.html')`）、`:96`（iframe src 同上）；仓库/嵌入资源中没有该文件（404）。
- **现象与影响**：打开 `/diag.html` 做设备 3D 检测，日志显示“课件下载: HTTP 404 / 大小 0.00 MB”，iframe 也 404，`__APP__` 永远不出现，40 秒后结论“课件 40 秒都没加载出来”；即使设备 WebGL 正常也无法通过检测，教师会误判为设备性能问题。
- **复现/证据**：V2 CDP 打开 `/diag.html`：`net404` 两次 `assets/task1-3d.html`；日志第 1 段“课件下载: HTTP 404”；iframe 无法就绪。
- **确认状态**：确认（V2 运行复现；README 已知限制提到原包缺该资源）。
- **来源**：F-19。
- **注**：若按 README 已知限制接受“原包缺该文件”，可将本条降为不修；但诊断页作为交付内的自检工具仍然不可用。见 D-16。

#### M-56 活动准备灯泡改为教师端专属，学生看不到步骤与安全警示（P2）

- **定位**：`web/assets/task3.html` 未提交版（`IS_TEACHER = role==='teacher'`，学生端 `prepBtn.hidden=true`）；`web/assets/teacher.js:47`（给 task3 iframe 加 `?role=teacher`）；`web/student.html:60`（学生端仍 `?mini=1`）。
- **现象与影响**：PRD 要求“活动准备是学生做实验必须看的步骤，平板端（mini iframe）也必须可用”；实际仅教师端可见 4 条步骤和红字“⚠ 通电时千万不要触摸钢丝！”，学生分组动手时看不到操作步骤和安全警示，只能靠教师口头转述。
- **复现/证据**：A4 学生端 1024×768 打开 task3 iframe（`?mini=1`），`#prepBtn.hidden===true`；教师端 `?role=teacher` 下灯泡可见、弹窗四条步骤与警告逐字正确。本次抽查确认 `teacher.js:47` 的 role 参数与 `student.html:60` 的 `mini=1`。
- **确认状态**：需求对照确认（A4 浏览器实测；未提交改动）。
- **来源**：R-03。
- **定级说明**：P2；方向待裁定（双端可见 vs 教师专属；若教师专属需补学生侧安全提示）。见 D-3。

#### M-57 导出 txt 不含辨光作答内容，“yes 选项”列恒为空（P2）

- **定位**：`internal/server/export.go` 的 `writeExport()`（只读 `answer.yes` 数组）、`:144`；辨光现行答案结构为 `picks/classes`（`task1.html` 的 `getAnswer()`），没有 `yes` 数组。
- **现象与影响**：`提交记录.txt` 是给非技术人员看的主文件，辨光提交的答案列永远为空；完整答案只在 `提交记录.json`。只看 txt 的教师拿不到任何作答结果。
- **复现/证据**：A4 与 R-04 同一次导出：txt 末列空白；JSON 中有 `picks`/`map` 等完整数据。
- **确认状态**：需求对照确认（A4 导出实测）。
- **来源**：R-05。
- **注**：FEATURES 只承诺 txt 列“answer.yes”，属既定格式；是否扩展为 `picks/classes` 需产品定。见 D-15。

#### M-58 造光/溯光学生端无“保存一次/提交任务”入口，教师保存作业永远为空（P2）

- **定位**：`web/assets/style.css:1009-1010`（`#task3 .task-actions,#task4 .task-actions{display:none!important}`）；task3/task4 页面内均无保存/提交按钮；`web/assets/student.js` 的 `saveOnce()` 只能由该按钮触发。
- **现象与影响**：学生在造光无法“保存一次”，教师端 `savesBar` 对所有任务永远不出现；README/FEATURES 承诺的“保存-翻看”整条链路不可达。
- **复现/证据**：A4 学生端浏览器实测 `#task3 .task-actions` computed `display:none`；`teacher.js` 无其它 save 触发路径。
- **确认状态**：需求对照确认（A4 浏览器实测）。
- **来源**：R-06。

### 2.4 P3 明细（26 条）

#### M-08 下课后无法开始新一课：`/api/start` 不清 `finished`（P3）

- **定位**：`internal/state/manager.go:113-128`（`Start` 不重置 `Finished`）；`web/assets/student.js:567`（先判断 `st.finished` 并进入结束页）。
- **现象与影响**：`-no-auto-exit` 下调用过 `/api/finish` 后再 `/api/start {started:true}`，返回 `ok:true`，但状态仍是 `finished:true, started:true`；学生端永久结束页，服务端却继续接受提交。教师无法在同一进程内开始下一节课，只能重启。
- **复现/证据**：V1 finish 后 `{finished:true,started:false}`；POST start 后 `{finished:true,started:true}`；随后 submit 仍 `ok:true`。V3 同样 `finished:true, started:true, paused:true`。
- **确认状态**：确认（V1、V3 运行复现）。
- **来源**：B-08、X-10。

#### M-10 `/api/export.zip` 无界面入口，自动退出还会截断下载（P3）

- **定位**：`cmd/classroom/main.go:120-134`（下课后约 9s 关闭，最多再等 3s）；`internal/server/export.go:163-235`（边压缩边写响应，无长度/超时保护）；`web/assets/teacher.js`（下课流程只 POST `/api/finish`，无下载链接，grep `export.zip` 零命中）。
- **现象与影响**：README 承诺可在浏览器下载导出 ZIP，但界面没有入口；手工拼 URL 下载时，若导出较大/网络较慢，进程约 12s 后退出，活动连接被断开，ZIP 截断无法打开。桌面导出目录仍完整，影响限于依赖 ZIP 的外部调用方。
- **复现/证据**：V1 5×6MB 导出 29MB，`curl --limit-rate 200k /api/export.zip` 收到 4,628,220 字节、退出码 18、22.6s，`unzip` 报 `cannot find zipfile directory`；A1 40MB 导出收到 3,884,636 字节、退出码 18。R-09 grep `teacher.js`/`student.js` 无 `export.zip`。
- **确认状态**：确认（V1 运行复现；R-09 静态核对）。
- **来源**：B-10、R-09。
- **定级说明**：B-10 原 P2，V1 因前端未调用建议 P3；本次按“无当前用户路径”取 P3。

#### M-14 `/api/saveShot` 的 `i` 解析失败时静默落到第 0 张（P3）

- **定位**：`internal/server/api.go:694`（`strconv.Atoi` 错误被忽略，`idx` 保持 0）。
- **现象与影响**：`GET /api/saveShot?t=&g=&i=abc`（或 `i=1.9`）返回第一张保存图并带 200，而不是 400/404；只有 `i=-1` 这类可解析越界值才 404。错误链接显示错误图片，排查困难。
- **复现/证据**：V1 同组只有一张保存图时，`i=0`、`i=abc`、`i=1.9` 响应 body MD5 完全相同；`i=-1`、`i=2` 返回 404。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-14。

#### M-15 `/qr.svg` 的 `t` 无长度限制、二维码缓存无上限（P3）

- **定位**：`internal/server/server.go:205-232`；`internal/qr/qr.go:21-36`（`Cache.text` 无淘汰）。
- **现象与影响**：超长文本在 `qr.Encode` 阶段失败，接口返回 500 `qr unavailable`；不同 `t` 的 SVG 永久保存在缓存中。正常教师页只用本机 URL，不会触发；局域网客户端可用来消耗内存。
- **复现/证据**：V1 `GET /qr.svg?t=<3000 个 a>` 返回 500；正常请求 200；缓存代码无删除分支。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-15。

#### M-16 局域网 IP 变化后复用旧证书，SAN 不再匹配（P3）

- **定位**：`internal/server/net.go:127-129`（`EnsureCert` 只要证书/私钥能加载就直接返回，不检查 SAN 是否覆盖当前 `ips`）。
- **现象与影响**：首次生成 `cast-cert.pem`/`cast-key.pem` 后，DHCP 或换网络使本机 IP 变化，再次启动仍用旧 SAN 的证书；手机访问新地址会证书名不匹配，已信任/导入证书的机器直接失败。
- **复现/证据**：V1 `go test -overlay` 注入测试：第一次 `EnsureCert(10.1.2.3)` → SAN `[127.0.0.1 ::1 10.1.2.3]`；第二次 `EnsureCert(10.9.9.9)` 仍返回同一证书，SAN 不变。端到端 IP 切换未实测。
- **确认状态**：确认（V1 overlay 测试补证）。
- **来源**：B-16。

#### M-17 单实例检测与端口绑定之间存在竞态（P3）

- **定位**：`cmd/classroom/main.go:56-76`（`FindRunning`）、`:92-99`（`ListenHTTP`）；探测实现 `internal/server/net.go:40-64`。
- **现象与影响**：短时间内启动两次，两个进程都完成探测、都未发现实例，然后分别绑定不同端口。V1 修正：不同数据目录双开时两进程均存活，监听 `*:8100` 与 `*:8101`；同一数据目录双开时第二进程在 `create schema` 阶段以 `SQLITE_BUSY` 退出，而不是报告原描述的“共享数据库互相覆盖状态”。单实例保护仍失效，教师/学生可能连到不同端口。
- **复现/证据**：V1 不同数据目录双开 **3/3** 次两进程存活，监听 8100/8101；同一数据目录双开 **6/6** 次第二进程报 `create schema: database is locked (5) (SQLITE_BUSY)`。
- **确认状态**：确认（V1 双进程实测；现象按实测修正）。
- **来源**：B-17。
- **事实修正**：A1 原文“两个实例共享同一 `classroom.db`，互相清空控制状态”未复现；默认同目录双开的实际表现是第二进程 SQLITE_BUSY 崩溃。缺陷（竞态/双监听）成立。

#### M-18 导出 `提交记录.txt` 未转义换行，学生可注入伪造行（P3）

- **定位**：`internal/server/export.go:133-145`（格式化字符串直接拼接 `it.Time` 和 `yes`）。
- **现象与影响**：学生提交时在 `time` 或 `answer.yes` 字符串里放换行和伪造字段，txt 里会出现额外的“第 98 组…伪造”行；`提交记录.json` 不受影响，截图不受影响。教师看到的文本报告可被学生污染。
- **复现/证据**：V1 注入 `time="10:00\n第 98 组 任务一 09:98 伪造"`、`answer.yes=["太阳\n第 99 组 …"]`，导出 txt 出现伪造的第 98/99 组行。
- **确认状态**：确认（V1 运行复现）。
- **来源**：B-18。

#### M-36 教师在任务四时，学生刷新/新进入卡在等待页且无内容（P3）

- **定位**：`web/assets/student.js:251-255`（`showTask('task4')` 直接 `return`，既不切 section 也不 `hideWait()`）、`:293-298`（`render` 在 `view=task4` 时只调用 `showTask`）。
- **现象与影响**：教师已切任务四且已开始上课，学生刷新/断线重连/新平板选组进入后，学生端显示等待遮罩，`stage4` 为 `about:blank`，四个 `.task` 都没有 `active`，没有任何任务内容；教师切回任务一后自动恢复。任务四本就不在学生端呈现，但不应显示错误的“未发布”提示。
- **复现/证据**：V2 服务端 `view=task4, started=true`，带 `ic_group=4` 刷新：`wait-mask show`、`stage4=about:blank`、无 active task，等待标题复现为“选择你们的组号”（A2 原报告为“请等老师发布任务”，渲染时序差异，核心空白等待现象一致）。
- **确认状态**：确认（V2 运行复现；文案按 V2 修正）。
- **来源**：F-20。
- **定级说明**：V2 建议 P2→P3，本次采纳（仅误导提示，任务四本就不呈现）。

#### M-37 无截图提交时教师多组查看显示破图（P3）

- **定位**：`web/assets/teacher.js:400-405`（无条件 `img.src='/api/shot?...'`）、`:386-408`；服务端对无截图记录返回 404 JSON。
- **现象与影响**：提交时 `shot` 为空（课件快照失败、接口直接提交），或服务端保存截图失败但记录保留，教师多选组号弹层对应 `<img>` 404 显示破图；教师无法区分“没交截图”和“加载失败”。
- **复现/证据**：V2 对 `task1#5`/`task1#6` 用空 `shot` 提交后，教师多选弹层 `GET /api/shot` 404，`img.naturalWidth=0`、`complete=true`。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-21。

#### M-38 `postMessage` 未校验来源/`targetOrigin`，任意窗口可驱动翻页（P3）

- **定位**：`web/assets/teacher.js:950-971`（只判断 `data.type==='task1-page'`，无 `ev.source`/`ev.origin` 校验）、`web/assets/task1.html:575`（`parent.postMessage(...,'*')`）、`web/student.html:110-116`（同样无 source 检查）；`student.js:612-619` 对 `task1-submit` 有 source 检查。
- **现象与影响**：教师页中任意 iframe 或控制台注入 `{type:'task1-page',page:4}`，教师端会切到第 4 页状态、改标题并 `POST /api/page`，学生端随之同步。当前只有同源课件 iframe，实际可利用面低；后续嵌入外部内容时会成为可驱动课堂状态的入口。
- **复现/证据**：V2 向教师窗口 `postMessage({type:'task1-page',page:4})`：`__T.t1Page=4`、标题切换、服务端 `taskPage=4`。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-22。

#### M-39 首帧 classId 晚于选组时，`checkClass` 清掉 `ic_group` 但保留内存组号（P3）

- **定位**：`web/assets/student.js:156-174`（`MY_CLASS!==s` 时无条件 `localStorage.removeItem('ic_group')`；`had` 为 false 时又不重置内存 `group`）、`:104-116`（选组时写入 `ic_class=MY_CLASS`，此时可能仍是空串）。
- **现象与影响**：WebSocket 不可用/很慢，首帧 `/api/state` 在用户选组之后才到：`ic_group` 被清空、`ic_class` 变为当前课次，但界面仍显示该组且任务已打开；刷新后组号为空，服务端 `picked` 仍保留该组，学生需重新选。
- **复现/证据**：V2 禁用 WebSocket + 首次 `/api/state` 延迟 3.5s，选第 14 组后 600ms：`ic_group=null, ic_class="1"`，`#groupSel` 仍为 14；随后旧状态到达触发 M-30 的误退回。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-23。

#### M-40 回首页/等待遮罩时隐藏 iframe 但未卸载，课件继续运行（P3）

- **定位**：`web/assets/teacher.js:214-227`（`showHome` 只移除 `sec.on`，不把任务 iframe 置 `about:blank`；对比 `showTask` 的卸载逻辑 `:102-110`）、`web/assets/student.js:216-243`（`showWait` 不卸载任务 iframe）。
- **现象与影响**：教师从任务页点“首页”或学生显示等待遮罩后，隐藏的任务 iframe 仍在跑计时器/动画/3D；教师从首页回到同一任务时旧状态还会沿用（与切任务会重载不一致）。大屏/平板额外 CPU/GPU 占用，老设备更明显。
- **复现/证据**：V2 教师任务二 → 点首页：`#stage1.src` 仍为 `assets/task1.html`，`body.className="teacher hide-ans home"`。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-24。

#### M-41 反复切换任务时 `ensureLoaded` 每次追加一个 `load` 监听器（P3）

- **定位**：`web/assets/teacher.js:42-54`（每次 `src` 为 `about:blank` 时重新赋值并 `addEventListener('load',...)`，旧监听器未移除）。
- **现象与影响**：教师多次“任务二↔任务三↔任务四”切换，同一个 `<iframe>` 上累积多个 `load` handler，每次加载重复执行隐藏 loading 的相同逻辑；监听器随切换次数增长，属资源泄漏。
- **复现/证据**：V2 6 次任务二/三往返：`stage1` 的 `load` 监听器数 0→1→2→…→6。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-25。

#### M-42 造光 `ready=true` 早于外链图片加载完成，过早提交的截图可能缺器材（P3）

- **定位**：`web/assets/task3.html:1513-1520`（脚本末尾直接 `ready:true`）、`:1341-1347`（`snapshot` 的 `drawImg` 对 `!img.complete || !naturalWidth` 的图片直接跳过）；学生提交按钮只等 `__APP__.ready`（`student.js:408-417`、`:452-477`）。
- **现象与影响**：平板在 task3 器材 PNG（sand_tray/battery/clips 等，共数 MB）下载完成前点提交，快照只有背景/导线/状态文字，没有沙盘、电池、夹头；`getLayout` 仍完整，但教师看到的提交画面不完整。
- **复现/证据**：V2 拦截 5 张器材 PNG：`__APP__.ready=true`，snapshot 长度 **38,303**；解除拦截加载完成后 **129,763**。
- **确认状态**：确认（V2 拦截实测）。
- **来源**：F-26。
- **注**：位于未提交 task3 版本；属于新交互的确定 bug。

#### M-43 辨光拖动只处理 `pointercancel`，丢失指针捕获时影子图会卡住（P3）

- **定位**：`web/assets/task1.html:637-697`（`setPointerCapture`，只有 `pointerup`/`pointercancel` 收尾，无 `lostpointercapture`）、`:687`（`_ignoreClickUntil` 仅 120ms）。
- **现象与影响**：系统强制收回指针捕获（来电、手势导航、浏览器失焦）或触屏 click 延迟超过 120ms 时，`ghost` 影子图留在页面上、`start` 不清空，后续拖动/点击行为异常；或拖拽结束后 120ms 才到的 click 再次切换选中状态。正常鼠标/单指拖动实测正常。
- **复现/证据**：V2 代码路径确认：只有 pointerup/pointercancel，无 lostpointercapture；正常拖动未丢捕获，真实触发未复现。
- **确认状态**：仅代码确认（真实触发未复现）。
- **来源**：F-27。

#### M-44 `task2.html` 是未被引用的旧版辨光页，内容与现行任务二分叉（P3）

- **定位**：`web/assets/task2.html`（整体；`:277-286` 的 8 个物品、`:317-325` 的实验选择题与 task1 不同）；`TASKS` 只含 task1/task3/task4。
- **现象与影响**：直接访问 `/assets/task2.html` 可加载 200，但呈现另一套题目/答案结构，与现行辨光（task1）不一致；没有 `getCatalog/toggleThinkCard`，也不是当前 `__APP__` 契约的完整实现。维护/排查时容易误改旧页；若有人分享该 URL，学生看到与课堂不同的内容。
- **复现/证据**：V2 `grep -rn "task2.html" web internal` 无引用；`curl` 200；与 task1 的 DATA/问题对比。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-28。

#### M-45 `task1-mock.html` 引用的 `assets/organs.js` 不存在，页面初始化即抛错、空白（P3）

- **定位**：`web/task1-mock.html:54`（`<script src="assets/organs.js"></script>`）、`:58`（`window.ORGANS.forEach`）。
- **现象与影响**：`organs.js` 404，随后 `TypeError: Cannot read properties of undefined (reading 'forEach')`，`#grid` 子节点 0，页面只剩标题和“已选 0 个”。预览/测试页不可用（当前不是主流程入口）。
- **复现/证据**：V2 CDP：`net404 assets/organs.js`；异常于 `task1-mock.html:58`；`grid.children.length=0`。
- **确认状态**：确认（V2 运行复现；README 已知限制）。
- **来源**：F-29。

#### M-46 1024×768 下教师页出现 6px 纵向滚动（P3）

- **定位**：`web/assets/style.css:394-399`（`.t1stage` `height:calc(100vh-262px); min-height:400px`）、`:958-961`（1200px 断点 `calc(100vh-248px)`）、`.t-body` padding `:329`。
- **现象与影响**：教师机 1024×768 下 `documentElement.scrollHeight=774`、`clientHeight=768`，出现 6px 纵向滚动；无横向溢出。1920/1366 无滚动，学生/投屏/课件页在 390/768/1024/1366 下均无横向溢出。轻微，滚动条可能造成底部 dock 贴边。
- **复现/证据**：V2 CDP 各尺寸测量：1024 时 `docSH=774, clientCH=768`。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-30（唯一纯样式项）。

#### M-47 投屏抓帧在 `video.videoWidth===0` 时直接 return，抓帧循环不会自我恢复（P3）

- **定位**：`web/cast.html:232-236`（`tick` 只安排一次 `grab`）、`:246-247`（`if (!stream || sending || !video.videoWidth) return;` 不重新 `tick`）。
- **现象与影响**：`start()`/切换摄像头后 `videoWidth` 仍为 0（元数据未就绪、摄像头返回空帧），或某次 `fetch('/api/castFrame')` 永久挂起导致 `sending` 长期为 true，摄像头已打开但之后没有帧被发送，服务端 `seq` 不增长，投屏黑屏/静止；只能停止/重开。
- **复现/证据**：V2 启动后 `videoWidth=0` 时 `/api/castInfo.seq=0`；随后把 `videoWidth/Height` 设为 640×480，再等 2.5s `seq` 仍为 0。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-31。

#### M-48 投屏开始时的“正在打开摄像头…”状态被 500ms 轮询覆盖（P3）

- **定位**：`web/cast.html:195`（`say('正在打开摄像头…')`）、`:291-295`（`setOnline` 在 `stream` 为空时会改写状态）、`:311`（`askLoop` 每轮 `setOnline(true)`）。
- **现象与影响**：`getUserMedia` 尚未 resolve 时轮询返回，用户看不到“正在打开摄像头…”/权限提示，500ms 后状态变回“已连上教室电脑…”，误以为没有响应，可能重复点开始。
- **复现/证据**：V2 mock `getUserMedia` 延迟 4s，2.6s 时状态为“已连上教室电脑…”，尽管已有 2 个 pending 请求。
- **确认状态**：确认（V2 运行复现）。
- **来源**：F-32。

#### M-49 地球纹理加载失败时加载遮罩永不消失（P3）

- **定位**：`web/assets/earth.html:296-303`（`done()` 只在 3 个纹理都成功回调时执行；`loader.load` 无 error 回调）、`:311-313`。
- **现象与影响**：内存不足/纹理解码失败/WebGL 纹理上传失败时，即使 WebGL 正常，`#loading` 也会一直显示“正在生成地球…”，星球不出现；与 M-34 不同，这条是纹理错误路径。
- **复现/证据**：V2 代码路径确认：三个 `loader.load` 均无 error 回调，`done()` 只在成功时执行；data URI 纹理为内嵌，正常环境未触发。
- **确认状态**：仅代码确认（真实触发未复现）。
- **来源**：F-33。

#### M-51 `/teacher/` 尾斜杠返回 404，而 `/cast/` 正常（P3）

- **定位**：静态路由 `/teacher/` 未兼容尾斜杠；`/cast/` 已兼容。
- **现象与影响**：手输 `/teacher/` 得到 404，`/teacher` 正常；`/cast/` 200。V3 修正：`/student` 本身不是路由（只有 `/` 与 `/student.html`），`/student/ 404` 不能作为尾斜杠一致性反例；只有 `/teacher/` 是真实小不一致。
- **复现/证据**：V3 `curl`：`/teacher/ 404`、`/student/ 404`、`/cast/ 200`、`/teacher 200`、`/student.html 200`。
- **确认状态**：确认（V3 运行复现；`/student/` 部分按 V3 修正剔除）。
- **来源**：X-11。

#### M-52 单实例检测固定探测 8100-8110，`-port` 启动的实例可能检测不到（P3）

- **定位**：`cmd/classroom/main.go:57`（`FindRunning(8100, 8110)`）；`:93-96`（`-port` 只改 `ListenHTTP` 范围）。
- **现象与影响**：单实例检测不看用户实际使用的 `-port`；用 `-port 8320` 启动的实例不会被其它 `-port` 实例检测到，两个实例可同时运行（同端口时第二个 bind 失败）。README 承诺“双击后提示已经在运行”“两个版本不能同时开”。
- **复现/证据**：V3 代码层面确认：`main.go:57` 固定范围，`-port` 只影响监听；8100–8110 为空时 A（`-port 8320`）与 B（`-port 8321`）可同时运行。双实例共存因测试机端口被占用未实机复现；外部观察所有 `-port 832x` 实例都被 8100 实例拦截。
- **确认状态**：仅代码确认（双实例共存未实机复现）。
- **来源**：X-12（V3 由疑似转代码确认）。

#### M-53 `-no-open` 在“已有实例”分支被忽略，仍会打开浏览器（P3）

- **定位**：`cmd/classroom/main.go:64-72`（`kind=="self"` 分支未检查 `*noOpen` 就调用 `OpenBrowser`）。
- **现象与影响**：已有课堂实例运行在 8100 时，执行 `classroom -no-open ...` 仍打印“已为你打开大屏页面”并打开浏览器，3 秒后退出；开发/无人值守场景违反参数语义。
- **复现/证据**：V3 设置 `CLASSROOM_NO_BROWSER=1` 并带 `-no-open` 启动，命中 8100 已有实例：日志仍打印“已为你打开大屏页面，本窗口 3 秒后自动关闭”，3 秒退出。
- **确认状态**：确认（V3 运行复现）。
- **来源**：X-08。

#### M-59 辨光第 4 页闪电、篝火图的白底圆角边框仍清晰可见（P3）

- **定位**：`web/assets/task1.html` 内嵌图 `lightning`/`bonfire`（已重编码，base64 头含 `Lavc63`，但四角白底圆角仍在；图与格子同为 4:3，`object-fit:cover` 裁不掉）。
- **现象与影响**：大屏投影下闪电、篝火两格四周白框明显（左下角同样有），与 PRD “去除白底粉边小方块”及 AC-21 不符；纯观感，不影响操作。
- **复现/证据**：A4 解码内嵌图（`/tmp/audit_shots/img_lightning.jpeg`、`img_bonfire.jpeg`）+ 教师端第 4 页整页截图目检；本次未复测。
- **确认状态**：需求对照确认（A4 目检）。
- **来源**：R-08。
- **定级说明**：A4 原 P2；按统一口径“纯样式小瑕疵”下调 P3。

#### M-60 `docs/FEATURES.md` 大面积过时，但 README 仍把它作为“完整功能对照”引用（P3）

- **定位**：`README.md:14`；`docs/FEATURES.md:15-16/46/48`（仍写“辨光（任务一）三页”“任务一=辨光”“hint1 只在第 3 页显示”“学生提交后绿色 `.sent`/已上传大屏”“无 POST /api/page”等旧口径）。
- **现象与影响**：辨光现为四页、编号任务二、hint1 只在第 4 页显示、提交后浅蓝 `t1-sent`、翻页同步走 `/api/page`。课堂操作不受影响，但新验收者/维护者按 README 指引读 FEATURES 会得出错误结论；与 M-50 的任务编号冲突同源。
- **复现/证据**：A4 将 FEATURES.md:15-16/46/48 与当前 `task1.html`、`student.js`、`teacher.js` 逐项对照。
- **确认状态**：需求对照确认（A4 文档对照）。
- **来源**：R-10。

## 3. 未提交改动引入的回归/待确认

### 3.1 改动范围（实测）

```text
$ git status --short
 M web/assets/task3.html
 M web/assets/teacher.js
?? docs/audit/
?? web/assets/alligator_clip_left_endpoint.png
?? web/assets/alligator_clip_right_endpoint.png
?? web/assets/alligator_clip_wire.png
?? web/assets/alligator_clip_wire_mirror.png
?? web/assets/battery_holder.png
?? web/assets/sand_tray.png
?? web/assets/steel_wire.png

$ git diff --stat
 web/assets/task3.html | 1991 +++++++++++++++++++++++++++++++++----------------
 web/assets/teacher.js |    3 +-
 2 files changed, 1367 insertions(+), 627 deletions(-)
```

- `teacher.js` 的唯一功能改动在第 47 行：task3 iframe 的 src 追加 `?role=teacher`。
- `task3.html` 为整体重写，新增 5 张器材 PNG（另有 2 张 `alligator_clip_*` 变体，共 7 张未跟踪 PNG）。
- **事实修正**：`task1.html` 不在未提交改动中。R-01/M-54 的页内提交按钮移除是基线 `d0db0d9` 与 PRD 的偏差，不是本次未提交改动引入；任务描述把它列入“未提交改动”与实测不符。

### 3.2 确定是 bug（无论产品选哪个方向）

| 编号 | 问题 | 为什么是确定 bug | 影响 |
| --- | --- | --- | --- |
| M-31（F-13） | 4 个夹头吸附即满足“埋线” | 与新版页面自己的提示“拖动红色导线中段埋进沙盘”矛盾；即使保留新交互，判定也不成立 | 核心教学判定可被跳过，3 秒发热 |
| M-42（F-26） | task3 `ready=true` 早于器材图加载 | 页面自身 `snapshot` 会跳过未完成图片，弱网下提交截图缺器材 | 教师讲评画面不完整 |
| M-55（R-02 第 6 项） | `getLayout` v1→v4，`applyLayout` 只认 v3/v4 | 若存在已提交版格式的 task3 数据，重放会被整体重置；当前无此类数据，属潜在回归 | 未来混用/回放旧数据会丢失摆法 |

### 3.3 需用户/产品裁定方向（不是单纯改代码）

| 编号 | 事项 | 现状 | 需要裁定 |
| --- | --- | --- | --- |
| M-55（R-02） | task3 整体改版 | 主题、材料、判定、材料行、版本号全面偏离两份 PRD；交互方向（埋线）与用户最初口述一致 | 按新方向补 PRD，还是回滚到已提交版？ |
| M-56（R-03） | 活动准备灯泡教师专属 | `teacher.js` 加 `?role=teacher` 后学生 `#prepBtn.hidden=true`，学生看不到步骤与安全警示 | 改回双端可见，还是接受教师专属并补学生侧安全提示？ |
| M-54（R-01） | 辨光页内提交按钮 | 页内按钮不存在，8/8 判定失效，外层按钮可交空卷；**基线问题，不是本次未提交改动** | 恢复页内按钮+8/8，还是保留外层按钮并补“防空卷”口径？ |

### 3.4 基线未单独回归（证据限制）

- A3/V3 均声明：二进制按工作树当前内容构建，结论对应当前内容，提交基线 `d0db0d9` 本身未单独回归。
- 若回滚未提交的 `task3.html`/`teacher.js`：M-31、M-42、M-55、M-56 会消失或改变；其余 B/F/X 条目位于基线代码，仍然成立。
- 因此本表对“未提交改动”的结论只覆盖当前工作树；若产品决定回滚，需要重新跑任务三相关浏览器流程和提交/快照用例。

## 4. 需用户或产品决定的事项

| 编号 | 事项 | 现状/风险 | 建议 |
| --- | --- | --- | --- |
| D-1 | R-01/M-54 辨光页内提交按钮与 8/8 判定 | 页内按钮不存在，外层按钮可交空卷；PRD/测试计划仍要求页内按钮 | 二选一：恢复页内按钮+8/8；或确认只用外层按钮，作废相关 AC 并补“防空卷”服务端/前端校验 |
| D-2 | R-02/M-55 task3 改版方向 | 未提交版与两份 PRD 全面冲突；埋线交互与用户口述一致 | 若新方向是用户最新要求，更新两份 PRD 与 AC 后按新页面验收（同时修 M-31/M-42）；否则回滚 |
| D-3 | R-03/M-56 活动准备灯泡 | 目前仅教师可见；PRD 要求双端可见 | 若保留教师专属，必须补学生侧步骤与“通电勿触钢丝”安全提示，并改 PRD；否则恢复双端 |
| D-4 | X-05/R-04 导出任务编号 | `TaskLabel` 把 task1 写“任务一”；PRD/页面为“任务二”；`FEATURES.md:15` 为“任务一” | 确认导出跟用户可见编号（task1=任务二）还是 FEATURES 旧内部编号；统一 `TaskLabel` 与文档 |
| D-5 | B-13/M-13 跨源安全 | 任意网页可读状态、下课、踢人、选组；属既有局域网无鉴权设计 | 若重视课堂数据保密，修 Origin 校验/CORS 白名单（可升 P1）；若接受，登记为设计风险并限制 `finish.dir` |
| D-6 | B-07/M-07 12 次保存上限 | 第 13 次起静默丢最早记录，文档未说明，界面无提示 | 确认是否有意；有意则写入文档并在达上限时提示；无意则去掉/提高上限 |
| D-7 | 保存作业跨课堂归属 | `/api/save` 记录跨重启、跨新课堂保留，`/api/start` 不清 `Saves`，新课堂会混入上一节作业 | 确认是否按 classId 分区或在“开始上课”清理；至少在大屏标注课次 |
| D-8 | 暂停期间服务端仍接受提交 | `paused:true` 时直接 `/api/submit` 仍成功，暂停只靠学生页禁用/遮罩 | 确认是否需要服务端拒绝暂停期提交（防绕过） |
| D-9 | 下课成功回执不可见 | 教师页在 WS 第一帧即替换为“本节课已结束”，看不到“已保存到：具体目录” | 确认是否保留回执/复制路径；导出本身成功 |
| D-10 | “继续任务”清空本轮提交 | `Pause(false)` 把当前提交归档并清空；FEATURES 写明与 Python 版一致，但教师刚收的作业会从大屏消失 | 确认保留（文档行为）还是在 UI 明确提示“继续会清空本轮” |
| D-11 | B-10/R-09 `/api/export.zip` | 前端无入口；自动退出会截断大 ZIP | 确认保留该端点并加界面入口/延后退，或从 README/FEATURES 删除承诺 |
| D-12 | B-01/X-03 定级 | 重启丢已归档轮次；V1/V3 按“仅重启触发、当前轮保留”定 P1 | 若“任何已提交数据静默丢失=P0”，升 P0；否则维持 P1 |
| D-13 | B-12 Windows 虚拟网卡 | 代码机理确定，Windows 触发未实测 | 在启用 Hyper-V/WSL/VPN 的 Windows 上验证 `ips[0]`；若常见则升 P1 并优先修 |
| D-14 | F-18/F-33 WebGL/纹理降级 | 禁用 WebGL 或纹理失败时任务一空白/遮罩不消失 | 确认是否加静态降级页/错误提示；若只支持有 GPU 设备，写入系统要求 |
| D-15 | R-05/M-57 txt 答案格式 | txt 只列 `answer.yes`，辨光 `picks/classes` 为空列 | 确认 txt 是否扩展到 `picks/classes`，或明确“明细看 JSON” |
| D-16 | F-19/F-29 已知限制 | `diag.html`/`task1-mock.html` 缺资源，README 已知限制提到原包缺文件 | 确认按已知限制不修，或补齐 `task1-3d.html`/`organs.js` 并恢复自检 |
| D-17 | R-08/M-59 白底角标优先级 | 纯观感问题，AC-21 不通过 | 确认本轮是否修图；不影响功能 |

## 5. 统计

### 5.1 按严重度与区域

| 区域 | P0 | P1 | P2 | P3 | 合计 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 状态与持久化 | 0 | 2 | 2 | 1 | 5 |
| 导出与下课 | 0 | 2 | 2 | 2 | 6 |
| 媒体与内存 | 0 | 0 | 2 | 1 | 3 |
| 网络、安全与启动 | 0 | 0 | 2 | 4 | 6 |
| 投屏 | 0 | 3 | 2 | 2 | 7 |
| 教师端 | 0 | 2 | 3 | 4 | 9 |
| 学生端 | 0 | 1 | 5 | 2 | 8 |
| 课件（辨光/造光/地球/诊断/预览） | 0 | 3 | 3 | 6 | 12 |
| 静态路由与样式 | 0 | 0 | 0 | 3 | 3 |
| 文档与需求口径 | 0 | 0 | 0 | 1 | 1 |
| **合计** | **0** | **13** | **21** | **26** | **60** |

按来源报告统计（原始共 76 条；R-11、R-12 疑似剔除后 74 条编号进入最终表）：

| 来源 | 原始条数 | 编号可追溯 | 说明 |
| --- | ---: | ---: | --- |
| 后端 B | 19 | 19 | B-01/B-04/B-06/B-08/B-09/B-10/B-19 参与跨报告合并 |
| 前端 F | 33 | 33 | F-01/F-03/F-05/F-06/F-14/F-16/F-17 参与跨报告合并 |
| 黑盒 X | 12 | 12 | X-01/X-02/X-03/X-04/X-05/X-06/X-07/X-09/X-10 参与跨报告合并 |
| 需求 R | 12 | 10 | R-11、R-12 疑似剔除；R-04/R-07/R-09 参与跨报告合并 |
| **合计** | **76** | **74** | 26 条原始条目→12 条合并项，净减 14；另 2 条疑似剔除 |

### 5.2 去重合并清单

| 合并后 | 来源编号 | 合并根因 | 原始条数 |
| --- | --- | --- | ---: |
| M-01 | B-01、X-03 | 重启 `ResetEphemeral` 清空归档轮次并重编号 | 2 |
| M-04 | B-04、F-17 | 下课导出无幂等/互斥，双击或并发产生多份导出 | 2 |
| M-06 | B-06、X-09 | `/api/pick` 空 `dev` 跳过冲突判断 | 2 |
| M-08 | B-08、X-10 | `Start` 不重置 `Finished` | 2 |
| M-09 | B-09、F-03、F-14 | `castAsk` 忽略 `after` + `askLoop` 无启动中标志，停止被自动重启、重复申请流 | 3 |
| M-10 | B-10、R-09 | `/api/export.zip` 无界面入口 + 自动退出截断 | 2 |
| M-19 | B-19、X-06、X-07 | 投屏 `Clear` 不清 `live.Frame`、不扫描 `data/cast`，旧帧可回放、磁盘孤儿 | 3 |
| M-20 | F-01、X-01 | 教师页 `bootDone` 不恢复服务端 `view` | 2 |
| M-23 | F-05、X-04 | HTTP 投屏 `#photoBox` CSS `display:none` 未被 JS 覆盖 | 2 |
| M-24 | F-06、X-02 | `/qr.svg` 默认编码 `StudentURL` | 2 |
| M-33 | F-16、R-07 | 教师投屏引导页照片墙/计数无渲染代码 | 2 |
| M-50 | X-05、R-04 | `TaskLabel("task1")="任务一"` | 2 |

净减少：26 − 12 = 14 条；原始 74 − 14 = 60 条最终缺陷，与统计一致。

### 5.3 误报/剔除清单及原因

#### 5.3.1 误报

- V1、V2、V3 三份独立验证均为 **0 条误报、0 条无法确认**。因此没有已确认缺陷因“误报”从主表删除。

#### 5.3.2 剔除/不计入（未达到确认标准或非缺陷）

| 条目 | 原因 | 处理 |
| --- | --- | --- |
| R-11（学生造光提示语指向不存在的“通电”按钮） | 疑似；用户要什么文案未定，文档已列为遗留待裁定 | 不进入主表；文案待用户确认 |
| R-12（学生平板 390 宽顶栏拥挤） | 疑似；本轮未在 390×844 复测，仅历史记忆，无溢出 | 不进入主表；如需修按 P3 样式项跟踪 |
| 黑盒观察：保存作业跨重启/跨新课堂保留 | 文档“重启后保留作业”可支持该行为，是否混入下一节课未定 | 不进入主表；见 D-7 |
| 黑盒观察：暂停期间服务端仍接受提交 | 文档未要求服务端拒绝，属是否防绕过 | 不进入主表；见 D-8 |
| 黑盒观察：下课成功回执不可见 | 导出成功，仅回执被结束页替换，未定是否算缺陷 | 不进入主表；见 D-9 |
| 黑盒观察：学生端不呈现任务四 | PRD §3.1 明确设计，不是缺陷 | 不进入主表 |
| 黑盒观察：`diag.html`/`task1-mock.html` 404 | README 已知限制；但 F-19/F-29 作为“诊断/预览页不可用”保留，标注可接受 | 保留 M-35/M-45，见 D-16 |
| 黑盒观察：导出 txt 只列 `answer.yes` | FEATURES 既定格式；但辨光答案结构导致空列，作为 R-05 保留 | 保留 M-57，见 D-15 |
| “继续任务”清空本轮已提交作业 | FEATURES 写明与 Python 版一致，是文档行为，不是缺陷；但课堂陷阱大 | 不进入主表；见 D-10 |
| A4 第一轮浏览器脚本多选状态异常 | 复跑两次干净序列均稳定，未复现 | 不进入主表，待端到端复现再并入 |

#### 5.3.3 验证者提出的事实/严重度修正（已落地）

| 原条目 | 修正 | 本文落点 |
| --- | --- | --- |
| B-17 | 竞态与双监听成立，但“同库互相覆盖”未复现；同目录双开第二进程 `SQLITE_BUSY` 退出，不同目录双开监听 8100/8101 | M-17 现象与证据按 V1 改写 |
| B-11 | 理论上限约 2.5GB 偏低，按 4 任务×15 组×12 份×10.7MB 可达数 GB | M-11 事实修正 |
| B-16 | 原只有验证方法，V1 用 `go test -overlay` 补证 SAN 不更新 | M-16 证据升级 |
| B-10 | 前端未调用 `/api/export.zip`，V1 建议 P2→P3；R-09 亦无界面入口 | M-10 降为 P3 |
| B-12 | 机理确认，Windows 触发未实测；若常见升 P1 | M-12 仅代码确认，保留升级条件 |
| B-13 | 若重视保密可升 P1 | M-13 保留 P2，升级条件写入 |
| F-04 | 笔迹 bbox 实测为 1915–2204（DPR2）/957–1102（DPR1），与原报告 1596–2404 不同但错位结论一致 | M-22 采用 V2 数值 |
| F-13 | P2→P1（只吸附 4 个夹头即可完成埋线判定） | M-31 升 P1 |
| F-20 | P2→P3；复现等待标题为“选择你们的组号”而非“请等老师发布任务” | M-36 降 P3 并修正文案 |
| X-06 | 原以 finish 后 1.06s 快照证明“仍在线”；V3 复验约 4 秒后 `online=false`，持久泄漏点是 `/cast/stream` 继续返回旧帧 | M-19 修正证据 |
| X-11 | `/student/` 不是路由，只有 `/teacher/ 404` 成立 | M-51 剔除 `/student/` 部分 |
| X-12 | 由疑似转代码确认（固定 8100-8110，与 `-port` 无关） | M-52 仅代码确认 |
| X-03 | 若“任何数据丢失=P0”可升 P0；V3 维持 P1 | M-01 保留 P1，升级条件见 D-12 |

#### 5.3.4 本表按统一口径的额外调整

| 条目 | 原级别 | 本表 | 理由 |
| --- | --- | --- | --- |
| R-08/M-59 | P2 | P3 | 纯观感，不影响操作 |
| B-13/M-13 | P2 | P2 | 保留；但按“安全可直接利用”口径，若产品把跨源读写视为可远程利用，应重新评估 P1/P0 |
| M-50 | R-04 P1 / X-05 P2 | P1 | 每次下课必现的编号错位；若确认按 FEATURES 旧编号则不成立 |
| M-54/M-55 | A4 P1 | P1 | 保留 P1 但标注“待裁定”；方向未定前不能按现行 PRD 验收 |

### 5.4 证据强度分布

| 证据强度 | 条数 | 编号 |
| --- | ---: | --- |
| 实际运行复现 | 48 | 其余全部条目；含 V1/V2/V3 的接口、浏览器、双进程、导出文件、拦截/overlay 测试 |
| 仅代码路径确认 | 5 | M-12（B-12，Windows 触发未实测）、M-32（F-15）、M-43（F-27）、M-49（F-33）、M-52（X-12，双实例共存未实机复现） |
| 需求对照确认 | 7 | M-54、M-55、M-56、M-57、M-58、M-59、M-60（A4 文档+实现核对，未经 V1~V3 独立复核） |
| **合计** | **60** | |

独立验证覆盖：V1 复核 19/19 后端（0 误报），V2 复核 33/33 前端（0 误报，其中 F-15/F-27/F-33 仅代码路径），V3 复核 12/12 黑盒（0 误报，X-12 代码层面确认）。需求审计 R 组未设独立验证者，本文按“需求对照确认”单列，不与运行复现混计。

## 6. 发布判断

- **当前不可发布/交付。** 前端 V2 明确“不可发布”，后端 V1 与黑盒 V3 也建议修复 P1 后再交付。
- **确定阻塞（不依赖产品口径）**：M-01、M-02、M-03、M-09、M-20、M-21、M-22、M-23、M-24、M-31。共 10 条 P1。
- **口径依赖的阻塞**：M-50（导出编号，需确认跟哪套编号）、M-54（页内提交按钮，需确认产品方向）、M-55（task3 改版，需确认是否按新方向补 PRD）。三条在口径确定前不能通过验收。
- **修复后复验范围**：
  1. 重启恢复：暂停→继续→提交→重启→导出，确认 `rounds`/`round` 与截图（M-01）。
  2. 持久化失败：注入 SQLite 写失败，确认接口报错/日志（M-02）。
  3. 下课并发：finish 期间并发提交、双击下课，确认无丢失/无半成品（M-03/M-04）。
  4. 教师刷新/重开：任务页刷新后恢复页签、暂停、下课；误点开始不再打回学生（M-20）。
  5. 学生换组/切任务：换组后答案清空；教师切任务再切回，未提交答案处理符合预期（M-21/M-26）。
  6. 高 DPI 批注：DPR=2/1.5 下画布与笔迹对齐（M-22）。
  7. 投屏：HTTP 回退页可见；二维码指向 HTTPS cast/APK；停止后摄像头不再自启；启动阶段只申请一条流；finish 后 stream 不再返回旧帧、重启后 cast 目录可清（M-09/M-19/M-23/M-24）。
  8. 造光：只吸附 4 个夹头不应完成埋线；弱网下截图含器材（M-31/M-42）。
  9. 导出：txt 任务编号、答案列、学生注入换行（M-50/M-57/M-18）。
- **可接受风险（需产品确认后登记）**：B-12 Windows 虚拟网卡未实测、B-13 局域网无鉴权设计、B-07 12 次保存上限、F-18 仅禁用 WebGL 设备、F-15/F-27/F-33 真实触发未复现、F-19/F-29 已知限制、X-12 双实例共存未实机、R-08 纯观感。
- **无 P0**：按当前口径；若产品把 M-01 的静默数据丢失定为 P0，则升 P0（D-12）。

## 7. 交付声明

- 本文仅新增 `docs/audit/bug-list.md`。
- 未修改任何源码、测试、配置、前端文件或其他审计报告；未执行 `git commit`，未切换分支。
- 本文的缺陷事实来自四份输入报告与三份独立验证报告；合并时抽查了 `internal/state/manager.go`、`internal/server/export.go`、`internal/server/server.go`、`internal/cast/cast.go`、`cmd/classroom/main.go`、`web/assets/teacher.js`、`web/assets/student.js`、`web/assets/task3.html`、`web/assets/task1.html` 的相关行，以及 `git status`/`git diff --stat`。未重新构建或运行课堂流程；需要新运行证据的部分沿用原报告与验证报告的命令和输出。
