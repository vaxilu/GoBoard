import { FormModal } from "@goboard/shared/components/dialog"
import {
  InputField,
  MultiSelectField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { msg, t } from "@goboard/shared/lib/i18n"
import { useId, useState } from "react"

import {
  routeRulesApi,
  type Outbound,
  type RouteAction,
  type RouteRule,
} from "../api/routes"
import type { ServerSummary } from "../api/servers"

export const routeActions: Record<
  RouteAction,
  { tone: "good" | "warning" | "danger" | "neutral"; label: string }
> = {
  block: { tone: "danger", label: msg("拦截") },
  direct: { tone: "good", label: msg("直连") },
  dns: { tone: "neutral", label: msg("指定 DNS") },
  proxy: { tone: "warning", label: msg("代理") },
}

const domainPrefixes = ["domain:", "full:", "regexp:", "geosite:"]
const allPrefixes = [...domainPrefixes, "ip:", "geoip:", "port:"]

export function RouteRuleModal({
  rule,
  servers,
  outbounds,
  onDone,
  onClose,
}: {
  rule?: RouteRule
  servers: ServerSummary[]
  outbounds: Outbound[]
  onDone: () => void
  onClose: () => void
}) {
  const id = useId()
  const [action, setAction] = useState<RouteAction>(rule?.action ?? "block")
  const [allServers, setAllServers] = useState(rule?.all_servers ?? true)
  // 只有直连和代理可以匹配全部地址
  const matchesAll = action === "direct" || action === "proxy"

  return (
    <FormModal
      title={rule ? t("编辑规则") : t("新建规则")}
      onClose={onClose}
      onSubmit={async (values) => {
        const input = {
          name: values.text("name"),
          action,
          matches: values.lines("match_rules"),
          all_servers: allServers,
          server_ids: values.list("server_ids").map(Number),
          dns: values.text("dns"),
          outbound_id: values.optionalNumber("outbound_id"),
        }
        if (rule) await routeRulesApi.update(rule.id, input)
        else await routeRulesApi.create(input)
        onDone()
      }}
    >
      <InputField
        label={t("名称")}
        name="name"
        defaultValue={rule?.name}
        maxLength={64}
        required
      />
      <SelectField
        label={t("动作")}
        value={action}
        onChange={(event) => setAction(event.target.value as RouteAction)}
      >
        {Object.entries(routeActions).map(([value, { label }]) => (
          <option key={value} value={value}>
            {t(label)}
          </option>
        ))}
      </SelectField>
      {action === "dns" && (
        <InputField
          fieldClassName="sm:col-span-2"
          label={t("DNS 地址（多个用逗号分隔）")}
          name="dns"
          className="font-mono"
          defaultValue={rule?.dns}
          placeholder="8.8.8.8,https://dns.google/dns-query"
          maxLength={512}
          autoCapitalize="none"
          spellCheck={false}
          required
        />
      )}
      {action === "proxy" && (
        <SelectField
          fieldClassName="sm:col-span-2"
          label={t("出站", { context: "item" })}
          name="outbound_id"
          defaultValue={rule?.outbound_id ?? ""}
          required
        >
          <option value="">{t("请选择")}</option>
          {outbounds.map(({ id, name }) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </SelectField>
      )}
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={
          matchesAll
            ? t("匹配规则（每行一条，* 匹配全部）")
            : t("匹配规则（每行一条）")
        }
        // 名为 matches 的输入框会遮蔽 form.matches 方法，使组件库出错
        name="match_rules"
        className="font-mono"
        rows={6}
        autoCapitalize="none"
        placeholder={"domain:example.com\ngeosite:netflix"}
        defaultValue={rule?.matches.join("\n")}
        aria-describedby={`${id}-matches`}
        required
      />
      <p
        id={`${id}-matches`}
        className="-mt-1 text-sm wrap-anywhere text-muted-foreground sm:col-span-2"
      >
        {t("不写前缀时匹配包含该文字的域名，可用前缀：{{prefixes}}", {
          prefixes: (action === "dns" ? domainPrefixes : allPrefixes).join(" "),
        })}
      </p>
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("作用范围")}
        value={allServers ? "all" : "selected"}
        onChange={(event) => setAllServers(event.target.value === "all")}
      >
        <option value="all">{t("全部节点")}</option>
        <option value="selected">{t("指定节点")}</option>
      </SelectField>
      {(action === "dns" || action === "proxy") && (
        <p className="text-sm text-muted-foreground sm:col-span-2">
          {t(
            "没有用安装命令对接过的节点，需要先运行一次安装命令，DNS 与代理规则才会生效。"
          )}
        </p>
      )}
      {!allServers && (
        <MultiSelectField
          fieldClassName="sm:col-span-2"
          label={t("节点")}
          name="server_ids"
          options={servers.map(({ id, name }) => ({ value: id, label: name }))}
          defaultValues={rule?.server_ids}
        />
      )}
    </FormModal>
  )
}
