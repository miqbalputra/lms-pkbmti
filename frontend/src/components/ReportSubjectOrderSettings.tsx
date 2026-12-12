import { useState, type FormEvent } from 'react'
import { ArrowDown, ArrowUp } from 'lucide-react'
import { toast } from 'sonner'
import { request, type ApiError } from '../lib/api'
import { Button } from './ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from './ui/dialog'
import { Select } from './ui/select'

const path = '/rapor-sumatif/global-subject-order'
type Subject = { mapelId: string; name: string; group: 'umum' | 'pemberdayaan' }
type SubjectOrder = { revision: number; subjects: Subject[] }

export function ReportSubjectOrderSettings({ token, disabled }: { token: string; disabled: boolean }) {
  const [open, setOpen] = useState(false)
  const [settings, setSettings] = useState<SubjectOrder>()
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [dirty, setDirty] = useState(false)
  const [reloadRequired, setReloadRequired] = useState(false)
  const [error, setError] = useState('')

  async function load() {
    setLoading(true)
    setSettings(undefined)
    setError('')
    setReloadRequired(false)
    try {
      setSettings(await request(path, token))
      setDirty(false)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Urutan mapel gagal dimuat.')
    } finally {
      setLoading(false)
    }
  }

  function changeGroup(index: number, group: Subject['group']) {
    if (!settings) return
    const subjects = settings.subjects.map((subject, i) => i === index ? { ...subject, group } : subject)
    setSettings({ ...settings, subjects: [...subjects.filter(subject => subject.group === 'umum'), ...subjects.filter(subject => subject.group === 'pemberdayaan')] })
    setDirty(true)
  }

  function move(index: number, next: number) {
    if (!settings) return
    const subjects = [...settings.subjects]
    const subject = subjects[index]
    subjects[index] = subjects[next]
    subjects[next] = subject
    setSettings({ ...settings, subjects })
    setDirty(true)
  }

  const canSave = settings && settings.subjects.length > 0 && (dirty || settings.revision === 0) && !saving && !reloadRequired

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!settings || !canSave) return
    setSaving(true)
    setError('')
    try {
      await request(path, token, 'PUT', { revision: settings.revision, subjects: settings.subjects.map(({ mapelId, group }) => ({ mapelId, group })) })
      setOpen(false)
      toast.success('Urutan mapel untuk semua kelas tersimpan.')
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Urutan mapel gagal disimpan.')
      setReloadRequired((cause as ApiError).status === 409)
    } finally {
      setSaving(false)
    }
  }

  return <Dialog open={open} onOpenChange={next => {
    if (saving) return
    setOpen(next)
    if (next) void load()
  }}>
    <DialogTrigger asChild><Button variant="outline" disabled={disabled}>Urutan mapel semua kelas</Button></DialogTrigger>
    <DialogContent className="flex max-h-[85dvh] flex-col overflow-hidden sm:max-w-2xl" onInteractOutside={event => event.preventDefault()}>
      <DialogHeader className="pr-8">
        <DialogTitle>Urutan Mapel Semua Kelas</DialogTitle>
        <DialogDescription>Aturan ini dipakai untuk PDF semua rombel, termasuk rapor final dan terbit. Setiap PDF hanya menampilkan mapel yang ada pada rapor siswa.</DialogDescription>
      </DialogHeader>
      {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
      {loading && <p role="status" className="text-sm">Memuat daftar mapel…</p>}
      {!loading && (!settings || reloadRequired) && <Button type="button" variant="outline" onClick={() => void load()}>Muat ulang daftar</Button>}
      {settings && settings.subjects.length === 0 && <p className="text-sm text-muted-foreground">Tambahkan mata pelajaran di Data Master sebelum mengatur urutan.</p>}
      {settings && settings.subjects.length > 0 && <form onSubmit={save} className="flex min-h-0 flex-col gap-4">
        <fieldset disabled={saving || reloadRequired} className="min-h-0 min-w-0 overflow-auto rounded-lg border" aria-label="Daftar urutan mapel">
          <ol className="divide-y">
            {settings.subjects.map((subject, i) => <li key={subject.mapelId} className="flex flex-wrap items-center gap-2 px-3 py-2">
              <span className="min-w-36 flex-1 text-sm font-medium">{i + 1}. {subject.name}</span>
              <Select className="w-44" aria-label={'Kelompok ' + subject.name} value={subject.group} onChange={event => changeGroup(i, event.target.value as Subject['group'])}>
                <option value="umum">Mapel umum</option>
                <option value="pemberdayaan">Pemberdayaan / keterampilan</option>
              </Select>
              <Button type="button" variant="outline" size="icon" aria-label={'Naikkan ' + subject.name} disabled={settings.subjects[i - 1]?.group !== subject.group} onClick={() => move(i, i - 1)}><ArrowUp aria-hidden="true" /></Button>
              <Button type="button" variant="outline" size="icon" aria-label={'Turunkan ' + subject.name} disabled={settings.subjects[i + 1]?.group !== subject.group} onClick={() => move(i, i + 1)}><ArrowDown aria-hidden="true" /></Button>
            </li>)}
          </ol>
        </fieldset>
        <div className="flex justify-end">
          <Button type="submit" disabled={!canSave}>{saving ? 'Menyimpan…' : 'Simpan untuk semua kelas'}</Button>
        </div>
      </form>}
    </DialogContent>
  </Dialog>
}
