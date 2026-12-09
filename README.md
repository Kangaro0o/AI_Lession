# 《光源》互动课堂（Go 轻后端 + Web 前端）

把原 Windows/PyInstaller 版《光源》互动课堂改造成单个 Go 可执行文件：教师大屏、学生平板和手机投屏都通过浏览器访问，Windows 与 macOS 通用。课件 HTML、图片、视频和 APK 原样嵌入二进制，不需要联网。

## 功能

- 教师端：首页、寻光（3D 地球）、辨光、造光、溯光、投屏，15 个小组状态、批注、暂停/继续、全部退回、下课导出。
- 学生端：选择 1–15 组、跟随教师切任务、提交答案与截图、暂停遮罩、教师批注同步、下课结束页。
- 投屏：手机浏览器 HTTPS 实时摄像头（MJPEG）、拍照/选图上传、安卓投屏 App 协议兼容。
- 实时：WebSocket 推送；连接失败自动回退到原来的 HTTP 轮询/长轮询。
- 数据：SQLite（`data/classroom.db`）保存课堂、提交、批注；学生截图写入 `photos/`。
- 下课：填写学校/班级/教师后导出到桌面（`提交记录.txt`、`提交记录.json`、`photos/`），并可在浏览器下载 `/api/export.zip`；导出后清空课堂数据。

完整功能与实现对照见 [docs/FEATURES.md](docs/FEATURES.md)。

## 环境要求

- 构建：Go 1.27（`go version` 确认；`go.mod` 要求 1.26+）。
- 运行：无需安装 Python、数据库或浏览器插件；教师电脑需要有现代浏览器。
- 依赖通过 Go module 获取。网络受限时使用模块代理：

```sh
export GOPROXY=https://goproxy.cn,direct
```

## 构建

```sh
make build
# 或
./scripts/build.sh
```

产物：

| 平台 | 文件 |
| --- | --- |
| macOS Apple Silicon | `build/classroom-darwin-arm64` |
| macOS Intel | `build/classroom-darwin-amd64` |
| Windows 64 位 | `build/classroom-windows-amd64.exe` |

`make all` 会先跑 `go vet ./...`、`go test ./...` 再构建。交叉编译使用 `CGO_ENABLED=0`，SQLite 为纯 Go 实现，因此不需要 C 编译器。

## 运行

macOS：

```sh
./build/classroom-darwin-arm64          # Apple Silicon
./build/classroom-darwin-amd64          # Intel
```

Windows：双击 `build\classroom-windows-amd64.exe`，或在命令行运行。

启动后控制台会打印：

```
  教师一体机大屏：http://<局域网IP>:8100/teacher
  学生平板答题页：http://<局域网IP>:8100
  手机浏览器投屏：https://<局域网IP>:8443/cast
```

- 程序会在可执行文件所在目录创建 `data/`、`photos/`，并自动打开教师页。
- HTTP 端口默认在 **8100–8110** 中自动选择第一个空闲端口；被占用时自动顺延并在控制台打印实际端口。
- HTTPS 投屏端口默认在 **8443–8453** 中自动选择。
- 再次双击同一个程序时，会探测已运行实例：提示“已经在运行”并打开教师页后退出，不会启动第二个课堂。
- 命令行参数：`-port`、`-https-port`、`-data`、`-photos`、`-no-open`、`-no-https`、`-no-single-check`、`-no-auto-exit`。日常使用不需要加参数。

### 防火墙

教师电脑需要允许局域网设备访问上面的 HTTP 和 HTTPS 端口：

- Windows：首次运行时在“Windows 安全中心 → 防火墙和网络保护 → 允许应用通过防火墙”里勾选本程序，至少允许“专用网络”；课堂网络若被识别为“公用”，临时允许或把网络改为专用。端口为 8100–8110 和 8443–8453 的 TCP 入站。
- macOS：首次运行如弹出“是否允许接受传入网络连接”，选择“允许”；若误点拒绝，到“系统设置 → 网络 → 防火墙 → 选项”里允许该程序。
- 学生平板与教师电脑必须在同一 Wi-Fi/局域网；访客网络常开启“客户端隔离”，会导致平板打不开教师地址。

