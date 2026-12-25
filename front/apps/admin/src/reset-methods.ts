import {
  resetMethodNames,
  type ResetMethod as EffectiveResetMethod,
} from "@goboard/shared/lib/billing"
import { msg } from "@goboard/shared/lib/i18n"

export type ResetMethod = "system" | EffectiveResetMethod

export const resetMethods: Record<ResetMethod, string> = {
  system: msg("使用系统设置"),
  ...resetMethodNames,
}
