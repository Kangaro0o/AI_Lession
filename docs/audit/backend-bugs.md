# 《光源》互动课堂后端缺陷审计

- 审计对象：`cmd/classroom`、`internal/server`、`internal/state`、`internal/store`、`internal/cast`、`internal/media`、`internal/qr`、`web/embed.go`
- 审计方式：白盒阅读 + 运行验证（`curl`、`httptest` 已有用例、独立 Node 脚本并发）
- 构建：`go build -o /tmp/audit-a1/classroom ./cmd/classroom`；`GOOS=windows GOARCH=amd64`、`GOOS=linux GOARCH=amd64`、`GOOS=darwin GOARCH=amd64` 交叉编译均成功
- 环境：Go 1.27.2 darwin/arm64（`go.mod` 声明 `go 1.26.0`）
- 运行隔离：服务统一以 `-data /tmp/... -photos /tmp/... -no-open -no-https -no-single-check -no-auto-exit` 启动（自动退出相关用例除外），结束后已清理临时目录，未在仓库 `data/`、`photos/` 写入任何内容。下文命令中的 `:18100` 等写法均指 `http://127.0.0.1:18100`。
- 未修改任何源码、测试、配置或前端文件；工作树中既有的 `web/assets/task3.html`、`web/assets/teacher.js` 改动与新增图片均非本次审计产物

## 结论

共 19 条：P1 3 条、P2 10 条、P3 6 条；确认 17 条、疑似 2 条（B-12、B-17），没有 P0。最需要先处理的是重启导致归档轮次丢失（B-01）、持久化失败无感知（B-02）和下课期间提交被吞（B-03）。正常课堂主流程的静态资源、Range、上传限制、组号归一化和单请求状态转换未发现新问题。

## 测试结果

```text
$ go vet ./...
（无输出，退出码 0）

$ go test ./...
ok  	internal/server
ok  	internal/state
ok  	internal/store
（cmd/classroom、internal/cast、internal/media、internal/qr、web 无测试文件）

$ go test -race -count=1 ./...
?   	.../cmd/classroom	[no test files]
?   	.../internal/cast	[no test files]
?   	.../internal/media	[no test files]
?   	.../internal/qr	[no test files]
ok  	.../internal/server	3.815s
ok  	.../internal/state	2.689s
ok  	.../internal/store	1.949s
?   	.../web	[no test files]
```

`go test -race` 未报告数据竞争。注意：`cmd/classroom`、`cast`、`media`、`qr` 没有测试，race 检测没有覆盖这些包，也不能证明其并发正确性。

## 严重度定义

本报告按「影响 × 触发概率」定级：

- **P0**：正常课堂主流程必现的阻断，或高概率数据丢失。本次未发现。
- **P1**：现实操作或常见故障下会丢失数据、导出失真，或课堂无法继续。
- **P2**：边缘时序、异常客户端、特定环境或资源耗尽条件下出错。
- **P3**：小瑕疵，影响局部或需要额外条件。

## 缺陷清单

### B-01 重启后归档轮次丢失，当前轮次被重新编号

- **严重度**：P1
- **位置**：`internal/state/manager.go:101-102`；`cmd/classroom/main.go:90`；导出合并逻辑 `internal/server/export.go:95-101`
- **状态**：确认
- **触发条件**：课堂中至少发生过一次「继续」把提交归档到 `Rounds`（`Pause(false)`），随后关闭并重新启动程序。
- **实际现象**：`ResetEphemeral` 在启动时把 `Rounds` 清空、把 `Round` 重置为 `1`，但保留当前 `Submissions`。重启后 `/api/state` 显示 `round:1`、`rounds:{}`，重启前已归档的第 1 轮（含截图路径）消失；当前第 2 轮的提交被标成第 1 轮。课后导出只包含当前提交，归档轮次不再出现，孤儿截图随后被 `clearDir` 删除。
- **影响**：教师中途重启程序（误关窗口、系统重启、崩溃后重开）会永久丢失此前轮次的学生答案与截图，导出记录轮次错位。
- **证据**：实际运行

