# GoBoard

[English](README.md) | 简体中文 | [繁體中文](README.zh-TW.md) | [العربية](README.ar.md)

代理服务的管理面板：用户购买套餐、获取订阅，管理员管理用户、订单和节点。节点程序使用 [soga](https://github.com/vaxilu/soga)，面板类型为 `soga-v1`。功能参考 [Xboard](https://github.com/cedar2025/Xboard)，用 Go 和 React 重新实现。

## 功能

- **用户端与管理端分开**：后台路径随机生成，也可以使用单独的域名
- **协议**：VMess、VLESS、Trojan、Shadowsocks、Hysteria 2、AnyTLS、Mieru、SOCKS5，支持 REALITY、子节点、动态倍率和路由规则
- **11 种订阅格式**：通用链接、Clash Meta、Clash、Stash、sing-box、Shadowrocket、Quantumult X、Loon、Surge、Surfboard、SIP008，模板可以修改
- **销售**：套餐、订单、优惠券、礼品卡、邀请佣金与提现
- **支付**：易支付、支付宝当面付、BTCPay、CoinPayments、MGate
- **服务**：工单、公告、知识库、邮件提醒、Telegram 机器人
- **界面**：适配手机，支持深色模式。用户端有简体中文、繁体中文、英语、日语、韩语、越南语、俄语、波斯语，管理端有简体中文、英语、俄语

## 环境要求

- 使用 systemd 的 Linux，amd64 或 arm64
- MySQL 8.0.19 以上版本
- nginx 或其他提供 HTTPS 的反向代理
- 至少一台运行 soga 的节点服务器

## 安装

以下命令用 root 运行。

### 1. 创建数据库

把 `your-password` 换成自己的密码。

```sql
CREATE DATABASE goboard CHARACTER SET utf8mb4;
CREATE USER 'goboard'@'localhost' IDENTIFIED BY 'your-password';
GRANT ALL ON goboard.* TO 'goboard'@'localhost';
```

### 2. 下载程序

arm64 服务器把 `amd64` 换成 `arm64`。

```bash
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz | tar -xz -C /usr/local
useradd --system --shell /usr/sbin/nologin goboard
install -D -o root -g goboard -m 640 /usr/local/goboard/goboard.env /etc/goboard/goboard.env
cp /usr/local/goboard/goboard.service /etc/systemd/system/
```

### 3. 修改配置

编辑 `/etc/goboard/goboard.env`，至少填写两项：

- `GOBOARD_JWT_SECRET`：用 `openssl rand -hex 32` 生成
- `GOBOARD_DSN`：把 `password` 换成第 1 步的数据库密码

### 4. 启动服务

把 `admin@example.com` 换成自己的邮箱。

```bash
systemctl daemon-reload
systemctl enable --now goboard
set -a; . /etc/goboard/goboard.env; set +a
/usr/local/goboard/goboard create-admin admin@example.com
/usr/local/goboard/goboard admin-path
```

最后两条命令分别显示管理员密码（在 `密码：` 之后）和后台路径。

### 5. 配置 HTTPS

面板只监听本机的 8080 端口，用 nginx 对外提供服务：

```nginx
server {
    listen 443 ssl;
    server_name www.example.com;
    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    gzip on;
    gzip_types application/json application/javascript text/javascript text/css image/svg+xml;
    client_max_body_size 16m;

    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

    location / { proxy_pass http://127.0.0.1:8080; }
    # These URLs contain tokens, keep them out of the logs
    location ~ "^/(soga/config/|api/v1/admin/|[A-Za-z0-9_-]+/[0-9a-f]{32}(/|$))" {
        proxy_pass http://127.0.0.1:8080;
        access_log off;
        error_log /dev/null crit;
    }
}
```

用户端是 `https://www.example.com/`，管理端是 `https://www.example.com/<后台路径>/`。

## 首次设置

登录管理端，依次完成：

1. **系统设置 → 站点**：填写**用户端网址**，节点对接、邮件和支付回调都会用到。注册默认关闭，需要时打开**开放注册**。
2. **权限组**：新建权限组，它决定用户可以使用哪些节点。
3. **节点**：新建节点并选择权限组，然后在节点详情中复制安装命令，到节点服务器上运行。
4. **套餐**：新建套餐，选择购买后所属的权限组。
5. **支付方式**：添加支付方式，用户才能付款。

一台服务器运行多个节点时，在**机器**中新建机器，需要 soga 3.0 或更高版本。

## 配置项

启动配置是 `/etc/goboard/goboard.env` 中的环境变量，修改后重启服务生效。其余设置在管理端修改。

| 变量 | 默认值 | 说明 |
|---|---|---|
| `GOBOARD_LISTEN` | `127.0.0.1:8080` | 监听地址，不要对公网开放 |
| `GOBOARD_JWT_SECRET` | 无，必填 | 登录令牌的签名密钥，至少 32 字节 |
| `GOBOARD_DSN` | 无，必填 | MySQL 连接串 |
| `GOBOARD_DB_MAX_CONNS` | `20` | 数据库最大连接数 |
| `GOBOARD_AMQP_URL` | 空 | RabbitMQ 4 的地址，适合节点较多、常在同一时刻上报流量的站点；留空时流量直接写入数据库 |
| `GOBOARD_TRUSTED_PROXIES` | `127.0.0.1,::1` | 反向代理的 IP 或网段，多个用逗号分隔。反向代理在另一台机器上时必须设置 |
| `GOBOARD_BACKUP_DIR` | 空 | 备份目录，留空时不能备份 |
| `GOBOARD_MYSQLDUMP` | `mysqldump` | `mysqldump` 的路径，需要 MySQL 8 的版本 |
| `GOBOARD_WEB_DIR` | 安装包中已设置 | 网页文件所在的目录 |

流量重置、每日统计和自动备份都按服务器的时区执行。

## 备份与恢复

备份需要 MySQL 8 客户端中的 `mysqldump`，不能使用 MariaDB 的版本。先设置备份目录：

```bash
install -d -o goboard -g goboard -m 700 /var/backups/goboard
sed -i 's|^GOBOARD_BACKUP_DIR=.*|GOBOARD_BACKUP_DIR=/var/backups/goboard|' /etc/goboard/goboard.env
systemctl restart goboard
```

然后在**系统设置 → 备份**中开启每天自动备份，也可以设置上传到 S3 兼容的存储。需要立即备份时，使用**数据库备份**页面，或执行：

```bash
sudo -u goboard sh -c 'set -a; . /etc/goboard/goboard.env; set +a; /usr/local/goboard/goboard backup'
```

> [!WARNING]
> 备份文件包含全部用户数据和密钥的明文，不要泄露。

恢复时把备份导入新建的数据库，原来的数据库保持不动。把 `<file>` 换成备份文件的名称：

```bash
systemctl stop goboard
mysql -u root -p -e "CREATE DATABASE goboard_restored CHARACTER SET utf8mb4; GRANT ALL ON goboard_restored.* TO 'goboard'@'localhost'"
gunzip -c /var/backups/goboard/<file>.sql.gz | mysql -u root -p --default-character-set=utf8mb4 goboard_restored
```

然后把 `GOBOARD_DSN` 中的数据库名改为 `goboard_restored`，执行 `systemctl start goboard`。备份之后写入的数据不在恢复的数据库里，包括已经收到的付款。

## 更新

先备份数据库。新版本启动时自动更新表结构。

```bash
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz -o /tmp/goboard.tar.gz
systemctl stop goboard
rm -rf /usr/local/goboard
tar -xzf /tmp/goboard.tar.gz -C /usr/local
systemctl start goboard
```

## 维护命令

执行前先用 `set -a; . /etc/goboard/goboard.env; set +a` 读取配置。

| 命令 | 作用 |
|---|---|
| `goboard version` | 查看版本 |
| `goboard create-admin <邮箱>` | 创建管理员，或重置已有账号的密码并设为管理员 |
| `goboard admin-path` | 查看后台路径 |
| `goboard reset-admin-path` | 重新生成后台路径，并取消后台域名，重启后生效 |
| `goboard backup` | 立即备份数据库，用运行服务的用户执行，见上文 |
| `goboard clear-users [--days 30]` | 删除注册超过 30 天、从未登录且没有任何记录的用户，执行前需要确认 |
| `goboard reset-subscriptions` | 更换全部用户的订阅地址和 UUID，执行前需要确认 |

程序位于 `/usr/local/goboard/goboard`。查看日志：`journalctl -u goboard -f`。

## 从源码编译

需要 Go 1.27.5 以上、Node.js 22.22 以上和 pnpm 11。

```bash
git clone https://github.com/vaxilu/GoBoard.git
cd GoBoard/front
pnpm install --frozen-lockfile
pnpm build
cd ../backend
CGO_ENABLED=0 go build -trimpath -o ../goboard ./cmd/goboard
cd ..
mkdir -p web
cp -r front/apps/user/dist web/user
cp -r front/apps/admin/dist web/admin
```

运行程序时，把 `GOBOARD_WEB_DIR` 设为 `web` 目录的绝对路径。

## 许可证

[MIT](LICENSE)。
