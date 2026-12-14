import { useState } from 'react'
import { CheckCircle2, RefreshCw } from 'lucide-react'
import { Button } from './ui/button'
import { Card } from './ui/card'
import { Input } from './ui/input'

type Check = { studentId: string; name: string; issues: string[] | null }
type Group = { label: string; matches: RegExp }

export function ReportClassOverview({ title, checks, error, groups, busy, archived, retry, review, openIssue, print }: {
  title: string
  checks?: Check[]
  error?: string
  groups: Group[]
  busy: boolean
  archived: boolean
  retry: () => void
  review: (id: string) => void
  openIssue: (issue: string, id: string) => void
  print: () => void
}) {
  const [filter, setFilter] = useState('')
  const [query, setQuery] = useState('')
  const [expanded, setExpanded] = useState<string[]>([])
  const total = checks?.length ?? 0
  const pending = checks?.filter(row => row.issues?.length) ?? []
  const complete = total - pending.length
  const percent = total ? Math.floor(100 * complete / total) : 0
  const categories = groups.map(group => ({
    ...group, count: pending.filter(row => row.issues?.some(issue => group.matches.test(issue))).length,
  })).filter(group => group.count)
  const selected = categories.find(group => group.label === filter)
  const shown = pending.filter(row => row.name.toLowerCase().includes(query.trim().toLowerCase())
    && (!selected || row.issues?.some(issue => selected.matches.test(issue))))
  return <section aria-label="Ringkasan rapor kelas" className="space-y-4">
    <Card className="space-y-4 p-4 sm:p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-lg font-bold">{title}</h3>
        <Button size="sm" variant="outline" disabled={busy || (!checks && !error)} onClick={retry}><RefreshCw className="size-4" /> Periksa ulang</Button>
      </div>
      {error ? <p role="alert" className="text-destructive">{error}</p> : !checks ? <p role="status">Memeriksa kelengkapan rapor…</p> : !total ? <p>Belum ada peserta didik di kelas ini.</p> : <>
        <div role="status" className="space-y-2">
          <div className="flex justify-between gap-2 font-semibold"><span>{complete} dari {total} rapor siap cetak</span><span>{percent}%</span></div>
          <div role="progressbar" aria-label="Rapor siap cetak" aria-valuenow={complete} aria-valuemax={total} className="h-2.5 overflow-hidden rounded-full bg-muted">
            <div className="h-full rounded-full bg-primary" style={{ width: (100 * complete / total) + '%' }} />
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <p className="text-sm text-muted-foreground">{pending.length ? 'Sampul, identitas, dan label map bisa diunduh sekarang.' : 'Semua rapor bisa dicetak tanpa menunggu finalisasi.'}</p>
          <Button disabled={busy} onClick={print}>Buka cetak & unduhan</Button>
        </div>
      </>}
    </Card>
    {pending.length > 0 && <Card className="space-y-4 p-4 sm:p-5">
      <div><h3 className="font-semibold">{pending.length} siswa perlu diperiksa</h3>
        <p className="text-sm text-muted-foreground">Pilih kategori untuk menyaring daftar. Klik nama siswa untuk melihat seluruh ceklisnya.</p></div>
      <div className="flex flex-wrap gap-2">
        {[{ label: '', count: pending.length }, ...categories].map(group =>
          <Button key={group.label} size="sm" className="h-auto whitespace-normal py-2" aria-pressed={(selected?.label ?? '') === group.label}
            variant={(selected?.label ?? '') === group.label ? 'default' : 'outline'} onClick={() => setFilter(group.label)}>
            {group.label || 'Semua'} · {group.count}
          </Button>)}
      </div>
      {pending.length > 5 && <Input type="search" aria-label="Cari nama siswa" placeholder="Cari nama siswa" value={query} onChange={event => setQuery(event.target.value)} />}
      {!shown.length && <p className="text-sm">Tidak ada siswa yang cocok. Coba nama atau kategori lain.</p>}
      <ul className="divide-y">{shown.map(row => {
        const issues = row.issues?.filter(issue => !selected || selected.matches.test(issue))
        if (!issues?.length) return null
        return <li key={row.studentId} className="grid gap-2 py-3 md:grid-cols-[minmax(10rem,1fr)_3fr]">
          <button className="self-start break-words py-1 text-left font-semibold text-primary hover:underline" disabled={busy} onClick={() => review(row.studentId)}>{row.name}</button>
          <div><ul className="space-y-2">{(expanded.includes(row.studentId) ? issues : issues.slice(0, 3)).map((issue, index) => <li key={index} className="flex items-center justify-between gap-3 text-sm">
            <span className="min-w-0 break-words">{issue}</span>
            <Button variant="outline" size="sm" disabled={busy} aria-label={`Periksa ${row.name} · ${issue}`} onClick={() => archived ? review(row.studentId) : openIssue(issue, row.studentId)}>
              {archived ? 'Lihat' : /^(Admin|Belum ada|Konflik)/.test(issue) ? 'Periksa' : 'Lengkapi'}
            </Button>
          </li>)}</ul>
          {issues.length > 3 && <button type="button" className="py-2 text-sm font-medium text-primary" aria-expanded={expanded.includes(row.studentId)}
            onClick={() => setExpanded(ids => ids.includes(row.studentId) ? ids.filter(id => id !== row.studentId) : [...ids, row.studentId])}>
            {expanded.includes(row.studentId) ? 'Ringkas daftar' : `Tampilkan ${issues.length - 3} isian lainnya`}
          </button>}</div>
        </li>
      })}</ul>
    </Card>}
    {!!total && !pending.length && <p className="flex items-center gap-2 text-sm text-emerald-700"><CheckCircle2 className="size-4" /> Semua isian wajib sudah lengkap.</p>}
  </section>
}
