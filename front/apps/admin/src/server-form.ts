import { ApiError } from "@goboard/shared/lib/api-client"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import type { Protocol } from "@goboard/shared/lib/protocol"
import { Rate, Traffic } from "@goboard/shared/lib/units"

import type {
  ServerClient,
  ServerConfig,
  ServerDetail,
  ServerInput,
} from "./api/servers"

export interface RateRangeFields {
  start: string
  end: string
  rate: string
}

// 数字与列表都以输入框中的文本保存，提交时再转换
export interface ServerFields {
  nodeId: string
  // 不为 null 时是子节点，只提交客户端侧的内容
  parentId: number | null
  machineId: number | null
  name: string
  protocol: Protocol
  host: string
  port: string
  nodePort: string
  rate: string
  rateRanges: RateRangeFields[]
  speedLimit: string
  trafficLimit: string
  stopOnLimit: boolean
  trafficResetDay: string
  visible: boolean
  enabled: boolean
  tags: string[]
  groupIds: number[]

  streamType: string
  tlsType: string
  path: string
  serviceName: string
  flow: string
  decryption: string
  xhttpHost: string
  xhttpPath: string
  xhttpMode: string
  xhttpExtra: string
  echKey: string
  serverNames: string
  privateKey: string
  shortIds: string
  dest: string
  cipher: string
  password: string
  obfs: string
  obfsHost: string
  obfsPassword: string
  upMbps: string
  downMbps: string
  paddingScheme: string
  transport: string
  trafficPattern: string

  sni: string
  clientHost: string
  // 以逗号分隔，空串表示由客户端决定
  alpn: string
  fingerprint: string
  allowInsecure: boolean
  encryption: string
  ports: string
  hopInterval: string
  clientUpMbps: string
  clientDownMbps: string
  multiplexing: string
  entryTls: boolean
  noEch: boolean
}

export class ServerForm {
  readonly fields: ServerFields
  // 设为子节点之前的内容，取消父节点时恢复
  private readonly own: ServerFields | undefined

  constructor(fields: ServerFields, own?: ServerFields) {
    this.fields = ServerForm.normalize(fields)
    this.own = own
  }

  static from(server?: ServerDetail): ServerForm {
    return new ServerForm({
      nodeId: String(server?.node_id ?? ""),
      parentId: server?.parent_id ?? null,
      machineId: server?.machine_id ?? null,
      name: server?.name ?? "",
      protocol: server?.protocol ?? "vless",
      host: server?.host ?? "",
      port: String(server?.port ?? 443),
      rate: Rate.toInput(server?.rate_percent ?? 100),
      rateRanges: (server?.rate_ranges ?? []).map((range) => ({
        start: range.start,
        end: range.end,
        rate: Rate.toInput(range.rate_percent),
      })),
      speedLimit: String(server?.speed_limit ?? ""),
      trafficLimit:
        server?.traffic_limit == null
          ? ""
          : Traffic.toGigabytes(server.traffic_limit),
      stopOnLimit: server?.stop_on_limit ?? false,
      trafficResetDay: String(server?.traffic_reset_day ?? ""),
      visible: server?.visible ?? true,
      enabled: server?.enabled ?? true,
      tags: server?.tags ?? [],
      groupIds: server?.group_ids ?? [],
      ...ServerForm.configFields(server?.config),
      ...ServerForm.clientFields(server?.client),
    })
  }

  private static configFields(config: Partial<ServerConfig> = {}) {
    const xhttp = config.xhttp_settings
    return {
      nodePort: String(config.port ?? 443),
      streamType: config.stream_type ?? "",
      tlsType: config.tls_type ?? "",
      path: config.path ?? "",
      serviceName: config.service_name ?? "",
      flow: config.flow ?? "",
      decryption: config.decryption ?? "",
      xhttpHost: xhttp?.host ?? "",
      xhttpPath: xhttp?.path ?? "",
      xhttpMode: xhttp?.mode ?? "auto",
      xhttpExtra: xhttp?.extra ? JSON.stringify(xhttp.extra, null, 2) : "",
      echKey: config.ech_key ?? "",
      serverNames: config.server_names?.join("\n") ?? "",
      privateKey: config.private_key ?? "",
      shortIds: config.short_ids?.join("\n") ?? "",
      dest: config.dest ?? "",
      cipher: config.cipher ?? "2022-blake3-aes-128-gcm",
      password: config.password ?? "",
      obfs: config.obfs ?? "",
      obfsHost: config.host ?? "",
      obfsPassword: config.obfs_password ?? "",
      upMbps: String(config.up_mbps ?? ""),
      downMbps: String(config.down_mbps ?? ""),
      paddingScheme: config.padding_scheme?.join("\n") ?? "",
      transport: config.transport ?? "TCP",
      trafficPattern: config.traffic_pattern ?? "",
    }
  }

