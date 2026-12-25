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

## Documentation

For installation, setup, updates and backups, see the [GoBoard documentation](https://www.yougotme.cc/en/goboard/).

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
