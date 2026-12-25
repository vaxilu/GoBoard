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
      {logo && (
        <img src={logo} alt="" className="size-6 shrink-0 object-contain" />
      )}
      <bdi className="truncate font-semibold">{name}</bdi>
    </span>
  )
}
