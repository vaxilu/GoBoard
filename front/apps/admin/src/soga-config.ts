import { msg, t } from "@goboard/shared/lib/i18n"

// soga 官方安装脚本，再次运行时只更新命令中给出的配置项
const INSTALL_SCRIPT =
  "https://raw.githubusercontent.com/vaxilu/soga/master/install.sh"

export type CertMode = "none" | "http" | "dns" | "self" | "file"

export interface CertFields {
  mode: CertMode
  domain: string
  certFile: string
  keyFile: string
  provider: string
  // 每行一个 DNS_xxx=值
  credentials: string
}

export interface SogaParam {
  key: string
  value: string
  // value 中需要遮挡的部分
  secret?: string
}

// 每组参数只会用到其中几个，其余的留在 soga 配置中会影响对接或证书
const exclusiveKeys = [
  ["nodes", "node_id", "server_type"],
  ["cert_domain", "cert_mode", "cert_file", "key_file", "dns_provider"],
]

// 需要填写的参数在界面上的名称
const labels: Record<string, string> = {
  webapi_url: msg("面板地址"),
  soga_key: msg("soga 授权码"),
  cert_domain: msg("证书域名"),
  dns_provider: msg("DNS 服务商"),
  cert_file: msg("证书文件路径"),
  key_file: msg("私钥文件路径"),
}

// soga 的一组配置参数，可以写成配置文件或安装命令
export class SogaConfig {
  readonly params: SogaParam[]

  constructor(params: SogaParam[]) {
    this.params = params
  }

  // panelUrl 形如 https://www.example.com/soga/，target 是节点或机器各自的参数
  static forTarget({
    panelUrl,
    key,
    configPath,
    configToken,
    target,
  }: {
    panelUrl: string
    key: string
    configPath: "nodes" | "machines"
    configToken: string
    target: SogaParam[]
  }): SogaConfig {
    const base = `${panelUrl.trim().replace(/\/*$/, "/")}`
    const file = (name: string) =>
      `${base}config/${configPath}/${configToken}/${name}`
    return new SogaConfig([
      { key: "type", value: "soga-v1" },
      { key: "api", value: "webapi" },
      { key: "webapi_url", value: base },
      { key: "webapi_key", value: key, secret: key },
      ...target,
      { key: "routes_url", value: file("routes.toml"), secret: configToken },
      { key: "dns_config_url", value: file("dns.yml"), secret: configToken },
    ])
  }

  withLicense(license: string): SogaConfig {
    const value = license.trim()
    return value === ""
      ? this
      : this.with([{ key: "soga_key", value, secret: value }])
  }

  withCert(cert: CertFields): SogaConfig {
    const domain = { key: "cert_domain", value: cert.domain.trim() }
    const mode = { key: "cert_mode", value: cert.mode }
    switch (cert.mode) {
      case "none":
        return this
      case "http":
      case "self":
        return this.with([domain, mode])
      case "dns":
        return this.with([
          domain,
          mode,
          { key: "dns_provider", value: cert.provider.trim() },
          ...SogaConfig.credentials(cert.credentials),
        ])
      case "file":
        return this.with([
          { key: "cert_file", value: cert.certFile.trim() },
          { key: "key_file", value: cert.keyFile.trim() },
        ])
      default:
        return cert.mode satisfies never
    }
  }

  private with(params: SogaParam[]): SogaConfig {
    return new SogaConfig([...this.params, ...params])
  }

  private static credentials(text: string): SogaParam[] {
    return text
      .split("\n")
      .map((line) => line.trim())
      .filter((line) => line !== "")
      .map((line) => {
        const at = line.indexOf("=")
        const key = at < 0 ? line : line.slice(0, at).trim()
        const value = at < 0 ? "" : line.slice(at + 1).trim()
        return { key, value, secret: value }
      })
  }

  // 参数不能原样写入 soga 配置时返回原因。安装脚本用 sed 写入，反斜杠会被转义；soga 把“ #”之后的内容当作注释
  get problem(): string | undefined {
    for (const { key, value } of this.params) {
      if (!/^([a-z_]+|DNS_[A-Za-z0-9_]+)$/.test(key)) {
        return t("DNS 凭据每行一条，格式为 DNS_xxx=值")
      }
      const name = labels[key] === undefined ? key : t(labels[key])
      if (value === "") return t("请填写“{{name}}”", { name })
      if (/[\\\p{Cc}\p{Zl}\p{Zp}]| #/u.test(value)) {
        return t("“{{name}}”不能包含换行、反斜杠或“ #”", { name })
      }
    }
    return undefined
  }

  // 遮挡密钥后的参数，只用于显示
  masked(): SogaConfig {
    return new SogaConfig(
      this.params.map(({ key, value, secret }) => ({
        key,
        value: secret ? value.replace(secret, () => "••••••••") : value,
      }))
    )
  }

  toFile(): string {
    return this.params.map(({ key, value }) => `${key}=${value}`).join("\n")
  }

  // 重复运行时安装脚本只更新命令中的参数，因此把不再使用的参数清空
  toInstallCommand(): string {
    const used = new Set(this.params.map(({ key }) => key))
    const cleared = exclusiveKeys
      .filter((keys) => keys.some((key) => used.has(key)))
      .flat()
      .filter((key) => !used.has(key))
      .map((key) => ({ key, value: "" }))
    const args = [...this.params, ...cleared].map(({ key, value }) =>
      SogaConfig.quote(`${key}=${value}`)
    )
    return [`bash <(curl -Ls ${INSTALL_SCRIPT})`, ...args].join(" ")
  }

  // 单引号内的内容 shell 不作任何解释，单引号本身写成 '\''
  private static quote(text: string): string {
    return `'${text.replaceAll("'", `'\\''`)}'`
  }
}
