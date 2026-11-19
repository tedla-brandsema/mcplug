import { useEffect, useState } from "react"

type Result<T> = {
  data: T
  ok: boolean
  href: string
}

export async function request<T>(path: string, body?: URLSearchParams, signal?: AbortSignal): Promise<Result<T>> {
  const response = await fetch(`/api${path}`, {
    method: body ? "POST" : "GET",
    headers: { Accept: "application/json" },
    body,
    signal,
  })
  if (!response.headers.get("Content-Type")?.startsWith("application/json")) {
    throw new Error(response.ok ? "The editor returned an unexpected response." : (await response.text()).trim() || response.statusText)
  }
  const url = new URL(response.url)
  const pathAfterRedirect = url.pathname.slice("/api".length)
  const href = (pathAfterRedirect === "/groups" ? "/" : pathAfterRedirect) + url.search
  return { data: await response.json() as T, ok: response.ok, href }
}

export async function save(path: string, body: URLSearchParams) {
  const result = await request<{ error?: string }>(path, body)
  if (!result.ok) throw new Error(result.data.error || "Could not save the change.")
  window.location.assign(result.href)
}

function messageFrom(error: unknown) {
  return error instanceof Error ? error.message : "An unexpected error occurred."
}

export function usePage<T extends { error?: string }>(path: string) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState("")
  useEffect(() => {
    const controller = new AbortController()
    request<T>(path, undefined, controller.signal).then((result) => {
      if (!result.ok) throw new Error(result.data.error || "Could not load this page.")
      setData(result.data)
    }).catch((error: unknown) => {
      if (!controller.signal.aborted) setError(messageFrom(error))
    })
    return () => controller.abort()
  }, [path])
  return { data, error }
}

export function useAction() {
  const [pending, setPending] = useState("")
  const [error, setError] = useState("")
  const run = async (action: string, work: () => Promise<void>) => {
    setPending(action)
    setError("")
    try {
      await work()
    } catch (error) {
      setError(messageFrom(error))
    } finally {
      setPending("")
    }
  }
  return { pending, error, run }
}
