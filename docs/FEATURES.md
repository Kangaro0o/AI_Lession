# 功能与实现对照

本项目的目标是保留原《光源》互动课堂的全部课堂行为，只替换运行方式：Python HTTP 服务 → Go 单二进制，前端仍使用原解包页面。除 `web/assets/teacher.js`、`web/assets/student.js` 的通信部分、`web/teacher.html`/`web/student.html`/`web/assets/style.css` 的界面层，以及随新版 EXE 更新的 `web/assets/task1.html`、`web/assets/earth.html` 外，其余课件 HTML/CSS/视频/图片均未改动。

## 页面与入口

| 原功能 | 实现 | 说明 |
| --- | --- | --- |
| 学生端 `/` | `web/student.html` + `web/assets/student.js` | `/`、`/student.html` 返回同一页 |
| 教师大屏 `/teacher` | `web/teacher.html` + `web/assets/teacher.js` | `/teacher`、`/teacher.html` |
| 手机投屏 `/cast` | `web/cast.html` | `/cast`、`/cast.html`；HTTPS 端口主要服务此页 |
| 3D 检测 `/diag.html` | 原样嵌入 | 原包缺少 `assets/task1-3d.html`，检测页只能显示下载失败 |
| 无 3D 预览 `/task1-mock.html` | 原样嵌入 | 原包缺少 `assets/organs.js`，预览卡片会显示“图片待补” |
| 寻光（地球） | `web/assets/earth.html` | 3D 地球，离线可用；可拖动旋转、滚轮缩放、双击/按钮复位 |
| 辨光（任务一） | `web/assets/task1.html` | 三页：①让字亮起来（演示）②是/不是光源分类 ③自然光源/人造光源分类；`window.__APP__` 暴露 snapshot/getAnswer/getLayout/applyLayout/reset |
| 造光（任务三） | `web/assets/task3.html` | 活动指导页；“保存一次”走 `/api/save` |
| 溯光（任务四） | `web/assets/task4.html` + `heiye.mp4` + `zhuiguang.png` | 视频支持 HTTP Range |
| 投屏 App | `web/assets/cast-app.apk` | `/cast.apk` 下载，MIME `application/vnd.android.package-archive` |
| 二维码 | `internal/qr` + `/qr.svg` | 服务端按“本机 IP:端口”生成 SVG，带内存缓存与 HTTP 缓存 |

## 教师大屏

| 行为 | 实现 |
| --- | --- |
| 6 个入口：首页、寻光、辨光、造光、溯光、投屏 | `teacher.html` 原结构；`teacher.js` 的 `showHome/showIntro/showTask/openCast` |
| 开始上课 | `POST /api/start`，随后 `POST /api/pause {paused:true}` 锁住学生；清空上一轮提交、批注，进入“寻光” |
| 暂停/继续 | `POST /api/pause`；继续时把当前提交归档到 `rounds[round]`、清空当前提交并 `round++`，与 Python 版一致 |
| 切任务 | `POST /api/view`；学生端经 WS 立即跟随，对应 iframe 锁定/解锁 |
| 15 个组号 | `/api/state` 的 `picked`/`submissions`；首页底部 `homeGroups` 玻璃芯片条 + 任务页底部 `groupBar`；已选组绿色高亮 |
| 光源的概念（辨光第 2 页） | 标题行右端 💡 玻璃圆按钮（`#conceptBtn`），点击弹出居中玻璃概念卡 `#conceptCard`（“能**自行**发光且**正在**发光的物体称为光源。”），点按钮或卡片收起；第 1 页/其他任务不显示 |
| 同组第二台平板被拒 | `/api/pick` 比较 `dev`；冲突返回 `{ok:false,error:"taken"}` |
| 全部退回重选 | **本项目保留**（新版 EXE 已删除）：`POST /api/kick`（空组号=全部）；学生端检测到本组不再在 `picked` 后回到选组遮罩 |
| 点组号看答案 | `POST /api/view` 选中后读 `/api/submissions` 里的 `state`；`/api/shot` 返回提交截图 |
| 查看保存的作业 | `/api/saves?t=&g=` 列出次数，`/api/saveShot?t=&g=&i=` 打开原图 |
| 批注画笔/撤回/清除/橡皮 | `POST /api/annot`（`add`/`undo`/`clear`）；`annotSeq` 递增 |
| 投屏 | `POST /api/castAsk {action:start}` 让手机自动开始；`/cast/stream` 播放 MJPEG |
| 下课 | `/api/finishInfo` 带默认目录/班级信息；`/api/finish` 导出并清空；`/api/export.zip` 下载 |

