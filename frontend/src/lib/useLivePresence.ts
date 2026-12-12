import { useCallback, useEffect, useRef } from 'react'
import { apiBase, request } from './api'
import { liveUsersEnabled, useLiveUsersEnabled } from './liveUserMode'

const heartbeatInterval = 20_000

function createTabId() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
}

export function useLivePresence(token: string, userId?: string) {
  const tokenRef = useRef(token)
  tokenRef.current = token
  const disconnect = useRef<(() => void) | null>(null)
  const authenticated = !!token
  const enabled = useLiveUsersEnabled()

  useEffect(() => {
    if (!authenticated || !userId || !enabled) return
    let tabId = createTabId()
    let lastToken = tokenRef.current
    let pending: Promise<void> | undefined

    function heartbeat() {
      if (!tabId || pending || !tokenRef.current || !liveUsersEnabled()) return
      lastToken = tokenRef.current
      const activeTab = tabId
      const controller = new AbortController()
      const timeout = window.setTimeout(() => controller.abort(), 8_000)
      pending = request('/auth/presence', lastToken, 'POST', {
        tabId: activeTab,
        visible: document.visibilityState === 'visible',
      }, controller.signal).then(() => undefined).catch(() => undefined).finally(() => {
        window.clearTimeout(timeout)
        if (tabId === activeTab) pending = undefined
      })
    }

    function leave(pageClosing = false) {
      if (!tabId) return
      const url = apiBase + '/auth/presence/' + tabId
      const accessToken = tokenRef.current || lastToken
      const previousHeartbeat = pending
      pending = undefined
      tabId = ''
      if (!liveUsersEnabled()) return
      const removeTab = () => fetch(url, {
        method: 'DELETE',
        headers: { Authorization: 'Bearer ' + accessToken },
        keepalive: true,
      }).catch(() => undefined)
      // A page can disappear before a pending request settles. In that case
      // the server timeout also clears any heartbeat that arrives afterward.
      if (pageClosing || !previousHeartbeat) void removeTab()
      else void previousHeartbeat.then(removeTab)
    }

    function resume() {
      if (!tabId) tabId = createTabId()
      heartbeat()
    }

    const hide = () => leave(true)
    disconnect.current = () => leave()
    heartbeat()
    const timer = window.setInterval(heartbeat, heartbeatInterval)
    document.addEventListener('visibilitychange', heartbeat)
    window.addEventListener('pagehide', hide)
    window.addEventListener('pageshow', resume)
    window.addEventListener('online', heartbeat)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', heartbeat)
      window.removeEventListener('pagehide', hide)
      window.removeEventListener('pageshow', resume)
      window.removeEventListener('online', heartbeat)
      leave()
      disconnect.current = null
    }
  }, [authenticated, enabled, userId])

  return useCallback(() => disconnect.current?.(), [])
}