  private static clientFields(client: ServerClient = {}) {
    return {
      sni: client.sni ?? "",
      clientHost: client.host ?? "",
      alpn: client.alpn?.join(",") ?? "",
      fingerprint: client.fingerprint ?? "",
      allowInsecure: client.allow_insecure ?? false,
      encryption: client.encryption ?? "",
      ports: client.ports ?? "",
      hopInterval: String(client.hop_interval ?? ""),
      clientUpMbps: String(client.up_mbps ?? ""),
      clientDownMbps: String(client.down_mbps ?? ""),
      multiplexing: client.multiplexing ?? "",
      entryTls: client.entry_tls ?? false,
      noEch: client.no_ech ?? false,
    }
  }

  with(patch: Partial<ServerFields>): ServerForm {
    return new ServerForm({ ...this.fields, ...patch }, this.own)
  }

  // 设为 parent 的子节点。协议与服务端配置只用来判断哪些客户端参数适用
  withParent(parent: ServerDetail): ServerForm {
    const own = this.isChild ? this.own : this.fields
    const fields = {
      ...this.fields,
      parentId: parent.id,
      protocol: parent.protocol,
      ...ServerForm.configFields(parent.config),
      ...ServerForm.clientFields({
        ...parent.client,
        // 留空沿用父节点的 SNI；端口属于各自的地址，不能沿用
        sni: "",
        ports: "",
        hop_interval: null,
        encryption: "",
        entry_tls: this.fields.entryTls,
        no_ech: this.fields.noEch,
      }),
    }
    return new ServerForm(fields, own)
  }

  // 恢复为独立节点，只保留子节点也能填写的基本信息。原本就是子节点的没有自己的配置，使用默认值，不能带入父节点的密钥
  withoutParent(): ServerForm {
    const { name, host, port, tags, groupIds, visible, enabled } = this.fields
    return new ServerForm({
      ...(this.own ?? ServerForm.from().fields),
      name,
      host,
      port,
      tags,
      groupIds,
      visible,
      enabled,
    })
  }

  static streamTypes(protocol: Protocol, tlsType: string): string[] {
    switch (protocol) {
      case "vmess":
      case "trojan":
      case "vless": {
        const xhttp = protocol === "vless" ? ["xhttp"] : []
        if (tlsType === "reality") return ["tcp", "grpc", ...xhttp]
        const h2 = tlsType === "tls" ? ["h2"] : []
        return ["tcp", "ws", "grpc", ...xhttp, ...h2, "http"]
      }
      case "shadowsocks":
      case "hysteria":
      case "anytls":
      case "mieru":
      case "socks":
        return []
      default:
        return protocol satisfies never
    }
  }

  static tlsTypes(protocol: Protocol): string[] {
    switch (protocol) {
      case "vmess":
      case "socks":
        return ["none", "tls"]
      case "vless":
        return ["none", "tls", "reality"]
      case "trojan":
      case "anytls":
        return ["tls", "reality"]
      case "shadowsocks":
      case "hysteria":
      case "mieru":
        return []
      default:
        return protocol satisfies never
    }
  }

  static obfsTypes(protocol: Protocol): string[] {
    switch (protocol) {
      case "shadowsocks":
        return ["plain", "simple_obfs_http", "simple_obfs_tls"]
      case "hysteria":
        return ["plain", "salamander"]
      case "vmess":
      case "vless":
      case "trojan":
      case "anytls":
      case "mieru":
      case "socks":
        return []
      default:
        return protocol satisfies never
    }
  }

  get isChild(): boolean {
    return this.fields.parentId !== null
  }

  get usesReality(): boolean {
    return this.fields.tlsType === "reality"
  }

  // 父节点没有使用 TLS 时，子节点的入口可以另外提供。TCP 传输上的 Flow 会绕过外层 TLS
  get canUseEntryTls(): boolean {
    const { tlsType, streamType, flow } = this.fields
    return (
      this.isChild &&
      tlsType === "none" &&
      !(streamType === "tcp" && flow !== "")
    )
  }

