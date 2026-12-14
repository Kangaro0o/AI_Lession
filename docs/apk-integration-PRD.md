# PRD：两个配套 APK 整合进项目

日期：2026-12-15 ｜ 角色：产品（张小龙） ｜ 状态：定稿

## 背景与目标

用户指示：「把这俩 APK 整合到当前项目，是配套的」。两个 APK 均为《光源》互动课堂的配套安卓端，v1.0、minSdk 21、targetSdk 33、自签名 CN=Tokeny：

| APK | 包名 | 作用 |
|---|---|---|
| `apk/课堂投屏手机.apk`（sha256 `ede4d06a…`） | com.tokeny.classcast | 扫教室电脑二维码，把手机摄像头帧 POST 到 `/api/castFrame` 投屏 |
| `apk/扫一扫.apk`（sha256 `97455b2a…`） | com.tokeny.scanqrcode | 扫老师二维码后在内置 WebView 打开学生页；支持手动输入地址、用浏览器打开 |

现状：投屏 App 已完整接入（`web/assets/cast-app.apk` 内嵌、`/cast.apk` 路由、教师页投屏层与 cast.html 入口、`/api/info` 与 `/api/castInfo` 的 `apk` 字段、HTTPS 放行、测试）；「扫一扫」只存在于 `apk/` 目录，项目内无任何接入。

**目标**：把「扫一扫」按投屏 App 同等标准接入——资源内嵌、可下载、页面可见、接口/文档一致、测试覆盖；同时把两个 APK 的存放关系固化为明确规则。**不改 APK 本身，不重新打包。**

成功标准：
1. 单二进制内嵌两个 APK，局域网内均可直接下载安装（无需联网）。
2. 教师大屏上能看到两个 App 的下载入口，文案与 App 实名一致。
3. API、路由、HTTPS 策略、文档、测试五处一致，全部有自动化测试覆盖。

## 范围

### F 功能清单

**F-1（P0）内嵌扫一扫 APK 资源**
- 新增 `web/assets/scan-app.apk`，与 `apk/扫一扫.apk` **逐字节相同**（sha256 必须等于 `97455b2a2267aa0777d06011804801492b8c410523f173a410e31c2b00749540`）。
- 资源经 go:embed 随 `web/` 一起进二进制（沿用现有 embed 机制，不新增构建步骤）。

**F-2（P0）下载路由 `/scan.apk`**
- 服务端新增 `GET /scan.apk`，沿用 `/cast.apk` 的实现方式：
  - MIME `application/vnd.android.package-archive`；
  - `Content-Disposition: attachment; filename="scan.apk"`；
  - 响应体来自内嵌 `assets/scan-app.apk`。
- 现有 `/cast.apk` 路由、字段名 `apk`、文件名 `classcast.apk` **一律不动**（兼容已装 App 的协议）。

**F-3（P0）HTTPS 放行 `/scan.apk`**
- `net.go` HTTPSHandler 白名单加入 `/scan.apk`，策略与 `/cast.apk` 相同（自签证书场景手机也能下载）。

**F-4（P1）教师页二维码放大层加入口**
- `teacher.html` 二维码放大层（`#qrLayer`）在地址文字下方新增一行：
  - 文案：`学生打不开？装「扫一扫」App 扫这个码：<a href="/scan.apk">下载 APK</a>`
  - 链接 href 固定 `/scan.apk`（相对路径，与 `castApkLink` 同风格）。
- 理由：该层的二维码编码学生页地址，「扫一扫」正是扫这个码进学生页的工具，场景直接对应。

**F-5（P1）学生页页脚入口**
- `student.html` 页脚新增一行小字链接：`扫码进不来？下载「扫一扫」App`，指向 `/scan.apk`。
- 理由：学生先用浏览器打开学生页，从这里最方便补装 App；文案用 App 实名「扫一扫」。

**F-6（P1）`/api/info` 返回字段**
- `GET /api/info` 响应新增 `"scanApk": "/scan.apk"`。
- `/api/castInfo` **不加**该字段：它是投屏 App 的兼容协议，保持最小改动，投屏 App 不需要知道扫一扫。

**F-7（P1）两个 APK 存放关系固化**
- 规则：`apk/` 目录是两个原始 APK 的**归档**（人可读的来源文件）；`web/assets/` 是**内嵌副本**（构建实际使用）。
- `web/assets/scan-app.apk` ↔ `apk/扫一扫.apk`，`web/assets/cast-app.apk` ↔ `apk/课堂投屏手机.apk`，两对均要求逐字节相同。
- 更新 `.gitignore`/README 说明（如现有规则冲突以本条为准）。

**F-8（P1）测试**
- `server_test.go` 新增 `TestScanAPKHeaders`：断言 `/scan.apk` 的 200、MIME、Content-Disposition、响应体长度与内嵌文件一致（对齐现有 `TestAPKHeaders`）。
- 新增字节一致性测试：读取仓库中 `apk/扫一扫.apk` 与内嵌副本比较 sha256（cast 一对若已有等价校验则补齐/对齐）。
- HTTPS 白名单测试补 `/scan.apk` 可访问、仍拒绝其他未列路径。

