import { Card, CardContent } from "@goboard/shared/components/card"
import { DataList } from "@goboard/shared/components/data-list"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { StatCard } from "@goboard/shared/components/stat-card"
import { Badge } from "@goboard/shared/components/status-badge"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Traffic } from "@goboard/shared/lib/units"
import { TriangleAlert } from "lucide-react"
import type { ReactNode } from "react"

import type {
  JobKind,
  Problem,
  QueueStatus,
  ScheduledTask,
  Space,
  SystemStatus,
  TrafficQueueStatus,
} from "../api/system"
import { BackupResult } from "./BackupResult"

// 后端返回的周期任务名为中文，列出后才会翻译
const taskNames = [
  msg("重置到期流量"),
  msg("重置节点流量"),
  msg("清理在线状态"),
  msg("保存节点负载"),
  msg("保存最后在线时间"),
  msg("恢复中断的任务"),
  msg("取消超时订单"),
  msg("重试未开通的订单"),
  msg("关闭无人回复的工单"),
  msg("检查离线节点"),
  msg("移除停用的 Telegram 机器人"),
  msg("清理 Telegram 记录"),
  msg("发放到期佣金"),
  msg("清理统计与审计日志"),
  msg("清理节点负载"),
  msg("清理操作日志"),
  msg("清理任务记录"),
  msg("清理会话与验证码"),
  msg("清理邮件发送日志"),
  msg("发送到期与流量提醒"),
  msg("清理批量操作记录"),
  msg("清理支付异常记录"),
  msg("自动备份"),
]

const taskName = (name: string) => (taskNames.includes(name) ? t(name) : name)

const duration = (ms: number) =>
  I18n.number(ms < 1000 ? ms : ms / 1000, {
    style: "unit",
    unit: ms < 1000 ? "millisecond" : "second",
    maximumFractionDigits: 1,
  })

const waitText = (seconds: number) =>
  seconds < 60 ? duration(seconds * 1000) : DateTime.uptime(seconds)

function trafficQueueText(queue: TrafficQueueStatus): string {
  if (!queue.enabled) return t("未启用")
  if (!queue.connected) return t("未连接")
  return t("等待 {{number}} 条，最长 {{time}}", {
    number: I18n.number(queue.messages),
    time: waitText(queue.delay_seconds),
  })
}

function problemText({ kind, name = "", count = 0 }: Problem): string {
  switch (kind) {
    case "queue_delayed":
      return t("队列任务已等待 {{count}} 分钟仍未执行", { count })
    case "jobs_failed":
      return t("近 1 小时有 {{count}} 个队列任务失败", { count })
    case "task_overdue":
      return t("周期任务“{{name}}”超时未执行", { name: taskName(name) })
    case "task_failed":
      return t("周期任务“{{name}}”执行失败", { name: taskName(name) })
    case "database_busy":
      return t("数据库连接已用完")
    case "disk_low":
      return t("磁盘可用空间不足 10%")
    case "memory_low":
      return t("服务器可用内存不足 10%")
    case "mail_failed":
      return t("近 1 小时有 {{count}} 封邮件发送失败", { count })
    case "backup_unavailable":
      return t("已开启自动备份，但服务器没有设置备份目录")
    case "backup_failed":
      return t("最近一次数据库备份失败")
    case "backup_unreadable":
      return t("无法读取备份目录，请检查目录的权限")
    case "backup_stale":
      return t("超过 26 小时没有成功的备份")
    case "upload_failed":
      return t("最近一次备份上传失败")
    case "traffic_queue_down":
      return t("流量队列连接断开")
    case "traffic_queue_delayed":
      return t("流量已等待 {{count}} 分钟仍未入账", { count })
  }
}

export function SystemStatusView({ status }: { status: SystemStatus }) {
  return (
    <div className="grid gap-6">
      <Problems problems={status.problems} />
      <Runtime status={status} />
      <QueueStats queue={status.queue} />
      <JobKinds kinds={status.queue.kinds} />
      <Schedule tasks={status.tasks} />
    </div>
  )
}

