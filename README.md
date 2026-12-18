# serv00 单体留言板

基于 Go 标准 HTTP 服务、SQLite 和嵌入式模板的单体个人主页与私密留言系统。根目录保留最小部署文件；数据、发布物和媒体相互分离。

访问 `/` 即为个人网站首页，HTML 源文件位于 `web/templates/index.html`，页面文案和语言切换由 HTML/JavaScript 提供；Go 在服务端注入可配置的托管名称和部署路径前缀。

## 目录

```text
cmd/server/              程序入口
internal/auth/           Argon2id 密码哈希
internal/db/             SQLite 打开、迁移与类型
internal/guestbook/      HTTP 业务与权限
web/templates/           首页（GET /）、留言、查回复、管理后台
web/static/              样式和前端脚本
deploy/                  跨平台安装器、Docker 可选安装器、systemd 示例
Dockerfile
docker-compose.yml
Caddyfile
.github/workflows/release.yml
```

## 本地运行

```bash
export ADMIN_KEY="$(openssl rand -hex 32)"
export HOST_NAME="示例托管于"
export DB_PATH="./data/guestbook.db"
export LISTEN_ADDR="127.0.0.1:8080"
go run ./cmd/server
```

访问 `http://127.0.0.1:8080/`、`/guestbook.html` 和 `/reply.html`。管理后台位于 `/admin.html`，请求需使用 `X-Admin-Key: $ADMIN_KEY`。

当前仅实现可选邮箱字段，不包含 SMTP、邮件找回或密码找回。用户需保存生成的用户名和密码；若凭证丢失，不能由邮箱重置。

## 留言与权限

- 留言无类别模板，标题、称呼和正文必填。
- 提交前询问是否需要回复。
- 不需要回复：不创建账户，也不建立后续凭证；提交后无法按留言查询。
- 需要回复：在最终事务中同时创建账户和留言。用户名为 2～9 位英文或数字，密码为 8～16 位，存储 Argon2id 哈希；凭证仅在本次提交响应中明文展示。
- 查看回复只通过登录后的账户会话读取关联留言，未回复时只显示安全状态摘要。
- 登录按 IP 和账户分别累计失败；任一达到 10 次即锁定 10 分钟；失败响应使用统一文案并有退避。
- 公开接口不列出 thread_id 或任意留言列表。

## 一键安装（无需 Go 或 Docker）

发布一个版本 tag（例如 `v1.0.0`）后，GitHub Actions 会构建 Debian/Ubuntu 的 Linux amd64/arm64 和 FreeBSD amd64/arm64 二进制并创建 Release。安装器从 Release 下载与当前系统匹配的文件，并核对 SHA-256。

Debian/Ubuntu（需要 root 和 systemd）：

```bash
curl -fsSL https://raw.githubusercontent.com/xuufaa/serv00/main/deploy/install.sh | sudo sh
```

FreeBSD root 主机：

```sh
fetch -o /tmp/guestbook-install.sh https://raw.githubusercontent.com/xuufaa/serv00/main/deploy/install.sh
sh /tmp/guestbook-install.sh
```

Serv00 等无 root 的 FreeBSD 账号：

```sh
fetch -o /tmp/guestbook-install.sh https://raw.githubusercontent.com/xuufaa/serv00/main/deploy/install.sh
sh /tmp/guestbook-install.sh
```

首次安装生成随机 `ADMIN_KEY`，配置文件为 Linux `/etc/guestbook.env`、FreeBSD root `/usr/local/etc/guestbook.env` 或无 root 用户的 `~/serv00-guestbook/guestbook.env`。请保管好密钥与 SQLite 数据库。重新运行安装器会更新程序，但保留已有配置和数据库。

Linux 使用 systemd；FreeBSD root 使用 rc.d。无 root 安装提供 `~/serv00-guestbook/start.sh`、`stop.sh` 和日志文件，但不能替代服务商的进程守护：请在 Serv00 面板配置后台进程/反向代理及重启后的启动方式。默认监听 `127.0.0.1:8080`；若平台分配了其他端口，可安装时设置 `PORT`（例如 `sudo env PORT=8081 sh deploy/install.sh`）或 `LISTEN_ADDR=地址:端口`。域名、HTTPS 与代理端口映射仍需在服务器或托管商面板配置。

指定版本安装示例（以 Linux root 为例）：

```bash
curl -fsSL https://raw.githubusercontent.com/xuufaa/serv00/main/deploy/install.sh \
  | sudo env VERSION=v1.0.0 sh
```

### Serv00：挂载到现有 PHP 网站的 `/guestbook/`

无需新增 DNS，也不改动 `xuufaa.com` 的 PHP 根网站或 Devil 域名绑定。无 root 安装会将 Go 服务限制在本机 `127.0.0.1:2404`，并在现有站点目录下创建 `guestbook/index.php` 与 `.htaccess`；PHP 入口将带有 `/guestbook/` 前缀的页面、静态文件和 API 请求转发给 Go 服务。只有设置 `WEB_ROOT` 时才启用这个挂载模式；未设置时，安装器保留独立服务部署方式。此功能要求发布含 PHP 代理文件的版本后再安装，命令中的版本号需使用该新版本 tag。

```sh
fetch -o /tmp/guestbook-install.sh https://raw.githubusercontent.com/xuufaa/serv00/main/deploy/install.sh
env PORT=2404 VERSION=v2.0.0 WEB_ROOT=/usr/home/dunala/domains/xuufaa.com sh /tmp/guestbook-install.sh
```

`WEB_ROOT` 应设置为 `xuufaa.com` 的实际文档根目录。安装器不会覆盖已有的非本项目 `guestbook/index.php` 或 `.htaccess`，也不会添加或删除 DNS/Devil 绑定。Serv00 的 PHP 必须启用 cURL，站点必须允许 `.htaccess` 的 rewrite 规则；否则页面入口可能打开，但子路径 API/静态资源不会工作。安装后检查：