**F-9（P2）文档更新**
- `README.md`：功能介绍、使用步骤、内嵌资源清单处各补一句「扫一扫」App 及 `/scan.apk` 下载方式；补充 apk/ 与 web/assets/ 的对应关系。
- `docs/FEATURES.md`：资源表加一行（`web/assets/scan-app.apk`｜`/scan.apk` 下载，同 MIME）；路由表、`/api/info` 字段表同步。

### 边界条件与异常路径

- `web/assets/scan-app.apk` 缺失或与 `apk/扫一扫.apk` 哈希不一致 → 字节一致性测试失败，禁止合并。
- 多网卡 IP 导致学生页地址变化：`/scan.apk` 是相对路径，不受影响；App 内手动输入地址场景不变。
- HTTP（非 HTTPS）访问：`/scan.apk` 照常可下载；App 走 HTTP 协议不受证书影响，无需额外处理。
- 已装旧版仅有投屏 App 的手机：`/cast.apk` 行为与字段完全不变，无回归风险。

## 非目标（明确不做）

- 不修改、不重打包、不重签名任何 APK（包括改图标、改包名、改 targetSdk）。
- 不做 App 版本管理/自动更新/升级提示。
- 不在 `cast.html`（投屏页）加「扫一扫」入口——投屏页场景与扫码进课堂无关。
- 不改 `/cast.apk` 路由、`/api/castInfo` 协议、`apk` 字段名、文件名 `classcast.apk`。
- 不做扫码后的会话绑定、鉴权、配对码等新机制（App 现状即扫地址进页）。
- 不新增构建步骤或 Makefile 改动（两份文件直接入库，人工保证一致 + 测试兜底）。
- 不在 iOS/桌面端做任何对应适配。

## 假设

- A1：两个 APK 功能判断以仓库现状与背景描述为准（已静态分析：局域网通信、无外联），不重复鉴定。
- A2：「扫一扫」面向**学生**（扫学生页码），「课堂投屏手机」面向**投屏手机**（扫投屏码），入口按此分工放置。
- A3：`/scan.apk`、`scan.apk`、`scan-app.apk` 命名沿用现有 `/cast.apk`/`cast-app.apk` 风格，视为可由产品直接定。

## 待用户决定事项

- D-1：「扫一扫」App 的对外称呼——PRD 按 App 界面实名「**扫一扫**」写文案；若用户希望叫别的名字（如「课堂扫码」），改 F-4/F-5/F-9 的文案即可，不影响实现。
- D-2：学生页页脚入口（F-5）是否保留——若担心学生页被非本班人员下载 App，可降级为只在教师页入口；建议保留（局域网教学场景，下载无风险）。

## AC 验收标准

- **AC-1**（F-1）：`web/assets/scan-app.apk` 存在，`shasum -a 256` 输出等于 `97455b2a2267aa0777d06011804801492b8c410523f173a410e31c2b00749540`，与 `apk/扫一扫.apk` 逐字节相同。
- **AC-2**（F-2）：`go build` 后启动服务，`curl -sI http://<ip>:<port>/scan.apk` 返回 200，`Content-Type: application/vnd.android.package-archive`，`Content-Disposition: attachment; filename="scan.apk"`；`curl -s` 下载体 sha256 与 AC-1 相同。
- **AC-3**（F-3）：HTTPS 启用时 `curl -sk https://<ip>:8443/scan.apk` 可完整下载；同策略下未列出的随意路径仍被拒绝。
- **AC-4**（F-4）：打开教师页，点首页或顶栏二维码图标放大，放大层内可见「扫一扫」下载链接，href 为 `/scan.apk`，点击可下载。
- **AC-5**（F-5）：手机浏览器打开学生页，页脚可见「扫一扫」下载入口，点击可下载安装。
- **AC-6**（F-6）：`GET /api/info` 响应含 `"scanApk": "/scan.apk"`；`GET /api/castInfo` 响应不含 `scanApk`，原有 `apk: "/cast.apk"` 字段不变。
- **AC-7**（F-7）：`web/assets/cast-app.apk` 与 `apk/课堂投屏手机.apk` 哈希仍相同（`ede4d06a…`），存量无回归。
- **AC-8**（F-8）：`go test ./...` 全绿，含新增 `/scan.apk` 头部测试、字节一致性测试、HTTPS 白名单用例。
- **AC-9**（F-9）：README 与 FEATURES.md 含 `/scan.apk`、「扫一扫」的说明及两对文件对应关系；全文无「只有投屏 App」的过时表述。
- **AC-10**（整体回归）：现有投屏链路不受影响——`/cast.apk` 响应头、`TestAPKHeaders`、教师页投屏层下载链接、`renderCastLinks` 行为均与改动前一致。
