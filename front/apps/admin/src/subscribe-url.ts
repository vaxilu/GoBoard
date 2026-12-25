import { Toast } from "@goboard/shared/components/toast"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"

import { usersApi } from "./api/users"

export class SubscribeUrl {
  // 读取用户的订阅地址并复制，用提示显示结果
  static async copy(userId: number): Promise<void> {
    const url = usersApi.get(userId).then(({ subscribe_url }) => subscribe_url)
    const copied = SubscribeUrl.write(url)
    try {
      if (!(await url)) Toast.error(t("请先在系统设置中填写用户端网址"))
      else if (await copied) Toast.success(t("已复制"))
      else Toast.error(t("复制失败"))
    } catch (reason) {
      Toast.error(ApiError.messageOf(reason))
    }
  }

  // Safari 只允许在点击的同时写入剪贴板，因此传入尚未取得的内容。非 HTTPS 页面没有 navigator.clipboard，按失败处理
  private static async write(text: Promise<string>): Promise<boolean> {
    try {
      await navigator.clipboard.write([
        new ClipboardItem({
          "text/plain": text.then((value) =>
            value
              ? new Blob([value], { type: "text/plain" })
              : Promise.reject(new Error("empty"))
          ),
        }),
      ])
      return true
    } catch {
      return false
    }
  }
}