```text
# 启动 -> start -> 提交 g1（第 1 轮，带截图）-> pause false（归档）-> 提交 g2（第 2 轮）
$ curl -s /api/state | jq -c '{round,rounds:(.rounds|keys),subs:(.submissions|keys)}'
{"round":2,"rounds":["1"],"subs":["task1#2"]}
# 终止进程并重启同一 data 目录
$ curl -s /api/state | jq -c '{round,rounds,subs:.submissions}'
{"round":1,"rounds":{},"subs":{"task1#2":{"group":"2","task":"task1","answer":{"yes":["B"]},"layout":[],"time":"round2"}}}
# 随后 /api/finish 导出
—— 第 1 轮 ——
第 2 组   任务一   round2   B
```

导出目录里只有 `r2-task1-g2-submit.jpg`，`r1-task1-g1-submit.jpg` 不在导出中，并在清空照片目录时被删除。

### B-02 持久化失败被静默忽略，接口仍返回成功

- **严重度**：P1
- **位置**：`internal/state/manager.go:79-89`（`commitLocked`）、`internal/state/manager.go:107-109`（`ResetEphemeral`）、`internal/state/manager.go:434-441`（`SaveNow`）；`internal/store/store.go:59-73`（SQLite 未设置 busy timeout，错误只向上返回一级）
- **状态**：确认
- **触发条件**：SQLite 写入失败。常见来源：磁盘满、数据目录只读/配额、杀毒软件或 OneDrive 锁住数据库、两个实例同时写库。
- **实际现象**：`persist.Save` 的错误被 `_ =` 丢弃，版本号照常递增，HTTP 接口返回 `ok:true`，服务端日志没有任何提示。内存中的课堂状态与数据库不一致，重启后回到旧数据。
- **影响**：老师会看到「已选组」「已提交」「已保存」等成功反馈，但整节课的提交、批注、设置都没有落库；重启后全部丢失，且事前无任何告警。
- **证据**：用 SQLite 触发器模拟写失败（未改源码）

```text
$ sqlite3 /tmp/.../classroom.db "CREATE TRIGGER fail_ins BEFORE INSERT ON classes BEGIN SELECT RAISE(ABORT,'injected'); END; CREATE TRIGGER fail_upd BEFORE UPDATE ON classes BEGIN SELECT RAISE(ABORT,'injected'); END;"
$ curl -s -X POST http://127.0.0.1:18100/api/pick -d '{"group":"3","dev":"pad-X"}'
{"group":"3","ok":true,"version":1}
$ sqlite3 /tmp/.../classroom.db "select state_json from classes;"
{"version":0,...,"picked":{},...}          # 数据库仍是旧状态（节选）
# 重启同一 data 目录
GET /api/state -> {"version":0,"picked":{}}
# 服务端日志没有 persist 错误
```

### B-03 下课导出期间学生仍可提交，提交被确认后又被清空

- **严重度**：P1
- **位置**：`internal/server/export.go:41`（取状态快照）、`:61`（写导出）、`:71-77`（清空照片、`FinishReset`）；`internal/server/api.go:591`（`/api/submit` 只检查 `Started`）
- **状态**：确认
- **触发条件**：`/api/finish` 正在导出（复制照片可能持续数百毫秒到数秒，目标在 OneDrive/网络盘时更久），此时学生或脚本调用 `/api/submit` 或 `/api/save`。
- **实际现象**：`Started` 直到 `FinishReset` 才变为 `false`，并发提交通过全部校验、写入照片并返回 `{ok:true}`；但导出使用的是更早的快照，既不包含这次提交，随后 `FinishReset` 又把它从内存清掉，`clearDir` 删除它的照片。客户端收到成功，数据实际不存在。
- **影响**：下课前最后一批提交可能被静默吞掉；学生已看到「已上传大屏」，导出和 ZIP 里却没有。
- **证据**：30 份带 8 MB 截图的预提交后，与 `/api/finish` 并发每 20 ms 发一次 `group:""` 的提交

```text
pre submissions: 30
finish: {"count":30,"dir":"/tmp/audit-a1/export/光源-S-C-T-20261214-0045","ok":true,"photos":30}
late acked ids: 0..6 (7)                    # 7 次提交返回 ok:true
grep late- /tmp/.../export/*/提交记录.txt     # 无输出
```

