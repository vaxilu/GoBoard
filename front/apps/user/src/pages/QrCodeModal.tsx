import { CopyButton } from "@goboard/shared/components/copy-button"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { SelectField } from "@goboard/shared/components/fields"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { msg, t } from "@goboard/shared/lib/i18n"
import { protocolNames } from "@goboard/shared/lib/protocol"
import { QRCodeSVG } from "qrcode.react"
import { useState } from "react"

import { serversApi } from "../api/servers"
import { useSiteConfig } from "../site-config"

// 键为订阅地址的 flag 参数，空表示由客户端自动识别
const formats: Record<string, string> = {
  "": msg("自动识别"),
  links: msg("通用链接"),
  meta: "Clash Meta",
  clash: "Clash",
  stash: "Stash",
  "sing-box": "sing-box",
  shadowrocket: "Shadowrocket",
  quantumult: "Quantumult X",
  loon: "Loon",
  surge: "Surge",
  surfboard: "Surfboard",
  sip008: "Shadowsocks (SIP008)",
}

export function QrCodeModal({
  url,
  onClose,
}: {
  url: string
  onClose: () => void
}) {
  const [flag, setFlag] = useState("")
  const [types, setTypes] = useState("")
  // 只列出用户有的协议。加载失败时仍可使用全部协议的地址
  const { data } = useQuery((signal) => serversApi.list(signal))
  const protocols = [
    ...new Set(data?.servers.map(({ protocol }) => protocol)),
  ].sort()

  const logo = useSiteConfig()?.logo_url

  const target = new URL(url)
  if (flag) target.searchParams.set("flag", flag)
  if (types) target.searchParams.set("types", types)

  return (
    <Modal title={t("订阅二维码")} className="max-w-md" onClose={onClose}>
      <ModalBody className="grid content-start gap-4">
        <div className="grid grid-cols-2 gap-3">
          <SelectField
            label={t("格式")}
            value={flag}
            onChange={(event) => setFlag(event.target.value)}
          >
            {Object.entries(formats).map(([value, label]) => (
              <option key={value} value={value}>
                {t(label)}
              </option>
            ))}
          </SelectField>
          <SelectField
            label={t("协议")}
            value={types}
            onChange={(event) => setTypes(event.target.value)}
          >
            <option value="">{t("全部")}</option>
            {protocols.map((protocol) => (
              <option key={protocol} value={protocol}>
                {protocolNames[protocol]}
              </option>
            ))}
          </SelectField>
        </div>
        {/* 深色模式下仍用黑码白底，否则部分客户端无法识别 */}
        <QRCodeSVG
          value={target.href}
          title={t("订阅地址二维码")}
          size={256}
          marginSize={4}
          // 图标会盖住一部分码块，需要最高的纠错级别
          level={logo ? "H" : "M"}
          imageSettings={
            logo
              ? { src: logo, width: 48, height: 48, excavate: true }
              : undefined
          }
          className="h-auto max-h-[50dvh] w-full max-w-72 justify-self-center rounded-lg"
        />
        <p
          dir="ltr"
          className="rounded-lg bg-muted p-3 font-mono text-sm break-all select-all"
        >
          {target.href}
        </p>
        <div className="justify-self-center">
          <CopyButton text={target.href} label={t("复制")} />
        </div>
      </ModalBody>
    </Modal>
  )
}