## 学生端

| 行为 | 实现 |
| --- | --- |
| 选 1–15 组 | `POST /api/pick {group,dev}`；数字组号归一化（`"01"` → `"1"`），非数字或超出 1–15 返回 400；空组号 pick 返回 400（与原实现 `no group` 一致） |
| 一个组只能一台平板 | `picked[group].dev` 不同即 `taken`；同设备刷新/重选不冲突 |
| 未开始/未发布任务 | 服务端 `started=false` 时提交返回 `not_started`；`render()` 以 `!group || !started` 为准：未选组时即使教师 `view` 为空也停留在选组/等待遮罩，不显示任务介绍页 |
| 辨光提示语按页显示 | `#hint1` 文案为“给光源分分类：哪些是自然光源，哪些是人造光源？”，只在 task1 第 3 页显示；第 1、2 页及刚进入时隐藏（`student.html` 内联脚本监听 `task1-page` 消息） |
| 提交答案与截图 | `POST /api/submit`：`answer`、`layout`、`shot`、`time`；截图解码后写入 `photos/` |
| 同轮重复提交 | 在同一轮内按 `(任务, 组)` 覆盖，最新一次生效；切换轮次时当前提交归档并清空，因此等价于按 `(轮次, 任务, 组)` 覆盖（与原 Python `STATE["submissions"][f"{task}#{group}"] = item` 一致）。返回 `{ok,version}`，没有 `duplicate` 字段；新提交不带 shot 时会删除旧确定性截图 |
| 切任务后旧任务提交 | `view` 是具体任务且 `task != view` 时返回 `not_current` |
| 暂停遮罩 | 状态 `paused` → `applyPause()` 给所有任务加遮罩 |
| 已提交锁定 | 快照/刷新后服务端 `submissions` 里有本组记录 → `lockTask` |
| 教师批注 | WS 状态里的 `annot`/`annotSeq` 立即重绘；WS 断开时长轮询 `/api/annotAsk` 兜底 |
| 下课结束页 | 状态 `finished=true` → `showFinished()`，并清理本机 localStorage 组号/课次 |

## 辨光（task1）三页与答案字段

| 页 | 内容 | 提交/还原字段 |
| --- | --- | --- |
| 第 1 页 | “让字亮起来”教师演示；两个实验可点但不阻塞，“下一步”随时可点 | `explore.tried1/tried2`，layout 里为 `e.t1/e.t2` |
| 第 2 页 | 8 张图分“是光源 / 不是光源”；随时可进入第 3 页 | `picks[id]` = `"光源"` / `"不是光源"` / `null`；layout 里为 `map` |
| 第 3 页 | 8 张图分“自然光源 / 人造光源”；未点燃的蜡烛不属于光源，可留在图片池；页脚只有“← 上一步” | `classes[id]` = `"自然光源"` / `"人造光源"` / `null`；layout 里为 `map3` |

- 大屏快照 `lines` 同时包含“自然光源”“人造光源”“没有放进两个区”三行。
- `applyLayout` 用 `map`/`map3` 恢复第 2、3 页摆法；`reset` 清空两页并回到第 1 页（学生端回到第 2 页）。

## HTTP API

兼容原前端的全部调用，字段名与原实现一致（camelCase）：

