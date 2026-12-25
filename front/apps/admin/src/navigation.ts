import type { NavGroup } from "@goboard/shared/components/navigation"
import { msg } from "@goboard/shared/lib/i18n"
import {
  Activity,
  BookOpen,
  CreditCard,
  DatabaseBackup,
  FileCode,
  Gauge,
  HandCoins,
  Gift,
  HardDrive,
  History,
  Mail,
  MailCheck,
  Megaphone,
  MessagesSquare,
  Package,
  ReceiptText,
  RotateCcw,
  Route,
  ScrollText,
  Server,
  Settings,
  TicketPercent,
  Users,
  UsersRound,
} from "lucide-react"

// 侧栏与命令面板共用
export const navigation: NavGroup[] = [
  {
    items: [{ to: "/", label: msg("概览"), icon: Gauge }],
  },
  {
    label: msg("用户与运营"),
    items: [
      { to: "/users", label: msg("用户"), icon: Users },
      {
        to: "/traffic-resets",
        label: msg("流量重置"),
        icon: RotateCcw,
      },
      { to: "/tickets", label: msg("工单"), icon: MessagesSquare },
      { to: "/notices", label: msg("公告"), icon: Megaphone },
      { to: "/knowledge", label: msg("知识库"), icon: BookOpen },
    ],
  },
  {
    label: msg("订阅与交易"),
    items: [
      { to: "/plans", label: msg("套餐"), icon: Package },
      { to: "/orders", label: msg("订单"), icon: ReceiptText },
      { to: "/payments", label: msg("支付方式"), icon: CreditCard },
      { to: "/withdrawals", label: msg("提现审核"), icon: HandCoins },
      { to: "/coupons", label: msg("优惠券"), icon: TicketPercent },
      { to: "/gift-cards", label: msg("礼品卡"), icon: Gift },
    ],
  },
  {
    label: msg("节点管理"),
    items: [
      { to: "/servers", label: msg("节点"), icon: Server },
      { to: "/machines", label: msg("机器"), icon: HardDrive },
      { to: "/groups", label: msg("权限组"), icon: UsersRound },
      { to: "/route-rules", label: msg("路由规则"), icon: Route },
      { to: "/audit-logs", label: msg("审计日志"), icon: ScrollText },
    ],
  },
  {
    label: msg("系统"),
    items: [
      { to: "/settings", label: msg("系统设置"), icon: Settings },
      {
        to: "/subscribe-templates",
        label: msg("订阅模板"),
        icon: FileCode,
      },
      { to: "/mail-templates", label: msg("邮件模板"), icon: Mail },
      { to: "/mail-logs", label: msg("发送日志"), icon: MailCheck },
      { to: "/admin-logs", label: msg("操作日志"), icon: History },
      { to: "/backups", label: msg("数据库备份"), icon: DatabaseBackup },
      { to: "/system", label: msg("系统状态"), icon: Activity },
    ],
  },
]
