import { FormError } from "@goboard/shared/components/fields"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { useEffect, useRef, useState, type RefObject } from "react"

import type { SiteConfig } from "../api/site"

type CaptchaConfig = NonNullable<SiteConfig["captcha"]>

interface Provider {
  render(container: HTMLElement, options: Record<string, unknown>): unknown
  getResponse(widget: unknown): string | undefined
  reset(widget: unknown): void
}

interface Recaptcha extends Provider {
  ready(callback: () => void): void
  execute(widget: unknown, options: { action: string }): Promise<string>
}

declare global {
  interface Window {
    grecaptcha?: Recaptcha
    turnstile?: Provider
  }
}

class CaptchaWidget {
  private static readonly scripts = new Map<string, Promise<void>>()

  private readonly container: HTMLElement
  private readonly response: () => Promise<string | undefined>

  private constructor(
    container: HTMLElement,
    response: () => Promise<string | undefined>
  ) {
    this.container = container
    this.response = response
  }

  static async mount(
    { type, site_key }: CaptchaConfig,
    parent: HTMLElement
  ): Promise<CaptchaWidget> {
    // 服务商会记住渲染过的元素，每次用新的元素
    const container = document.createElement("div")
    const dark = document.documentElement.classList.contains("dark")
    const options = {
      sitekey: site_key,
      theme: dark ? "dark" : "light",
      // 标准尺寸的宽度，最窄的手机放不下
      size: parent.parentElement!.clientWidth < 304 ? "compact" : "normal",
    }
    switch (type) {
      case "turnstile": {
        const provider = await CaptchaWidget.turnstile()
        parent.append(container)
        const id = provider.render(container, options)
        return CaptchaWidget.interactive(container, provider, id)
      }
      case "recaptcha": {
        const provider = await CaptchaWidget.recaptcha()
        parent.append(container)
        const id = provider.render(container, options)
        return CaptchaWidget.interactive(container, provider, id)
      }
      case "recaptcha_v3": {
        const provider = await CaptchaWidget.recaptcha()
        parent.append(container)
        const id = provider.render(container, { ...options, size: "invisible" })
        // 后端只接受 account 这个操作名
        return new CaptchaWidget(container, () =>
          provider.execute(id, { action: "account" })
        )
      }
      default:
        return type satisfies never
    }
  }

  // 令牌只能使用一次，取出后重置以便下次验证
  private static interactive(
    container: HTMLElement,
    provider: Provider,
    id: unknown
  ): CaptchaWidget {
    return new CaptchaWidget(container, async () => {
      const token = provider.getResponse(id)
      if (token) provider.reset(id)
      return token
    })
  }

  async token(): Promise<string> {
    const token = await this.response()
    if (!token) {
      throw new ApiError(0, "captcha_required", t("请先完成人机验证"))
    }
    return token
  }

  remove(): void {
    this.container.remove()
  }

  private static async turnstile(): Promise<Provider> {
    await CaptchaWidget.load(
      "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit"
    )
    return window.turnstile!
  }

  private static async recaptcha(): Promise<Recaptcha> {
    // google.com 在部分地区无法访问，recaptcha.net 是官方提供的替代域名
    await CaptchaWidget.load(
      "https://www.recaptcha.net/recaptcha/api.js?render=explicit"
    )
    await new Promise<void>((resolve) => window.grecaptcha!.ready(resolve))
    return window.grecaptcha!
  }

  private static load(src: string): Promise<void> {
    let loaded = CaptchaWidget.scripts.get(src)
    if (!loaded) {
      loaded = new Promise<void>((resolve, reject) => {
        const script = document.createElement("script")
        script.src = src
        script.onload = () => resolve()
        script.onerror = () => {
          CaptchaWidget.scripts.delete(src)
          script.remove()
          reject(new Error(src))
        }
        document.head.append(script)
      })
      CaptchaWidget.scripts.set(src, loaded)
    }
    return loaded
  }
}

export interface Captcha {
  config: CaptchaConfig | null
  parent: RefObject<HTMLDivElement | null>
  failed: boolean
  // 取得一次性令牌，没有开启人机验证时为空串
  token: () => Promise<string>
}

// 在表单里放 <CaptchaField captcha={captcha} />，提交前调用 captcha.token()
export function useCaptcha(config: CaptchaConfig | null = null): Captcha {
  const parent = useRef<HTMLDivElement>(null)
  const widget = useRef<CaptchaWidget>(undefined)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!config || !parent.current) return
    let unmounted = false
    CaptchaWidget.mount(config, parent.current).then(
      (mounted) => {
        if (unmounted) mounted.remove()
        else widget.current = mounted
      },
      () => setFailed(true)
    )
    return () => {
      unmounted = true
      widget.current?.remove()
      widget.current = undefined
    }
  }, [config])

  async function token(): Promise<string> {
    if (!config) return ""
    if (!widget.current) {
      throw new ApiError(0, "captcha_loading", t("人机验证还没有加载完成"))
    }
    return widget.current.token()
  }

  return { config, parent, failed, token }
}

export function CaptchaField({ captcha }: { captcha: Captcha }) {
  if (!captcha.config) return null
  return (
    <>
      <div ref={captcha.parent} className="empty:hidden" />
      {captcha.failed && (
        <FormError>{t("人机验证加载失败，请刷新页面重试")}</FormError>
      )}
    </>
  )
}
