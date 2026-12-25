import { useEffect, useState } from "react"

// 距离指定时刻的剩余秒数
export function useCountdown(until: number): number {
  const remaining = () => Math.max(0, Math.ceil((until - Date.now()) / 1000))
  const [seconds, setSeconds] = useState(remaining)

  useEffect(() => {
    const tick = () => {
      const left = remaining()
      setSeconds(left)
      if (left === 0) clearInterval(timer)
    }
    const timer = setInterval(tick, 500)
    tick()
    return () => clearInterval(timer)
  }, [until])

  return seconds
}
