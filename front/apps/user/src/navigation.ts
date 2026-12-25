import type { NavGroup, NavItem } from "@goboard/shared/components/navigation"
import { msg } from "@goboard/shared/lib/i18n"
import {
  BookOpen,
  ChartColumn,
  CircleUser,
  Gift,
  House,
  Megaphone,
  MessagesSquare,
  Package,
  ReceiptText,
  Server,
  UserPlus,
} from "lucide-react"

export interface UserNavItem extends NavItem {
  // 手机底部栏的入口，最多 4 个，其余在“更多”里
  primary?: boolean
}

export interface UserNavGroup extends NavGroup {
  items: UserNavItem[]
}

export const navigation: UserNavGroup[] = [
  {
    items: [{ to: "/", label: msg("首页"), icon: House, primary: true }],
  },
  {
    label: msg("订阅"),
    items: [
      { to: "/plans", label: msg("套餐"), icon: Package, primary: true },
      { to: "/servers", label: msg("节点"), icon: Server, primary: true },
      { to: "/traffic", label: msg("流量明细"), icon: ChartColumn },
    ],
  },
  {
    label: msg("帮助"),
    items: [
      { to: "/knowledge", label: msg("使用文档"), icon: BookOpen },
      { to: "/notices", label: msg("公告"), icon: Megaphone },
      {
        to: "/tickets",
        label: msg("工单"),
        icon: MessagesSquare,
        pendingLabel: msg("新回复"),
      },
    ],
  },
  {
    label: msg("我的"),
    items: [
      { to: "/orders", label: msg("订单"), icon: ReceiptText },
      { to: "/invites", label: msg("我的邀请"), icon: UserPlus },
      { to: "/gift-cards", label: msg("礼品卡"), icon: Gift },
      { to: "/account", label: msg("账号"), icon: CircleUser, primary: true },
    ],
  },
]
