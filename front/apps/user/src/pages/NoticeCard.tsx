import { Tags } from "@goboard/shared/components/status-badge"
import { DateTime } from "@goboard/shared/lib/date-time"
import { cn } from "@goboard/shared/lib/utils"
import { Link } from "react-router"

import type { Notice } from "../api/notices"

export function NoticeCard({ notice }: { notice: Notice }) {
  const cover = notice.image_url !== ""

  return (
    <Link
      to={`/notices/${notice.id}`}
      className={cn(
        "relative flex h-full min-h-28 flex-col justify-end gap-2 overflow-hidden rounded-xl bg-card p-4 text-sm ring-1 ring-foreground/10 outline-none focus-visible:ring-3 focus-visible:ring-ring/60",
        cover && "text-white"
      )}
    >
      {cover && (
        <>
          <img
            src={notice.image_url}
            alt=""
            loading="lazy"
            referrerPolicy="no-referrer"
            className="absolute inset-0 size-full object-cover"
          />
          {/* 保证文字在任何图片上都清晰 */}
          <span className="absolute inset-0 bg-black/60" />
        </>
      )}
      <bdi className="relative line-clamp-2 text-base font-medium wrap-anywhere">
        {notice.title}
      </bdi>
      <span className="relative flex flex-wrap items-center gap-2">
        <time dateTime={notice.updated_at}>
          {DateTime.formatDate(notice.updated_at)}
        </time>
        <span className="contents text-foreground">
          <Tags tags={notice.tags} />
        </span>
      </span>
    </Link>
  )
}
