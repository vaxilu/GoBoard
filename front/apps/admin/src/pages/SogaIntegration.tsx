import { Button } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import {
  FormError,
  InputField,
  SecretField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Eye, EyeOff } from "lucide-react"
import { useState } from "react"

import {
  SogaConfig,
  type CertFields,
  type CertMode,
  type SogaParam,
} from "../soga-config"

const certModes: Record<CertMode, string> = {
  none: msg("不设置"),
  http: msg("自动申请（HTTP 验证，需要 80 端口）"),
  dns: msg("自动申请（DNS 验证）"),
  self: msg("自签名"),
  file: msg("证书文件"),
}

const code = {
  className: "font-mono",
  autoCapitalize: "none",
  autoComplete: "off",
  spellCheck: false,
}

// 对接 soga 所需的配置内容与安装命令，节点与机器共用
export function SogaIntegration({
  siteUrl,
  apiKey,
  configPath,
  configToken,
  target,
  usesTls,
  resetKeyDescription,
  onResetKey,
  onResetConfigToken,
}: {
  siteUrl: string
  apiKey: string
  configPath: "nodes" | "machines"
  configToken: string
  target: SogaParam[]
  usesTls: boolean
  resetKeyDescription: string
  onResetKey: () => Promise<void>
  onResetConfigToken: () => Promise<void>
}) {
  const [url, setUrl] = useState(`${siteUrl || window.location.origin}/soga/`)
  const [license, setLicense] = useState("")
  const [cert, setCert] = useState<CertFields>({
    mode: usesTls ? "http" : "none",
    domain: "",
    certFile: "",
    keyFile: "",
    provider: "",
    credentials: "",
  })
  // 开始填写后才显示错误
  const [touched, setTouched] = useState(false)
  const [visible, setVisible] = useState(false)
  const [confirming, setConfirming] = useState<"key" | "config">()

  const config = SogaConfig.forTarget({
    panelUrl: url,
    key: apiKey,
    configPath,
    configToken,
    target,
  })
    .withLicense(license)
    .withCert(cert)
  const shown = visible ? config : config.masked()
  const { problem } = config
  const bindCert = (name: Exclude<keyof CertFields, "mode">) => ({
    ...code,
    value: cert[name],
    onChange: (event: { target: { value: string } }) =>
      setCert({ ...cert, [name]: event.target.value }),
  })

  return (
    <section
      className="grid min-w-0 content-start gap-3"
      onChange={() => setTouched(true)}
    >
      <h2 className="font-medium">{t("soga 对接配置")}</h2>
      <InputField
        label={t("面板地址")}
        type="url"
        value={url}
        onChange={(event) => setUrl(event.target.value)}
      />
      <SecretField
        label={t("soga 授权码")}
        placeholder={t("可留空")}
        value={license}
        onChange={(event) => setLicense(event.target.value)}
      />
      <SelectField
        label={t("证书")}
        value={cert.mode}
        onChange={(event) =>
          setCert({ ...cert, mode: event.target.value as CertMode })
        }
      >
        {Object.entries(certModes).map(([value, label]) => (
          <option key={value} value={value}>
            {t(label)}
          </option>
        ))}
      </SelectField>
      {usesTls && (
        <p className="text-sm text-muted-foreground">
          {t("节点使用 TLS，需要设置证书。")}
        </p>
      )}
      {["http", "dns", "self"].includes(cert.mode) && (
        <InputField
          label={t("证书域名")}
          placeholder="hk1.example.com"
          {...bindCert("domain")}
        />
      )}
      {cert.mode === "dns" && (
        <>
          <InputField
            label={t("DNS 服务商")}
            placeholder="cloudflare"
            {...bindCert("provider")}
          />
          <TextareaField
            label={t("DNS 凭据（每行一条）")}
            placeholder="DNS_CF_Token=xxx"
            {...bindCert("credentials")}
          />
        </>
      )}
      {cert.mode === "file" && (
        <>
          <InputField
            label={t("证书文件路径")}
            placeholder="/etc/soga/cert.pem"
            {...bindCert("certFile")}
          />
          <InputField
            label={t("私钥文件路径")}
            placeholder="/etc/soga/key.pem"
            {...bindCert("keyFile")}
          />
        </>
      )}
      <Output title={t("安装命令")} text={shown.toInstallCommand()} />
      <Output title={t("配置文件")} text={shown.toFile()} />
      <FormError>{touched ? problem : undefined}</FormError>
      <div className="flex flex-wrap gap-2">
        {problem === undefined && (
          <>
            <CopyButton
              text={config.toInstallCommand()}
              label={t("复制安装命令")}
            />
            <CopyButton text={config.toFile()} label={t("复制配置")} />
          </>
        )}
        <Button variant="outline" onClick={() => setVisible(!visible)}>
          {visible ? <EyeOff /> : <Eye />}
          {visible ? t("隐藏密钥") : t("显示密钥")}
        </Button>
        <Button variant="destructive" onClick={() => setConfirming("key")}>
          {t("重置密钥")}
        </Button>
        <Button variant="destructive" onClick={() => setConfirming("config")}>
          {t("重置规则地址")}
        </Button>
      </div>
      {confirming === "key" && (
        <ConfirmDialog
          title={t("重置对接密钥？")}
          description={resetKeyDescription}
          confirmLabel={t("重置")}
          onClose={() => setConfirming(undefined)}
          onConfirm={async () => {
            await onResetKey()
            setConfirming(undefined)
          }}
        />
      )}
      {confirming === "config" && (
        <ConfirmDialog
          title={t("重置规则地址？")}
          description={t(
            "旧地址立即失效，在 soga 上更新配置前，路由与 DNS 规则不再更新。"
          )}
          confirmLabel={t("重置")}
          onClose={() => setConfirming(undefined)}
          onConfirm={async () => {
            await onResetConfigToken()
            setConfirming(undefined)
          }}
        />
      )}
    </section>
  )
}

function Output({ title, text }: { title: string; text: string }) {
  return (
    <figure className="grid min-w-0 gap-2">
      <figcaption className="text-sm leading-none font-medium">
        {title}
      </figcaption>
      <pre
        dir="ltr"
        className="rounded-lg bg-muted p-3 font-mono text-sm break-all whitespace-pre-wrap"
      >
        {text}
      </pre>
    </figure>
  )
}
