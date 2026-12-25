import { Button } from "@goboard/shared/components/button"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  FormError,
  InputField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery, type Query } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import {
  useEffect,
  useEffectEvent,
  useRef,
  useState,
  type ReactNode,
} from "react"

import { newRequestId } from "../api/client"
import { mailApi } from "../api/mail"
import type { Plan } from "../api/plans"
import {
  usersApi,
  type BatchAction,
  type BatchParams,
  type UserBatch,
  type UserScope,
} from "../api/users"
import { QuickExpiryField } from "./QuickExpiryField"

const REFRESH_MS = 2000

export const batchLabels: Record<BatchAction, string> = {
  ban: msg("封禁用户"),
  unban: msg("解除封禁"),
  reset_traffic: msg("重置流量"),
  reset_subscription: msg("重置订阅"),
  extend: msg("调整到期时间"),
  set_plan: msg("更换套餐"),
  delete: msg("删除用户"),
}

// 后台执行的批量操作，进行中时定时刷新
export function useUserBatches(): Query<UserBatch[]> {
  const batches = useQuery((signal) => usersApi.batches(signal))
  const { data, reload } = batches
  const running = data?.some(({ status }) => status === "running") ?? false

  useEffect(() => {
    if (!running) return
    const timer = setInterval(reload, REFRESH_MS)
    return () => clearInterval(timer)
  }, [running, reload])

  return batches
}

// 进行中的批量操作。页面打开期间有操作结束时提示结果，并通知 onFinish
export function UserBatches({
  batches: { data, reload },
  onFinish,
}: {
  batches: Query<UserBatch[]>
  onFinish: () => void
}) {
  const [stopping, setStopping] = useState<UserBatch>()
  const known = useRef<Map<number, UserBatch["status"]>>(undefined)

  const report = useEffectEvent((items: UserBatch[]) => {
    const previous = known.current
    known.current = new Map(items.map(({ id, status }) => [id, status]))
    if (!previous) return
    const finished = items.filter(
      ({ id, status }) => status !== "running" && previous.get(id) !== status
    )
    for (const { action, status, changed } of finished) {
      const params = { action: t(batchLabels[action]), count: changed }
      if (status === "failed") {
        Toast.error(
          t("批量{{action}}执行失败", { action: t(batchLabels[action]) })
        )
        continue
      }
      if (status === "done") {
        Toast.success(t("批量{{action}}已完成，{{count}} 个用户生效", params))
        continue
      }
      const stopped = t("批量{{action}}已停止，{{count}} 个用户生效", params)
      if (status === "revoked") Toast.error(stopped)
      else Toast.success(stopped)
    }
    if (finished.length > 0) onFinish()
  })
  useEffect(() => {
    if (data) report(data)
  }, [data])

  const unfinished =
    data?.filter(
      ({ status }) =>
        status === "running" || status === "failed" || status === "revoked"
    ) ?? []
  if (unfinished.length === 0) return null
  return (
    <section aria-label={t("批量操作")} className="mb-4 grid gap-2">
      {unfinished.map((batch) => (
        <div
          key={batch.id}
          className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-xl bg-card px-4 py-2 text-sm ring-1 ring-foreground/10"
        >
          <span className="font-medium">{t(batchLabels[batch.action])}</span>
          <div
            role="progressbar"
            aria-label={t(batchLabels[batch.action])}
            aria-valuemax={batch.total}
            aria-valuenow={batch.processed}
            className="h-2 min-w-24 flex-1 overflow-hidden rounded-full bg-foreground/10"
          >
            <div
              className="h-full rounded-full bg-chart-1"
              style={{ width: `${(batch.processed / batch.total) * 100}%` }}
            />
          </div>
          <span className="tabular-nums">
            {I18n.isolate(
              `${I18n.number(batch.processed)} / ${I18n.number(batch.total)}`
            )}
          </span>
          {batch.status === "failed" && (
            <>
              <Badge tone="danger">{t("执行失败")}</Badge>
              <ResumeButton batch={batch} onResume={reload} />
            </>
          )}
          {batch.status === "revoked" ? (
            <>
              <Badge tone="warning">{t("已停止")}</Badge>
              <p className="basis-full text-muted-foreground">
                {t("操作者的密码或账号状态已变化，剩余用户没有处理。")}
              </p>
            </>
          ) : (
            <Button
              size="sm"
              variant="destructive"
              aria-label={t("停止 {{name}}", {
                name: t(batchLabels[batch.action]),
              })}
              onClick={() => setStopping(batch)}
            >
              {t("停止")}
            </Button>
          )}
        </div>
      ))}
      {stopping && (
        <ConfirmDialog
          title={t("停止批量{{action}}？", {
            action: t(batchLabels[stopping.action]),
          })}
          description={t("已处理的用户不会恢复，停止后不能继续。")}
          confirmLabel={t("停止")}
          onClose={() => setStopping(undefined)}
          onConfirm={async () => {
            await usersApi.stopBatch(stopping.id)
            setStopping(undefined)
            reload()
          }}
        />
      )}
    </section>
  )
}

