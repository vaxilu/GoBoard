# GoBoard

代理服务的管理面板：用户购买套餐、获取订阅，管理员管理用户、订单和节点。节点程序使用 [soga](https://github.com/vaxilu/soga)，面板类型为 `soga-v1`。功能参考 [Xboard](https://github.com/cedar2025/Xboard)，用 Go 和 React 重新实现。

## 功能

- 用户端与管理端分开，后台路径随机生成，也可以使用单独的域名
- VMess、VLESS、Trojan、Shadowsocks、Hysteria 2、AnyTLS、Mieru、SOCKS5 节点，支持 REALITY、子节点、动态倍率和路由规则
- 11 种订阅格式：通用链接、Clash Meta、Clash、Stash、sing-box、Shadowrocket、Quantumult X、Loon、Surge、Surfboard、SIP008，模板可以修改
- 套餐、订单、优惠券、礼品卡、邀请佣金与提现
- 易支付、支付宝当面付、BTCPay、CoinPayments、MGate 收款
- 工单、公告、知识库、邮件提醒、Telegram 机器人
- 适配手机，支持深色模式，用户端 8 种语言，管理端 3 种语言

## 安装

需要使用 systemd 的 Linux（amd64 或 arm64）和 MySQL 8.0.19 以上版本，以下命令用 root 运行。

1. 创建数据库，把 `密码` 换成自己的：

   ```sql
   CREATE DATABASE goboard CHARACTER SET utf8mb4;
   CREATE USER 'goboard'@'localhost' IDENTIFIED BY '密码';
   GRANT ALL ON goboard.* TO 'goboard'@'localhost';
   ```

2. 下载程序，arm64 服务器把 `amd64` 换成 `arm64`：

   ```bash
   curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz | tar -xz -C /usr/local
   useradd --system --shell /usr/sbin/nologin goboard
   install -D -o root -g goboard -m 640 /usr/local/goboard/goboard.env /etc/goboard/goboard.env
   cp /usr/local/goboard/goboard.service /etc/systemd/system/
   ```

3. 编辑 `/etc/goboard/goboard.env`，至少填写 `GOBOARD_JWT_SECRET`（用 `openssl rand -hex 32` 生成）和 `GOBOARD_DSN` 中的数据库密码。

4. 启动，然后创建管理员并查看后台路径：

   ```bash
   systemctl daemon-reload
   systemctl enable --now goboard
   set -a; . /etc/goboard/goboard.env; set +a
   /usr/local/goboard/goboard create-admin admin@example.com
   /usr/local/goboard/goboard admin-path
   ```

5. 面板只监听本机的 8080 端口，用 nginx 提供 HTTPS：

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
       # 这些地址包含令牌，不写日志
       location ~ "^/(soga/config/|api/v1/admin/|[A-Za-z0-9_-]+/[0-9a-f]{32}(/|$))" {
           proxy_pass http://127.0.0.1:8080;
           access_log off;
           error_log /dev/null crit;
       }
   }
   ```

用户端是 `https://www.example.com/`，管理端是 `https://www.example.com/<后台路径>/`。注册默认关闭，在管理端“系统设置 → 站点”打开。节点的 soga 配置和安装命令在节点详情中复制。

节点较多、常在同一时刻上报流量时，可以另外安装 RabbitMQ 4，并填写 `GOBOARD_AMQP_URL`。

## 更新

先备份数据库，再替换程序，表结构在启动时自动更新：

```bash
systemctl stop goboard
rm -rf /usr/local/goboard
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz | tar -xz -C /usr/local
systemctl start goboard
```

## 维护命令

执行前先用 `set -a; . /etc/goboard/goboard.env; set +a` 读取配置。

| 命令 | 作用 |
|---|---|
| `goboard version` | 查看版本 |
| `goboard create-admin <邮箱>` | 创建管理员，或重置已有账号的密码 |
| `goboard admin-path` | 查看后台路径 |
| `goboard reset-admin-path` | 重新生成后台路径，重启后生效 |
| `goboard backup` | 立即备份数据库，需要先设置 `GOBOARD_BACKUP_DIR`，用运行服务的用户执行 |

查看日志：`journalctl -u goboard -f`

## 许可证

[MIT](LICENSE)。默认订阅模板的部分规则取自 Xboard，许可证见 [LICENSE-xboard](LICENSE-xboard)。安装包中的 `THIRD-PARTY-LICENSES.txt` 是所用第三方库的许可证。
