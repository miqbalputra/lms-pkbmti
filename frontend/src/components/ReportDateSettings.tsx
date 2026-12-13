import { useState, type FormEvent } from 'react'
import { toast } from 'sonner'
import { request } from '../lib/api'
import { Button } from './ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from './ui/dialog'
import { Input } from './ui/input'
import { Label } from './ui/label'

type DateSettingsProps = {
  token: string
  disabled: boolean
  period?: { year: string; name: string; semester: string; onSaved: (date: string) => void }
}

export function ReportDateSettings({ token, disabled, period }: DateSettingsProps) {
  const path = period
    ? '/rapor-sumatif/semester-date?' + new URLSearchParams({ tahunAjaranId: period.year, semester: period.semester })
    : '/rapor-sumatif/identity-settings'
  const label = period ? 'Tanggal rapor' : 'Tanggal identitas'
  const id = period ? 'report-semester-date' : 'report-identity-date'
  const [open, setOpen] = useState(false)
  const [savedDate, setSavedDate] = useState<string>()
  const [date, setDate] = useState('')
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  async function load() {
    setLoading(true)
    setSavedDate(undefined)
    setError('')
    try {
      const result: { date: string } = await request(path, token)
      setSavedDate(result.date)
      setDate(result.date)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : label + ' gagal dimuat.')
    } finally {
      setLoading(false)
    }
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!date || date === savedDate || savedDate === undefined || saving) return
    setSaving(true)
    setError('')
    try {
      await request(path, token, 'PUT', { date })
      setOpen(false)
      period?.onSaved(date)
      toast.success(label + ' untuk semua kelas tersimpan.')
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : label + ' gagal disimpan.')
    } finally {
      setSaving(false)
    }
  }

  return <Dialog open={open} onOpenChange={next => {
    if (saving || (next && loading)) return
    setOpen(next)
    if (next) void load()
  }}>
    <DialogTrigger asChild><Button variant="outline" disabled={disabled || loading}>Atur {label.toLowerCase()}</Button></DialogTrigger>
    <DialogContent className="sm:max-w-md" onInteractOutside={event => event.preventDefault()}>
      <DialogHeader className="pr-12">
        <DialogTitle>{period ? 'Tanggal rapor semua kelas dan rombel' : 'Tanggal Identitas Peserta Didik'}</DialogTitle>
        <DialogDescription>{period ? <>Semester {period.semester} · {period.name}. Tanggal ini berlaku untuk semua kelas dan rombel, termasuk cetak ulang rapor final dan terbit. Tanggal lembar identitas tetap terpisah.</> : 'Tanggal ini dicetak di atas nama jabatan Kepala PKBM pada lembar identitas semua kelas.'}</DialogDescription>
      </DialogHeader>
      {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
      {loading && <p role="status" className="text-sm">Memuat tanggal identitas…</p>}
      {!loading && savedDate === undefined && <Button type="button" variant="outline" onClick={() => void load()}>Muat ulang</Button>}
      {!loading && savedDate !== undefined && <form onSubmit={save} className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor={id}>{label}</Label>
          <Input id={id} type="date" required value={date} disabled={saving} onChange={event => setDate(event.target.value)} />
        </div>
        <div className="flex justify-end">
          <Button type="submit" disabled={!date || date === savedDate || saving}>{saving ? 'Menyimpan…' : 'Simpan tanggal'}</Button>
        </div>
      </form>}
    </DialogContent>
  </Dialog>
}