### macOS Gatekeeper

如果从网上/U 盘拷贝来的可执行文件被系统拦截：

1. 在 Finder 里右键程序 →“打开”→“仍要打开”；或
2. 终端执行 `xattr -d com.apple.quarantine <程序路径>`。

本仓库的 `make build` 在本机生成的文件通常不会带隔离属性。若在 SMB/网络盘上直接运行二进制，macOS 可能无法完成代码签名校验而挂起；请把程序复制到本机磁盘（如“应用程序”或桌面）再运行。

### HTTPS 证书提示

手机浏览器打开 `https://<IP>:8443/cast` 时，第一次会提示证书不受信任（自签证书）。按手机浏览器提示选择“高级 → 继续前往”即可。证书保存在 `data/cast-cert.pem` 和 `data/cast-key.pem`，重启复用；删除后会自动重新生成。

安卓 App 也可以通过 `http://<IP>:端口/cast.apk` 下载，App 走 HTTP 接口，不受自签证书影响。

## 数据与隐私

所有数据都在程序所在目录，不上传任何服务器：

```
<程序目录>/
  data/
    classroom.db        SQLite：课堂状态、提交、批注
    cast-cert.pem       手机投屏自签证书
    cast-key.pem        私钥（仅本机）
    cast/               手机浏览器上传的投屏照片（最近 40 张）
    exports/            桌面不可用时的导出兜底目录
  photos/               学生提交的截图（导出时复制到导出目录）
```

- 下课导出默认写到当前用户桌面，按顺序尝试 `~/Desktop`、`~/桌面`、`$OneDrive/Desktop`、`$OneDrive/桌面`、`~/OneDrive/Desktop`、`~/OneDrive/桌面`（Windows 中文桌面与 OneDrive 重定向都覆盖），全部不存在时退回 `data/exports/`。
- 导出完成后清空 `submissions`、`saves`、批注、`photos/` 和投屏缓存；数据库只保留空的当前课堂记录。
- 没有任何遥测、外联接口或自动更新；除 Go 模块代理（仅构建时）外不访问网络。
- 如需彻底清除本机数据：停止程序后删除 `data/` 和 `photos/`。

## 测试

```sh
go test ./...
go vet ./...
```

测试覆盖状态机、SQLite 存取、HTTP 路由/MIME/Range、路径穿越、上传限制、WS 首帧推送与重连、下课导出/ZIP，以及“1 名教师 + 15 名学生 + 投屏帧”的端到端流程。

## 已知限制

- Windows 产物已交叉编译并通过文件格式检查，但未在真实 Windows 教室电脑上实机验证（防火墙、浏览器和证书提示行为需现场确认）。
- `assets/cast-app.apk` 为原包自带文件，未在真机安装验证；浏览器 HTTPS 投屏路径已按同一协议实现。
- 不建议把程序或 `data/` 放在 SMB/网络共享盘上：macOS 从网络盘直接执行二进制可能挂起，SQLite 的文件锁在网络盘上也可能卡住。请复制到本机磁盘（桌面、应用程序目录等）后再运行。
- 原包中的 `diag.html` 引用 `assets/task1-3d.html`、`task1-mock.html` 引用 `assets/organs.js`，这两个文件在原始解包中就不存在；页面本身可正常打开，检测/预览的对应功能不可用。课件主体（寻光/辨光/造光/溯光）不受影响。
- 手机摄像头页面依赖浏览器安全上下文；必须使用 HTTPS 地址或安装 App，HTTP 页面只提供拍照/选图上传。
- 教师电脑需要与手机/平板同一局域网；不支持跨网段或公网访问。
