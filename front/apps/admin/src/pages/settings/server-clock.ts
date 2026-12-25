// 服务器所在时区的当前时间，按打开页面时与浏览器时间的差值推算
export class ServerClock {
  // 与 UTC 的差，如 UTC+08:00
  readonly zone: string
  private readonly ahead: number

  constructor(iso: string) {
    this.zone = `UTC${iso.slice(19).replace("Z", "+00:00")}`
    this.ahead = Date.parse(`${iso.slice(0, 19)}Z`) - Date.now()
  }

  now(): string {
    return new Date(Date.now() + this.ahead).toISOString().slice(11, 16)
  }
}