```sh
curl -i https://xuufaa.com/guestbook/
curl -i https://xuufaa.com/guestbook/static/app.css
curl -i https://xuufaa.com/guestbook/api/threads
```

最后一个 GET 应返回应用的 `405 Method Not Allowed`（而非 PHP/Apache 的 404），表示 API 路由已转发。应用数据和管理密钥仍在 `~/serv00-guestbook/`，PHP 入口配置位于 `xuufaa.com/guestbook/`。

主页的背景音乐与 MV 直接从 Cloudflare R2 加载，不随网站部署或迁移：

- 背景音乐：《我在那一角落患过伤风》- 冯曦妤：`https://r2.xuufaa.com/mp3/darling.mp3`
- MV：`https://r2.xuufaa.com/video/darling.mp4`

## 可选 Docker 部署

Docker 不是必需依赖。若已安装 Docker Compose，可从仓库检出目录运行：

```bash
sh deploy/install-docker.sh
docker compose logs --tail=100 guestbook
```

脚本首次运行创建权限为 `600` 的 `.env` 并生成随机 `ADMIN_KEY`；已有 `.env` 不会被覆盖。宿主机默认只监听 `127.0.0.1:8080`，由 Caddy 或其他反向代理接入。

### `.env` 示例

```dotenv
ADMIN_KEY=replace-with-a-random-secret
HOST_NAME=自托管服务器
```

## 手动 systemd 部署（无需 Docker）

```bash
sudo useradd --system --home /opt/guestbook --shell /usr/sbin/nologin guestbook
sudo mkdir -p /opt/guestbook/data /opt/guestbook/media
sudo install -m 0755 ./guestbook /opt/guestbook/server
sudo install -d -m 0750 -o guestbook -g guestbook /opt/guestbook/data
sudo sh -c 'printf "LISTEN_ADDR=127.0.0.1:8080\nDB_PATH=/opt/guestbook/data/guestbook.db\nADMIN_KEY=%s\nHOST_NAME=自托管服务器\nMEDIA_DIR=/opt/guestbook/media\n" "$(openssl rand -hex 32)" > /etc/guestbook.env'
sudo chmod 600 /etc/guestbook.env
sudo install -m 0644 deploy/guestbook.service /etc/systemd/system/guestbook.service
sudo systemctl daemon-reload
sudo systemctl enable --now guestbook
```

发布二进制可从 GitHub Release 下载；Linux 与 FreeBSD 各提供 amd64 和 arm64 构建物。

## Cloudflare R2 媒体

主页通过固定的 `r2.xuufaa.com` 公共 URL 加载音乐和 MV；换服务器、操作系统或重新部署网站时不需要重新上传媒体。R2 对象与自定义域名需由 Cloudflare 账户保持可用；如将来更改对象 URL，请同步更新 `web/templates/index.html`。

## 发布与维护

`.github/workflows/release.yml` 在 `main` 推送、`v*` 标签或手工触发时运行测试并构建四个目标；构建物作为 Actions artifact 上传。推送 `v*` 标签还会生成带 SHA-256 校验文件的 GitHub Release，供一键安装器使用。推荐：

- 日常合并到 `main`：自动验证并生成 Linux/FreeBSD 跨架构构建物。
- 正式发布：打 `vX.Y.Z` 标签，自动发布 Release 和安装器所需的二进制资产。

不要把 `ADMIN_KEY`、密码、数据库或 `.env` 提交到 Git。修改密钥会使现有服务端会话失效，但不会改变数据库中的密码哈希。

## SQLite 一致性备份与恢复验证

停止应用写入后执行：

```bash
sqlite3 /opt/guestbook/data/guestbook.db ".backup '/srv/backups/guestbook-$(date +%F-%H%M%S).db'"
sqlite3 /srv/backups/guestbook-YYYY-MM-DD-HHMMSS.db "PRAGMA integrity_check;"
```

Docker 部署可在容器停止后使用宿主机卷路径：

```bash
docker compose stop guestbook
sqlite3 "$(docker volume inspect --format '{{.Mountpoint}}' serv00_guestbook-data)/guestbook.db" \
  ".backup '/srv/backups/guestbook.db'"
docker compose start guestbook
```

恢复测试（不要覆盖生产库）：

```bash
mkdir -p /tmp/guestbook-recovery
sqlite3 /tmp/guestbook-recovery/test.db ".restore '/srv/backups/guestbook.db'"
sqlite3 /tmp/guestbook-recovery/test.db "PRAGMA integrity_check;"
sqlite3 /tmp/guestbook-recovery/test.db "SELECT COUNT(*) FROM accounts; SELECT COUNT(*) FROM threads;"
```

## 阿里云 / 加州服务器迁移

设置、数据库、媒体和应用发布物分开保存：

1. 在旧服务器停写：停止 `guestbook.service` 或 `docker compose stop guestbook`。
2. 使用应用停机后的 SQLite `.backup` 创建一致性快照；运行 `PRAGMA integrity_check`。
3. 校验备份：恢复到临时文件并检查 `accounts`、`threads`、`sessions` 表。
4. 使用加密传输把数据库快照、`/opt/guestbook/media` 或 `./media` 和发布二进制分别传到新服务器。
5. 新服务器先不解析到生产域名，启动应用并通过临时地址验收主页、留言和管理后台。
6. 验收后再切 DNS/负载均衡；最后确认旧实例停止。
7. 切换完成前不要让阿里云和加州实例同时写同一份 SQLite。跨主机共享 SQLite 文件不可用作高可用方案。

保留旧实例只读或备份流量，DNS TTL 到期后再销毁旧数据。
