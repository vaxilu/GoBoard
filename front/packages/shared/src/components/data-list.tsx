import { ArrowDown, ArrowDownUp, ArrowUp, ArrowUpDown } from "lucide-react"
import {
  lazy,
  Suspense,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react"
import { flushSync } from "react-dom"
import { cn } from "cn"

import { useKeptFocus } from "../hooks/use-kept-focus"
import { useMediaQuery } from "../hooks/use-media-query"
import { I18n, t } from "../lib/i18n"
import {
  HiddenColumns,
  Selections,
  type Selection,
  type Sort,
} from "../lib/list-state"
import { Button } from "./button"
import { Card, CardContent } from "./card"
import { EmptyState } from "./empty-state"
import { SelectField } from "./fields"
import { Details } from "./page"
import { Loading } from "./query-view"
import { Toast } from "./toast"

// 拖动库只在进入排序模式时加载
const ReorderList = lazy(() => import("./reorder-list"))
const ColumnMenu = lazy(() => import("./column-menu"))

export interface Column<T> {
  header: string
  cell: (row: T) => ReactNode
  // 内容可能很长，表格中允许在任意位置换行；其余列不换行
  long?: boolean
  // 稳定的列标识，不随语言变化。设置后可以被用户隐藏，也是排序时的字段名
  key?: string
  sortable?: boolean
  // 点击表头时先按降序排列
  descFirst?: boolean
  // 默认隐藏，用户可以在“显示的列”中打开。需要设置 key，并给列表设置 name
  hidden?: boolean
}

export interface ListSelection {
  value: Selection
  onChange: (selection: Selection) => void
  // 符合当前筛选条件的总数，大于已选数量时提供“选择全部”
  total: number
  // 批量操作按钮
  actions: ReactNode
}

// 宽屏显示为表格，窄屏或表格放不下时每行显示为一张卡片。第一列是该行的标题
export function DataList<T>(props: ComponentProps<typeof Content<T>>) {
  return (
    <div {...useKeptFocus()}>
      <Content {...props} />
    </div>
  )
}

function Content<T>({
  label,
  rows: loaded,
  rowKey,
  columns: [title, ...rest],
  actions,
  empty,
  name,
  sort,
  onSort,
  selection,
  onReorder,
}: {
  label: string
  rows: T[]
  rowKey: (row: T) => number
  columns: [Column<T>, ...Column<T>[]]
  actions?: (row: T) => ReactNode
  empty: string
  // 列表名，设置后用户可以隐藏带 key 的列，选择保存在本地
  name?: string
  sort?: Sort
  // 设置后 sortable 的列可以排序，undefined 表示恢复默认顺序
  onSort?: (sort: Sort | undefined) => void
  selection?: ListSelection
  // 设置后可以拖动排序，保存时传入全部行的新顺序。rows 必须是完整列表，不能分页
  onReorder?: (ids: number[]) => Promise<void>
}) {
  const [hidden, setHidden] = useState(() =>
    name
      ? new HiddenColumns(name).load(
          rest.flatMap(({ key, hidden }) => (key && hidden ? [key] : []))
        )
      : []
  )
  const [reordering, setReordering] = useState(false)
  const reorderButton = useRef<HTMLButtonElement>(null)
  // 保存排序后，在新数据到达前按新顺序显示
  const before = loaded.map(rowKey).join()
  const [saved, setSaved] = useState<{ before: string; ids: number[] }>()
  if (saved && saved.before !== before) setSaved(undefined)
  const rows =
    saved?.before === before
      ? saved.ids.map((id) => loaded.find((row) => rowKey(row) === id)!)
      : loaded

  const columns = rest.filter(({ key }) => !key || !hidden.includes(key))
  const optional = name ? rest.filter(({ key }) => key) : []
  const sortable = onSort
    ? [title, ...columns].filter(({ key, sortable }) => key && sortable)
    : []
  const ids = rows.map(rowKey)
  const { frame, wide, tight, wrap } = useTableLayout(
    [I18n.language, ...ids, ...columns.map(({ header }) => header)].join()
  )

  if (rows.length === 0) return <EmptyState>{empty}</EmptyState>

  function closeReorder() {
    flushSync(() => setReordering(false))
    reorderButton.current?.focus()
  }

  if (reordering && onReorder) {
    return (
      <Suspense fallback={<Loading />}>
        <ReorderList
          label={label}
          items={rows.map((row) => ({
            id: rowKey(row),
            content: title.cell(row),
          }))}
          onSave={async (ids) => {
            await onReorder(ids)
            setSaved({ before, ids })
            closeReorder()
          }}
          onCancel={closeReorder}
        />
      </Suspense>
    )
  }

  function toggleColumn(key: string, visible: boolean) {
    const next = visible
      ? hidden.filter((item) => item !== key)
      : [...hidden, key]
    setHidden(next)
    if (name) new HiddenColumns(name).save(next)
    if (!visible && sort?.key === key) onSort?.(undefined)
  }

  function toggleRows(changed: number[], checked: boolean) {
    if (!selection) return
    const next = Selections.toggle(selection.value, changed, checked, ids)
    if (selection.value.all && next.ids.size > 0) {
      Toast.success(
        t("已改为只选择本页的其余 {{count}} 条", { count: next.ids.size })
      )
    }
    selection.onChange(next)
  }

  const checkRow = (row: T) =>
    selection && (
      <RowCheckbox
        label={t("选择第 {{number}} 行", { number: rows.indexOf(row) + 1 })}
        checked={Selections.has(selection.value, rowKey(row))}
        onChange={(checked) => toggleRows([rowKey(row)], checked)}
      />
    )

  const checkPage = selection && (
    <PageCheckbox
      ids={ids}
      value={selection.value}
      onChange={(checked) => toggleRows(ids, checked)}
    />
  )

  const toolbar = (optional.length > 0 ||
    onReorder ||
    (!wide && (sortable.length > 0 || selection))) && (
    <div className="mb-3 flex flex-wrap items-end gap-2">
      {!wide && checkPage && (
        <span className="flex items-center text-sm">
          {checkPage}
          {t("全选本页")}
        </span>
      )}
      <div className="ms-auto flex flex-wrap items-end justify-end gap-2">
        {!wide && onSort && sortable.length > 0 && (
          <SortSelect columns={sortable} sort={sort} onSort={onSort} />
        )}
        {onReorder && (
          <span title={sort && t("取消按列排序后才能编辑")}>
            <Button
              ref={reorderButton}
              variant="outline"
              disabled={sort !== undefined}
              onClick={() => setReordering(true)}
            >
              <ArrowUpDown />
              {t("编辑排序")}
            </Button>
          </span>
        )}
        {optional.length > 0 && (
          <Suspense fallback={<span className="size-11 compact:size-9" />}>
            <ColumnMenu
              columns={optional}
              hidden={hidden}
              onToggle={toggleColumn}
            />
          </Suspense>
        )}
      </div>
    </div>
  )

  const bar = selection && <SelectionBar {...selection} />

  if (!wide) {
    return (
      <>
        {toolbar}
        <ul aria-label={label} className="grid gap-3 md:grid-cols-2">
          {rows.map((row) => (
            <li key={rowKey(row)} data-row className="min-w-0">
              <Card className="h-full">
                <CardContent className="grid gap-3">
                  <div className="flex min-w-0 items-start">
                    {selection && (
                      <span className="-ms-3 -mt-2.5 -mb-3">
                        {checkRow(row)}
                      </span>
                    )}
                    <div className="min-w-0 flex-1 text-base font-medium wrap-anywhere">
                      {title.cell(row)}
                    </div>
                  </div>
                  <Details
                    items={columns.map(({ header, cell }) => [
                      header,
                      cell(row),
                    ])}
                  />
                </CardContent>
                {actions && (
                  <div className="mt-auto flex flex-wrap gap-2 px-4">
                    {actions(row)}
                  </div>
                )}
              </Card>
            </li>
          ))}
        </ul>
        {bar}
      </>
    )
  }

  return (
    <>
      {toolbar}
      <Card ref={frame} className="py-0">
        <table aria-label={label} className="w-full text-start text-sm">
          <thead className="border-b bg-muted/70 text-muted-foreground">
            <tr>
              {selection && <td className="w-0 ps-1">{checkPage}</td>}
              {[title, ...columns].map((column) => (
                <HeaderCell
                  key={column.header}
                  column={column}
                  sort={sort}
                  tight={tight}
                  onSort={sortable.includes(column) ? onSort : undefined}
                />
              ))}
              {actions && (
                <th className="px-4 py-3 text-end font-medium">{t("操作")}</th>
              )}
            </tr>
          </thead>
          <tbody className="divide-y">
            {rows.map((row) => (
              <tr key={rowKey(row)} data-row className="transition-colors hover:bg-primary/5">
                {selection && <td className="w-0 ps-1">{checkRow(row)}</td>}
                <th
                  scope="row"
                  className={cn(
                    "py-2.5 pe-3 text-start font-medium wrap-anywhere",
                    tight ? "min-w-36" : "min-w-48",
                    selection ? "ps-1" : "ps-4"
                  )}
                >
                  {title.cell(row)}
                </th>
                {columns.map(({ header, cell, long }) => (
                  <td
                    key={header}
                    className={cn(
                      "py-2.5 tabular-nums",
                      tight ? "px-1.5" : "px-3 whitespace-nowrap",
                      long && "wrap-anywhere whitespace-normal",
                      long && (tight ? "min-w-24" : "min-w-32")
                    )}
                  >
                    {cell(row)}
                  </td>
                ))}
                {actions && (
                  <td className={cn("py-2.5 pe-4", tight ? "ps-1.5" : "ps-4")}>
                    <div
                      className={cn(
                        "flex justify-end gap-1",
                        wrap && "flex-wrap"
                      )}
                    >
                      {actions(row)}
                    </div>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      {bar}
    </>
  )
}

// 列数、语言和内容长度都会影响表格宽度，先按表格排版，超出容器时依次允许各列换行、
// 操作按钮换行，仍放不下再改用卡片。
// contentKey 或窗口宽度变化后重新判断；都在绘制前完成，不会闪动
function useTableLayout(contentKey: string) {
  const desktop = useMediaQuery("(min-width: 80rem)")
  const frame = useRef<HTMLDivElement>(null)
  const [overflow, setOverflow] = useState({ attempt: "", times: 0 })
  const [resizes, setResizes] = useState(0)
  const attempt = `${resizes},${contentKey}`
  const times = overflow.attempt === attempt ? overflow.times : 0

  useLayoutEffect(() => {
    const listener = () => setResizes((count) => count + 1)
    window.addEventListener("resize", listener)
    return () => window.removeEventListener("resize", listener)
  }, [])

  useLayoutEffect(() => {
    const element = frame.current
    if (element && element.scrollWidth > element.clientWidth) {
      setOverflow({ attempt, times: times + 1 })
    }
  })

  return {
    frame,
    wide: desktop && times < 3,
    tight: times > 0,
    wrap: times > 1,
  }
}

function HeaderCell<T>({
  column: { header, key, descFirst = false },
  sort,
  tight,
  onSort,
}: {
  column: Column<T>
  sort: Sort | undefined
  tight: boolean
  onSort: ((sort: Sort | undefined) => void) | undefined
}) {
  const className = cn(
    "py-3 text-start font-medium first:ps-4 [td+&]:ps-1",
    tight ? "px-1.5" : "px-3 whitespace-nowrap"
  )
  if (!key || !onSort) return <th className={className}>{header}</th>

  const active = sort?.key === key ? sort : undefined
  return (
    <th
      className={className}
      aria-sort={
        active ? (active.desc ? "descending" : "ascending") : undefined
      }
    >
      <button
        type="button"
        className={cn(
          "-mx-1 -my-1.5 inline-flex min-h-11 items-center gap-1 rounded-md px-1 text-start outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/60 compact:min-h-8",
          active && "text-foreground"
        )}
        // 依次为升序、降序、默认，descFirst 时先降序
        onClick={() =>
          onSort(
            !active
              ? { key, desc: descFirst }
              : active.desc === descFirst
                ? { key, desc: !descFirst }
                : undefined
          )
        }
      >
        {header}
        {active ? (
          active.desc ? (
            <ArrowDown className="size-3.5" aria-hidden />
          ) : (
            <ArrowUp className="size-3.5" aria-hidden />
          )
        ) : (
          <ArrowDownUp className="size-3.5 opacity-50" aria-hidden />
        )}
      </button>
    </th>
  )
}

function SortSelect<T>({
  columns,
  sort,
  onSort,
}: {
  columns: Column<T>[]
  sort: Sort | undefined
  onSort: (sort: Sort | undefined) => void
}) {
  return (
    <SelectField
      label={t("排序")}
      value={sort ? `${sort.desc ? "-" : ""}${sort.key}` : ""}
      onChange={({ target: { value } }) =>
        onSort(
          value === ""
            ? undefined
            : { key: value.replace(/^-/, ""), desc: value.startsWith("-") }
        )
      }
    >
      <option value="">{t("默认")}</option>
      {columns.flatMap(({ key, header }) => [
        <option key={key} value={key}>
          {t("{{name}}：升序", { name: header })}
        </option>,
        <option key={`-${key}`} value={`-${key}`}>
          {t("{{name}}：降序", { name: header })}
        </option>,
      ])}
    </SelectField>
  )
}

function RowCheckbox({
  label,
  checked,
  indeterminate = false,
  onChange,
}: {
  label: string
  checked: boolean
  indeterminate?: boolean
  onChange: (checked: boolean) => void
}) {
  return (
    <label className="flex size-11 cursor-pointer items-center justify-center compact:size-9">
      <input
        type="checkbox"
        aria-label={label}
        className="size-4.5 accent-primary"
        checked={checked}
        ref={(input) => {
          if (input) input.indeterminate = indeterminate
        }}
        onChange={(event) => onChange(event.target.checked)}
      />
    </label>
  )
}

function PageCheckbox({
  ids,
  value,
  onChange,
}: {
  ids: number[]
  value: Selection
  onChange: (checked: boolean) => void
}) {
  const count = ids.filter((id) => Selections.has(value, id)).length
  return (
    <RowCheckbox
      label={t("全选本页")}
      checked={count === ids.length}
      indeterminate={count > 0 && count < ids.length}
      onChange={onChange}
    />
  )
}

// 有选中的行时显示在列表之后，滚动时保持在屏幕底部，不会使列表移位
function SelectionBar({ value, total, actions, onChange }: ListSelection) {
  const count = Selections.count(value, total)
  if (count === 0) return null
  return (
    <div className="sticky bottom-[max(0.5rem,env(safe-area-inset-bottom))] z-5 mt-3 flex flex-wrap items-center gap-2 rounded-xl bg-popover px-3 py-2 text-sm shadow-md ring-1 ring-foreground/10">
      <span role="status" className="tabular-nums">
        {t("已选 {{count}} 条", { count })}
      </span>
      {!value.all && total > count && (
        <Button
          size="sm"
          variant="link"
          onClick={() => onChange({ ids: new Set(), all: true })}
        >
          {t("选择全部符合条件的 {{count}} 条", { count: total })}
        </Button>
      )}
      <div className="ms-auto flex flex-wrap items-center gap-2">
        {actions}
        <Button
          size="sm"
          variant="ghost"
          onClick={() => onChange(Selections.none)}
        >
          {t("取消选择")}
        </Button>
      </div>
    </div>
  )
}
