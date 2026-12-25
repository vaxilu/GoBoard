import { Button, buttonVariants } from "@goboard/shared/components/button"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { Markdown } from "@goboard/shared/components/markdown"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Paging } from "@goboard/shared/lib/paging"
import { useState } from "react"
import { Link } from "react-router"

import { auth } from "../api/client"
import { noticesApi, SeenNotices } from "../api/notices"
import { NoticeCard } from "./NoticeCard"

// 首页的公告：最近几条横向滚动，弹窗公告逐条弹出。加载失败时不显示，不影响首页其他内容
export function HomeNotices() {
  const { data } = useQuery((signal) => noticesApi.list(new Paging(1, 6), signal))

  return (
    <>
      {data && data.items.length > 0 && (
        <section aria-labelledby="home-notices" className="min-w-0">
          <div className="mb-2 flex items-center justify-between gap-3">
            <h2 id="home-notices" className="font-medium">
              {t("公告")}
            </h2>
            <Link
              to="/notices"
              className={buttonVariants({ variant: "link", size: "sm" })}
            >
              {t("全部公告")}
            </Link>
          </div>
          <ul className="-m-1 flex snap-x gap-3 overflow-x-auto p-1">
            {data.items.map((notice) => (
              <li
                key={notice.id}
                className="shrink-0 grow basis-[85%] snap-start scroll-ms-1 sm:basis-[45%] lg:basis-[30%]"
              >
                <NoticeCard notice={notice} />
              </li>
            ))}
          </ul>
        </section>
      )}
      <NoticePopup />
    </>
  )
}

function NoticePopup() {
  const { data } = useQuery(async (signal) => {
    const popups = await noticesApi.popups(signal)
    if (popups.length === 0) return undefined
    const seen = new SeenNotices((await auth.profile(signal)).id)
    const notices = await Promise.all(
      popups
        .filter((notice) => !seen.has(notice))
        .map(({ id }) => noticesApi.get(id, signal))
    )
    return { seen, notices }
  })
  const [closed, setClosed] = useState(0)
  const rest = data?.notices.slice(closed) ?? []
  const [notice] = rest
  if (!data || !notice) return null

  const close = (count: number) => {
    setClosed(closed + count)
    for (const item of rest.slice(0, count)) data.seen.add(item)
  }

  return (
    <Modal key={notice.id} title={notice.title} onClose={() => close(1)}>
      <ModalBody>
        {notice.image_url && (
          <img
            src={notice.image_url}
            alt=""
            referrerPolicy="no-referrer"
            className="mb-4 max-h-64 w-full rounded-lg object-cover"
          />
        )}
        <Markdown>{notice.content}</Markdown>
      </ModalBody>
      <div className="flex shrink-0 justify-end gap-2 border-t p-3">
        {rest.length > 1 && (
          <Button
            variant="outline"
            className="sheet:flex-1"
            onClick={() => close(rest.length)}
          >
            {t("全部已读")}
          </Button>
        )}
        <Button className="sheet:flex-1" onClick={() => close(1)}>
          {t("我知道了")}
        </Button>
      </div>
    </Modal>
  )
}