导出目录中没有 `未编号` 记录，也没有对应截图。

### B-04 并发/重复下课不是幂等操作，产生多份导出和半成品目录

- **严重度**：P2
- **位置**：`internal/server/export.go:20-83`（整个 `handleFinish` 无互斥）、`:60`（`uniqueDir` 先检查后创建，非原子）
- **状态**：确认
- **触发条件**：老师双击「保存并下课」按钮（前端 `web/assets/teacher.js:883` 附近的下课按钮没有在请求期间禁用），或同时打开两个教师页分别点下课。
- **实际现象**：多个请求各自取快照、选目录、复制照片、清空照片目录。实测 5 个并发请求：2 个成功并各导出 15 张照片，3 个失败（`open .../r1-task1-g5-submit.jpg: no such file or directory`），留下 5 个导出目录，其中 3 个只有部分照片且没有 `提交记录.txt/json`；`classId` 增加了 2。成功导出的内容本身是完整的，但界面可能显示后到的「导出失败」，桌面留下多个半成品目录。若后到的请求在第一个 `FinishReset` 之后才取快照，还会得到一个 `ok:true` 的空导出，并可能成为 `lastExportDir`。
- **影响**：重复下课会产生空/半成品导出目录、误导性的失败提示和多余的课次递增；`classId` 与 `lastExportDir` 取决于完成顺序。
- **证据**：5 个并发 `/api/finish`（15 组、每组 200 KB 截图）

```text
响应：
{"count":15,"dir":"/tmp/audit-a1b/out/光源-S-C-T-20261214-0059","ok":true,"photos":15}
{"count":15,"dir":"/tmp/audit-a1b/out/光源-S-C-T-20261214-0059-2","ok":true,"photos":15}
{"error":"open /tmp/audit-a1b/photos/r1-task1-g5-submit.jpg: no such file or directory","ok":false}
{"error":"open /tmp/audit-a1b/photos/r1-task1-g13-submit.jpg: no such file or directory","ok":false}
{"error":"open /tmp/audit-a1b/photos/r1-task1-g13-submit.jpg: no such file or directory","ok":false}
导出目录：2 个 15 张 + 完整记录；3 个 10/4/4 张，无记录
classId: 3
```

### B-05 截图覆盖写失败会先删掉旧截图，旧答案截图永久丢失

- **严重度**：P2
- **位置**：`internal/media/media.go:72-82`
- **状态**：确认
- **触发条件**：同一轮同一任务同一组重复提交，新截图写盘失败（磁盘满、配额、权限、杀毒锁文件）。`SaveDataURLNamed` 先删除同基名的旧文件，再写新文件，写失败时旧文件已经不在。
- **实际现象**：接口返回 `400 bad shot`，旧提交仍在内存中，`/api/shot` 暂时还能从内存里的 `Shot` 返回 200；重启后 `Shot` 不再持久化（数据库只存路径），`/api/shot` 返回 404，导出 `photos` 为 0。
- **影响**：一次失败的覆盖提交会破坏此前成功保存的截图，且错误只体现在提交响应里，学生/老师很难意识到旧图已丢。
- **证据**：用一个同名目录让新文件写入失败

```text
# 先提交 jpg，确认 /api/shot -> 200
$ mkdir /tmp/.../photos/r1-task1-g1-submit.png
$ curl -X POST /api/submit ... "shot":"data:image/png;base64,..."
{"error":"bad shot","ok":false}
$ ls /tmp/.../photos            # r1-task1-g1-submit.jpg 已被删除
$ curl -o /dev/null -w '%{http_code}' /api/shot?t=task1&g=1
200                              # 内存 Shot 兜底
# 重启后
$ curl ... /api/shot?t=task1&g=1
404
$ curl -X POST /api/finish ... -> {"count":1,"dir":"...","ok":true,"photos":0}
```

### B-06 `/api/pick` 省略 `dev` 可以清空原平板的归属，并让任意平板接管已选组