| 方法 | 路径 | 主要返回 |
| --- | --- | --- |
| GET | `/api/state` | 全量课堂状态；`submissions[*].shot` 被移除，`saves` 变为次数，附 `studentUrl/groupMax/site` |
| GET | `/api/info` | 服务信息、端口、投屏地址 |
| GET | `/api/saves?t=&g=` | `{ok,items:[{i,time,has}]}` |
| GET | `/api/saveShot?t=&g=&i=` | JPEG/PNG/WebP 原图 |
| GET | `/api/shot?t=&g=` | 当前提交截图 |
| GET | `/api/finishInfo` | `{ok,defaultDir,title,classInfo}` |
| GET | `/api/annotAsk?after=&locked=` | 长轮询最多 10s：`{ok,seq,strokes,paused}` |
| GET | `/api/castAsk?after=` | `{ok,on,askSeq,askTs,online,seq,action,n}` |
| GET | `/api/castInfo` | `online/ts/connected/seq/size/ago/from/ua/phone/phoneUa/http/https/apk` |
| GET | `/cast/stream` | `multipart/x-mixed-replace; boundary=frame` MJPEG |
| GET | `/cast/latest?f=` | 最近一张手机投屏照片 |
| GET | `/api/export.zip` | 最近一次导出目录的 ZIP |
| POST | `/api/pick` | `{ok,version,group}` / `taken` |
| POST | `/api/submit` | `{ok,version}` / `not_started` / `not_current` / `bad task` |
| POST | `/api/save` | `{ok,count}` |
| POST | `/api/start` | `{ok,started,version}` |
| POST | `/api/pause` | `{ok,paused,version}` |
| POST | `/api/view` | `{ok,view,version}` |
| POST | `/api/kick` | `{ok,version}` |
| POST | `/api/control` | `{ok,accepting,version}` |
| POST | `/api/annot` | `{ok,seq,count}` |
| POST | `/api/clear` | `{ok:true}` |
| POST | `/api/cast` | `{ok,version,file}`（浏览器拍照/选图上传） |
| POST | `/api/cast/clear` | `{ok:true}` |
| POST | `/api/castAsk` | `{ok,action,n}` |
| POST | `/api/castFrame` | 手机逐帧 JPEG；`{ok,seq}`，单帧 300B–8MB |
| POST | `/api/homework` | 保存作业文字/班级信息 |
| POST | `/api/finish` | `{ok,dir,photos,count}`，成功后清空课堂 |

所有 API 错误仍返回 JSON（多数保持 HTTP 200 + `ok:false`，与原前端兼容）；非法方法返回 405，越界请求体/非法图片返回 400/413。

## 实时通信

- 新增 `GET /ws` WebSocket。连接成功先发送全量状态；任何状态变化（开始、暂停、切任务、提交、批注、下课）都会广播完整快照。
- 消息格式：`{"type":"state","state":{...}}`。
- `teacher.js` / `student.js` 默认使用 WS；`onclose` 后指数退避重连（1s→10s）。WS 不可用时原有的 1.5s/2s 轮询和 250ms 批注长轮询继续工作。
- 断线重连后服务端第一帧就是全量状态，因此无需刷新页面。

## 数据与持久化

- SQLite 表：`classes`（当前课堂 JSON 快照、学校/班级/教师/作业）、`submissions`（按 class/round/task/group 归一化）、`annotations`（按 class/seq）。
- 每次状态变更同步落库；重启后保留提交、作业、班级信息和课次，但重置开始/暂停/切任务/批注等课堂控制（与原程序一致）。
- 学生提交/保存的 data URL 会校验 `image/jpeg|png|webp`，解码后写入 `photos/`；数据库只保存相对路径，避免体积膨胀。
- 下课导出：
  - 目录名：`光源-学校-班级-教师-YYYYMMDD-HHMM`（空字段跳过，自动去重）。
  - 桌面候选（按顺序，取第一个存在的目录）：`~/Desktop`、`~/桌面`、`$OneDrive/Desktop`、`$OneDrive/桌面`、`~/OneDrive/Desktop`、`~/OneDrive/桌面`；macOS 同样支持中文“桌面”。全部不存在时退回 `data/exports/`。
  - `提交记录.txt`：逐轮逐组列出组号、任务、时间、答案里的 `yes` 选项。
  - `提交记录.json`：`{"各轮提交": {轮次: {task#group: {...}}}}`（不含 base64 截图）。
  - `photos/`：只复制仍被当前提交、已归档轮次或保存记录引用的截图；孤儿文件不会进入导出。
  - `/api/export.zip` 打包上述目录；导出成功后清空提交、保存、批注、照片与投屏缓存。
  - 校验先于落盘：被拒绝的 submit/save 不会在 `photos/` 写文件；同轮覆盖不带 shot 时会删除旧截图。

