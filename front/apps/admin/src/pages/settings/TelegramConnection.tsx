import { Button } from "@goboard/shared/components/button"
import { FormError } from "@goboard/shared/components/fields"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"

import { telegramApi, type TelegramStatus } from "../../api/telegram"

// 已保存的机器人的 webhook 状态
export function TelegramConnection({ isDirty }: { isDirty: () => boolean }) {
  const status = useQuery((signal) => telegramApi.status(signal))
  const { pending, error, run } = useAction()

  function register() {
    if (isDirty()) {
      Toast.error(t("请先保存修改"))
      return
    }
    void run(async () => {
      await telegramApi.register()
      Toast.success(t("Webhook 已设置"))
      status.reload()
    })
  }

  return (
    <div className="grid min-w-0 gap-4 sm:col-span-2">
      <QueryView query={status}>
        {(data) => <StatusDetails status={data} />}
      </QueryView>
      <div className="flex flex-wrap items-center gap-3">
        <Button
          variant="outline"
          className="max-sm:w-full"
          disabled={pending}
          onClick={register}
        >
          {pending ? t("提交中…") : t("设置 Webhook")}
        </Button>
        <FormError>{error}</FormError>
      </div>
    </div>
  )
}

function StatusDetails({ status }: { status: TelegramStatus }) {
  if (!status.registered) {
    return (
      <Details
        items={[
          [t("状态"), <Badge tone="warning">{t("未设置 Webhook")}</Badge>],
        ]}
      />
    )
  }
  return (
    <Details
      items={[
        [
          t("状态"),
          status.rejected ? (
            <Badge tone="danger">{t("Telegram 的请求被拒绝，请重新设置")}</Badge>
          ) : status.outdated ? (
            <Badge tone="warning">{t("网址已变化，需要重新设置")}</Badge>
          ) : (
            <Badge tone="good">{t("已设置 Webhook")}</Badge>
          ),
        ],
        [t("用户名"), <bdi>@{status.username}</bdi>],
        [t("Webhook 网址"), <bdi>{status.url || "—"}</bdi>],
        [
          t("已绑定的管理员"),
          <>
            {t("{{count}} 人", { count: status.admins })}
            {status.admins === 0 && (
              <p>
                {t("现在没有人能收到通知，请管理员登录用户端，在“账号”页绑定。")}
              </p>
            )}
          </>,
        ],
        [t("等待投递的消息"), I18n.number(status.pending)],
        [
          t("最近的投递错误"),
          status.last_error_at === null ? (
            t("无")
          ) : (
            <>
              <bdi>{status.last_error}</bdi>
              <br />
              <DateTimeText iso={status.last_error_at} />
            </>
          ),
        ],
      ]}
    />
  )
}