function ResumeButton({
  batch,
  onResume,
}: {
  batch: UserBatch
  onResume: () => void
}) {
  const [pending, setPending] = useState(false)

  async function resume() {
    setPending(true)
    try {
      await usersApi.resumeBatch(batch.id)
    } catch (reason) {
      Toast.error(ApiError.messageOf(reason))
    }
    setPending(false)
    onResume()
  }

  return (
    <Button
      size="sm"
      variant="outline"
      disabled={pending}
      aria-label={t("继续 {{name}}", { name: t(batchLabels[batch.action]) })}
      onClick={() => void resume()}
    >
      {t("继续")}
    </Button>
  )
}

export type BatchDialog = BatchAction | "mail" | "export"

export function UserBatchDialogs({
  dialog,
  scope,
  count,
  plans,
  onStart,
  onClose,
}: {
  dialog: BatchDialog
  scope: UserScope
  // 范围内的人数
  count: number
  plans: Plan[]
  onStart: () => void
  onClose: () => void
}) {
  const [requestId] = useState(newRequestId)
  const start = async (action: BatchAction, params: BatchParams = {}) => {
    await usersApi.startBatch({
      ...scope,
      ...params,
      request_id: requestId,
      action,
      expected: count,
    })
    onStart()
  }
  const everyone = scope.scope === "all"
  const total = I18n.number(count)
  const confirm = (
    action: BatchAction,
    title: string,
    description: string,
    confirmLabel: string
  ) => (
    <ConfirmDialog
      title={title}
      description={description}
      confirmLabel={confirmLabel}
      onClose={onClose}
      onConfirm={() => start(action)}
    />
  )
  const confirmCount = (
    action: BatchAction,
    title: string,
    description: string,
    submitLabel: string
  ) => (
    <FormModal
      title={title}
      submitLabel={submitLabel}
      destructive
      onClose={onClose}
      onSubmit={() => start(action)}
    >
      <p className="text-sm text-muted-foreground sm:col-span-2">
        {description}
      </p>
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("输入人数 {{total}} 以确认", { total })}
        inputMode="numeric"
        autoComplete="off"
        // 显示的人数带有分隔符，照着输入也接受
        pattern={[...String(count)].join("\\D?")}
        title={t("请输入 {{total}}", { total })}
        required
      />
    </FormModal>
  )
  const affected = <Affected count={count} everyone={everyone} />

  switch (dialog) {
    case "ban":
      return (everyone ? confirmCount : confirm)(
        dialog,
        everyone
          ? t("封禁全部用户（{{total}} 个）？", { total })
          : t("封禁 {{count}} 个用户？", { count }),
        t("封禁后不能登录和使用节点。管理员不会被封禁。"),
        t("封禁用户")
      )
    case "unban":
      return confirm(
        dialog,
        everyone
          ? t("解除全部用户（{{total}} 个）的封禁？", { total })
          : t("解除 {{count}} 个用户的封禁？", { count }),
        t("解除后可以登录，套餐有效的用户可以继续使用节点。"),
        t("解除封禁")
      )
    case "reset_subscription":
      return confirm(
        dialog,
        everyone
          ? t("重置全部用户（{{total}} 个）的订阅？", { total })
          : t("重置 {{count}} 个用户的订阅？", { count }),
        t("这些用户的订阅地址和已导入的节点将立即失效。"),
        t("重置")
      )
    case "delete":
      return confirmCount(
        dialog,
        everyone
          ? t("删除全部用户（{{total}} 个）？", { total })
          : t("删除 {{count}} 个用户？", { count }),
        t("删除后无法恢复。管理员不会被删除。"),
        t("删除")
      )
    case "reset_traffic":
      return (
        <FormModal
          title={t("重置流量")}
          submitLabel={t("重置")}
          onClose={onClose}
          onSubmit={(values) => start(dialog, { note: values.text("note") })}
        >
          {affected}
          <ResetNoteField />
        </FormModal>
      )
    case "extend":
      return (
        <FormModal
          title={t("调整到期时间")}
          submitLabel={t("调整")}
          onClose={onClose}
          onSubmit={(values) =>
            start(dialog, {
              days:
                values.number("days") *
                (values.text("direction") === "less" ? -1 : 1),
            })
          }
        >
          {affected}
          <SelectField label={t("调整方式")} name="direction">
            <option value="more">{t("延长")}</option>
            <option value="less">{t("提前")}</option>
          </SelectField>
          <InputField
            label={t("天数")}
            name="days"
            type="number"
            inputMode="numeric"
            min={1}
            max={3650}
            suffix={t("天")}
            required
          />
          <p className="text-sm text-muted-foreground sm:col-span-2">
            {t("已过期的用户从现在起延长，长期有效的用户不变。")}
          </p>
        </FormModal>
      )
    case "set_plan":
      return (
        <SetPlanDialog
          scope={scope}
          plans={plans}
          onSubmit={(params) => start(dialog, params)}
          onClose={onClose}
        >
          {affected}
        </SetPlanDialog>
      )
    case "mail":
      return (
        <MailDialog scope={scope} requestId={requestId} onClose={onClose} />
      )
    case "export":
      return (
        <FormModal
          title={t("导出用户")}
          submitLabel={t("导出")}
          onClose={onClose}
          onSubmit={async (values) => {
            await usersApi.export(scope, values.checked("with_subscribe_url"))
            onClose()
          }}
        >
          {affected}
          <CheckboxField
            fieldClassName="sm:col-span-2"
            label={t("包含订阅地址")}
            name="with_subscribe_url"
          />
        </FormModal>
      )
    default:
      return dialog satisfies never
  }
}

