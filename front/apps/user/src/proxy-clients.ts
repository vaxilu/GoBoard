export type Platform = "ios" | "android" | "windows" | "macos"

export const platformNames: Record<Platform, string> = {
  ios: "iOS",
  android: "Android",
  windows: "Windows",
  macos: "macOS",
}

export interface ProxyClient {
  name: string
  platforms: Platform[]
  download: string
  // 打开客户端并导入订阅的链接
  importLink: (url: string, name: string) => string
}

const clashLink: ProxyClient["importLink"] = (url, name) =>
  `clash://install-config?url=${encodeURIComponent(url)}&name=${encodeURIComponent(name)}`

export class ProxyClients {
  // 显示的顺序即推荐的顺序
  static readonly all: ProxyClient[] = [
    {
      name: "Clash Verge Rev",
      platforms: ["windows", "macos"],
      download:
        "https://github.com/clash-verge-rev/clash-verge-rev/releases/latest",
      importLink: clashLink,
    },
    {
      name: "Clash Meta",
      platforms: ["android"],
      download:
        "https://github.com/MetaCubeX/ClashMetaForAndroid/releases/latest",
      importLink: clashLink,
    },
    {
      name: "FlClash",
      platforms: ["android", "windows", "macos"],
      download: "https://github.com/chen08209/FlClash/releases/latest",
      importLink: clashLink,
    },
    {
      name: "Shadowrocket",
      platforms: ["ios", "macos"],
      download: "https://apps.apple.com/app/shadowrocket/id932747118",
      importLink: (url, name) =>
        `shadowrocket://add/sub://${ProxyClients.base64Url(url)}?remark=${encodeURIComponent(name)}`,
    },
    {
      name: "Stash",
      platforms: ["ios", "macos"],
      download: "https://stash.ws",
      importLink: (url, name) =>
        `stash://install-config?url=${encodeURIComponent(url)}&name=${encodeURIComponent(name)}`,
    },
    {
      name: "sing-box",
      platforms: ["ios", "android", "macos"],
      download: "https://sing-box.sagernet.org/clients/",
      importLink: (url, name) =>
        `sing-box://import-remote-profile?url=${encodeURIComponent(url)}#${encodeURIComponent(name)}`,
    },
    {
      name: "Hiddify",
      platforms: ["ios", "android", "windows", "macos"],
      download: "https://github.com/hiddify/hiddify-app/releases/latest",
      importLink: (url, name) =>
        `hiddify://import/${url}#${encodeURIComponent(name)}`,
    },
    {
      name: "Quantumult X",
      platforms: ["ios", "macos"],
      download: "https://apps.apple.com/app/quantumult-x/id1443988620",
      importLink: (url, name) =>
        `quantumult-x:///update-configuration?remote-resource=${encodeURIComponent(
          // 逗号分隔参数，不能出现在标签里
          JSON.stringify({
            server_remote: [`${url}, tag=${name.replaceAll(",", " ")}`],
          })
        )}`,
    },
    {
      name: "Loon",
      platforms: ["ios", "macos"],
      download: "https://apps.apple.com/app/loon/id1373567447",
      importLink: (url) => `loon://import?sub=${encodeURIComponent(url)}`,
    },
    {
      name: "Surge",
      platforms: ["ios", "macos"],
      download: "https://nssurge.com",
      importLink: (url) =>
        `surge:///install-config?url=${encodeURIComponent(url)}`,
    },
    {
      name: "NekoBox",
      platforms: ["android"],
      download:
        "https://github.com/MatsuriDayo/NekoBoxForAndroid/releases/latest",
      importLink: clashLink,
    },
    {
      name: "Surfboard",
      platforms: ["android"],
      download: "https://getsurfboard.com",
      importLink: (url) =>
        `surfboard:///install-config?url=${encodeURIComponent(url)}`,
    },
  ]

  static for(platform: Platform): ProxyClient[] {
    return ProxyClients.all.filter(({ platforms }) =>
      platforms.includes(platform)
    )
  }

  // 当前设备的系统。Linux 等没有单独列出的系统显示 Windows 的客户端，它们大多跨平台
  static detect({
    userAgent,
    maxTouchPoints,
  }: Pick<Navigator, "userAgent" | "maxTouchPoints">): Platform {
    if (/iPhone|iPad|iPod/.test(userAgent)) return "ios"
    if (/Android/.test(userAgent)) return "android"
    // iPad 默认使用与 Mac 相同的 User-Agent
    if (/Macintosh/.test(userAgent)) return maxTouchPoints > 1 ? "ios" : "macos"
    return "windows"
  }

  private static base64Url(text: string): string {
    return btoa(text)
      .replaceAll("+", "-")
      .replaceAll("/", "_")
      .replace(/=+$/, "")
  }
}