  get usesEntryTls(): boolean {
    return this.canUseEntryTls && this.fields.entryTls
  }

  // 父节点改变后已有的设置可能不再适用，仍然显示并提交，由接口指出原因
  get showsEntryTls(): boolean {
    return this.isChild && (this.canUseEntryTls || this.fields.entryTls)
  }

  get showsNoEch(): boolean {
    return this.isChild && (this.fields.echKey !== "" || this.fields.noEch)
  }

  // 客户端用证书验证所连接的服务器，按 SNI 校验。Reality 不属于这种情况
  get usesTls(): boolean {
    const { protocol, tlsType } = this.fields
    return protocol === "hysteria" || tlsType === "tls" || this.usesEntryTls
  }

  get usesSni(): boolean {
    return this.usesTls || this.usesReality
  }

  get usesPath(): boolean {
    return ["ws", "h2", "http"].includes(this.fields.streamType)
  }

  get usesFlow(): boolean {
    const { protocol, streamType, tlsType } = this.fields
    return (
      protocol === "vless" &&
      ((streamType === "tcp" && tlsType !== "none") || this.usesEncryption)
    )
  }

  get usesEncryption(): boolean {
    const { protocol, decryption } = this.fields
    return protocol === "vless" && !["", "none"].includes(decryption.trim())
  }

  get usesEch(): boolean {
    return this.usesTls && this.fields.protocol !== "socks"
  }

  get usesFingerprint(): boolean {
    const { protocol } = this.fields
    return this.usesSni && protocol !== "hysteria" && protocol !== "socks"
  }

  get usesAlpn(): boolean {
    return (
      this.usesTls &&
      this.usesFingerprint &&
      ["", "tcp", "xhttp"].includes(this.fields.streamType)
    )
  }

  // 只有 Shadowsocks 2022 需要服务端密码，其他加密方式只用用户密码
  get usesServerPassword(): boolean {
    const { protocol, cipher } = this.fields
    return protocol === "shadowsocks" && cipher.startsWith("2022-")
  }

  toInput(): ServerInput {
    const { fields } = this
    return {
      node_id: this.isChild ? null : ServerForm.optionalNumber(fields.nodeId),
      parent_id: fields.parentId,
      machine_id: this.isChild ? null : fields.machineId,
      name: fields.name.trim(),
      protocol: fields.protocol,
      host: fields.host.trim(),
      port: Number(fields.port),
      rate_percent: Rate.parse(fields.rate),
      rate_ranges: fields.rateRanges.map(({ start, end, rate }) => ({
        start,
        end,
        rate_percent: Rate.parse(rate),
      })),
      speed_limit: ServerForm.optionalNumber(fields.speedLimit),
      visible: fields.visible,
      enabled: fields.enabled,
      tags: fields.tags,
      group_ids: fields.groupIds,
      traffic_limit:
        fields.trafficLimit.trim() === ""
          ? null
          : Traffic.parseGigabytes(fields.trafficLimit),
      stop_on_limit: fields.trafficLimit.trim() !== "" && fields.stopOnLimit,
      traffic_reset_day: ServerForm.optionalNumber(fields.trafficResetDay),
      // 子节点使用父节点的服务端配置
      config: this.isChild ? { port: Number(fields.nodePort) } : this.config(),
      client: this.client(),
    }
  }

  private client(): ServerClient {
    const { fields } = this
    return {
      ports: fields.ports.trim(),
      ...(this.usesSni && { sni: fields.sni.trim() }),
      ...(this.usesTls && { allow_insecure: fields.allowInsecure }),
      ...(this.usesFingerprint && { fingerprint: fields.fingerprint }),
      ...(this.usesAlpn && {
        alpn: fields.alpn === "" ? [] : fields.alpn.split(","),
      }),
      ...(this.usesPath && { host: fields.clientHost.trim() }),
      // 子节点始终使用父节点的 encryption，接口不接受单独填写
      ...(this.usesEncryption &&
        !this.isChild && { encryption: fields.encryption.trim() }),
      ...(fields.protocol === "hysteria" && {
        hop_interval:
          fields.ports.trim() === ""
            ? null
            : ServerForm.optionalNumber(fields.hopInterval),
        up_mbps: ServerForm.optionalNumber(fields.clientUpMbps),
        down_mbps: ServerForm.optionalNumber(fields.clientDownMbps),
      }),
      ...(fields.protocol === "mieru" && { multiplexing: fields.multiplexing }),
      ...(this.isChild && fields.entryTls && { entry_tls: true }),
      ...(this.isChild && fields.noEch && { no_ech: true }),
    }
  }

