import { useEffect, useRef, useState } from 'react'
import { Activity, GraduationCap, RefreshCw, Users } from 'lucide-react'
import { Alert, AlertDescription } from '../components/ui/alert'
import { Badge } from '../components/ui/badge'
import { Button } from '../components/ui/button'
import { Card } from '../components/ui/card'
import { EmptyState, PageToolbar } from '../components/ui/page'
import { Select } from '../components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../components/ui/table'
import { request } from '../lib/api'
import { useLiveUsersEnabled } from '../lib/liveUserMode'
import { WIB_TIME_ZONE } from '../lib/wib'

type LiveUser = {
  id: string
  name: string
  username: string
  role: string
  lastSeen: string
  visible: boolean
}

type LiveUserStatus = { users: LiveUser[]; checkedAt: string; expiresAfterSeconds: number }

const pollInterval = 5_000
const roleLabels: Record<string, string> = {
  admin: 'Admin',
  guru: 'Guru',
  kepala_sekolah: 'Kepala Sekolah',
  siswa: 'Peserta Didik',
  orang_tua: 'Orang Tua',
}
const clock = new Intl.DateTimeFormat('id-ID', {
  timeZone: WIB_TIME_ZONE, hour: '2-digit', minute: '2-digit', second: '2-digit',
})
const timeLabel = (value: string) => clock.format(new Date(value)) + ' WIB'

