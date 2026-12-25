import { DateTimeText } from "@goboard/shared/components/page"
import { t } from "@goboard/shared/lib/i18n"

import type { User } from "../api/users"

// 正在使用的用户显示在线，保存的时间最多延迟 5 分钟
export function LastOnline({ user }: { user: User }) {
  if (user.online_devices > 0) return t("在线")
  if (user.last_online_at === null) return t("暂无记录")
  return <DateTimeText iso={user.last_online_at} />
}