## 安全

- 静态资源从 `go:embed` 读取，不拼接磁盘路径；任何包含 `..` 的路径直接 404。
- JSON 请求体上限 32 MiB；投屏单帧 300 B–8 MiB；提交/保存/投屏图片只接受 `data:image/jpeg|png|webp;base64`（投屏帧要求 JPEG 头），并限制解码后大小 8 MiB。
- 导出目录名做路径分隔符/控制字符清洗，目标必须位于用户选择的目录内。
- 运行期无外联请求、无动态命令执行；唯一的外部进程调用是启动系统默认浏览器。
- HTTPS 自签证书使用 `crypto/x509` 生成，10 年有效期，SAN 含 `localhost`、`127.0.0.1`、`::1` 和本机局域网地址；私钥权限 `0600`。

## 与原 Python 实现的对照依据

以下三点来自 `/tmp/exe_extract/server`（Python 3.12 marshal 字节码，反汇编只读，不运行原 exe）的对照结果：

1. **下课导出目录**：`_default_save_dir` 的候选顺序为 `~/Desktop`、`~/OneDrive/Desktop`、`~/OneDrive/桌面`、`~/桌面`，之后才用 Windows Shell 的桌面已知文件夹兜底。Go 实现在保留这些候选的同时，按 T3 要求补充了 `$OneDrive/Desktop`、`$OneDrive/桌面`（以及 `$OneDriveConsumer`、`$OneDriveCommercial`），并统一在全部缺失时回退到 `data/exports/`。
2. **重复提交**：`/api/submit` 的反汇编直接执行 `STATE['submissions'][f'{task}#{group}'] = item`，没有“已存在就返回/追加”的分支。因此同一任务、同一组再次提交是**覆盖**，版本号递增，返回 `{ok,version}`。Go 的 `Manager.Submit` 与 `/api/submit` 已按此语义实现；同轮截图使用确定文件名，覆盖时不会留下旧快照。
3. **组号解析**：原字节码在 `/api/pick`、`/api/save`、`/api/submit` 中都只做 `str(payload.get('group','')).strip()`，**没有** `int()`；其中 `/api/submit` 和 `/api/save` 把空串回退为 `"未编号"`，`/api/pick` 对空串返回 `no group` 400。严格按原实现，`"01"` 与 `"1"` 会成为不同的键；T3 的验收要求“数字字符串归一化、非数字 400”，Go 实现据此增加了 `NormalizeGroup`（`"01"` → `"1"`，1–15，非 ASCII 数字/越界拒绝），同时 `NormalizeSubmitGroup` 对空串和 `"未编号"` 保持幂等，恢复原实现允许空组号 submit/save 的行为；`/api/pick` 仍拒绝空组号。前端本来就只发送 1–15，因此正常课堂行为不受影响。组号归一化是按 T3 要求做的、有意保留的加固。

Go 的测试覆盖了这三个点：`TestDefaultSaveDirDesktopLayouts`、`TestFinishUsesChineseDesktop`、`TestDesktopCandidatesOrder`、`TestStudentFlowAndOverwrite`、`TestSubmitRulesAndOverwrite`、`TestGroupNormalization`、`TestGroupNormalizationAPI`、`TestEmptyGroupSubmitAndSave`、`TestRejectedRequestsDoNotWritePhotos`、`TestOverwriteWithoutShotRemovesOldPhotoAndExportHasNoOrphans`。

## 构建与测试

- `go test ./...`：状态机、SQLite、HTTP/MIME/Range、路径穿越、上传限制、WS、导出/ZIP、HTTPS 投屏接口、1 教师 + 15 学生 + 投屏帧端到端。
- `go vet ./...`、`go test -race ./...` 均通过。
- `make build` / `scripts/build.sh` 产出 darwin-arm64、darwin-amd64、windows-amd64 三个可执行文件。
