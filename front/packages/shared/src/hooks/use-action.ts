import { useState } from "react"

import { ApiError } from "../lib/api-client"

export function useAction() {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string>()

  async function run(action: () => Promise<void>): Promise<void> {
    setError(undefined)
    setPending(true)
    try {
      await action()
    } catch (reason) {
      setError(ApiError.messageOf(reason))
    } finally {
      setPending(false)
    }
  }

  return { pending, error, setError, run }
}
