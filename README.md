# GoBoard

English | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [العربية](README.ar.md)

A management panel for proxy services. Users buy plans and get their subscriptions; administrators manage users, orders and nodes. Nodes run [soga](https://github.com/vaxilu/soga) with the panel type `soga-v1`. The features are modeled on [Xboard](https://github.com/cedar2025/Xboard) and re-implemented in Go and React.

## Features

- **Separate user and admin sites**: the admin path is generated at random, and the admin site can also use its own domain
- **Protocols**: VMess, VLESS, Trojan, Shadowsocks, Hysteria 2, AnyTLS, Mieru and SOCKS5, with REALITY, child nodes, time-based traffic rates and route rules
- **11 subscription formats**: share links, Clash Meta, Clash, Stash, sing-box, Shadowrocket, Quantumult X, Loon, Surge, Surfboard and SIP008, with editable templates
- **Sales**: plans, orders, coupons, gift cards, referral commissions and withdrawals
- **Payments**: EPay, Alipay face-to-face, BTCPay, CoinPayments and MGate
- **Support**: tickets, notices, a knowledge base, email reminders and a Telegram bot
- **Interface**: works on phones and has a dark mode. The user site is available in English, Simplified Chinese, Traditional Chinese, Japanese, Korean, Vietnamese, Russian and Persian; the admin site in English, Simplified Chinese and Russian

## Requirements

- Linux with systemd, amd64 or arm64
- MySQL 8.0.19 or later
- nginx or another reverse proxy that provides HTTPS
- One or more servers running soga as nodes

## Installation

Run the following commands as root.

### 1. Create the database

Replace `your-password` with your own password.

```sql
CREATE DATABASE goboard CHARACTER SET utf8mb4;
CREATE USER 'goboard'@'localhost' IDENTIFIED BY 'your-password';
GRANT ALL ON goboard.* TO 'goboard'@'localhost';
```

### 2. Download GoBoard

On an arm64 server, replace `amd64` with `arm64`.

```bash
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz | tar -xz -C /usr/local
useradd --system --shell /usr/sbin/nologin goboard
install -D -o root -g goboard -m 640 /usr/local/goboard/goboard.env /etc/goboard/goboard.env
cp /usr/local/goboard/goboard.service /etc/systemd/system/
```

### 3. Edit the configuration

Open `/etc/goboard/goboard.env` and set at least these two values:

- `GOBOARD_JWT_SECRET`: generate it with `openssl rand -hex 32`
- `GOBOARD_DSN`: replace `password` with the database password from step 1

### 4. Start the service

Replace `admin@example.com` with your own email address.

```bash
systemctl daemon-reload
systemctl enable --now goboard
set -a; . /etc/goboard/goboard.env; set +a
/usr/local/goboard/goboard create-admin admin@example.com
/usr/local/goboard/goboard admin-path
```

The last two commands print the administrator password (after `密码：`) and the admin path.

### 5. Set up HTTPS

GoBoard only listens on port 8080 of the local machine. Put nginx in front of it:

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

The user site is at `https://www.example.com/` and the admin site at `https://www.example.com/<admin path>/`.

## First-time setup

Sign in to the admin site and go through these steps:

1. **Settings → Site**: fill in **User site URL**, which is used by nodes, emails and payment callbacks. Registration is off by default; turn on **Allow registration** if you need it.
2. **Groups**: create a group. A group decides which nodes a user can use.
3. **Nodes**: create a node and select its groups. Then open the node details, copy the install command and run it on the node server.
4. **Plans**: create a plan and select the group that its users belong to.
5. **Payment methods**: add a payment method so that users can pay.

To run several nodes on one server, create a machine under **Machines**. This requires soga 3.0 or later.

## Configuration

Startup options are environment variables in `/etc/goboard/goboard.env`. Restart the service after changing them. Everything else is set on the admin site.

| Variable | Default | Description |
|---|---|---|
| `GOBOARD_LISTEN` | `127.0.0.1:8080` | Listen address. Do not expose it to the internet |
| `GOBOARD_JWT_SECRET` | none, required | Key for signing login tokens, at least 32 bytes |
| `GOBOARD_DSN` | none, required | MySQL connection string |
| `GOBOARD_DB_MAX_CONNS` | `20` | Maximum number of database connections |
| `GOBOARD_AMQP_URL` | empty | RabbitMQ 4 address. Useful when many nodes report traffic at the same moment; when empty, traffic is written directly to the database |
| `GOBOARD_TRUSTED_PROXIES` | `127.0.0.1,::1` | IPs or subnets of the reverse proxy, separated by commas. Required when the proxy runs on another machine |
| `GOBOARD_BACKUP_DIR` | empty | Backup directory. Backups are unavailable when it is empty |
| `GOBOARD_MYSQLDUMP` | `mysqldump` | Path of `mysqldump`, which must be the MySQL 8 version |
| `GOBOARD_WEB_DIR` | set in the package | Directory of the web pages |

Traffic resets, daily statistics and automatic backups follow the time zone of the server.

## Backup and restore

Backups need `mysqldump` from the MySQL 8 client; the MariaDB version does not work. Set the backup directory first:

```bash
install -d -o goboard -g goboard -m 700 /var/backups/goboard
sed -i 's|^GOBOARD_BACKUP_DIR=.*|GOBOARD_BACKUP_DIR=/var/backups/goboard|' /etc/goboard/goboard.env
systemctl restart goboard
```

Then turn on daily backups in **Settings → Backup**, where you can also set up uploads to S3-compatible storage. To back up right away, use the **Database backups** page or run:

```bash
sudo -u goboard sh -c 'set -a; . /etc/goboard/goboard.env; set +a; /usr/local/goboard/goboard backup'
```

> [!WARNING]
> Backup files contain all user data and keys in plain text. Keep them private.

To restore, import the backup into a new database and leave the original one untouched. Replace `<file>` with the name of the backup file:

```bash
systemctl stop goboard
mysql -u root -p -e "CREATE DATABASE goboard_restored CHARACTER SET utf8mb4; GRANT ALL ON goboard_restored.* TO 'goboard'@'localhost'"
gunzip -c /var/backups/goboard/<file>.sql.gz | mysql -u root -p --default-character-set=utf8mb4 goboard_restored
```

Then change the database name in `GOBOARD_DSN` to `goboard_restored` and run `systemctl start goboard`. Data written after the backup, including payments already received, is not in the restored database.

## Updating

Back up the database first. The tables are updated automatically when the new version starts.

```bash
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz -o /tmp/goboard.tar.gz
systemctl stop goboard
rm -rf /usr/local/goboard
tar -xzf /tmp/goboard.tar.gz -C /usr/local
systemctl start goboard
```

## Commands

Load the configuration with `set -a; . /etc/goboard/goboard.env; set +a` before running a command. The output is in Chinese.

| Command | Description |
|---|---|
| `goboard version` | Show the version |
| `goboard create-admin <email>` | Create an administrator, or reset the password of an existing account and make it an administrator |
| `goboard admin-path` | Show the admin path |
| `goboard reset-admin-path` | Generate a new admin path and clear the admin domain. Takes effect after a restart |
| `goboard backup` | Back up the database now. Run it as the service user, as shown above |
| `goboard clear-users [--days 30]` | Delete users who registered more than 30 days ago, never signed in and have no records. Asks for confirmation |
| `goboard reset-subscriptions` | Replace the subscription URLs and UUIDs of all users. Asks for confirmation |

The program is at `/usr/local/goboard/goboard`. View the logs with `journalctl -u goboard -f`.

## Building from source

You need Go 1.27.5 or later, Node.js 22.22 or later and pnpm 11.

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

Set `GOBOARD_WEB_DIR` to the absolute path of the `web` directory when you run the program.

## License

[MIT](LICENSE).