function SetPlanDialog({
  scope,
  plans,
  children,
  onSubmit,
  onClose,
}: {
  scope: UserScope
  plans: Plan[]
  children: ReactNode
  onSubmit: (params: BatchParams) => Promise<void>
  onClose: () => void
}) {
  const [keepExpiry, setKeepExpiry] = useState(true)
  const { data, error } = useQuery(() => usersApi.summary(scope))

  return (
    <FormModal
      title={t("更换套餐")}
      submitLabel={t("更换")}
      onClose={onClose}
      onSubmit={(values) =>
        onSubmit({
          plan_id: values.number("plan_id"),
          expired_at: values.dateTime("expired_at") ?? undefined,
        })
      }
    >
      {children}
      <SelectField
        label={t("套餐", { context: "item" })}
        name="plan_id"
        fieldClassName="sm:col-span-2"
        required
      >
        {plans.map((plan) => (
          <option key={plan.id} value={plan.id}>
            {plan.name}
          </option>
        ))}
      </SelectField>
      <SelectField
        label={t("到期时间")}
        value={keepExpiry ? "keep" : "date"}
        onChange={({ target }) => setKeepExpiry(target.value === "keep")}
      >
        <option value="keep">{t("保持不变")}</option>
        <option value="date">{t("指定日期")}</option>
      </SelectField>
      {!keepExpiry && (
        <QuickExpiryField
          label={t("新的到期时间")}
          name="expired_at"
          required
        />
      )}
      {keepExpiry && data && data.no_expiry > 0 && (
        <p role="status" className="text-sm font-medium sm:col-span-2">
          {t("{{count}} 个用户没有到期时间，将长期有效", {
            count: data.no_expiry,
          })}
        </p>
      )}
      <FormError>{error}</FormError>
    </FormModal>
  )
}

