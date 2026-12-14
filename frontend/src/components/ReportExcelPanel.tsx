import { useRef, useState } from 'react'
import { Button } from './ui/button'
import { Card } from './ui/card'
import { Input } from './ui/input'
import { Label } from './ui/label'

export type ReportExcelState = {
  complete: boolean
  locked: boolean
  hasLock: boolean
  needsRelock: boolean
  missing: string[]
}

export function ReportExcelPanel({ singleSubject, state, isAdmin, readOnly, archived, canWrite, subject, disabled, onLock, onCheck, onDownload, onUpload }: {
  singleSubject?: boolean
  state: ReportExcelState
  isAdmin: boolean
  readOnly: boolean
  archived: boolean
  canWrite: boolean
  subject?: string
  disabled: boolean
  onLock: (locked: boolean) => Promise<boolean>
  onCheck: () => Promise<boolean>
  onDownload: () => Promise<boolean>
  onUpload: (file: File) => Promise<boolean>
}) {
  const [file, setFile] = useState<File | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const canUseExcel = state.locked && canWrite && !archived && !readOnly

  return <Card id="report-excel" role="region" tabIndex={-1} className="space-y-3 p-4" aria-labelledby="report-excel-title">
    <h3 id="report-excel-title" className="font-semibold">{singleSubject ? 'Excel satu mata pelajaran' : 'Input nilai dari Excel'}</h3>
    {archived ? <p className="text-sm text-muted-foreground">Template pengisian tersedia untuk kelas dan semester aktif.</p> : <>
      <div role="status" className="space-y-1 text-sm">
        {state.locked ? <p className="font-medium">CP semua mapel sudah dikunci admin.</p> : <>
          <p className="font-medium">{state.needsRelock ? 'Admin perlu mengunci ulang CP semua mapel.' : 'Template per mapel tersedia setelah CP semua mapel lengkap dan dikunci admin.'}</p>
          {!!state.missing.length && <p className="text-muted-foreground">CP belum lengkap di {state.missing.join(', ')}.</p>}
          {!state.complete && !state.missing.length && <p className="text-muted-foreground">Tetapkan mata pelajaran rombel terlebih dahulu.</p>}
        </>}
      </div>
      <div className="flex flex-wrap gap-2">
        {isAdmin && !readOnly && <Button variant="outline" disabled={disabled || !state.hasLock && !state.complete} onClick={() => void onLock(!state.hasLock)}>
          {state.hasLock ? 'Buka kunci CP' : 'Kunci CP semua mapel'}
        </Button>}
        <Button variant="outline" disabled={disabled} onClick={() => void onCheck()}>Cek ulang status CP</Button>
      </div>
      {isAdmin && state.hasLock && <p className="text-sm text-muted-foreground">Membuka kunci membatalkan template per mapel yang sudah diunduh. Rapor final dan terbit tetap memakai versi yang tersimpan.</p>}
      {state.locked && !subject && !readOnly && <p className="text-sm text-muted-foreground">Pilih mapel di atas untuk mengunduh template.</p>}
      {state.locked && subject && !canWrite && !readOnly && <p className="text-sm text-muted-foreground">Template dapat digunakan oleh guru yang memiliki akses mengisi nilai mapel ini.</p>}
      {canUseExcel && <div className="space-y-3 border-t pt-3">
        <p className="text-sm text-muted-foreground">Unduh template {subject}, isi kolom nilai CP, lalu unggah berkas .xlsx. Sel kosong mempertahankan nilai yang tersimpan.</p>
        <Button variant="outline" disabled={disabled} onClick={() => void onDownload()}>Unduh template Excel</Button>
        <div className="flex flex-wrap items-end gap-2">
          <div className="space-y-1">
            <Label htmlFor="report-excel-file">Template yang sudah diisi</Label>
            <Input ref={input} id="report-excel-file" type="file" accept=".xlsx" disabled={disabled} onChange={e => setFile(e.target.files?.[0] || null)} />
          </div>
          <Button disabled={disabled || !file} onClick={async () => {
            if (!file || !await onUpload(file)) return
            setFile(null)
            if (input.current) input.current.value = ''
          }}>Unggah dan simpan nilai</Button>
        </div>
      </div>}
    </>}
  </Card>
}
