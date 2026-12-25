# GoBoard

[English](README.md) | [简体中文](README.zh-CN.md) | 繁體中文 | [العربية](README.ar.md)

代理服務的管理面板：使用者購買方案、取得訂閱，管理員管理使用者、訂單和節點。節點程式使用 [soga](https://github.com/vaxilu/soga)，面板類型為 `soga-v1`。功能參考 [Xboard](https://github.com/cedar2025/Xboard)，以 Go 和 React 重新實作。

## 功能

- **使用者端與管理端分開**：後台路徑隨機產生，也可以使用獨立的網域
- **協定**：VMess、VLESS、Trojan、Shadowsocks、Hysteria 2、AnyTLS、Mieru、SOCKS5，支援 REALITY、子節點、動態倍率和路由規則
- **11 種訂閱格式**：通用連結、Clash Meta、Clash、Stash、sing-box、Shadowrocket、Quantumult X、Loon、Surge、Surfboard、SIP008，範本可以修改
- **銷售**：方案、訂單、優惠券、禮品卡、邀請佣金與提領
- **付款**：易支付、支付寶當面付、BTCPay、CoinPayments、MGate
- **服務**：工單、公告、知識庫、郵件提醒、Telegram 機器人
- **介面**：支援手機和深色模式。使用者端有繁體中文、簡體中文、英文、日文、韓文、越南文、俄文、波斯文，管理端有簡體中文、英文、俄文

## 環境需求

- 使用 systemd 的 Linux，amd64 或 arm64
- MySQL 8.0.19 以上版本
- nginx 或其他提供 HTTPS 的反向代理
- 至少一台執行 soga 的節點伺服器

## 安裝

以下指令以 root 執行。

### 1. 建立資料庫

把 `your-password` 換成自己的密碼。

```sql
CREATE DATABASE goboard CHARACTER SET utf8mb4;
CREATE USER 'goboard'@'localhost' IDENTIFIED BY 'your-password';
GRANT ALL ON goboard.* TO 'goboard'@'localhost';
```

### 2. 下載程式

arm64 伺服器把 `amd64` 換成 `arm64`。

```bash
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz | tar -xz -C /usr/local
useradd --system --shell /usr/sbin/nologin goboard
install -D -o root -g goboard -m 640 /usr/local/goboard/goboard.env /etc/goboard/goboard.env
cp /usr/local/goboard/goboard.service /etc/systemd/system/
```

### 3. 修改設定

編輯 `/etc/goboard/goboard.env`，至少填寫兩項：

- `GOBOARD_JWT_SECRET`：用 `openssl rand -hex 32` 產生
- `GOBOARD_DSN`：把 `password` 換成第 1 步的資料庫密碼

### 4. 啟動服務

把 `admin@example.com` 換成自己的電子郵件地址。

```bash
systemctl daemon-reload
systemctl enable --now goboard
set -a; . /etc/goboard/goboard.env; set +a
/usr/local/goboard/goboard create-admin admin@example.com
/usr/local/goboard/goboard admin-path
```

最後兩條指令分別顯示管理員密碼（在 `密码：` 之後）和後台路徑。

### 5. 設定 HTTPS

面板只監聽本機的 8080 連接埠，用 nginx 對外提供服務：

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

使用者端是 `https://www.example.com/`，管理端是 `https://www.example.com/<後台路徑>/`。

## 首次設定

管理端沒有繁體中文，以下名稱以簡體中文介面為準，括號內是英文介面的名稱。登入管理端，依序完成：

1. **系统设置 → 站点**（Settings → Site）：填寫**用户端网址**（User site URL），節點對接、郵件和付款回呼都會用到。註冊預設關閉，需要時開啟**开放注册**（Allow registration）。
2. **权限组**（Groups）：新增權限組，它決定使用者可以使用哪些節點。
3. **节点**（Nodes）：新增節點並選擇權限組，然後在節點詳情中複製安裝指令，到節點伺服器上執行。
4. **套餐**（Plans）：新增方案，選擇購買後所屬的權限組。
5. **支付方式**（Payment methods）：新增付款方式，使用者才能付款。

一台伺服器執行多個節點時，在**机器**（Machines）中新增機器，需要 soga 3.0 或更新版本。

## 設定項目

啟動設定是 `/etc/goboard/goboard.env` 中的環境變數，修改後重新啟動服務才會生效。其餘設定在管理端修改。

| 變數 | 預設值 | 說明 |
|---|---|---|
| `GOBOARD_LISTEN` | `127.0.0.1:8080` | 監聽位址，不要對公用網路開放 |
| `GOBOARD_JWT_SECRET` | 無，必填 | 登入權杖的簽章金鑰，至少 32 位元組 |
| `GOBOARD_DSN` | 無，必填 | MySQL 連線字串 |
| `GOBOARD_DB_MAX_CONNS` | `20` | 資料庫最大連線數 |
| `GOBOARD_AMQP_URL` | 空 | RabbitMQ 4 的位址，適合節點較多、常在同一時刻回報流量的站點；留空時流量直接寫入資料庫 |
| `GOBOARD_TRUSTED_PROXIES` | `127.0.0.1,::1` | 反向代理的 IP 或網段，多個以逗號分隔。反向代理在另一台機器上時必須設定 |
| `GOBOARD_BACKUP_DIR` | 空 | 備份目錄，留空時無法備份 |
| `GOBOARD_MYSQLDUMP` | `mysqldump` | `mysqldump` 的路徑，需要 MySQL 8 的版本 |
| `GOBOARD_WEB_DIR` | 安裝檔中已設定 | 網頁檔案所在的目錄 |

流量重設、每日統計和自動備份都依伺服器的時區執行。

## 備份與還原

備份需要 MySQL 8 用戶端中的 `mysqldump`，不能使用 MariaDB 的版本。先設定備份目錄：

```bash
install -d -o goboard -g goboard -m 700 /var/backups/goboard
sed -i 's|^GOBOARD_BACKUP_DIR=.*|GOBOARD_BACKUP_DIR=/var/backups/goboard|' /etc/goboard/goboard.env
systemctl restart goboard
```

然後在**系统设置 → 备份**（Settings → Backup）中開啟每天自動備份，也可以設定上傳到 S3 相容的儲存服務。需要立即備份時，使用**数据库备份**（Database backups）頁面，或執行：

```bash
sudo -u goboard sh -c 'set -a; . /etc/goboard/goboard.env; set +a; /usr/local/goboard/goboard backup'
```

> [!WARNING]
> 備份檔案包含全部使用者資料和金鑰的明文，請勿外洩。

還原時把備份匯入新建立的資料庫，原來的資料庫保持不動。把 `<file>` 換成備份檔案的名稱：

```bash
systemctl stop goboard
mysql -u root -p -e "CREATE DATABASE goboard_restored CHARACTER SET utf8mb4; GRANT ALL ON goboard_restored.* TO 'goboard'@'localhost'"
gunzip -c /var/backups/goboard/<file>.sql.gz | mysql -u root -p --default-character-set=utf8mb4 goboard_restored
```

然後把 `GOBOARD_DSN` 中的資料庫名稱改為 `goboard_restored`，執行 `systemctl start goboard`。備份之後寫入的資料不在還原的資料庫裡，包括已經收到的付款。

## 更新

先備份資料庫。新版本啟動時會自動更新資料表結構。

```bash
curl -fL https://github.com/vaxilu/GoBoard/releases/latest/download/goboard-linux-amd64.tar.gz -o /tmp/goboard.tar.gz
systemctl stop goboard
rm -rf /usr/local/goboard
tar -xzf /tmp/goboard.tar.gz -C /usr/local
systemctl start goboard
```

## 維護指令

執行前先用 `set -a; . /etc/goboard/goboard.env; set +a` 讀取設定。指令的輸出是簡體中文。

| 指令 | 作用 |
|---|---|
| `goboard version` | 查看版本 |
| `goboard create-admin <email>` | 建立管理員，或重設既有帳號的密碼並設為管理員 |
| `goboard admin-path` | 查看後台路徑 |
| `goboard reset-admin-path` | 重新產生後台路徑，並取消後台網域，重新啟動後生效 |
| `goboard backup` | 立即備份資料庫，以執行服務的使用者執行，見上文 |
| `goboard clear-users [--days 30]` | 刪除註冊超過 30 天、從未登入且沒有任何紀錄的使用者，執行前需要確認 |
| `goboard reset-subscriptions` | 更換全部使用者的訂閱網址和 UUID，執行前需要確認 |

程式位於 `/usr/local/goboard/goboard`。查看日誌：`journalctl -u goboard -f`。

## 從原始碼編譯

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

執行程式時，把 `GOBOARD_WEB_DIR` 設為 `web` 目錄的絕對路徑。

## 授權條款

[MIT](LICENSE)。
