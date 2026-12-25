import {
  closestCenter,
  DndContext,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  type Active,
  type Over,
} from "@dnd-kit/core"
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable"
import { CSS } from "@dnd-kit/utilities"
import { GripVertical } from "lucide-react"
import { useEffect, useRef, useState, type ReactNode } from "react"
import { cn } from "cn"

import { useAction } from "../hooks/use-action"
import { t } from "../lib/i18n"
import { Button } from "./button"
import { FormError } from "./fields"

interface Item {
  id: number
  content: ReactNode
}

// 由 DataList 的 onReorder 使用
export default function ReorderList({
  label,
  items: initial,
  onSave,
  onCancel,
}: {
  label: string
  items: Item[]
  onSave: (ids: number[]) => Promise<void>
  onCancel: () => void
}) {
  const [items, setItems] = useState(initial)
  const { pending, error, run } = useAction()
  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    })
  )

  // “编辑排序”按钮随工具栏消失，把焦点交给第一个拖动按钮
  const list = useRef<HTMLOListElement>(null)
  useEffect(() => list.current?.querySelector("button")?.focus(), [])

  const position = ({ id }: Active | Over) =>
    items.findIndex((item) => item.id === id) + 1

  return (
    <>
      <div className="sticky top-[calc(env(safe-area-inset-top)+3.5rem)] z-5 mb-3 flex flex-wrap items-center justify-end gap-2 bg-background py-2 lg:top-0">
        <FormError>{error}</FormError>
        <Button variant="outline" disabled={pending} onClick={onCancel}>
          {t("取消")}
        </Button>
        <Button
          disabled={pending}
          onClick={() => void run(() => onSave(items.map(({ id }) => id)))}
        >
          {pending ? t("提交中…") : t("保存排序")}
        </Button>
      </div>
      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        accessibility={{
          screenReaderInstructions: {
            draggable: t("按空格键拿起，用方向键移动，再按空格键放下"),
          },
          announcements: {
            onDragStart: ({ active }) =>
              t("已拿起第 {{position}} 项", { position: position(active) }),
            onDragOver: ({ over }) =>
              over
                ? t("移动到第 {{position}} 位", { position: position(over) })
                : undefined,
            onDragEnd: ({ over }) =>
              over
                ? t("已放到第 {{position}} 位", { position: position(over) })
                : undefined,
            onDragCancel: () => t("已取消移动"),
          },
        }}
        onDragEnd={({ active, over }) => {
          if (over) {
            setItems(arrayMove(items, position(active) - 1, position(over) - 1))
          }
        }}
      >
        <SortableContext items={items} strategy={verticalListSortingStrategy}>
          <ol ref={list} aria-label={label} className="grid gap-2">
            {items.map((item, index) => (
              <Row
                key={item.id}
                number={index + 1}
                disabled={pending}
                {...item}
              />
            ))}
          </ol>
        </SortableContext>
      </DndContext>
    </>
  )
}

function Row({
  id,
  content,
  number,
  disabled,
}: Item & { number: number; disabled: boolean }) {
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id, disabled })

  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={cn(
        "flex min-w-0 items-center gap-1 rounded-xl bg-card pe-4 text-sm ring-1 ring-foreground/10",
        isDragging && "relative z-1 shadow-lg"
      )}
    >
      <button
        type="button"
        ref={setActivatorNodeRef}
        {...attributes}
        {...listeners}
        aria-label={t("移动第 {{number}} 项", { number })}
        className="flex size-11 shrink-0 cursor-grab touch-none items-center justify-center rounded-xl text-muted-foreground outline-none focus-visible:ring-3 focus-visible:ring-ring/60"
      >
        <GripVertical className="size-4" aria-hidden />
      </button>
      <div className="min-w-0 flex-1 py-2 font-medium wrap-anywhere">
        {content}
      </div>
    </li>
  )
}