- **严重度**：P2
- **位置**：`internal/state/manager.go:186-191`；`internal/server/api.go:337-343`
- **状态**：确认
- **触发条件**：调用 `POST /api/pick` 时 `dev` 缺失或为空串，且目标组已被另一台平板占用。
- **实际现象**：冲突判断要求 `cur.Dev != "" && dev != "" && cur.Dev != dev`，任一方为空就跳过 `taken` 并覆盖记录。一次不带 `dev` 的请求把组 1 的 `dev` 清空，随后另一台平板带自己的 `dev` 再选同组也成功。
- **影响**：绕过了「同组第二台平板被拒」的约束，可抢占组号或让原平板失去归属；正常前端始终发送 `dev`（`web/assets/student.js:132`），但旧页面、脚本或 localStorage 异常时会触发。
- **证据**：

```text
POST /api/pick {"group":"1","dev":"pad-A"} -> {"ok":true}
POST /api/pick {"group":"1"}               -> {"ok":true}   # picked.dev 变为 ""
POST /api/pick {"group":"1","dev":"pad-B"} -> {"ok":true}   # 正常应返回 taken
```

### B-07 每组每任务只保留最近 12 次「保存一次」，更早的静默丢弃

- **严重度**：P2
- **位置**：`internal/state/manager.go:303-309`
- **状态**：确认
- **触发条件**：同一任务、同一组第 13 次及以后调用 `/api/save`。
- **实际现象**：`len(list) > 12` 时直接截断为最后 12 条，不返回错误，也不删除被丢弃记录的截图（成为孤儿，导出时过滤掉）。学生界面用返回的 `count` 显示「已保存第 12 次」，此后再点仍显示 12，旧快照悄悄消失。
- **影响**：教师端「查看保存的作业」和课后导出会缺少前几次保存；文档 `docs/FEATURES.md` 未说明该上限。若 12 次是有意的产品限制，应写入文档，并在达到上限时向学生提示，而不是继续显示「已保存第 12 次」。
- **证据**：连续 13 次保存，`/api/saves` 只剩 `T2` 到 `T13`，没有 `T1`，每次响应都是 `ok:true`。

```text
$ curl -s '/api/saves?t=task3&g=2'
{"items":[{"has":false,"i":0,"time":"T2"},{"has":false,"i":1,"time":"T3"},...,{"has":false,"i":11,"time":"T13"}],"ok":true}
```

### B-08 `/api/start` 不清除 `finished`，下课后无法开始新一课

- **严重度**：P2
- **位置**：`internal/state/manager.go:113-128`
- **状态**：确认
- **触发条件**：使用 `-no-auto-exit` 运行，调用过 `/api/finish` 后再调用 `/api/start {started:true}`。
- **实际现象**：`Start` 只处理 `Started`、`Submissions` 等字段，不重置 `Finished`。接口返回 `ok:true`，状态变成 `finished:true` 且 `started:true`；学生端 `handleState` 先判断 `st.finished`（`web/assets/student.js:567`）并永久进入结束页，服务端却继续接受提交。
- **影响**：带 `-no-auto-exit`（flag 说明为「下课后继续运行」）时，教师无法在同一进程内开始下一节课，只能重启程序。
- **证据**：

```text
finish 后：$ curl -s /api/state | jq -c '{finished,started,classId}'
{"finished":true,"started":false,"classId":2}
POST /api/start {"started":true} -> {"ok":true,"started":true,"version":40}
$ curl -s /api/state | jq -c '{finished,started,classId}'
{"finished":true,"started":true,"classId":2}
POST /api/submit -> {"ok":true,"version":41}
```

### B-09 `/api/castAsk` 忽略 `after`，手机端「停止投屏」会被自动重启

- **严重度**：P2
- **位置**：`internal/server/api.go:180-200`（GET 直接返回当前状态，不读取 `after`）；`internal/cast/cast.go:101-121`；调用方 `web/cast.html:300-311`
- **状态**：确认（后端行为）；影响路径依据 `cast.html` 代码确认
- **触发条件**：教师在大屏点「实时投屏」（`POST /api/castAsk {action:"start"}`）后，手机在投屏页按「停止投屏」。
- **实际现象**：`cast.html` 每 500 ms 带 `after=askN` 轮询，但后端始终返回 `action:"start"`。手机 `stop()` 只关闭本地摄像头，下一次轮询看到 `action === "start" && !stream` 立即重新 `start()`，停止按钮失效，直到教师关闭投屏层（后端才收到 `action:"stop"`）。
- **影响**：学生无法主动停止摄像头；在教师未关闭投屏层期间，手机会反复重新打开摄像头。
- **证据**：

