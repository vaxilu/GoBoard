import { t } from "@goboard/shared/lib/i18n"
import { Link } from "react-router"

// 打开用户详情的邮箱。用户删除后 id 为 null，此时显示保留的邮箱
export function UserLink({
  id,
  email,
}: {
  id: number | null
  email: string | null
}) {
  if (id === null) return email ? <bdi>{email}</bdi> : t("已删除的用户")
  return (
    <Link
      to={`/users/${id}`}
      className="-my-3 inline-block py-3 wrap-anywhere hover:underline compact:my-0 compact:py-0"
    >
      <bdi>{email}</bdi>
    </Link>
  )
}
