import { t } from "./i18n"

export class Password {
  // 上限按 UTF-8 字节计算，一个汉字占 3 字节
  static problem(password: string, confirmation: string): string | undefined {
    const bytes = new TextEncoder().encode(password).length
    if (bytes < 8) return t("密码至少 8 位")
    if (bytes > 72) return t("密码过长")
    if (password !== confirmation) return t("两次输入的密码不一致")
    return undefined
  }
}
