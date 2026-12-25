import { Button } from "@goboard/shared/components/button"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { SelectField } from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"
import { BookOpen } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { Link } from "react-router"

import type { PrivateConfig } from "../api/site"
import { platformNames, ProxyClients, type Platform } from "../proxy-clients"
import { usePrivateConfig, useSiteConfig } from "../site-config"

export function ImportModal({
  url,
  onClose,
}: {
  url: string
  onClose: () => void
}) {
  const [platform, setPlatform] = useState(() => ProxyClients.detect(navigator))
  const siteName = useSiteConfig()?.name ?? document.title
  const app = siteApp(usePrivateConfig()?.app, platform)

  return (
    <Modal title={t("一键导入")} onClose={onClose}>
      <ModalBody className="grid content-start gap-4">
        <SelectField
          label={t("设备")}
          value={platform}
          onChange={(event) => setPlatform(event.target.value as Platform)}
        >
          {Object.entries(platformNames).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </SelectField>
        <ul className="divide-y">
          {app && (
            <ClientRow
              name={siteName}
              version={app.version}
              download={app.download}
            />
          )}
          {ProxyClients.for(platform).map((client) => (
            <ClientRow
              key={client.name}
              name={client.name}
              download={client.download}
              importLink={client.importLink(url, siteName)}
            />
          ))}
        </ul>
        <Button
          nativeButton={false}
          role={undefined}
          render={<Link to="/knowledge" />}
          variant="outline"
          className="justify-self-start"
        >
          <BookOpen />
          {t("查看使用教程")}
        </Button>
      </ModalBody>
    </Modal>
  )
}

// 点击导入后，过了这段时间页面仍在前台，多半是没有安装客户端
const OPEN_TIMEOUT = 1500

function ClientRow({
  name,
  version,
  download,
  importLink,
}: {
  name: string
  version?: string
  download: string
  importLink?: string
}) {
  const [missing, setMissing] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])

  function handleImport() {
    clearTimeout(timer.current)
    timer.current = setTimeout(
      () => setMissing(!document.hidden),
      OPEN_TIMEOUT
    )
  }

  return (
    <li className="flex flex-wrap items-center gap-2 py-2">
      <p className="min-w-32 flex-1 text-sm font-medium wrap-anywhere">
        <bdi>{name}</bdi>
        {version && (
          <span className="ms-2 font-normal text-muted-foreground">
            {version}
          </span>
        )}
      </p>
      <Button
        nativeButton={false}
        role={undefined}
        render={<a href={download} target="_blank" rel="noopener noreferrer" />}
        size="sm"
        variant="outline"
        aria-label={t("下载 {{name}}", { name })}
      >
        {t("下载")}
      </Button>
      {importLink && (
        <Button
          nativeButton={false}
          role={undefined}
          render={<a href={importLink} onClick={handleImport} />}
          size="sm"
          aria-label={t("导入到 {{name}}", { name })}
        >
          {t("导入")}
        </Button>
      )}
      <div role="status" className="basis-full empty:hidden">
        {missing && (
          <div className="flex flex-wrap items-center gap-2 rounded-lg bg-muted p-3 text-sm">
            <p className="min-w-40 flex-1 wrap-anywhere">
              {t("没有打开 {{name}}？请先安装，再点击导入。", { name })}
            </p>
            <Button
              nativeButton={false}
              role={undefined}
              render={
                <a href={download} target="_blank" rel="noopener noreferrer" />
              }
              size="sm"
              variant="outline"
              className="max-w-full"
            >
              {t("下载 {{name}}", { name })}
            </Button>
          </div>
        )}
      </div>
    </li>
  )
}

// 站点自己的客户端，没有设置下载地址时不显示
function siteApp(app: PrivateConfig["app"] | undefined, platform: Platform) {
  if (!app || platform === "ios") return undefined
  const download = app[`${platform}_download_url`]
  return download ? { version: app[`${platform}_version`], download } : undefined
}
