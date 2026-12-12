# 云服务器部署（Linux + Caddy）

目标：多台设备通过公网访问同一套课堂，教师电脑不再需要与学生在同一局域网。

## 1. 构建 Linux 版本

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
  go build -trimpath -ldflags "-s -w" -o build/classroom-linux-amd64 ./cmd/classroom
```

## 2. 安装

```sh
# 服务器上
useradd --system --home /opt/classroom --shell /usr/sbin/nologin classroom 2>/dev/null || true
mkdir -p /opt/classroom /var/lib/classroom/data /var/lib/classroom/photos
# 上传
scp build/classroom-linux-amd64 root@139.196.144.6:/opt/classroom/classroom
scp deploy/classroom.service root@139.196.144.6:/etc/systemd/system/
ssh root@139.196.144.6 'chmod 755 /opt/classroom/classroom && chown -R classroom:classroom /var/lib/classroom && systemctl daemon-reload && systemctl enable --now classroom'
```

## 3. Caddy 反向代理（自动 HTTPS）

把 `deploy/caddy.conf` 的内容追加到 `/etc/caddy/Caddyfile`，然后：

```sh
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
systemctl reload caddy
```

## 4. 验证

- 教师大屏：<https://ai-lession.xiaomanjizhang.top/teacher>
- 学生入口：<https://ai-lession.xiaomanjizhang.top/>
- 手机投屏：<https://ai-lession.xiaomanjizhang.top/cast>（Caddy 提供真证书，无需点“继续前往”）

## 关键参数

| 参数 | 作用 |
| --- | --- |
| `-public-url` | 学生二维码 / 页面显示的公网地址；不再使用局域网 IP |
| `-listen 127.0.0.1` | 只监听本机，由 Caddy 对外提供 HTTPS |
| `-no-https` | 不启动自带的自签 HTTPS（Caddy 已提供证书） |
| `-no-auto-exit` | 下课后不退出进程，可连续上多节课 |
| `-no-open` | 服务器没有桌面，不尝试打开浏览器 |
| `-no-single-check` | 交给 systemd 管理单实例 |

## 注意

- 当前状态机只有一套课堂（组号 1–15）。多位教师同时上课会互相覆盖，需要按班级分实例或改造为多房间。
- 公网默认可被任何人打开教师页；如需加访问口令，可在 Caddy 对 `/teacher` 和教师控制接口加 `basic_auth`。
- 数据在 `/var/lib/classroom/`；升级时替换二进制后 `systemctl restart classroom`，数据保留。