export function ResetNoteField() {
  return (
    <InputField
      fieldClassName="sm:col-span-2"
      label={t("原因（选填）")}
      name="note"
      maxLength={255}
      autoComplete="off"
    />
  )
}

function Affected({ count, everyone }: { count: number; everyone: boolean }) {
  return (
    <p className="text-sm text-muted-foreground sm:col-span-2">
      {everyone
        ? t("全部用户（{{total}} 个）", { total: I18n.number(count) })
        : t("共 {{count}} 个用户", { count })}
    </p>
  )
}

const mailVariables: Record<string, string> = {
  "user.id": msg("用户 ID"),
  "user.email": msg("邮箱"),
  "user.plan": msg("套餐"),
  "user.expired_at": msg("到期时间"),
  "user.traffic_limit": msg("流量额度"),
  "user.traffic_used": msg("已用流量"),
  "user.traffic_left": msg("剩余流量"),
  name: msg("站点名称"),
  url: msg("用户端网址"),
  now: msg("发送时间"),
}

function MailDialog({
  scope,
  requestId,
  onClose,
}: {
  scope: UserScope
  requestId: string
  onClose: () => void
}) {
  const content = useRef<HTMLDivElement>(null)
  const { data, error } = useQuery(() => usersApi.summary(scope))

  function insert(variable: string) {
    const textarea = content.current!.querySelector("textarea")!
    const { selectionStart, selectionEnd } = textarea
    textarea.setRangeText(
      `{{${variable}}}`,
      selectionStart,
      selectionEnd,
      "end"
    )
    textarea.focus()
  }

  return (
    <FormModal
      title={t("群发邮件")}
      submitLabel={t("发送")}
      onClose={onClose}
      onSubmit={async (values) => {
        const { recipients } = await mailApi.broadcast({
          ...scope,
          request_id: requestId,
          subject: values.text("subject"),
          content: values.raw("content"),
        })
        Toast.success(t("已开始向 {{count}} 个用户发送", { count: recipients }))
        onClose()
      }}
    >
      <p
        role="status"
        className="min-h-5 text-sm text-muted-foreground sm:col-span-2"
      >
        {data &&
          (scope.scope === "all"
            ? t("发送给全部用户（{{total}} 个，不含已封禁）", {
                total: I18n.number(data.recipients),
              })
            : t("将发送给 {{count}} 个用户", { count: data.recipients }))}
      </p>
      <FormError>{error}</FormError>
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("主题")}
        name="subject"
        maxLength={200}
        required
      />
      <div ref={content} className="sm:col-span-2">
        <TextareaField
          label={t("内容")}
          name="content"
          rows={8}
          spellCheck
          required
        />
      </div>
      <section className="grid gap-2 sm:col-span-2">
        <h3 className="text-sm font-medium">{t("插入变量")}</h3>
        <ul className="flex flex-wrap gap-2">
          {Object.entries(mailVariables).map(([variable, label]) => (
            <li key={variable}>
              <Button
                size="sm"
                variant="outline"
                onClick={() => insert(variable)}
              >
                {t(label)}
              </Button>
            </li>
          ))}
        </ul>
      </section>
    </FormModal>
  )
}
