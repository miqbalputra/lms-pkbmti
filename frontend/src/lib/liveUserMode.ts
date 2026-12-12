import { useSyncExternalStore } from 'react'

let revision = -1
let enabled = false
const listeners = new Set<() => void>()

export function readLiveUserMode(value: string | null) {
  const match = value?.match(/^(\d+):(true|false)$/)
  if (!match) return
  const nextRevision = Number(match[1])
  if (!Number.isSafeInteger(nextRevision) || nextRevision <= revision) return
  revision = nextRevision
  const nextEnabled = match[2] === 'true'
  if (enabled !== nextEnabled) {
    enabled = nextEnabled
    listeners.forEach(listener => listener())
  }
}

export const liveUsersEnabled = () => enabled

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

export function useLiveUsersEnabled() {
  return useSyncExternalStore(subscribe, liveUsersEnabled)
}
