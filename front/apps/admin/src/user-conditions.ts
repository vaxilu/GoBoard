import { statuses } from "@goboard/shared/components/status-badge"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Traffic } from "@goboard/shared/lib/units"

import type { ConditionOp, UserCondition } from "./api/users"

type FieldKind =
  | "text"
  // 只能完整匹配
  | "secret"
  | "integer"
  | "reference"
  | "traffic"
  | "money"
  | "time"
  | "boolean"
  | "online"
  | "status"
  | "plan"
  | "group"

const equality: ConditionOp[] = ["eq", "ne"]
const ordering: ConditionOp[] = ["gte", "lte", "gt", "lt", "eq", "ne"]

const opsOf: Record<FieldKind, ConditionOp[]> = {
  text: ["contains", "not_contains", "eq", "ne"],
  secret: equality,
  integer: ordering,
  reference: equality,
  traffic: ordering,
  money: ordering,
  time: ["gte", "lte", "gt", "lt", "on_day"],
  boolean: ["eq"],
  online: ["eq"],
  status: equality,
  plan: equality,
  group: equality,
}

const opLabels: Record<ConditionOp, string> = {
  eq: msg("等于"),
  ne: msg("不等于"),
  gt: msg("大于"),
  gte: msg("大于等于"),
  lt: msg("小于"),
  lte: msg("小于等于"),
  contains: msg("包含"),
  not_contains: msg("不包含"),
  on_day: msg("在当天"),
  empty: msg("为空"),
  not_empty: msg("不为空"),
}

const timeOpLabels: Partial<Record<ConditionOp, string>> = {
  gt: msg("晚于"),
  gte: msg("不早于"),
  lt: msg("早于"),
  lte: msg("不晚于"),
}

export interface Option {
  value: string
  label: string
}

// 值为套餐和权限组时的选项，来自接口
export interface ConditionOptions {
  plans: { id: number; name: string }[]
  groups: { id: number; name: string }[]
}

// 可以筛选的字段。输入框里的内容一律是文字，提交时换算为接口所需的类型
export class ConditionField {
  readonly key: string
  readonly label: string
  readonly kind: FieldKind
  private readonly nullable: boolean

  constructor(key: string, label: string, kind: FieldKind, nullable = false) {
    this.key = key
    this.label = label
    this.kind = kind
    this.nullable = nullable
  }

  get ops(): ConditionOp[] {
    return this.nullable
      ? [...opsOf[this.kind], "empty", "not_empty"]
      : opsOf[this.kind]
  }

  opLabel(op: ConditionOp): string {
    return t((this.kind === "time" && timeOpLabels[op]) || opLabels[op])
  }

  static hasValue(op: ConditionOp): boolean {
    return op !== "empty" && op !== "not_empty"
  }

  // 需要从列表中选择值的字段返回选项
  options({ plans, groups }: ConditionOptions): Option[] | undefined {
    const items = (rows: { id: number; name: string }[]) =>
      rows.map(({ id, name }) => ({ value: String(id), label: name }))
    switch (this.kind) {
      case "boolean":
        return [
          { value: "true", label: t("是") },
          { value: "false", label: t("否") },
        ]
      case "online":
        return [
          { value: "true", label: t("在线") },
          { value: "false", label: t("离线") },
        ]
      case "status":
        return Object.entries(statuses).map(([value, { label }]) => ({
          value,
          label: t(label),
        }))
      case "plan":
        return items(plans)
      case "group":
        return items(groups)
      case "text":
      case "secret":
      case "integer":
      case "reference":
      case "traffic":
      case "money":
      case "time":
        return undefined
      default:
        return this.kind satisfies never
    }
  }

  parse(op: ConditionOp, text: string): UserCondition["value"] {
    switch (this.kind) {
      case "text":
      case "secret":
      case "status":
        return text.trim()
      case "integer":
      case "reference":
      case "plan":
      case "group":
        return Number(text)
      case "traffic":
        return Traffic.parseGigabytes(text)
      case "money":
        return Money.parse(text.trim()) ?? 0
      case "time":
        return op === "on_day"
          ? DateTime.dayStart(text)
          : new Date(text).toISOString()
      case "boolean":
      case "online":
        return text === "true"
      default:
        return this.kind satisfies never
    }
  }

  toInput(op: ConditionOp, value: UserCondition["value"]): string {
    if (value === undefined) return ""
    switch (this.kind) {
      case "traffic":
        return Traffic.toGigabytes(Number(value))
      case "money":
        return Money.toInput(Number(value))
      case "time": {
        const text = DateTime.toInput(String(value))
        return op === "on_day" ? text.slice(0, 10) : text
      }
      case "text":
      case "secret":
      case "status":
      case "integer":
      case "reference":
      case "plan":
      case "group":
      case "boolean":
      case "online":
        return String(value)
      default:
        return this.kind satisfies never
    }
  }

