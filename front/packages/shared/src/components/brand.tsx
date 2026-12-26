import { cn } from "cn"

// 站点图标与名称，配置加载完成前为空白
export function Brand({
  name,
  logo,
  className,
}: {
  name: string | undefined
  logo: string | undefined
  className?: string
}) {
  return (
    <span className={cn("flex min-w-0 items-center gap-2", className)}>
      {logo ? (
        <img src={logo} alt="" className="size-6 shrink-0 object-contain" />
      ) : name && (
        <span aria-hidden className="grid size-7 shrink-0 place-items-center rounded-lg bg-primary font-bold text-primary-foreground">
          {Array.from(name)[0]}
        </span>
      )}
      <bdi className="truncate font-semibold">{name}</bdi>
    </span>
  )
}
