import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Button } from './ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from './ui/dialog'
import { Input } from './ui/input'
import { Select } from './ui/select'
import { downloadFile, request, type ApiError } from '../lib/api'

type Identity = {
  name: string; nis: string; nisn: string
  fields: Record<string, string>; revision: number; canEdit: boolean
  city: string; date: string; principal: string; principalSignature: string; principalStampHeightMm?: number
}

const admissionStatuses = ['Peserta Didik Baru', 'Pindahan']
const grades = ['Satu', 'Dua', 'Tiga', 'Empat', 'Lima', 'Enam', 'Tujuh', 'Delapan', 'Sembilan', 'Sepuluh', 'Sebelas', 'Dua Belas']
const birthDateFormatter = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })

function IdentityRow({ number, label, htmlFor, children }: { number: string; label: string; htmlFor?: string; children: ReactNode }) {
  return <div className="grid grid-cols-[1.6rem_minmax(0,1fr)] items-start gap-x-2 sm:grid-cols-[1.6rem_13rem_minmax(0,1fr)] sm:items-baseline">
    <span className="pt-1.5 text-right tabular-nums text-muted-foreground">{number}</span>
    {htmlFor ? <label htmlFor={htmlFor} className="pt-1.5 font-medium">{label}</label> : <span className="pt-1.5 font-medium">{label}</span>}
    <div className="col-start-2 min-w-0 sm:col-start-3">{children}</div>
  </div>
}