```text
POST /api/castAsk {"action":"start"} -> {"ok":true,"action":"start","n":1}
GET /api/castAsk?after=0       -> {"action":"start","n":1,...}
GET /api/castAsk?after=999999  -> {"action":"start","n":1,...}   # 完全相同
```

### B-10 自动退出会截断 `/api/export.zip` 下载，留下不完整 ZIP

- **严重度**：P2
- **位置**：`cmd/classroom/main.go:120-134`（下课后 9 s 关闭，最多再等 3 s）；`internal/server/export.go:163-235`（边压缩边写响应，无长度/超时保护）
- **状态**：确认
- **触发条件**：默认自动退出模式下，下课导出完成后 9 s 内开始下载 `/api/export.zip`，且导出体积较大/网络较慢；下载持续超过约 12 s。
- **实际现象**：`http.Server.Shutdown` 到期后进程退出，活动连接被断开。实测 5 张 8 MB 照片的导出（约 40 MB）以 200 KB/s 下载，只收到 3,884,636 字节，`curl` 退出码 18（transfer closed with outstanding read data），ZIP 不完整。
- **影响**：通过 API 下载的导出包静默截断，无法打开；桌面上的导出目录仍完整，但依赖 ZIP 的使用方（脚本、外部工具）会拿到坏文件。当前前端没有调用该端点，影响取决于调用方。
- **证据**：

```text
finish -> ok, 5 张 8 MB 照片
curl --limit-rate 200k -o partial.zip http://.../api/export.zip
curl exit done code=200 size=3884636
curl-exit=18
partial.zip: 3,884,636 字节；原始导出来源 40,001,280 字节
进程在约 12 s 后退出
```

### B-11 已落盘的截图 base64 仍长期留在内存，课堂规模下可占用数百 MB

- **严重度**：P2
- **位置**：`internal/server/api.go:572-574`（`/api/save` 传 `Shot`）、`:633-636`（`/api/submit` 传 `Shot`）；`internal/state/manager.go:262-263`、`:303-309`（存入 `Submissions`/`Saves`）
- **状态**：确认（代码 + RSS 实测）
- **触发条件**：学生提交截图或连续「保存一次」，图片接近允许上限（8 MB 原始字节，base64 约 10.7 MB）。
- **实际现象**：`DecodeDataURL` 已把图片写入 `photos/`，但完整的 `data:` 字符串还保存在 `Submission.Shot`/`Save.Shot`。数据库保存时会剥离，可是进程内存不会释放，直到同键覆盖、`FinishReset` 或重启。当前最多 4 个任务 × 15 组 = 60 份提交，加上保存记录（每组最多 12 份），理论上限约 2.5 GB；实测 5 份 8 MB 提交使 RSS 从 15,392 KB 升到 130,944 KB。`answer`、`layout`、`dev` 等客户端字符串同样只受 32 MiB 请求体限制并长期保留，效果会叠加。
- **影响**：低内存教室电脑可能被拖慢或 OOM；无鉴权客户端可直接用大图占满内存，形成拒绝服务。正常前端截图通常远小于 8 MB，但 API 允许上限。
- **证据**：

```text
rss before: 15392 KB
submitted 5 x 8MB raw
rss after 5 submits: 130944 KB
photos 目录: 38M
```

### B-12 【疑似】Windows 上 `LANIPs` 可能选中虚拟网卡地址，学生 URL/二维码不可达

