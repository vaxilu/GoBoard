import { Button } from "@goboard/shared/components/button"
import {
  FormModal,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  FormError,
  InputField,
  SecretField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { QueryView } from "@goboard/shared/components/query-view"
import { TagsField } from "@goboard/shared/components/tags-field"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { msg, t } from "@goboard/shared/lib/i18n"
import { protocolNames, type Protocol } from "@goboard/shared/lib/protocol"
import { ArrowRight, ChevronDown, Plus, Sparkles, Trash2 } from "lucide-react"
import { useEffect, useRef, useState, type ReactNode } from "react"

import { groupsApi, type Group } from "../api/groups"
import type { Machine } from "../api/machines"
import {
  serversApi,
  type GeneratedKeys,
  type KeyKind,
  type ServerDetail,
  type ServerSummary,
} from "../api/servers"
import {
  ServerForm,
  type RateRangeFields,
  type ServerFields,
} from "../server-form"

const optionLabels: Record<string, string> = {
  tcp: "TCP",
  ws: "WebSocket",
  grpc: "gRPC",
  xhttp: "XHTTP",
  h2: "HTTP/2",
  http: msg("HTTP（需要 soga 3.0）"),
  none: msg("无"),
  tls: "TLS",
  reality: "Reality",
  plain: msg("无"),
  simple_obfs_http: "simple-obfs HTTP",
  simple_obfs_tls: "simple-obfs TLS",
  salamander: "Salamander",
  UDP: msg("UDP（需要 soga 3.0）"),
}

const ciphers = [
  "2022-blake3-aes-128-gcm",
  "2022-blake3-aes-256-gcm",
  "aes-128-gcm",
  "aes-192-gcm",
  "aes-256-gcm",
  "chacha20-ietf-poly1305",
]

const xhttpModes = ["auto", "packet-up", "stream-up", "stream-one"]

const fingerprints = [
  "chrome",
  "firefox",
  "safari",
  "ios",
  "android",
  "edge",
  "360",
  "qq",
  "random",
  "randomized",
]

const multiplexing: Record<string, string> = {
  MULTIPLEXING_OFF: msg("关闭"),
  MULTIPLEXING_LOW: msg("低"),
  MULTIPLEXING_MIDDLE: msg("中"),
  MULTIPLEXING_HIGH: msg("高"),
}

const code = {
  className: "font-mono",
  autoCapitalize: "none",
  autoComplete: "off",
  spellCheck: false,
}

const optional = (example: string) => t("可留空，例如 {{example}}", { example })

interface ServerFormProps {
  groups: Group[]
  machines: Machine[]
  servers: ServerSummary[]
  onGroupCreated: () => void
  // 新建时传入新节点的 ID，编辑时不传
  onDone: (createdId?: number) => void
  onClose: () => void
}

export function ServerFormModal({
  id,
  ...props
}: ServerFormProps & { id?: number }) {
  return id === undefined ? (
    <ServerEditor {...props} />
  ) : (
    <ExistingServer id={id} {...props} />
  )
}

function ExistingServer({ id, ...props }: ServerFormProps & { id: number }) {
  const server = useQuery((signal) => serversApi.get(id, signal))

  if (server.data) return <ServerEditor server={server.data} {...props} />
  return (
    <Modal title={t("编辑节点")} className="max-w-3xl" onClose={props.onClose}>
      <ModalBody>
        <QueryView query={server}>{() => null}</QueryView>
      </ModalBody>
    </Modal>
  )
}

type TextField = {
  [Key in keyof ServerFields]: ServerFields[Key] extends string ? Key : never
}[keyof ServerFields]

interface EditorProps {
  form: ServerForm
  set: (patch: Partial<ServerFields>) => void
  bind: (name: Exclude<TextField, "protocol">) => BoundProps
  // 最近一次保存失败的原因
  failure: string
}

function ServerEditor({
  server,
  groups,
  machines,
  servers,
  onGroupCreated,
  onDone,
  onClose,
}: ServerFormProps & { server?: ServerDetail }) {
  const [form, setForm] = useState(() => ServerForm.from(server))
  const [failure, setFailure] = useState("")
  const parenting = useAction()
  const { fields } = form
  const set = (patch: Partial<ServerFields>) =>
    setForm((form) => form.with(patch))
  const bind: EditorProps["bind"] = (name) => ({
    value: fields[name],
    onChange: (event) => set({ [name]: event.target.value }),
  })
  const editor = { form, set, bind, failure }

  const isParent = servers.some(({ parent_id }) => parent_id === server?.id)
  const parents = servers.filter(
    ({ id, parent_id }) => parent_id === null && id !== server?.id
  )

  function selectParent(value: string) {
    if (value === "") return setForm((form) => form.withoutParent())
    void parenting.run(async () => {
      const parent = await serversApi.get(Number(value))
      setForm((form) => form.withParent(parent))
    })
  }

  return (
    <FormModal
      title={server ? t("编辑节点") : t("新建节点")}
      className="max-w-3xl"
      onClose={onClose}
      onSubmit={async (values) => {
        setFailure("")
        try {
          const input = form.with({ tags: values.list("tags") }).toInput()
          if (server) {
            await serversApi.update(server.id, input)
            onDone()
          } else {
            const { id } = await serversApi.create(input)
            onDone(id)
          }
        } catch (error) {
          setFailure(ApiError.messageOf(error))
          throw error
        }
      }}
    >
      <InputField label={t("名称")} maxLength={64} required {...bind("name")} />
      {parents.length > 0 && !isParent && (
        <div className="grid content-start gap-2">
          <SelectField
            label={t("父节点")}
            value={fields.parentId ?? ""}
            disabled={parenting.pending}
            onChange={(event) => selectParent(event.target.value)}
          >
            <option value="">{t("无，独立对接 soga")}</option>
            {parents.map(({ id, name }) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </SelectField>
          <FormError>{parenting.error}</FormError>
        </div>
      )}
      {form.isChild ? (
        <p className="text-sm text-muted-foreground sm:col-span-2">
          {t(
            "子节点使用父节点的协议、监听端口和倍率，流量计入父节点；这里只设置名称、地址和客户端参数。"
          )}
        </p>
      ) : (
        <SelectField
          label={t("协议")}
          value={fields.protocol}
          onChange={(event) =>
            set({ protocol: event.target.value as Protocol })
          }
        >
          {Object.entries(protocolNames).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </SelectField>
      )}
      <InputField
        label={t("连接地址")}
        placeholder="hk1.example.com"
        autoCapitalize="none"
        autoComplete="off"
        spellCheck={false}
        required
        {...bind("host")}
      />
      {form.isChild ? (
        <PortField label={t("连接端口")} {...bind("port")} />
      ) : (
        <>
          <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-end gap-2">
            <PortField label={t("连接端口")} {...bind("port")} />
            <Button
              variant="outline"
              size="icon"
              aria-label={t("监听端口使用连接端口")}
              title={t("监听端口使用连接端口")}
              disabled={fields.port === fields.nodePort}
              onClick={() => set({ nodePort: fields.port })}
            >
              <ArrowRight className="rtl:rotate-180" />
            </Button>
            <PortField label={t("监听端口")} {...bind("nodePort")} />
          </div>
          <RateField label={t("倍率")} {...bind("rate")} />
          {machines.length > 0 && (
            <SelectField
              label={t("机器", { context: "item" })}
              value={fields.machineId ?? ""}
              onChange={({ target }) =>
                set({
                  machineId: target.value === "" ? null : Number(target.value),
                })
              }
            >
              <option value="">{t("无")}</option>
              {machines.map(({ id, name }) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </SelectField>
          )}
        </>
      )}
      <TagsField
        label={t("标签")}
        name="tags"
        maxLength={64}
        defaultValues={fields.tags}
      />
      <div className="flex flex-wrap items-end gap-x-6">
        <CheckboxField
          label={t("启用")}
          checked={fields.enabled}
          onChange={(event) => set({ enabled: event.target.checked })}
        />
        <CheckboxField
          label={t("对用户显示")}
          checked={fields.visible}
          onChange={(event) => set({ visible: event.target.checked })}
        />
      </div>

      <Section title={t("权限组")}>
        {groups.length > 0 && (
          <div className="grid gap-x-4 sm:col-span-2 sm:grid-cols-2">
            {groups.map((group) => (
              <CheckboxField
                key={group.id}
                label={group.name}
                checked={fields.groupIds.includes(group.id)}
                onChange={(event) =>
                  set({
                    groupIds: event.target.checked
                      ? [...fields.groupIds, group.id]
                      : fields.groupIds.filter((id) => id !== group.id),
                  })
                }
              />
            ))}
          </div>
        )}
        <NewGroup
          onCreated={(id) => {
            setForm((form) =>
              form.with({ groupIds: [...form.fields.groupIds, id] })
            )
            onGroupCreated()
          }}
        />
      </Section>

      {!form.isChild && (
        <>
          <ProtocolSection {...editor} />
          <AdvancedSection {...editor} />
        </>
      )}
      <ClientSection {...editor} />
      {!form.isChild && (
        <>
          <RateRangesSection {...editor} />
          <LimitSection {...editor} existing={server !== undefined} />
        </>
      )}
    </FormModal>
  )
}

function NewGroup({ onCreated }: { onCreated: (id: number) => void }) {
  const [name, setName] = useState("")
  const { pending, error, run } = useAction()
  const create = () =>
    void run(async () => {
      const { id } = await groupsApi.create({ name: name.trim() })
      setName("")
      onCreated(id)
    })
  const ready = name.trim() !== "" && !pending

  return (
    <div className="grid gap-2 sm:col-span-2">
      <div className="flex items-end gap-2">
        <InputField
          fieldClassName="flex-1"
          label={t("新权限组名称")}
          maxLength={64}
          value={name}
          onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => {
            // 回车新建权限组，不提交整个表单
            if (event.key !== "Enter" || event.nativeEvent.isComposing) return
            event.preventDefault()
            if (ready) create()
          }}
        />
        <Button variant="outline" disabled={!ready} onClick={create}>
          {t("新建权限组")}
        </Button>
      </div>
      <FormError>{error}</FormError>
    </div>
  )
}

// 协议、传输方式与握手所必需的参数
function ProtocolSection({ form, set, bind }: EditorProps) {
  const { fields } = form
  const reality = form.usesReality
  return (
    <Section title={t("协议配置")}>
      <OptionField
        label="TLS"
        options={ServerForm.tlsTypes(fields.protocol)}
        {...bind("tlsType")}
      />
      <OptionField
        label={t("传输方式")}
        options={ServerForm.streamTypes(fields.protocol, fields.tlsType)}
        labels={reality ? { grpc: msg("gRPC（需要 soga 3.0）") } : undefined}
        {...bind("streamType")}
      />
      {form.usesPath && (
        <InputField
          label={t("传输路径")}
          placeholder="/ws"
          required
          {...code}
          {...bind("path")}
        />
      )}
      {fields.streamType === "grpc" && (
        <InputField
          label={t("gRPC 服务名")}
          required
          {...code}
          {...bind("serviceName")}
        />
      )}
      {fields.streamType === "xhttp" && (
        <>
          <InputField
            label={t("XHTTP 路径")}
            placeholder="/xhttp"
            required
            {...code}
            {...bind("xhttpPath")}
          />
          <InputField
            label="XHTTP Host" // i18n-ignore
            placeholder={t("可留空")}
            {...code}
            {...bind("xhttpHost")}
          />
          <OptionField
            label={t("XHTTP 模式")}
            options={xhttpModes}
            {...bind("xhttpMode")}
          />
        </>
      )}
      {form.usesSni && (
        <InputField
          label="SNI"
          placeholder={reality ? t("留空使用第一个域名") : "hk1.example.com"}
          required={!reality}
          {...code}
          {...bind("sni")}
        />
      )}
      {form.usesFlow && (
        <SelectField
          label="Flow" // i18n-ignore
          {...bind("flow")}
        >
          <option value="">{t("无")}</option>
          <option value="xtls-rprx-vision">xtls-rprx-vision</option>
        </SelectField>
      )}
      {reality && (
        <>
          <InputField
            label={t("Reality 目标地址")}
            placeholder="www.example.com:443"
            required
            {...code}
            {...bind("dest")}
          />
          <Generated
            kind="reality"
            label={t("生成 Reality 私钥")}
            onDone={(keys) => set({ privateKey: keys.private_key })}
          >
            <SecretField
              label={t("Reality 私钥")}
              placeholder={t("留空自动生成")}
              {...bind("privateKey")}
            />
          </Generated>
          <TextareaField
            label={t("Reality 域名（每行一个）")}
            placeholder="www.example.com"
            required
            {...code}
            {...bind("serverNames")}
          />
          <Generated
            kind="short_id"
            label={t("生成 Short ID")}
            onDone={(keys) =>
              set({
                shortIds: `${fields.shortIds.trim()}\n${keys.short_id}`.trim(),
              })
            }
          >
            <TextareaField
              label={t("Short ID（每行一个）")}
              placeholder={t("留空自动生成")}
              {...code}
              {...bind("shortIds")}
            />
          </Generated>
        </>
      )}
      {fields.protocol === "shadowsocks" && (
        <SelectField
          label={t("加密方式")}
          value={fields.cipher}
          onChange={(event) =>
            // 不同加密方式的密钥长度不同，切换后重新生成
            set({ cipher: event.target.value, password: "" })
          }
        >
          {ciphers.map((cipher) => (
            <option key={cipher} value={cipher}>
              {cipher}
            </option>
          ))}
        </SelectField>
      )}
      {form.usesServerPassword && (
        <Generated
          kind="shadowsocks"
          param={fields.cipher}
          label={t("生成节点密码")}
          onDone={(keys) => set({ password: keys.password })}
        >
          <SecretField
            label={t("节点密码")}
            placeholder={t("留空自动生成")}
            {...bind("password")}
          />
        </Generated>
      )}
      <OptionField
        label={t("混淆")}
        options={ServerForm.obfsTypes(fields.protocol)}
        {...bind("obfs")}
      />
      {fields.obfs.startsWith("simple_obfs") && (
        <InputField
          label={t("混淆域名")}
          required
          {...code}
          {...bind("obfsHost")}
        />
      )}
      {fields.obfs === "simple_obfs_http" && (
        <InputField
          label={t("混淆路径")}
          placeholder={t("可留空")}
          {...code}
          {...bind("path")}
        />
      )}
      {fields.obfs === "salamander" && (
        <Generated
          kind="obfs_password"
          label={t("生成混淆密码")}
          onDone={(keys) => set({ obfsPassword: keys.obfs_password })}
        >
          <SecretField
            label={t("混淆密码")}
            placeholder={t("留空自动生成")}
            {...bind("obfsPassword")}
          />
        </Generated>
      )}
      {fields.protocol === "hysteria" && (
        <>
          <NumberField
            label={t("节点上行带宽")}
            max={1_000_000}
            suffix={t("Mbps")}
            placeholder={t("不限")}
            {...bind("upMbps")}
          />
          <NumberField
            label={t("节点下行带宽")}
            max={1_000_000}
            suffix={t("Mbps")}
            placeholder={t("不限")}
            {...bind("downMbps")}
          />
        </>
      )}
      {fields.protocol === "mieru" && (
        <OptionField
          label={t("传输方式")}
          options={["TCP", "UDP"]}
          {...bind("transport")}
        />
      )}
    </Section>
  )
}

// 大多数节点不需要的服务端参数
function AdvancedSection({ form, set, bind, failure }: EditorProps) {
  const { fields } = form
  const [outer, setOuter] = useState("")
  const vless = fields.protocol === "vless"
  const xhttp = fields.streamType === "xhttp"
  const anytls = fields.protocol === "anytls"
  const mieru = fields.protocol === "mieru"
  if (!form.usesEch && !vless && !xhttp && !anytls && !mieru) return null

  return (
    <FoldedSection
      // 切换协议后按新协议的内容决定是否展开
      key={fields.protocol}
      title={t("高级协议参数")}
      failure={failure}
      open={[
        form.usesEch && fields.echKey,
        vless && fields.decryption,
        xhttp && fields.xhttpExtra,
        anytls && fields.paddingScheme,
        mieru && fields.trafficPattern,
      ].some(Boolean)}
    >
      {vless && (
        <>
          <Generated
            kind="vless"
            label={t("生成 VLESS 加密密钥")}
            onDone={(keys) =>
              set({
                decryption: keys.decryption,
                encryption: keys.encryption,
              })
            }
          >
            <SecretField
              label="Decryption" // i18n-ignore
              placeholder={t("可留空")}
              {...bind("decryption")}
            />
          </Generated>
          {form.usesEncryption && (
            <InputField
              label="Encryption" // i18n-ignore
              placeholder={t("留空自动生成")}
              {...code}
              {...bind("encryption")}
            />
          )}
        </>
      )}
      {xhttp && (
        <TextareaField
          fieldClassName="sm:col-span-2"
          label={t("XHTTP 附加参数（JSON）")}
          placeholder={optional('{"xPaddingBytes": "100-1000"}')}
          rows={6}
          {...code}
          {...bind("xhttpExtra")}
        />
      )}
      {form.usesEch && (
        <>
          <Generated
            kind="ech"
            param={outer.trim()}
            label={t("生成 ECH 密钥")}
            onDone={(keys) => set({ echKey: keys.ech_key })}
          >
            <InputField
              label={t("ECH 外层域名")}
              placeholder="cover.example.com"
              {...code}
              value={outer}
              onChange={(event) => setOuter(event.target.value)}
            />
          </Generated>
          <TextareaField
            fieldClassName="sm:col-span-2"
            label={t("ECH 密钥")}
            placeholder={optional("-----BEGIN ECH KEYS-----")}
            rows={5}
            {...code}
            {...bind("echKey")}
          />
        </>
      )}
      {anytls && (
        <TextareaField
          fieldClassName="sm:col-span-2"
          label={t("填充方案（每行一条）")}
          placeholder={optional("stop=8")}
          rows={5}
          {...code}
          {...bind("paddingScheme")}
        />
      )}
      {mieru && (
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("流量模式（mieru 导出的 base64）")}
          placeholder={t("可留空")}
          {...code}
          {...bind("trafficPattern")}
        />
      )}
    </FoldedSection>
  )
}

// 只影响订阅内容的参数
function ClientSection({ form, set, bind, failure }: EditorProps) {
  const { fields } = form
  return (
    <FoldedSection
      title={t("客户端参数")}
      failure={failure}
      open={form.isChild}
    >
      {form.showsEntryTls && (
        <CheckboxField
          fieldClassName="sm:col-span-2"
          label={t("入口 TLS（由 CDN 或反向代理提供）")}
          checked={fields.entryTls}
          onChange={(event) => set({ entryTls: event.target.checked })}
        />
      )}
      {form.usesEntryTls && fields.protocol === "socks" && (
        <p className="text-sm text-muted-foreground sm:col-span-2">
          {t(
            "sing-box、Shadowrocket、v2rayN 和 v2rayNG 不显示该节点；SNI 与连接地址不同时，Clash 系列客户端可能也不显示。"
          )}
        </p>
      )}
      {form.isChild && form.usesSni && (
        <InputField
          label="SNI"
          placeholder={
            form.usesEntryTls ? "cdn.example.com" : t("留空沿用父节点")
          }
          required={form.usesEntryTls}
          {...code}
          {...bind("sni")}
        />
      )}
      {form.usesPath && (
        <InputField
          label="Host" // i18n-ignore
          placeholder={form.usesTls ? t("留空使用 SNI") : t("留空使用连接地址")}
          {...code}
          {...bind("clientHost")}
        />
      )}
      {form.usesFingerprint && (
        <SelectField label={t("uTLS 指纹")} {...bind("fingerprint")}>
          <option value="">{t("默认")}</option>
          {fingerprints.map((name) => (
            <option key={name} value={name}>
              {name}
            </option>
          ))}
          {!form.usesReality && <option value="none">{t("关闭")}</option>}
        </SelectField>
      )}
      {form.usesAlpn && (
        <SelectField
          label="ALPN" // i18n-ignore
          {...bind("alpn")}
        >
          <option value="">{t("默认")}</option>
          <option value="h2,http/1.1">h2, http/1.1</option>
          <option value="http/1.1,h2">http/1.1, h2</option>
          <option value="h2">h2</option>
          <option value="http/1.1">http/1.1</option>
        </SelectField>
      )}
      <InputField
        label={
          fields.protocol === "hysteria" ? t("端口跳跃范围") : t("连接端口范围")
        }
        placeholder={optional("20000-30000")}
        pattern="[0-9]{1,5}-[0-9]{1,5}"
        title={t("格式为 20000-30000")}
        {...code}
        {...bind("ports")}
      />
      {fields.protocol === "hysteria" && (
        <>
          <NumberField
            label={t("端口跳跃间隔")}
            min={5}
            max={3600}
            suffix={t("秒")}
            placeholder={t("默认")}
            disabled={fields.ports.trim() === ""}
            {...bind("hopInterval")}
          />
          <NumberField
            label={t("客户端上行带宽")}
            max={1_000_000}
            suffix={t("Mbps")}
            placeholder={t("自动")}
            {...bind("clientUpMbps")}
          />
          <NumberField
            label={t("客户端下行带宽")}
            max={1_000_000}
            suffix={t("Mbps")}
            placeholder={t("自动")}
            {...bind("clientDownMbps")}
          />
        </>
      )}
      {fields.protocol === "mieru" && (
        <SelectField label={t("多路复用")} {...bind("multiplexing")}>
          <option value="">{t("默认")}</option>
          {Object.entries(multiplexing).map(([value, label]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
      )}
      {form.usesTls && (
        <CheckboxField
          fieldClassName="self-end"
          label={t("允许不安全的证书")}
          checked={fields.allowInsecure}
          onChange={(event) => set({ allowInsecure: event.target.checked })}
        />
      )}
      {form.showsNoEch && (
        <CheckboxField
          fieldClassName="self-end"
          label={t("不使用 ECH")}
          checked={fields.noEch}
          onChange={(event) => set({ noEch: event.target.checked })}
        />
      )}
    </FoldedSection>
  )
}

function RateRangesSection({ form, set, failure }: EditorProps) {
  const { rateRanges } = form.fields
  const change = (index: number, patch: Partial<RateRangeFields>) =>
    set({
      rateRanges: rateRanges.map((range, i) =>
        i === index ? { ...range, ...patch } : range
      ),
    })

  return (
    <FoldedSection
      title={t("倍率时段（服务器时间）")}
      failure={failure}
      open={rateRanges.length > 0}
    >
      {rateRanges.map((range, index) => (
        <fieldset
          // 时段没有稳定标识，输入框都是受控的，用序号不会错位
          key={index}
          className="grid min-w-0 grid-cols-2 items-end gap-3 rounded-lg border p-3 sm:col-span-2 sm:grid-cols-[1fr_1fr_1fr_auto]"
        >
          <legend className="sr-only">
            {t("时段 {{number}}", { number: index + 1 })}
          </legend>
          <InputField
            label={t("开始时间")}
            type="time"
            className="appearance-none"
            required
            value={range.start}
            onChange={(event) => change(index, { start: event.target.value })}
          />
          <InputField
            label={t("结束时间")}
            type="time"
            className="appearance-none"
            required
            value={range.end}
            onChange={(event) => change(index, { end: event.target.value })}
          />
          <RateField
            label={t("时段倍率")}
            value={range.rate}
            onChange={(event) => change(index, { rate: event.target.value })}
          />
          <Button
            variant="outline"
            size="icon"
            className="justify-self-end"
            aria-label={t("删除时段 {{number}}", { number: index + 1 })}
            onClick={() =>
              set({ rateRanges: rateRanges.filter((_, i) => i !== index) })
            }
          >
            <Trash2 />
          </Button>
        </fieldset>
      ))}
      {rateRanges.length < 24 && (
        <Button
          variant="outline"
          className="justify-self-start"
          onClick={() =>
            set({
              rateRanges: [...rateRanges, { start: "", end: "", rate: "" }],
            })
          }
        >
          <Plus />
          {t("添加时段")}
        </Button>
      )}
    </FoldedSection>
  )
}

function LimitSection({
  form,
  set,
  bind,
  failure,
  existing,
}: EditorProps & { existing: boolean }) {
  const { fields } = form
  return (
    <FoldedSection
      title={t("限额与节点 ID")}
      failure={failure}
      open={Boolean(
        fields.speedLimit || fields.trafficLimit || fields.trafficResetDay
      )}
    >
      <NumberField
        label={t("节点限速")}
        min={1}
        max={1_000_000}
        suffix={t("Mbps")}
        placeholder={t("不限")}
        {...bind("speedLimit")}
      />
      <NumberField
        label={t("节点 ID")}
        min={1}
        max={2_147_483_647}
        placeholder={existing ? undefined : t("自动分配")}
        required={existing}
        {...bind("nodeId")}
      />
      <InputField
        label={t("节点流量限额")}
        type="number"
        inputMode="decimal"
        min={0}
        step="any"
        suffix={t("GB")}
        placeholder={t("不限")}
        {...bind("trafficLimit")}
      />
      <NumberField
        label={t("每月流量重置日")}
        min={1}
        max={31}
        suffix={t("日")}
        placeholder={t("不自动重置")}
        {...bind("trafficResetDay")}
      />
      {fields.trafficLimit.trim() !== "" && (
        <SelectField
          label={t("流量用尽后")}
          value={String(fields.stopOnLimit)}
          onChange={(event) =>
            set({ stopOnLimit: event.target.value === "true" })
          }
        >
          <option value="false">{t("对用户隐藏")}</option>
          <option value="true">{t("对用户隐藏并停止服务")}</option>
        </SelectField>
      )}
    </FoldedSection>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <fieldset className="grid min-w-0 gap-4 border-t pt-4 sm:col-span-2 sm:grid-cols-2">
      <legend className="float-left text-sm font-semibold sm:col-span-2">
        {title}
      </legend>
      {children}
    </fieldset>
  )
}

function FoldedSection({
  title,
  open: initial,
  failure,
  children,
}: {
  title: string
  open: boolean
  // 其中提到了本分区的某一项时展开
  failure: string
  children: ReactNode
}) {
  const [open, setOpen] = useState(initial)
  const details = useRef<HTMLDetailsElement>(null)

  useEffect(() => {
    const text = failure.toLowerCase()
    const labels = details.current!.querySelectorAll("label, summary")
    // 标签括号里的内容是补充说明，错误信息中没有
    const names = [...labels].map((label) =>
      label.textContent.split(/[（(]/)[0]!.trim().toLowerCase()
    )
    if (names.some((name) => name !== "" && text.includes(name))) setOpen(true)
  }, [failure])

  return (
    <details
      ref={details}
      className="group min-w-0 border-t pt-2 sm:col-span-2"
      open={open}
      onToggle={(event) => setOpen(event.currentTarget.open)}
      // 折叠时浏览器无法定位到其中填写有误的输入框，需要先展开
      onInvalidCapture={(event) => {
        event.currentTarget.open = true
      }}
    >
      <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-2 rounded-md text-sm font-semibold outline-none focus-visible:ring-3 focus-visible:ring-ring/60 compact:min-h-9 [&::-webkit-details-marker]:hidden">
        {title}
        <ChevronDown
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
        />
      </summary>
      <div className="grid gap-4 pt-2 pb-1 sm:grid-cols-2">{children}</div>
    </details>
  )
}

// 输入框右侧带生成按钮
function Generated({
  kind,
  param,
  label,
  onDone,
  children,
}: {
  kind: KeyKind
  param?: string
  label: string
  onDone: (keys: GeneratedKeys) => void
  children: ReactNode
}) {
  const [pending, setPending] = useState(false)

  async function generate() {
    setPending(true)
    try {
      onDone(await serversApi.generate(kind, param))
    } catch (error) {
      Toast.error(ApiError.messageOf(error))
    } finally {
      setPending(false)
    }
  }

  return (
    <div className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-end gap-2">
      {children}
      <Button
        variant="outline"
        size="icon"
        aria-label={label}
        title={label}
        disabled={pending}
        onClick={() => void generate()}
      >
        <Sparkles />
      </Button>
    </div>
  )
}

interface BoundProps {
  value: string
  onChange: (event: { target: { value: string } }) => void
}

function NumberField({
  min = 0,
  ...props
}: BoundProps & {
  label: string
  min?: number
  max?: number
  suffix?: string
  placeholder?: string
  required?: boolean
  disabled?: boolean
}) {
  return <InputField type="number" inputMode="numeric" min={min} {...props} />
}

function PortField(props: BoundProps & { label: string }) {
  return <NumberField min={1} max={65535} required {...props} />
}

function RateField(props: BoundProps & { label: string }) {
  return (
    <InputField
      type="number"
      inputMode="decimal"
      min={0}
      max={1000}
      step={0.01}
      suffix={t("倍")}
      required
      {...props}
    />
  )
}

function OptionField({
  label,
  options,
  labels,
  ...bound
}: BoundProps & {
  label: string
  options: string[]
  // 覆盖个别选项的名称
  labels?: Record<string, string>
}) {
  if (options.length === 0) return null
  return (
    <SelectField label={label} {...bound}>
      {options.map((option) => (
        <option key={option} value={option}>
          {t(labels?.[option] ?? optionLabels[option] ?? option)}
        </option>
      ))}
    </SelectField>
  )
}