function Problems({ problems }: { problems: Problem[] }) {
  if (problems.length === 0) {
    return (
      <p>
        <Badge tone="good">{t("运行正常")}</Badge>
      </p>
    )
  }
  return (
    <section>
      <h2 className="mb-3 font-medium">{t("需要处理")}</h2>
      <Card>
        <CardContent>
          <ul className="grid gap-2">
            {problems.map((problem) => (
              <li
                key={`${problem.kind} ${problem.name}`}
                className="flex items-start gap-2 text-destructive"
              >
                <TriangleAlert aria-hidden className="mt-0.5 size-4 shrink-0" />
                <span className="min-w-0 wrap-anywhere">
                  {problemText(problem)}
                </span>
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>
    </section>
  )
}

const spaceText = (space: Space | null) =>
  space === null
    ? "—"
    : I18n.isolate(
        `${Traffic.format(space.available)} / ${Traffic.format(space.total)}`
      )

function Runtime({ status }: { status: SystemStatus }) {
  const { database, mail, backup } = status
  const server: [string, ReactNode][] = [
    [t("程序版本"), <bdi>{status.version || "—"}</bdi>],
    [t("运行时间"), DateTime.uptime(status.uptime_seconds)],
    [t("程序占用内存"), Traffic.format(status.process_memory)],
    [t("服务器可用内存"), spaceText(status.memory)],
    [t("磁盘可用空间"), spaceText(status.disk)],
  ]
  const services: [string, ReactNode][] = [
    [t("数据库版本"), <bdi>{database.version}</bdi>],
    [t("数据库响应时间"), duration(database.latency_ms)],
    [
      t("使用中的数据库连接"),
      I18n.isolate(
        `${I18n.number(database.in_use)} / ${I18n.number(database.max)}`
      ),
    ],
    [t("流量队列"), trafficQueueText(status.traffic_queue)],
    [
      t("近 1 小时邮件"),
      mail.configured
        ? t("成功 {{sent}}，失败 {{failed}}", {
            sent: mail.sent_hour,
            failed: mail.failed_hour,
          })
        : t("没有设置发件服务器"),
    ],
    [
      t("最近备份"),
      backup.running_since !== null ? (
        t("备份中…")
      ) : backup.latest === null ? (
        t("暂无备份")
      ) : (
        <>
          <DateTimeText iso={backup.latest.started_at} />{" "}
          <BackupResult backup={backup.latest} />
        </>
      ),
    ],
  ]
  return (
    <section>
      <h2 className="mb-3 font-medium">{t("运行环境")}</h2>
      <div className="grid gap-3 lg:grid-cols-2">
        {[server, services].map((items, index) => (
          <Card key={index}>
            <CardContent>
              <Details items={items} />
            </CardContent>
          </Card>
        ))}
      </div>
    </section>
  )
}

function QueueStats({ queue }: { queue: QueueStatus }) {
  return (
    <section>
      <h2 className="mb-3 font-medium">{t("任务队列")}</h2>
      <ul className="grid grid-cols-2 gap-3 lg:grid-cols-5">
        <StatCard
          label={t("等待中")}
          value={I18n.number(queue.pending)}
          hint={t("执行中 {{number}}", {
            number: I18n.number(queue.running),
          })}
        />
        <StatCard
          label={t("最长等待")}
          value={waitText(queue.delay_seconds)}
        />
        <StatCard
          label={t("每分钟处理")}
          value={I18n.number(queue.per_minute)}
        />
        <StatCard
          label={t("近 1 小时完成")}
          value={I18n.number(queue.done_hour)}
          hint={t("失败 {{number}}", {
            number: I18n.number(queue.failed_hour),
          })}
        />
        <StatCard
          label={t("近 24 小时完成")}
          value={I18n.number(queue.done_day)}
          hint={t("失败 {{number}}", {
            number: I18n.number(queue.failed_day),
          })}
        />
      </ul>
    </section>
  )
}

function JobKinds({ kinds }: { kinds: JobKind[] }) {
  return (
    <section>
      <h2 className="mb-4 font-medium">{t("近 1 小时的任务")}</h2>
      <DataList
        label={t("近 1 小时的任务")}
        rows={kinds.map((kind, id) => ({ ...kind, id }))}
        rowKey={({ id }) => id}
        empty={t("暂无任务")}
        columns={[
          {
            header: t("任务"),
            cell: ({ kind }) => (
              <span className="font-mono text-sm">
                <bdi>{kind}</bdi>
              </span>
            ),
          },
          { header: t("数量"), cell: ({ total }) => I18n.number(total) },
          {
            header: t("失败"),
            cell: ({ failed }) =>
              failed === 0 ? (
                I18n.number(failed)
              ) : (
                <span className="text-destructive">{I18n.number(failed)}</span>
              ),
          },
          {
            header: t("平均等待"),
            cell: ({ average_wait_ms }) => duration(average_wait_ms),
          },
          {
            header: t("平均耗时"),
            cell: ({ average_time_ms }) => duration(average_time_ms),
          },
          {
            header: t("最长耗时"),
            cell: ({ max_time_ms }) => duration(max_time_ms),
          },
        ]}
      />
    </section>
  )
}

function Schedule({ tasks }: { tasks: ScheduledTask[] }) {
  return (
    <section>
      <h2 className="mb-4 font-medium">{t("周期任务")}</h2>
      <DataList
        label={t("周期任务")}
        rows={tasks.map((task, id) => ({ ...task, id }))}
        rowKey={({ id }) => id}
        empty={t("暂无周期任务")}
        columns={[
          { header: t("名称"), cell: ({ name }) => taskName(name) },
          {
            header: t("间隔"),
            cell: ({ interval_seconds }) => DateTime.uptime(interval_seconds),
          },
          {
            header: t("最近执行"),
            cell: ({ last_run_at }) =>
              last_run_at === null ? "—" : <DateTimeText iso={last_run_at} />,
          },
          {
            header: t("结果"),
            long: true,
            cell: (task) => <TaskResult task={task} />,
          },
        ]}
      />
    </section>
  )
}

function TaskResult({ task }: { task: ScheduledTask }) {
  if (task.last_run_at === null && !task.overdue) return "—"
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      {task.overdue && <Badge tone="danger">{t("超时未执行")}</Badge>}
      {task.last_error ? (
        <span className="text-destructive">{task.last_error}</span>
      ) : (
        !task.overdue && <Badge tone="good">{t("成功")}</Badge>
      )}
    </span>
  )
}