- **严重度**：P2
- **位置**：`internal/server/net.go:94-100`；使用方 `cmd/classroom/main.go:51-52`
- **状态**：疑似（macOS 上行为正常，未在 Windows 实机验证）
- **触发条件**：Windows 教室电脑装有 Hyper-V、WSL、VirtualBox、VPN 等虚拟网卡，并启用了私有网段地址（如 172.x）。
- **实际现象**：排序规则只对「接口名以 `en` 开头且为私有地址」给最优分 0；Windows 网卡名不满足该前缀，所有私有地址同分 1，最终取枚举顺序中的第一个。若虚拟网卡排在 Wi-Fi/有线之前，`ips[0]` 就是不可达地址；启动横幅、学生 URL 和二维码都基于 `ips[0]`，会指向错误地址。
- **影响**：学生连不上服务，课堂投屏/答题入口失效；需要手工改用另一个 IP。
- **证据与验证方法**：`net.go:94-100` 的分支使 Windows 网卡无法获得 `score=0`，只按枚举顺序排序。在启用 Hyper-V/WSL/VPN 的 Windows 10/11 上运行二进制，对比启动横幅中的 IP 与 `ipconfig` 的 Wi-Fi/有线地址；或在该环境跑一次 `/api/info`，检查 `ip` 字段。

### B-13 跨源暴露：任意网页可读取课堂状态并触发下课/踢人/选组

- **严重度**：P2
- **位置**：`internal/server/ws.go:64-66`（`InsecureSkipVerify: true`，不校验 Origin）；`internal/server/server.go:272-276`（JSON 响应统一 `Access-Control-Allow-Origin: *`）；`internal/server/api.go:298-313`（`readJSON` 不检查 `Content-Type`，`text/plain` 也解析）
- **状态**：确认（行为）；属于既有「局域网无鉴权」设计上的额外暴露面
- **触发条件**：教室电脑或学生设备上的浏览器打开任意第三方网页，该网页向 `http://<教室 IP>:8100` 发请求。
- **实际现象**：`GET /api/state` 带 `ACAO: *`，网页可直接读取学生答案/布局；`POST /api/finish` 用 `Content-Type: text/plain` 即可绕过预检，实测返回 `ok:true` 并执行导出、清空课堂；`/ws` 接受任意 Origin，网页可读全量状态。`/api/finish` 的 `dir` 还允许把导出目录写到任意可写路径（仅受目录名清洗限制）。
- **影响**：一次误访问恶意页面即可泄露课堂数据、结束课堂、清空提交，或写入垃圾导出目录。即使产品决定不引入登录，跨源读写也应默认拒绝。
- **证据**：

```text
$ curl -s -D - -o /dev/null http://127.0.0.1:18106/api/state
HTTP/1.1 200 OK
Access-Control-Allow-Origin: *

$ curl -s -X POST -H 'Content-Type: text/plain' -d '{"school":"csrf",...}' http://127.0.0.1:18106/api/finish
{"count":0,"dir":".../光源-csrf-x-y-...","ok":true,"photos":0}
```

### B-14 `/api/saveShot` 的 `i` 解析失败时静默落到第 0 张

- **严重度**：P3
- **位置**：`internal/server/api.go:694`
- **状态**：确认
- **触发条件**：`GET /api/saveShot?t=&g=&i=abc`（或 `i=1.9` 等非整数）。
- **实际现象**：`strconv.Atoi` 的错误被忽略，`idx` 保持 0，返回第一张保存图并带 200，而不是 400/404。只有 `i=-1` 这类可解析的越界值才会 404。
- **影响**：错误链接显示错误图片，排查困难；无数据破坏。
- **证据**：同一组只有一张保存图时，`i=0`、`i=abc`、`i=1.9` 三种请求的响应 body MD5 完全相同（`4ef138d258f1741a0d27a34187104202`）。

### B-15 `/qr.svg` 的 `t` 无长度限制、二维码缓存无上限

- **严重度**：P3
- **位置**：`internal/server/server.go:205-232`；`internal/qr/qr.go:21-36`
- **状态**：确认
- **触发条件**：任意客户端请求 `/qr.svg?t=<超长文本>`，或不断更换 `t`。
- **实际现象**：超长文本在 `qr.Encode` 阶段失败，接口返回 500 `qr unavailable`（输入问题，不是服务端故障）；不同 `t` 的 SVG 永久保存在 `Cache.text` 中，没有淘汰。当前教师页只用本机 URL，正常使用不会触发。
- **影响**：可被局域网客户端用来消耗内存；错误状态码语义偏差。
- **证据**：`GET /qr.svg?t=<3000 个 a>` 返回 500；`GET /qr.svg` 返回 200。缓存代码无删除分支。