export function StudentIdentitySheet({ studentId, token, onClose }: { studentId: string; token: string; onClose: () => void }) {
  const formId = useId()
  const opener = useRef<HTMLElement | null>(null)
  const tokenRef = useRef(token)
  tokenRef.current = token
  const [data, setData] = useState<Identity>()
  const [fields, setFields] = useState<Record<string, string>>({})
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const [conflict, setConflict] = useState(false)
  const [confirmClose, setConfirmClose] = useState(false)
  const [saved, setSaved] = useState(false)
  const path = '/peserta-didik/' + encodeURIComponent(studentId) + '/identitas-rapor'
  const edits = Object.fromEntries(Object.entries(fields).filter(([key, value]) => value !== (data?.fields[key] || '')))
  const dirty = Object.keys(edits).length > 0

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    void request(path, tokenRef.current, 'GET', undefined, controller.signal).then((result: Identity) => {
      if (controller.signal.aborted) return
      setData(result)
      setFields(result.fields)
      setConflict(false)
    }).catch((err: Error) => {
      if (!controller.signal.aborted) setError(err.message || 'Lembar identitas gagal dimuat.')
    }).finally(() => {
      if (!controller.signal.aborted) setLoading(false)
    })
    return () => controller.abort()
  }, [path, retry])

  useEffect(() => {
    if (!dirty && !busy) return
    const protect = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', protect)
    return () => window.removeEventListener('beforeunload', protect)
  }, [dirty, busy])

  function close() {
    if (busy) return
    if (dirty) setConfirmClose(true)
    else onClose()
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!data?.canEdit || !dirty || busy || loading || conflict) return
    setBusy(true)
    setError('')
    try {
      const result: Pick<Identity, 'revision' | 'fields'> = await request(path, tokenRef.current, 'PUT', { revision: data.revision, fields: edits })
      const values = { ...data.fields, ...result.fields }
      setData({ ...data, revision: result.revision, fields: values })
      setFields(values)
      setSaved(true)
      setConfirmClose(false)
    } catch (err) {
      setConflict((err as ApiError).status === 409)
      setError(err instanceof Error ? err.message : 'Identitas gagal disimpan.')
    } finally {
      setBusy(false)
    }
  }

  async function download() {
    if (dirty || busy || loading || conflict) return
    setBusy(true)
    setError('')
    try {
      await downloadFile(path + '?format=pdf', tokenRef.current, 'identitas-peserta-didik.pdf')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'PDF identitas gagal diunduh.')
    } finally {
      setBusy(false)
    }
  }

  function show(value: string) {
    return <span className="block break-words py-1.5">{value || <span className="text-muted-foreground">Belum diisi</span>}</span>
  }

  function field(number: string, label: string, key: string) {
    const value = fields[key] || ''
    const id = formId + '-' + key
    const canEdit = data?.canEdit
    const gradeIndex = /^[1-9]\d?$/.test(value) ? Number(value) - 1 : -1
    const classText = grades[gradeIndex] ? `${value} (${grades[gradeIndex]})` : value
    const date = key === 'birthDate' && /^\d{4}-\d{2}-\d{2}$/.test(value) ? new Date(value + 'T00:00:00Z') : undefined
    const dateText = date && Number.isFinite(date.valueOf()) ? birthDateFormatter.format(date) : ''
    const onChange = (next: string) => {
      setFields(current => ({ ...current, [key]: next }))
      setSaved(false)
    }
    const disabled = busy || loading
    let control: ReactNode
    if (!canEdit) {
      control = show(key === 'admissionClass' ? classText : dateText || value)
    } else if (key === 'admissionStatus' || key === 'admissionClass' || key === 'gender') {
      const options = key === 'admissionClass'
        ? grades.map((name, index) => [String(index + 1), `${index + 1} (${name})`])
        : (key === 'gender' ? ['Laki-laki', 'Perempuan'] : admissionStatuses).map(option => [option, option])
      const known = options.some(([option]) => option === value)
      control = <><Select id={id} disabled={disabled} value={known ? value : ''} onChange={e => onChange(e.target.value)}>
        <option value="" disabled>Belum diisi</option>
        {options.map(([option, text]) => <option key={option} value={option}>{text}</option>)}
      </Select>{value && !known && <p className="mt-1 text-xs text-muted-foreground">Data lama · {value}</p>}</>
    } else if (key === 'address') {
      control = <textarea id={id} disabled={disabled} rows={2} maxLength={180} value={value} onChange={e => onChange(e.target.value)}
        placeholder="Dusun, RT/RW, desa, kecamatan, kabupaten"
        className="w-full rounded-md border border-input bg-background px-3 py-2 text-base focus-visible:outline-2 focus-visible:outline-ring disabled:opacity-50 sm:text-sm" />
    } else if (key === 'birthDate') {
      control = <><Input id={id} disabled={disabled} type="date" value={dateText ? value : ''} onChange={e => onChange(e.target.value)} />
        {(dateText || value) && <p className="mt-1 text-xs text-muted-foreground">{dateText || `Data lama · ${value}`}</p>}</>
    } else {
      control = <Input id={id} disabled={disabled} value={value} maxLength={key === 'admissionYear' ? 4 : key === 'phone' ? 33 : 60}
        placeholder={key === 'phone' ? '081234567890 / 085123456789' : key === 'admissionYear' ? '2025' : undefined}
        inputMode={key === 'admissionYear' ? 'numeric' : undefined}
        onChange={e => onChange(key === 'admissionYear' ? e.target.value.replace(/[^0-9]/g, '') : e.target.value)} />
    }
    return <IdentityRow number={number} label={label} htmlFor={canEdit ? id : undefined}>{control}</IdentityRow>
  }

  return <Dialog open onOpenChange={open => { if (!open) close() }}>
    <DialogContent className="flex max-w-4xl flex-col gap-0 overflow-hidden p-0 sm:p-0 md:p-0"
      onInteractOutside={e => e.preventDefault()}
      onOpenAutoFocus={() => { opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null }}
      onCloseAutoFocus={e => { if (opener.current?.isConnected) { e.preventDefault(); opener.current.focus() } }}>
      <DialogHeader className="border-b px-4 py-4 pr-16 sm:px-6 sm:pr-16">
        <DialogTitle>Identitas Peserta Didik</DialogTitle>
        <DialogDescription>{data?.canEdit ? 'Lengkapi data peserta didik, lalu simpan.' : 'Lembar identitas peserta didik dalam ukuran A4.'}</DialogDescription>
      </DialogHeader>
      <div className="min-h-0 overflow-auto bg-muted/50 px-2 py-3 sm:p-5">
        {loading && <p role="status" className="p-4">Memuat lembar identitas…</p>}
        {!loading && !data && <div className="space-y-3 p-4">
          <p role="alert">{error}</p><Button variant="outline" onClick={() => setRetry(retry + 1)}>Muat ulang</Button>
        </div>}
        {data && <form id={formId} onSubmit={save} aria-label="Lembar identitas A4"
          className="mx-auto w-full max-w-[210mm] rounded-sm border bg-card px-3 py-5 text-sm shadow-sm sm:min-h-[min(297mm,134.7vw)] sm:px-8 sm:py-10">
          <h3 className="mb-5 text-center text-base font-bold uppercase">Identitas Peserta Didik</h3>
          <div className="space-y-2">
            <IdentityRow number="1" label="Nama Peserta Didik">{show(data.name.toUpperCase())}</IdentityRow>
            <IdentityRow number="2" label="NIS">{show(data.nis)}</IdentityRow>
            <IdentityRow number="3" label="NISN">{show(data.nisn)}</IdentityRow>
            {field('4', 'Tempat Lahir', 'birthPlace')}
            {field('5', 'Tanggal Lahir', 'birthDate')}
            {field('6', 'Jenis Kelamin', 'gender')}
            {field('7', 'Agama', 'religion')}
            {field('8', 'Telepon', 'phone')}
            {field('9', 'Alamat Peserta Didik', 'address')}
            <fieldset className="space-y-2">
              <legend className="px-2 pt-2 font-semibold">10. Diterima di Sekolah ini</legend>
              {field('a.', 'Kelas', 'admissionClass')}
              {field('b.', 'Sebagai', 'admissionStatus')}
              {field('c.', 'Tahun Masuk', 'admissionYear')}
            </fieldset>
            <fieldset className="space-y-2">
              <legend className="px-2 pt-2 font-semibold">11. Nama Orang Tua</legend>
              {field('a.', 'Nama Ayah', 'father')}
              {field('b.', 'Nama Ibu', 'mother')}
            </fieldset>
            <fieldset className="space-y-2">
              <legend className="px-2 pt-2 font-semibold">12. Pekerjaan Orang Tua</legend>
              {field('a.', 'Pekerjaan Ayah', 'fatherJob')}
              {field('b.', 'Pekerjaan Ibu', 'motherJob')}
            </fieldset>
            {field('13', 'Nama Wali Peserta Didik', 'guardian')}
            {field('14', 'Pekerjaan Wali Peserta Didik', 'guardianJob')}
          </div>
          <div className="mt-7 flex flex-wrap items-start justify-center gap-x-9 gap-y-4 sm:justify-between sm:px-8">
            <div className="grid h-[40mm] w-[30mm] place-content-center border text-center">Pas Foto<br />3 × 4</div>
            <div>
              <p>{[data.city, data.date].filter(Boolean).join(', ')}</p>
              <p>Kepala PKBM Tunas Ilmu</p>
              {data.principalSignature && data.principalStampHeightMm ? (
                <div className="relative mt-[1mm]" style={{ height: `${data.principalStampHeightMm - 2}mm` }}>
                  <img src={data.principalSignature} alt="Pengesahan Kepala PKBM" className="absolute top-0 left-[4mm] w-auto max-w-none object-contain" style={{ height: `${data.principalStampHeightMm}mm` }} />
                </div>
              ) : (
                <div className="flex h-[30mm] w-[43mm] items-center justify-center py-1">
                  {data.principalSignature && <img src={data.principalSignature} alt="Pengesahan Kepala PKBM" className="max-h-full max-w-full object-contain" />}
                </div>
              )}
              <p className="relative font-semibold underline">{data.principal}</p>
            </div>
          </div>
        </form>}
      </div>
      {data && <div className="space-y-2 border-t px-4 py-3 sm:px-6">
        {!data.date && <p className="text-sm text-muted-foreground">Tanggal identitas belum diatur oleh admin.</p>}
        {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
        {conflict && <Button type="button" size="sm" variant="outline" disabled={loading} onClick={() => setRetry(retry + 1)}>Muat ulang dan buang isian belum tersimpan</Button>}
        {saved && <p role="status" className="text-sm">Identitas tersimpan.</p>}
        {confirmClose && <div className="flex flex-wrap items-center gap-2">
          <p role="alert" className="text-sm">Ada isian yang belum disimpan.</p>
          <Button type="button" size="sm" variant="outline" onClick={() => setConfirmClose(false)}>Lanjut mengisi</Button>
          <Button type="button" size="sm" variant="destructive" onClick={onClose}>Buang dan tutup</Button>
        </div>}
        <div className="flex flex-wrap items-center justify-end gap-2">
          {dirty && !conflict && <p className="mr-auto text-xs text-muted-foreground">Simpan perubahan untuk mengunduh PDF.</p>}
          <Button type="button" variant="outline" disabled={dirty || busy || loading || conflict} onClick={() => void download()}>Unduh PDF A4</Button>
          {data.canEdit && <Button type="submit" form={formId} disabled={!dirty || busy || loading || conflict}>Simpan identitas</Button>}
        </div>
      </div>}
    </DialogContent>
  </Dialog>
}