export function LiveUsersView({ token, currentUserId }: { token: string; currentUserId: string }) {
  const enabled = useLiveUsersEnabled()
  const [data, setData] = useState<LiveUserStatus | null>(null)
  const [error, setError] = useState('')
  const [refreshing, setRefreshing] = useState(false)
  const [role, setRole] = useState('')
  const [savingMode, setSavingMode] = useState(false)
  const [modeError, setModeError] = useState('')
  const refresh = useRef<(() => void) | null>(null)

  useEffect(() => {
    if (!enabled) {
      setData(null)
      setError('')
      setRefreshing(false)
      return
    }
    let disposed = false
    let timer: number | undefined
    let running: AbortController | undefined

    async function load() {
      if (disposed || running) return
      window.clearTimeout(timer)
      const controller = new AbortController()
      running = controller
      const timeout = window.setTimeout(() => controller.abort(), 8_000)
      setRefreshing(true)
      try {
        const result: LiveUserStatus | null = await request('/live-users', token, 'GET', undefined, controller.signal)
        if (!disposed) {
          setData(result)
          setError('')
        }
      } catch (err) {
        if (!disposed) {
          setError(controller.signal.aborted ? 'Server belum merespons.' : err instanceof Error ? err.message : 'Pemeriksaan gagal.')
        }
      } finally {
        window.clearTimeout(timeout)
        running = undefined
        if (!disposed) {
          setRefreshing(false)
          timer = window.setTimeout(load, pollInterval)
        }
      }
    }

    const sync = () => void load()
    refresh.current = sync
    sync()
    window.addEventListener('focus', sync)
    window.addEventListener('online', sync)
    return () => {
      disposed = true
      window.clearTimeout(timer)
      running?.abort()
      window.removeEventListener('focus', sync)
      window.removeEventListener('online', sync)
      refresh.current = null
    }
  }, [token, enabled])

  async function toggleMode() {
    setModeError('')
    setSavingMode(true)
    const controller = new AbortController()
    const timeout = window.setTimeout(() => controller.abort(), 8_000)
    try {
      await request('/live-users/settings', token, 'PUT', { enabled: !enabled }, controller.signal)
    } catch (err) {
      setModeError(controller.signal.aborted ? 'Server belum merespons.' : err instanceof Error ? err.message : 'Pengaturan gagal disimpan.')
    } finally {
      window.clearTimeout(timeout)
      setSavingMode(false)
    }
  }

  const users = data?.users ?? []
  const others = users.filter(user => user.id !== currentUserId)
  const teachers = others.filter(user => user.role === 'guru')
  const filtered = others.filter(user => !role || user.role === role)

  return <div className="space-y-4">
    <PageToolbar
      title="Live User"
      description="Lihat akun lain yang sedang membuka LMS."
      actions={enabled && <Button type="button" variant="outline" disabled={refreshing} onClick={() => refresh.current?.()}>
        <RefreshCw aria-hidden="true" className={refreshing ? 'size-4 animate-spin' : 'size-4'} /> Muat ulang
      </Button>}
    />

    <Card className="space-y-3 p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-1">
          <h2 className="font-semibold">Pemantauan Live User</h2>
          <p className="text-sm text-muted-foreground">{enabled ? 'LMS sedang mendeteksi tab yang terbuka.' : 'Saat nonaktif, browser tidak mengirim sinyal aktivitas dan daftar tidak diperbarui.'}</p>
        </div>
        <button type="button" role="switch" aria-label="Pemantauan Live User" aria-checked={enabled} disabled={savingMode}
          onClick={() => void toggleMode()}
          className="inline-flex min-h-11 items-center gap-2 rounded-md px-2 text-sm font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-60">
          <span aria-hidden="true" className={`relative h-6 w-11 rounded-full transition-colors ${enabled ? 'bg-primary' : 'bg-muted-foreground'}`}>
            <span className={`absolute top-1 left-1 size-4 rounded-full bg-white transition-transform ${enabled ? 'translate-x-5' : ''}`} />
          </span>
          {savingMode ? 'Menyimpan…' : enabled ? 'Aktif' : 'Nonaktif'}
        </button>
      </div>
      {modeError && <Alert variant="destructive"><AlertDescription>{modeError}</AlertDescription></Alert>}
    </Card>

    {enabled && (error ? <Alert variant="destructive"><AlertDescription>
      Status terkini tidak tersedia. {error}{data && ` Pemeriksaan terakhir pukul ${timeLabel(data.checkedAt)}.`}
    </AlertDescription></Alert> : data ? (
      <Card className="space-y-3 border-primary/25 bg-primary/5 p-4 sm:p-5">
        <div className="flex flex-wrap items-center gap-3">
          <Badge variant={others.length ? 'warning' : 'success'}>
            <Activity aria-hidden="true" className="mr-1 size-3.5" />
            {others.length ? 'Ada pengguna lain' : 'Tidak ada pengguna lain terdeteksi'}
          </Badge>
          <p className="text-xs text-muted-foreground">Diperbarui pukul {timeLabel(data.checkedAt)}</p>
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="flex items-center gap-3 rounded-lg border bg-card p-3">
            <Users aria-hidden="true" className="size-5 text-primary" />
            <p><strong className="mr-2 text-lg">{others.length}</strong>Akun lain terdeteksi</p>
          </div>
          <div className="flex items-center gap-3 rounded-lg border bg-card p-3">
            <GraduationCap aria-hidden="true" className="size-5 text-primary" />
            <p><strong className="mr-2 text-lg">{teachers.length}</strong>Guru terdeteksi</p>
          </div>
        </div>
        <p className="text-sm text-muted-foreground">Diperiksa otomatis setiap {pollInterval / 1000} detik. Tab tanpa sinyal selama {data.expiresAfterSeconds} detik hilang dari daftar.</p>
      </Card>
    ) : <p role="status" className="text-sm text-muted-foreground">Memeriksa pengguna yang sedang membuka LMS…</p>)}

    {enabled && data && !error && <Card className="overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-3 p-4">
        <h2 className="font-semibold">Pengguna terdeteksi</h2>
        <Select className="w-auto min-w-44" aria-label="Filter peran" value={role} onChange={event => setRole(event.target.value)}>
          <option value="">Semua peran</option>
          {Object.entries(roleLabels).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
        </Select>
      </div>
      <Table>
        <TableHeader><TableRow><TableHead>Akun</TableHead><TableHead>Peran</TableHead><TableHead>Status tab</TableHead><TableHead>Sinyal terakhir</TableHead></TableRow></TableHeader>
        <TableBody>
          {filtered.map(user => <TableRow key={user.id}>
            <TableCell><p className="font-semibold text-foreground">{user.name || user.username}</p>
              {user.name && user.name !== user.username && <p className="text-xs text-muted-foreground">@{user.username}</p>}
            </TableCell>
            <TableCell>{roleLabels[user.role] ?? user.role}</TableCell>
            <TableCell><Badge variant={user.visible ? 'success' : 'secondary'}>{user.visible ? 'Sedang ditampilkan' : 'Terbuka di latar belakang'}</Badge></TableCell>
            <TableCell className="whitespace-nowrap">{timeLabel(user.lastSeen)}</TableCell>
          </TableRow>)}
          {filtered.length === 0 && <EmptyState colSpan={4} label={role ? 'Tidak ada pengguna terdeteksi untuk peran ini.' : 'Tidak ada akun lain yang sedang terdeteksi.'} />}
        </TableBody>
      </Table>
    </Card>}
  </div>
}