### B-16 局域网 IP 变化后复用旧证书，SAN 不再匹配

- **严重度**：P3
- **位置**：`internal/server/net.go:127-129`
- **状态**：确认（代码路径；未做 IP 变更实测）
- **触发条件**：首次运行生成 `cast-cert.pem`/`cast-key.pem` 后，DHCP 或换网络使本机 IP 变化，再次启动。
- **实际现象**：`EnsureCert` 只要证书/私钥能加载就直接返回，不检查 SAN 是否覆盖当前 `ips`。证书仍是旧 IP，手机访问新地址会得到证书名不匹配警告（自签场景本来也需要手动继续，但已信任/导入证书的机器会失效）。
- **影响**：投屏 HTTPS 的证书提示更频繁；若学校曾导入证书，IP 变化后直接失败。
- **证据与验证方法**：`net.go:127-129` 在证书可加载时直接返回，不比较 `ips`。生成证书后用 `openssl x509 -in data/cast-cert.pem -text -noout` 记录 SAN；换一个 IP 启动同一 data 目录，再比对 SAN 未变化。

### B-17 【疑似】单实例检测与端口绑定之间存在竞态

- **严重度**：P3
- **位置**：`cmd/classroom/main.go:56-76`（`FindRunning`）、`:92-99`（`ListenHTTP`）；探测实现 `internal/server/net.go:40-64`
- **状态**：疑似（代码路径确定，未在干净环境双进程实测；测试机 8100 已有其他实例，干扰复现）
- **触发条件**：短时间内启动两次（例如连续双击图标），两个进程都完成 `/api/state` 探测、都未发现实例，然后分别绑定 8100、8101。
- **实际现象**：两个进程同时运行、共享同一个 `classroom.db`，各自启动时都会执行 `ResetEphemeral` 并写库；后启动者会清空先启动者的选组、轮次、批注等控制状态，教师和学生可能连到不同端口。
- **影响**：单实例保护失效，课堂状态互相覆盖。
- **证据与验证方法**：`main.go:56-76` 只做探测，`main.go:96-99` 才绑定，两者之间没有锁或预留。在没有其他实例占用 8100-8110 的机器上，同时启动两个二进制（`&` 两次），等待 2 s 后检查 `ps` 与 8100/8101 的监听及两边的 `/api/state`；或给探测与绑定之间人为加延迟复现。

### B-18 导出 `提交记录.txt` 未转义换行，学生可用 `time`/`answer` 注入伪造行

- **严重度**：P3
- **位置**：`internal/server/export.go:133-145`
- **状态**：确认
- **触发条件**：学生提交时在 `time` 或 `answer.yes` 的字符串里放换行和伪造字段。
- **实际现象**：文本报告用格式化字符串直接拼接 `it.Time` 和 `yes`，换行会原样写入文件，产生额外的「第 X 组」行。`提交记录.json` 不受影响。
- **影响**：教师看到的文本报告可被学生伪造/污染；不影响导出 JSON 和实际截图。
- **证据**：

```text
提交 time = "10:00\n第 98 组   任务一   09:98   伪造"
answer.yes = ["太阳\n第 99 组   任务一   09:99   伪造"]
导出的 提交记录.txt：
第 1 组   任务一   10:00
第 98 组   任务一   09:98   伪造   太阳
第 99 组   任务一   09:99   伪造
```

### B-19 投屏照片列表只在内存，重启后文件残留但接口不可见，清空也删不掉

- **严重度**：P3
- **位置**：`internal/cast/cast.go:227-244`（只把文件名加入内存 `s.files`）、`:283-293`（`Clear` 只删内存中列出的文件）
- **状态**：确认
- **触发条件**：上传过投屏照片后重启进程，再访问 `/cast/latest` 或调用 `/api/cast/clear`；或多次上课后未重启地清理。
- **实际现象**：文件仍在 `data/cast/`，但 `s.files` 为空，`/cast/latest` 返回 404，`/api/cast/clear` 和下课时的 `cst.Clear()` 都不会删除这些旧文件。
- **影响**：投屏照片跨重启不可用；旧文件长期累积占用磁盘（每次运行最多 40 张，单张最大 8 MB）。
- **证据**：

