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

## 使用文件

安裝、設定、更新和備份請見 [GoBoard 使用文件](https://www.yougotme.cc/zh-tw/goboard/)。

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
