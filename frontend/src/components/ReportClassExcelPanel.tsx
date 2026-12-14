import { useRef, useState } from 'react'
import { downloadFile, request, type ApiError } from '../lib/api'
import { AlertDialog, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from './ui/alert-dialog'
import { Button } from './ui/button'
import { Card } from './ui/card'
import { Input } from './ui/input'
import { Label } from './ui/label'

export type ClassExcelResult = { scores: number; attendance: number; extras: number }
type PendingCP = { error: string; missing: { name: string; teacher: string }[] }

export function ReportClassExcelPanel({ qs, token, disabled, onBusy, onImported, attendanceMode, sourceSelected }: {
  attendanceMode?: string
  sourceSelected?: boolean
  qs: string
  token: string
  disabled: boolean
  onBusy: (busy: boolean) => void
  onImported: (result: ClassExcelResult) => Promise<void>
}) {
  const input = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [pending, setPending] = useState<PendingCP | null>(null)
  const [confirm, setConfirm] = useState(false)
  const [error, setError] = useState('')

  async function download() {
    setError('')
    onBusy(true)
    try {
      await downloadFile('/rapor-sumatif/excel-rombel-template?' + qs, token, 'template-rapor-rombel.xlsx')
    } catch (cause) {
      const issue = cause as ApiError
      const payload = issue.payload as PendingCP | undefined
      if (issue.status === 409 && Array.isArray(payload?.missing)) setPending(payload)
      else setError(issue.message)
    } finally {
      onBusy(false)
    }
  }

  async function upload() {
    if (!file) return
    setConfirm(false)
    setError('')
    onBusy(true)
    try {
      const body = new FormData()
      body.append('file', file)
      const result: ClassExcelResult = await request('/rapor-sumatif/excel-rombel-upload?' + qs, token, 'POST', body)
      setFile(null)
      if (input.current) input.current.value = ''
      await onImported(result)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Impor rapor gagal.')
    } finally {
      onBusy(false)
    }
  }

  return <Card id="report-class-excel" tabIndex={-1} className="space-y-3 border-primary/30 p-4" aria-labelledby="report-class-excel-title">
    <h3 id="report-class-excel-title" className="font-semibold">Excel satu kelas · Semua mata pelajaran</h3>
    <p className="text-sm text-muted-foreground">Gunakan satu file untuk nilai dan ekstrakurikuler seluruh kelas. Template tersedia setelah Capaian Pembelajaran (CP) semua mata pelajaran lengkap.</p>
    <p className="rounded-lg bg-primary/5 p-3 text-sm">
      {attendanceMode === 'excel' ? <><strong>Presensi dari Excel.</strong> Isi Sakit, Izin, dan Alpa di tab Presensi. Tulis 0 jika nihil, lalu unggah file di sini.</>
        : attendanceMode === 'manual' ? <><strong>Presensi manual.</strong> Kosongkan tab Presensi di Excel. Isi jumlah hari di menu Rapor → Presensi rapor.</>
        : sourceSelected ? <><strong>Presensi dari aplikasi.</strong> Kosongkan tab Presensi di Excel. Rapor memakai presensi harian.</>
        : <><strong>Presensi dari aplikasi atau rekap lama.</strong> Kosongkan tab Presensi di Excel. Lihat sumber tiap siswa di Rapor → Presensi rapor.</>}
    </p>
    <Button className="h-auto whitespace-normal" disabled={disabled} onClick={() => void download()}>Unduh Template Excel Input Rapor</Button>
    <div className="flex flex-wrap items-end gap-2">
      <div className="space-y-1">
        <Label htmlFor="report-class-excel-file">Template rapor yang sudah diisi</Label>
        <Input ref={input} id="report-class-excel-file" type="file" accept=".xlsx" disabled={disabled} onChange={event => {
          setFile(event.target.files?.[0] || null)
          setError('')
        }} />
      </div>
      <Button disabled={disabled || !file} onClick={() => setConfirm(true)}>Impor Nilai Rapor</Button>
    </div>
    {error && <p role="alert" className="text-sm text-red-700 dark:text-red-400">{error}</p>}
    <AlertDialog open={!!pending} onOpenChange={open => { if (!open) setPending(null) }}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{pending?.missing.length ? 'CP belum lengkap' : 'Mata pelajaran belum ditetapkan'}</AlertDialogTitle>
          <AlertDialogDescription>{pending?.error}</AlertDialogDescription>
        </AlertDialogHeader>
        {!!pending?.missing.length && <ul className="space-y-2 text-sm">
          {pending.missing.map((subject, index) => <li key={index} className="rounded-lg bg-muted p-2">
            <p className="font-medium">{subject.name}</p>
            <p className="text-muted-foreground">{subject.teacher ? `Guru penyusun CP · ${subject.teacher}` : 'Belum ada guru penyusun CP aktif.'}</p>
          </li>)}
        </ul>}
        <AlertDialogFooter><AlertDialogCancel>Tutup</AlertDialogCancel></AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
    <AlertDialog open={confirm} onOpenChange={setConfirm}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Simpan isian dari Excel?</AlertDialogTitle>
          <AlertDialogDescription>Perubahan dalam {file?.name} akan disimpan ke draf rapor rombel dan semester yang dipilih.</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Batal</AlertDialogCancel>
          <Button disabled={disabled || !file} onClick={() => void upload()}>Impor dan simpan</Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  </Card>
}