  // 只提交当前协议与传输方式用到的字段，多余字段会被接口拒绝
  private config(): ServerConfig {
    const { fields } = this
    const port = Number(fields.nodePort)
    switch (fields.protocol) {
      case "vmess":
      case "trojan":
        return { port, ...this.stream(), ...this.tls() }
      case "vless":
        return {
          port,
          ...this.stream(),
          ...this.tls(),
          flow: this.usesFlow ? fields.flow : "",
          decryption: fields.decryption.trim(),
        }
      case "shadowsocks":
        return {
          port,
          cipher: fields.cipher,
          ...(this.usesServerPassword && { password: fields.password.trim() }),
          obfs: fields.obfs,
          ...(fields.obfs !== "plain" && {
            host: fields.obfsHost.trim(),
          }),
          ...(fields.obfs === "simple_obfs_http" && {
            path: fields.path.trim(),
          }),
        }
      case "hysteria":
        return {
          port,
          ech_key: fields.echKey.trim(),
          obfs: fields.obfs,
          ...(fields.obfs === "salamander" && {
            obfs_password: fields.obfsPassword.trim(),
          }),
          up_mbps: ServerForm.optionalNumber(fields.upMbps),
          down_mbps: ServerForm.optionalNumber(fields.downMbps),
        }
      case "anytls":
        return {
          port,
          ...this.tls(),
          padding_scheme: FormValues.splitLines(fields.paddingScheme),
        }
      case "mieru":
        return {
          port,
          transport: fields.transport,
          traffic_pattern: fields.trafficPattern.trim(),
        }
      case "socks":
        return { port, ...this.tls() }
      default:
        return fields.protocol satisfies never
    }
  }

  private stream(): Partial<ServerConfig> {
    const { fields } = this
    return {
      stream_type: fields.streamType,
      ...(this.usesPath && { path: fields.path.trim() }),
      ...(fields.streamType === "grpc" && {
        service_name: fields.serviceName.trim(),
      }),
      ...(fields.streamType === "xhttp" && {
        xhttp_settings: {
          host: fields.xhttpHost.trim(),
          path: fields.xhttpPath.trim(),
          mode: fields.xhttpMode,
          extra: this.extra(),
        },
      }),
    }
  }

  private extra(): Record<string, unknown> | undefined {
    const text = this.fields.xhttpExtra.trim()
    if (text === "") return undefined
    try {
      const extra: unknown = JSON.parse(text)
      if (
        typeof extra === "object" &&
        extra !== null &&
        !Array.isArray(extra)
      ) {
        return extra as Record<string, unknown>
      }
    } catch {
      // 与不是对象的情况一样处理
    }
    throw new ApiError(0, "invalid", t("XHTTP 附加参数应为 JSON 对象"))
  }

  private tls(): Partial<ServerConfig> {
    const { fields } = this
    return {
      tls_type: fields.tlsType,
      ...(this.usesEch && { ech_key: fields.echKey.trim() }),
      ...(this.usesReality && {
        server_names: FormValues.splitLines(fields.serverNames),
        private_key: fields.privateKey.trim(),
        short_ids: FormValues.splitLines(fields.shortIds),
        dest: fields.dest.trim(),
      }),
    }
  }

  // 已选项不在当前协议的范围内时取第一项
  private static normalize(fields: ServerFields): ServerFields {
    const pick = (value: string, options: string[]) =>
      options.includes(value) ? value : (options[0] ?? "")
    const tlsType = pick(fields.tlsType, ServerForm.tlsTypes(fields.protocol))
    return {
      ...fields,
      tlsType,
      streamType: pick(
        fields.streamType,
        ServerForm.streamTypes(fields.protocol, tlsType)
      ),
      obfs: pick(fields.obfs, ServerForm.obfsTypes(fields.protocol)),
      // Reality 必须使用 uTLS 指纹
      fingerprint:
        tlsType === "reality" && fields.fingerprint === "none"
          ? ""
          : fields.fingerprint,
    }
  }

  private static optionalNumber(text: string): number | null {
    return text.trim() === "" ? null : Number(text)
  }
}