```text
上传 -> /cast/latest 200，data/cast/c1797181058370.jpg
重启同一 data 目录 -> /cast/latest 404，文件仍在
POST /api/cast/clear -> {"ok":true}，文件仍在
```

## 覆盖清单

| 区域 | 检查内容 | 结果 |
| --- | --- | --- |
| `cmd/classroom` | 启动顺序、单实例、端口探测、证书、HTTPS、自动退出 | B-10、B-17 |
| `internal/server` 静态与路由 | `..`、`%2e%2e`、MIME、缓存头、Range、APK、QR、CORS | B-15、B-13；路径穿越和 mp4 Range 未发现问题 |
| `internal/server` HTTP API | 参数校验、组号、图片、响应字段、方法限制 | B-03、B-09、B-11、B-14、B-18 |
| `internal/server` 导出 | 目录选择、照片引用、ZIP、下课清空 | B-03、B-04、B-18 |
| `internal/state` | start/pause/view/pick/kick/submit/annot/finish、锁与克隆 | B-01、B-06、B-07、B-08 |
| `internal/store` | schema、Save/Load、事务、错误传播 | B-02 |
| `internal/cast` | 帧缓冲、MJPEG、Ask、照片文件 | B-09、B-19 |
| `internal/media` | data URL 解码、命名、覆盖写 | B-05 |
| `internal/qr` | 编码、缓存 | B-15 |
| `web/embed.go` | 嵌入范围与静态读取 | 未发现问题 |

已逐项检查且未发现问题的点：静态文件路径穿越（`TestPathTraversalRejected` 覆盖三种编码）、`night.mp4` 的 Range/206、32 MiB JSON 与 8 MiB 图片上限、非法图片返回 400/413、`/api/state` 剥离 `shot`/`shotPath`、组号归一化与 1–15 边界、HTTPS 仅暴露投屏路由、嵌入文件不拼接磁盘路径、二维码 SVG 无文本注入、导出目录名清洗与子目录 `within` 校验（所选父目录本身不限制，见 B-13）、单请求下轮次归档的锁内一致性。

## 按区域统计

按主要根因文件统计（跨文件问题归到主因文件）：

| 区域 | 缺陷编号 | 数量 |
| --- | --- | --- |
| 状态机 `internal/state` | B-01、B-06、B-07、B-08 | 4 |
| 持久化 `internal/store` | B-02 | 1 |
| HTTP/API `internal/server/api.go` | B-09、B-11、B-14 | 3 |
| 导出 `internal/server/export.go` | B-03、B-04、B-18 | 3 |
| 网络/单实例/证书 `internal/server/net.go` | B-12、B-16、B-17 | 3 |
| 静态/二维码/WS `internal/server/server.go`、`ws.go`、`internal/qr` | B-13、B-15 | 2 |
| 媒体写盘 `internal/media` | B-05 | 1 |
| 投屏存储 `internal/cast` | B-19 | 1 |
| 启动/退出 `cmd/classroom` | B-10 | 1 |
| `web/embed.go` | 无 | 0 |

严重度分布：P0 0 条，P1 3 条，P2 10 条，P3 6 条；其中确认 17 条，疑似 2 条（B-12、B-17）。

## 最严重的 5 条

1. **B-01** 重启后归档轮次丢失、当前轮次重新编号：课堂中途重启会永久丢失前面轮次的答案和截图，导出记录错位。
2. **B-02** 持久化错误被静默吞掉：磁盘/数据库异常时接口仍报成功，整节课数据在重启后消失且无日志。
3. **B-03** 下课导出期间的提交被确认后又清空：学生看到上传成功，导出中没有记录和截图。
4. **B-07** 每组只保留最近 12 次保存：第 13 次起旧快照静默消失，教师端和导出缺少内容。
5. **B-11** 截图 base64 长期驻留内存：课堂满负荷或异常客户端可让进程占用数百 MB 至 GB 级内存，存在拖慢/OOM 风险。