  // 显示在筛选栏上的条件，如“余额 大于等于 ¥100.00”
  describe({ op, value }: UserCondition, options: ConditionOptions): string {
    const head = `${t(this.label)} ${this.opLabel(op)}`
    return ConditionField.hasValue(op)
      ? `${head} ${this.format(op, value, options)}`
      : head
  }

  private format(
    op: ConditionOp,
    value: UserCondition["value"],
    options: ConditionOptions
  ): string {
    switch (this.kind) {
      case "traffic":
        return Traffic.format(Number(value))
      case "money":
        return Money.format(Number(value))
      case "integer":
        return I18n.number(Number(value))
      case "time": {
        const day = DateTime.formatDate(String(value))
        return op === "on_day"
          ? day
          : `${day} ${DateTime.formatTime(String(value))}`
      }
      case "text":
      case "secret":
      case "reference":
        return String(value)
      case "status":
      case "plan":
      case "group":
      case "boolean":
      case "online":
        return (
          this.options(options)?.find((item) => item.value === String(value))
            ?.label ?? String(value)
        )
      default:
        return this.kind satisfies never
    }
  }

  accepts({ op, value }: UserCondition): boolean {
    if (!this.ops.includes(op)) return false
    if (!ConditionField.hasValue(op)) return true
    switch (this.kind) {
      case "text":
      case "secret":
      case "status":
        return typeof value === "string" && value !== ""
      case "time":
        return typeof value === "string" && !isNaN(Date.parse(value))
      case "integer":
      case "reference":
      case "plan":
      case "group":
      case "traffic":
      case "money":
        return Number.isInteger(value)
      case "boolean":
      case "online":
        return typeof value === "boolean"
      default:
        return this.kind satisfies never
    }
  }
}

export class UserConditions {
  // 接口接受的上限
  static readonly max = 20

  static readonly fields: [ConditionField, ...ConditionField[]] = [
    new ConditionField("email", msg("邮箱"), "text"),
    new ConditionField("id", msg("用户 ID"), "integer"),
    new ConditionField("status", msg("状态"), "status"),
    new ConditionField("plan_id", msg("套餐"), "plan", true),
    new ConditionField("group_id", msg("权限组"), "group"),
    new ConditionField("expired_at", msg("到期时间"), "time", true),
    new ConditionField("traffic_limit", msg("流量额度"), "traffic"),
    new ConditionField("traffic_used", msg("已用流量"), "traffic"),
    new ConditionField("traffic_left", msg("剩余流量"), "traffic"),
    new ConditionField("balance", msg("余额"), "money"),
    new ConditionField("commission_balance", msg("佣金余额"), "money"),
    new ConditionField("online", msg("在线状态"), "online"),
    new ConditionField("online_devices", msg("在线设备"), "integer"),
    new ConditionField("inviter_email", msg("邀请人邮箱"), "text"),
    new ConditionField("inviter_id", msg("邀请人 ID"), "reference", true),
    new ConditionField("remarks", msg("备注"), "text", true),
    new ConditionField("telegram_id", msg("Telegram 账号"), "reference", true),
    new ConditionField("uuid", msg("UUID"), "secret"),
    new ConditionField("subscribe_token", msg("订阅令牌"), "secret"),
    new ConditionField("created_at", msg("注册时间"), "time"),
    new ConditionField("last_login_at", msg("最近登录"), "time", true),
    new ConditionField("last_online_at", msg("最后在线"), "time", true),
    new ConditionField("banned", msg("已封禁"), "boolean"),
    new ConditionField("is_admin", msg("管理员"), "boolean"),
  ]

  static field(key: string): ConditionField | undefined {
    return UserConditions.fields.find((field) => field.key === key)
  }

  // 读取地址栏里的条件，忽略不认识或不完整的
  static parse(text: string | null): UserCondition[] {
    if (!text) return []
    try {
      const items: unknown = JSON.parse(text)
      if (!Array.isArray(items)) return []
      return items
        .filter(
          (item: Partial<UserCondition> | null): item is UserCondition =>
            typeof item?.field === "string" &&
            !!UserConditions.field(item.field)?.accepts(item as UserCondition)
        )
        .slice(0, UserConditions.max)
    } catch {
      return []
    }
  }

  // 凭据不写入地址栏，否则会留在浏览历史和访问日志里
  static split(conditions: UserCondition[]): {
    open: UserCondition[]
    secret: UserCondition[]
  } {
    const isSecret = ({ field }: UserCondition) =>
      UserConditions.field(field)?.kind === "secret"
    return {
      open: conditions.filter((condition) => !isSecret(condition)),
      secret: conditions.filter(isSecret),
    }
  }

  static stringify(conditions: UserCondition[]): string {
    return conditions.length > 0 ? JSON.stringify(conditions) : ""
  }

  // 只含一个“等于”条件的用户列表地址
  static link(field: string, value: string | number): string {
    const conditions = UserConditions.stringify([{ field, op: "eq", value }])
    return `/users?${new URLSearchParams({ conditions })}`
  }
}
