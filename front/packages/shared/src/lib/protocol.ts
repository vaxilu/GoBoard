export type Protocol =
  | "vmess"
  | "vless"
  | "trojan"
  | "shadowsocks"
  | "hysteria"
  | "anytls"
  | "mieru"
  | "socks"

export const protocolNames: Record<Protocol, string> = {
  vmess: "VMess",
  vless: "VLESS",
  trojan: "Trojan",
  shadowsocks: "Shadowsocks",
  hysteria: "Hysteria 2",
  anytls: "AnyTLS",
  mieru: "Mieru",
  socks: "SOCKS5",
}
