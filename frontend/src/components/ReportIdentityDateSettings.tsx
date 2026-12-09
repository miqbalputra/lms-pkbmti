import { useState, type FormEvent } from 'react'
import { toast } from 'sonner'
import { request } from '../lib/api'
import { Button } from './ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from './ui/dialog'
import { Input } from './ui/input'
import { Label } from './ui/label'

const path = '/rapor-sumatif/identity-settings'

export function ReportIdentityDateSettings({ token, disabled }: { token: string; disabled: boolean }) {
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
      setError(cause instanceof Error ? cause.message : 'Tanggal identitas gagal dimuat.')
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
      toast.success('Tanggal identitas untuk semua kelas tersimpan.')
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Tanggal identitas gagal disimpan.')
    } finally {
      setSaving(false)
    }
  }

  return <Dialog open={open} onOpenChange={next => {
    if (saving || (next && loading)) return
    setOpen(next)
    if (next) void load()
  }}>
    <DialogTrigger asChild><Button variant="outline" disabled={disabled || loading}>Atur tanggal identitas</Button></DialogTrigger>
    <DialogContent className="sm:max-w-md" onInteractOutside={event => event.preventDefault()}>
      <DialogHeader className="pr-12">
        <DialogTitle>Tanggal Identitas Peserta Didik</DialogTitle>
        <DialogDescription>Tanggal ini dicetak di atas nama jabatan Kepala PKBM pada lembar identitas semua kelas.</DialogDescription>
      </DialogHeader>
      {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
      {loading && <p role="status" className="text-sm">Memuat tanggal identitas…</p>}
      {!loading && savedDate === undefined && <Button type="button" variant="outline" onClick={() => void load()}>Muat ulang</Button>}
      {!loading && savedDate !== undefined && <form onSubmit={save} className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor="report-identity-date">Tanggal identitas</Label>
          <Input id="report-identity-date" type="date" required value={date} disabled={saving} onChange={event => setDate(event.target.value)} />
        </div>
        <div className="flex justify-end">
          <Button type="submit" disabled={!date || date === savedDate || saving}>{saving ? 'Menyimpan…' : 'Simpan tanggal'}</Button>
        </div>
      </form>}
    </DialogContent>
  </Dialog>
}
