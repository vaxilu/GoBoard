import { FormModal } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  InputField,
  MaskedSecretField,
  SelectField,
} from "@goboard/shared/components/fields"
import type { FormValues } from "@goboard/shared/lib/form-values"
import { msg, t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import {
  outboundsApi,
  type Outbound,
  type OutboundSettings,
  type OutboundType,
} from "../api/routes"

type Part =
  | "auth"
  | "cipher"
  | "password"
  | "uuid"
  | "transport"
  | "security"
  | "reality"
  | "obfs"
  | "tls"

// parts 是该类型用到的参数，security 可以选择是否开启 TLS，tls 始终开启
export const outboundTypes: Record<
  OutboundType,
  { label: string; parts: Part[] }
> = {
  socks: { label: "SOCKS5", parts: ["auth"] },
  http: { label: "HTTP", parts: ["auth"] },
  ss: { label: "Shadowsocks", parts: ["cipher", "password"] },
  trojan: { label: "Trojan", parts: ["password", "tls"] },
  vmess: { label: "VMess", parts: ["uuid", "transport", "security"] },
  vless: {
    label: msg("VLESS（需要 soga 3.0）"),
    parts: ["uuid", "transport", "security", "reality"],
  },
  anytls: { label: msg("AnyTLS（需要 soga 3.0）"), parts: ["password", "tls"] },
  hysteria2: {
    label: msg("Hysteria2（需要 soga 3.0）"),
    parts: ["password", "obfs", "tls"],
  },
}

const ciphers = ["aes-128-gcm", "aes-256-gcm", "chacha20-ietf-poly1305"]
// soga 2.x 不支持
const ciphers2022 = ["2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm"]

const code = {
  className: "font-mono",
  autoCapitalize: "none",
  autoComplete: "off",
  spellCheck: false,
}

type Security = "none" | "tls" | "reality"

export function OutboundModal({
  outbound,
  onDone,
  onClose,
}: {
  outbound?: Outbound
  onDone: () => void
  onClose: () => void
}) {
  const [type, setType] = useState<OutboundType>(outbound?.type ?? "socks")
  const { parts } = outboundTypes[type]
  const has = (part: Part) => parts.includes(part)
  // 更换类型后不沿用原有参数
  const old: Partial<OutboundSettings> =
    outbound?.type === type ? outbound.settings : {}
  const [network, setNetwork] = useState(outbound?.settings.network ?? "tcp")
  const [chosen, setSecurity] = useState<Security>(
    outbound?.settings.reality_public_key
      ? "reality"
      : outbound?.settings.tls
        ? "tls"
        : "none"
  )
  // soga 的 gRPC 传输必须开启 TLS
  const needsTls = has("transport") && network === "grpc"
  const allowed = {
    none: !needsTls,
    tls: true,
    reality: has("reality") && network !== "ws",
  }
  const security: Security = has("security")
    ? allowed[chosen]
      ? chosen
      : needsTls
        ? "tls"
        : "none"
    : has("tls")
      ? "tls"
      : "none"

  // 没有显示的参数为空，后端按类型检查
  const settings = (values: FormValues): OutboundSettings => ({
    server: values.text("server"),
    port: values.number("port"),
    username: values.text("username"),
    password: values.text("password"),
    uuid: values.text("uuid"),
    cipher: values.text("cipher"),
    flow: values.text("flow"),
    network: has("transport") ? network : "",
    ws_path: values.text("ws_path"),
    service_name: values.text("service_name"),
    tls: security !== "none",
    sni: values.text("sni"),
    skip_cert_verify: values.checked("skip_cert_verify"),
    reality_public_key: values.text("reality_public_key"),
    reality_short_id: values.text("reality_short_id"),
    obfs_param: values.text("obfs_param"),
  })

  return (
    <FormModal
      title={outbound ? t("编辑出站") : t("新建出站")}
      className="max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const input = {
          name: values.text("name"),
          type,
          settings: settings(values),
        }
        if (outbound) await outboundsApi.update(outbound.id, input)
        else await outboundsApi.create(input)
        onDone()
      }}
    >
      <InputField
        label={t("名称")}
        name="name"
        defaultValue={outbound?.name}
        maxLength={64}
        required
      />
      <SelectField
        label={t("类型")}
        value={type}
        onChange={(event) => setType(event.target.value as OutboundType)}
      >
        {Object.entries(outboundTypes).map(([value, { label }]) => (
          <option key={value} value={value}>
            {t(label)}
          </option>
        ))}
      </SelectField>
      <InputField
        label={t("服务器地址")}
        name="server"
        defaultValue={outbound?.settings.server}
        placeholder="proxy.example.com"
        {...code}
        required
      />
      <InputField
        label={t("端口")}
        name="port"
        type="number"
        min={1}
        max={65535}
        defaultValue={outbound?.settings.port}
        required
      />
      {/* 更换类型时重新填入默认值 */}
      <div key={type} className="contents">
        {has("auth") && (
          <>
            <InputField
              label={t("用户名")}
              name="username"
              defaultValue={old.username}
              placeholder={t("可留空")}
              {...code}
            />
            <MaskedSecretField
              label={t("密码")}
              name="password"
              defaultValue={old.password}
              placeholder={t("可留空")}
            />
          </>
        )}
        {has("cipher") && (
          <SelectField
            label={t("加密方式")}
            name="cipher"
            defaultValue={old.cipher}
          >
            {ciphers.map((cipher) => (
              <option key={cipher}>{cipher}</option>
            ))}
            {ciphers2022.map((cipher) => (
              <option key={cipher} value={cipher}>
                {t("{{name}}（需要 soga 3.0）", { name: cipher })}
              </option>
            ))}
          </SelectField>
        )}
        {has("password") && (
          <MaskedSecretField
            label={t("密码")}
            name="password"
            defaultValue={old.password}
            required
          />
        )}
        {has("uuid") && (
          <MaskedSecretField
            label="UUID"
            name="uuid"
            defaultValue={old.uuid}
            required
          />
        )}
        {has("transport") && (
          <SelectField
            label={t("传输方式")}
            value={network}
            onChange={(event) => setNetwork(event.target.value)}
          >
            <option value="tcp">TCP</option>
            <option value="ws">WebSocket</option>
            <option value="grpc">gRPC</option>
          </SelectField>
        )}
        {has("transport") && network === "ws" && (
          <InputField
            label={t("路径")}
            name="ws_path"
            defaultValue={old.ws_path ?? "/"}
            {...code}
            required
          />
        )}
        {has("transport") && network === "grpc" && (
          <InputField
            label={t("gRPC 服务名")}
            name="service_name"
            defaultValue={old.service_name}
            {...code}
            required
          />
        )}
        {has("security") && (
          <SelectField
            label={t("传输层安全")}
            value={security}
            onChange={(event) => setSecurity(event.target.value as Security)}
          >
            {allowed.none && <option value="none">{t("无")}</option>}
            <option value="tls">TLS</option>
            {allowed.reality && <option value="reality">Reality</option>}
          </SelectField>
        )}
        {has("reality") && network === "tcp" && security !== "none" && (
          <SelectField label={t("流控")} name="flow" defaultValue={old.flow}>
            <option value="">{t("无")}</option>
            <option>xtls-rprx-vision</option>
          </SelectField>
        )}
        {has("obfs") && (
          <MaskedSecretField
            label={t("混淆密码")}
            name="obfs_param"
            minLength={4}
            defaultValue={old.obfs_param}
            placeholder={t("可留空")}
          />
        )}
        {security === "reality" && (
          <>
            <InputField
              label={t("Reality 公钥")}
              name="reality_public_key"
              defaultValue={old.reality_public_key}
              {...code}
              required
            />
            <InputField
              label={t("Short ID（可留空）")}
              name="reality_short_id"
              defaultValue={old.reality_short_id}
              {...code}
            />
          </>
        )}
        {security !== "none" && (
          <InputField
            label="SNI"
            name="sni"
            defaultValue={old.sni}
            placeholder={
              security === "reality" ? "www.example.com" : t("可留空")
            }
            {...code}
            required={security === "reality"}
          />
        )}
        {security === "tls" && (
          <CheckboxField
            label={t("跳过证书验证")}
            name="skip_cert_verify"
            defaultChecked={old.skip_cert_verify}
          />
        )}
      </div>
    </FormModal>
  )
}
