import { useCallback, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { Download, FileSpreadsheet, FileText, GripVertical, History, ListChecks, Pencil, Plus, Save, Trash2, Users } from 'lucide-react'
import { toast } from 'sonner'
import { downloadFile } from './lib/api'
import { ClassEditor } from './ClassEditor'
import { ClassHistory } from './ClassHistory'
import { StudentEditor } from './StudentEditor'
import { StudentImport } from './StudentImport'
import { StudentIdentitySheet } from './components/StudentIdentitySheet'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from './components/ui/alert-dialog'
import { Badge } from './components/ui/badge'
import { Button } from './components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from './components/ui/card'
import { Checkbox } from './components/ui/checkbox'
import { Input } from './components/ui/input'
import { Label } from './components/ui/label'
import { FormField } from './components/ui/form-field'
import { EmptyState, FormCard, PageToolbar } from './components/ui/page'
import { Select } from './components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from './components/ui/table'

const apiBase = import.meta.env.VITE_API_BASE_URL || '/api'
type Row = Record<string, unknown> & { id: string }
type Options = { kelas: Row[]; tutor: Row[]; pokjar: Row[]; years: Row[]; parents: Row[]; mapel: Row[]; kelasMapel: Row[] }

function rombelLabel(row: Row) {
  let value = String(row.namaRombel || '').trim().toUpperCase().replace(/^KELAS\s*/, '')
  const level = String(row.jenjang || '')
  if (level && value.startsWith(level)) value = value.slice(level.length).trim()
  return value || '-'
}

function classLabel(row: Row) {
  return `Kelas ${String(row.jenjang || '')}${rombelLabel(row)}`
}

export function ClassesView({ token, readOnly }: { token: string; readOnly: boolean }) {
  const [rows, setRows] = useState<Row[]>([])
  const [options, setOptions] = useState<Options>()
  const [adding, setAdding] = useState(false)
  const [history, setHistory] = useState<Row>()
  const [editing, setEditing] = useState<Row>()
  const [deletingRow, setDeletingRow] = useState<Row | null>(null)
  const [isDeleting, setIsDeleting] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const load = useCallback(() => request('/kelas', token).then(setRows), [token])

  useEffect(() => {
    void load()
    if (!readOnly) void loadOptions(token).then(setOptions)
  }, [load, readOnly, token])

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setSubmitting(true)
    try {
      const body: Record<string, unknown> = Object.fromEntries(new FormData(e.currentTarget))
      body.jenjang = Number(body.jenjang)
      await request('/kelas', token, 'POST', body)
      toast.success('Rombongan belajar berhasil dibuat.')
      setAdding(false)
      void load()
    } catch (err: any) {
      toast.error(err.message || 'Gagal membuat rombel.')
    } finally {
      setSubmitting(false)
    }
  }

  async function confirmDelete() {
    if (!deletingRow) return
    setIsDeleting(true)
    try {
      await request('/kelas/' + deletingRow.id, token, 'DELETE')
      toast.success(`Kelas ${String(deletingRow.jenjang)}${String(deletingRow.namaRombel)} berhasil dihapus.`)
      setDeletingRow(null)
      void load()
    } catch (err: any) {
      toast.error(err.message || 'Gagal menghapus kelas.')
    } finally {
      setIsDeleting(false)
    }
  }

  return (
    <div className="space-y-4">
      <PageToolbar
        title="Kelas & Rombongan Belajar"
        description={`${rows.length} rombel aktif terdaftar. Gunakan nama rombel singkat seperti A atau B; sistem menampilkan kode lengkap seperti Kelas 1A.`}
        actions={
          !readOnly && (
            <Button onClick={() => setAdding(true)}>
              <Plus className="h-4 w-4" />
              Buat rombel
            </Button>
          )
        }
      />

      {editing && (
        <ClassEditor
          classRow={editing}
          token={token}
          close={() => setEditing(undefined)}
          saved={load}
        />
      )}

      {history && (
        <ClassHistory
          classID={history.id}
          title={classLabel(history)}
          token={token}
          close={() => setHistory(undefined)}
        />
      )}

      {adding && options && (
        <FormCard title="Buat rombel" description="Tentukan kelas, nama rombel singkat (A/B/C), lokasi, periode, dan wali kelas.">
          <form className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5" onSubmit={submit}>
            <Field label="Jenjang">
              <Select name="jenjang" defaultValue="1">
                {[1, 2, 3, 4, 5, 6].map((n) => (
                  <option key={n}>{n}</option>
                ))}
              </Select>
            </Field>
            <Field label="Nama rombel (A/B/C)">
              <Input name="namaRombel" placeholder="A" required />
            </Field>
            <Picker label="Pokjar" name="pokjarId" rows={options.pokjar} field="namaPokjar" />
            <Picker label="Tahun ajaran" name="tahunAjaranId" rows={options.years} field="namaTahunAjaran" />
            <Picker label="Wali kelas" name="waliKelasId" rows={options.tutor} field="nama" optional />
            <div className="flex gap-2 sm:col-span-2 lg:col-span-5">
              <Button disabled={submitting}>{submitting ? 'Menyimpan...' : 'Simpan'}</Button>
              <Button variant="outline" type="button" disabled={submitting} onClick={() => setAdding(false)}>
                Batal
              </Button>
            </div>
          </form>
        </FormCard>
      )}

      <Card className="rounded-2xl border border-border bg-card shadow-2xs overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="border-b border-border">
              <TableHead>Kelas / rombel</TableHead>
              <TableHead>Pokjar</TableHead>
              <TableHead>Wali kelas</TableHead>
              <TableHead>Tahun ajaran</TableHead>
              <TableHead className="text-right">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => (
              <TableRow key={r.id}>
                <TableCell className="font-medium">
                  <div>{classLabel(r)}</div>
                  <div className="text-xs font-normal text-muted-foreground">Rombel: {rombelLabel(r)}</div>
                </TableCell>
                <TableCell>{String((r.pokjar as Row)?.namaPokjar || '-')}</TableCell>
                <TableCell>{String((r.waliKelas as Row)?.nama || 'Belum ditetapkan')}</TableCell>
                <TableCell>{String((r.tahunAjaran as Row)?.namaTahunAjaran || '-')}</TableCell>
                <TableCell>
                  <div className="flex justify-end gap-2">
                    <Button size="sm" variant="outline" onClick={() => setHistory(r)}>
                      <History className="h-3.5 w-3.5" />
                      Riwayat
                    </Button>
                    {!readOnly && (
                      <>
                        <Button size="sm" variant="outline" onClick={() => setEditing(r)}>
                          <Pencil className="h-3.5 w-3.5" />
                          Edit data
                        </Button>
                        <Button size="sm" variant="destructive" aria-label="Hapus" onClick={() => setDeletingRow(r)}>
                          <Trash2 className="h-3.5 w-3.5" />
                        </Button>
                      </>
                    )}
                  </div>
                </TableCell>
              </TableRow>
            ))}
            {!rows.length && <EmptyState colSpan={5} />}
          </TableBody>
        </Table>
      </Card>

      {/* Delete Modal Confirmation */}
      <AlertDialog open={!!deletingRow} onOpenChange={(open) => !open && setDeletingRow(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Hapus Rombongan Belajar?</AlertDialogTitle>
            <AlertDialogDescription>
              Apakah Anda yakin ingin menghapus{' '}
                <strong>
                {deletingRow ? classLabel(deletingRow) : ''}
              </strong>
              ? Tindakan ini tidak dapat dibatalkan.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={isDeleting}>Batal</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={confirmDelete}
              disabled={isDeleting}
            >
              {isDeleting ? 'Menghapus...' : 'Hapus Rombel'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

export function StudentsView({ token, readOnly, user }: { token: string; readOnly: boolean; user?: { role: string } }) {
  const [rows, setRows] = useState<Row[]>([])
  const [o, setO] = useState<Options>()
  const [editing, setEditing] = useState<Row>()
  const [identityId, setIdentityId] = useState('')
  const [importing, setImporting] = useState(false)
  const [deletingRow, setDeletingRow] = useState<Row | null>(null)
  const [isDeleting, setIsDeleting] = useState(false)

  const load = useCallback(() => request('/peserta-didik', token).then(setRows), [token])

  useEffect(() => {
    void load()
    if (!readOnly) void loadOptions(token).then(setO)
  }, [load, readOnly, token])

  async function confirmDelete() {
    if (!deletingRow) return
    setIsDeleting(true)
    try {
      await request('/peserta-didik/' + deletingRow.id, token, 'DELETE')
      toast.success(`Peserta didik ${String(deletingRow.nama)} berhasil dihapus.`)
      setDeletingRow(null)
      void load()
    } catch (err: any) {
      toast.error(err.message || 'Gagal menghapus peserta didik.')
    } finally {
      setIsDeleting(false)
    }
  }

  return (
    <div className="space-y-4">
      <PageToolbar
        title="Data Peserta Didik"
        description={`${rows.length} peserta didik tercatat. Pilih nama untuk membuka lembar identitas A4.`}
        actions={
          <>
            <Button
              variant="outline"
              onClick={() => downloadFile('/peserta-didik/export?format=xlsx', token, 'daftar-peserta-didik.xlsx').catch((e) => toast.error(e.message || 'Gagal mengunduh Excel.'))}
            >
              <FileSpreadsheet className="h-4 w-4" />
              Excel
            </Button>
            <Button
              variant="outline"
              onClick={() => downloadFile('/peserta-didik/export?format=pdf', token, 'daftar-peserta-didik.pdf').catch((e) => toast.error(e.message || 'Gagal mengunduh PDF.'))}
            >
              <FileText className="h-4 w-4" />
              PDF
            </Button>
            {!readOnly && (
              <>
                <Button variant="outline" onClick={() => setImporting(true)}>
                  <Download className="h-4 w-4" />
                  Import Excel
                </Button>
                <Button onClick={() => setEditing({} as Row)}>
                  <Plus className="h-4 w-4" />
                  Tambah Siswa
                </Button>
              </>
            )}
          </>
        }
      />
      {user?.role === 'guru' && <StudentRosterOrder token={token} />}
      {importing && <StudentImport token={token} close={() => setImporting(false)} done={load} />}
      {identityId && <StudentIdentitySheet key={identityId} studentId={identityId} token={token} onClose={() => setIdentityId('')} />}
      {editing && o && (
        <StudentEditor
          row={editing.id ? editing : undefined}
          options={o}
          token={token}
          close={() => setEditing(undefined)}
          saved={load}
        />
      )}
      <Card className="rounded-2xl border border-border bg-card shadow-2xs overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="border-b border-border">
              <TableHead>Peserta didik</TableHead>
              <TableHead>NIS / NISN</TableHead>
              <TableHead>Kelas</TableHead>
              <TableHead>Status</TableHead>
              {!readOnly && <TableHead className="text-right">Aksi</TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => (
              <TableRow key={r.id}>
                <TableCell>
                  <button type="button" aria-haspopup="dialog" onClick={() => setIdentityId(r.id)}
                    className="min-h-8 rounded text-left font-semibold text-primary underline decoration-primary/40 underline-offset-4 hover:decoration-current focus-visible:outline-2 focus-visible:outline-offset-2">
                    {String(r.nama)}
                  </button>
                  <div className="text-xs text-muted-foreground">{String(r.jenisKelamin)}</div>
                </TableCell>
                <TableCell>
                  {String(r.nis || '-')} / {String(r.nisn || '-')}
                </TableCell>
                <TableCell>
                  Kelas {String((r.kelas as Row)?.jenjang || '')}
                  {String((r.kelas as Row)?.namaRombel || '')}
                </TableCell>
                <TableCell>
                  <Badge variant="secondary">{String(r.status)}</Badge>
                </TableCell>
                {!readOnly && (
                  <TableCell>
                    <div className="flex justify-end gap-2">
                      <Button size="sm" variant="outline" onClick={() => setEditing(r)}>
                        <Pencil className="h-3.5 w-3.5" />
                        Ubah
                      </Button>
                      <Button size="sm" variant="destructive" aria-label="Hapus" onClick={() => setDeletingRow(r)}>
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  </TableCell>
                )}
              </TableRow>
            ))}
            {!rows.length && <EmptyState colSpan={readOnly ? 4 : 5} />}
          </TableBody>
        </Table>
      </Card>

      {/* Delete Student Modal Confirmation */}
      <AlertDialog open={!!deletingRow} onOpenChange={(open) => !open && setDeletingRow(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Hapus Peserta Didik?</AlertDialogTitle>
            <AlertDialogDescription>
              Apakah Anda yakin ingin menghapus peserta didik <strong>{String(deletingRow?.nama)}</strong>?
              Data riwayat dan entri terkait akan dihapus secara permanen.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={isDeleting}>Batal</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={confirmDelete}
              disabled={isDeleting}
            >
              {isDeleting ? 'Menghapus...' : 'Hapus Siswa'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

function StudentRosterOrder({ token }: { token: string }) {
  const [classes, setClasses] = useState<Row[]>([])
  const [classID, setClassID] = useState('')
  const [students, setStudents] = useState<Row[]>([])
  const [draggingID, setDraggingID] = useState('')
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [dirty, setDirty] = useState(false)

  useEffect(() => {
    void request('/kelas', token)
      .then((rows: Row[]) => {
        const next = rows || []
        setClasses(next)
        if (next.length) setClassID(next[0].id)
      })
      .catch(() => setClasses([]))
  }, [token])

  useEffect(() => {
    if (!classID) {
      setStudents([])
      return
    }
    setLoading(true)
    void request(`/peserta-didik?kelasId=${classID}`, token)
      .then((rows: Row[]) => {
        setStudents(rows || [])
        setDirty(false)
      })
      .catch(() => setStudents([]))
      .finally(() => setLoading(false))
  }, [token, classID])

  function changeClass(nextID: string) {
    if (dirty && !window.confirm('Perubahan urutan belum disimpan. Ganti rombel dan batalkan perubahan ini?')) return
    setClassID(nextID)
  }

  function moveStudent(sourceID: string, targetID: string) {
    if (!sourceID || sourceID === targetID) return
    setStudents((current) => {
      const sourceIndex = current.findIndex((student) => student.id === sourceID)
      const targetIndex = current.findIndex((student) => student.id === targetID)
      if (sourceIndex < 0 || targetIndex < 0) return current
      const next = [...current]
      const [moved] = next.splice(sourceIndex, 1)
      next.splice(targetIndex, 0, moved)
      return next
    })
    setDirty(true)
  }

  async function saveOrder() {
    if (!classID || !dirty) return
    setSaving(true)
    try {
      await request(`/kelas/${classID}/peserta-didik-order`, token, 'PUT', {
        pesertaDidikIds: students.map((student) => student.id),
      })
      setDirty(false)
      toast.success('Urutan peserta didik berhasil disimpan.')
    } catch (err: any) {
      toast.error(err.message || 'Gagal menyimpan urutan peserta didik.')
    } finally {
      setSaving(false)
    }
  }

  const selectedClass = classes.find((row) => row.id === classID)

  return (
    <Card className="rounded-2xl border border-primary/20 bg-card shadow-2xs">
      <CardHeader className="border-b border-border/60 flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
        <div>
          <CardTitle>Atur Urutan Peserta Didik untuk Dapodik</CardTitle>
          <CardDescription>
            Susun sesuai urutan nama pada template Dapodik. Urutan tersimpan akan dipakai bersama pada nilai, presensi,
            peminjaman buku, kartu pelajar, dan export.
          </CardDescription>
        </div>
        <Button disabled={!dirty || saving || loading} onClick={() => void saveOrder()}>
          <Save className="h-4 w-4" />
          {saving ? 'Menyimpan...' : 'Simpan urutan'}
        </Button>
      </CardHeader>
      <CardContent className="space-y-4 pt-6">
        <div className="grid gap-2 sm:max-w-sm">
          <Label>Rombel wali</Label>
          <Select aria-label={"Rombel wali"} value={classID} onChange={(event) => changeClass(event.target.value)} disabled={!classes.length || loading}>
            <option value="">Pilih rombel</option>
            {classes.map((row) => (
              <option key={row.id} value={row.id}>
                {classLabel(row)}
              </option>
            ))}
          </Select>
        </div>
        {selectedClass && (
          <p className="text-xs text-muted-foreground">
            Tarik baris dengan ikon ⋮⋮ lalu lepas pada posisi yang sesuai. {students.length} peserta didik di {classLabel(selectedClass)}.
          </p>
        )}
        <div className="overflow-x-auto rounded-xl border border-border/60">
          <Table>
            <TableHeader>
              <TableRow className="border-b border-border">
                <TableHead className="w-16 text-center">No.</TableHead>
                <TableHead>Urutan nama Dapodik</TableHead>
                <TableHead>NIS / NISN</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {students.map((student, index) => (
                <TableRow
                  key={student.id}
                  draggable
                  onDragStart={(event) => {
                    setDraggingID(student.id)
                    event.dataTransfer.effectAllowed = 'move'
                    event.dataTransfer.setData('text/plain', student.id)
                  }}
                  onDragOver={(event) => event.preventDefault()}
                  onDrop={(event) => {
                    event.preventDefault()
                    moveStudent(draggingID || event.dataTransfer.getData('text/plain'), student.id)
                    setDraggingID('')
                  }}
                  onDragEnd={() => setDraggingID('')}
                  className={`cursor-grab active:cursor-grabbing ${draggingID === student.id ? 'opacity-50' : ''}`}
                >
                  <TableCell className="text-center font-semibold text-muted-foreground">{index + 1}</TableCell>
                  <TableCell>
                    <div className="flex items-center gap-2 font-medium">
                      <GripVertical className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      {String(student.nama)}
                    </div>
                  </TableCell>
                  <TableCell>
                    {String(student.nis || '-')} / {String(student.nisn || '-')}
                  </TableCell>
                </TableRow>
              ))}
              {!students.length && (
                <tr>
                  <td colSpan={3} className="h-24 text-center text-sm text-muted-foreground">
                    {loading ? 'Memuat peserta didik...' : 'Belum ada peserta didik di rombel ini.'}
                  </td>
                </tr>
              )}
            </TableBody>
          </Table>
        </div>
      </CardContent>
    </Card>
  )
}

export function AssignmentsView({ token, readOnly }: { token: string; readOnly: boolean }) {
  const [rows, setRows] = useState<Row[]>([])
  const [o, setO] = useState<Options>()
  const [editorOpen, setEditorOpen] = useState(false)
  const [tutorID, setTutorID] = useState('')
  const [checked, setChecked] = useState<Record<string, boolean>>({})
  const [deletingRow, setDeletingRow] = useState<Row | null>(null)
  const [isDeleting, setIsDeleting] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const load = useCallback(() => request('/penugasan', token).then(setRows), [token])

  useEffect(() => {
    void load()
    void loadOptions(token).then(setO)
  }, [load, token])

  function assignmentKey(kelasID: string, mapelID: string) {
    return `${kelasID}:${mapelID}`
  }

  function availableMapelIDs(kelasID: string) {
    const configured = o?.kelasMapel.filter((row) => String(row.kelasId) === kelasID).map((row) => String(row.mapelId)) || []
    const selected = Object.keys(checked)
      .filter((key) => key.startsWith(`${kelasID}:`))
      .map((key) => key.slice(kelasID.length + 1))
    return Array.from(new Set(configured.length ? [...configured, ...selected] : (o?.mapel || []).map((row) => row.id)))
  }

  function openEditor() {
    const firstTutor = o?.tutor[0]?.id || ''
    const selectedTutor = tutorID || firstTutor
    setTutorID(selectedTutor)
    setChecked(Object.fromEntries(
      rows
        .filter((row) => String(row.tutorId) === selectedTutor)
        .map((row) => [assignmentKey(String(row.kelasId), String(row.mapelId)), true])
    ))
    setEditorOpen(true)
  }

  function selectTutor(value: string) {
    setTutorID(value)
    setChecked(Object.fromEntries(
      rows
        .filter((row) => String(row.tutorId) === value)
        .map((row) => [assignmentKey(String(row.kelasId), String(row.mapelId)), true])
    ))
  }

  function setAll(value: boolean) {
    if (!o) return
    const next: Record<string, boolean> = {}
    o.kelas.forEach((kelas) => availableMapelIDs(kelas.id).forEach((mapelID) => {
      next[assignmentKey(kelas.id, mapelID)] = value
    }))
    setChecked(next)
  }

  function setClassAll(kelasID: string, value: boolean) {
    const next = { ...checked }
    availableMapelIDs(kelasID).forEach((mapelID) => {
      next[assignmentKey(kelasID, mapelID)] = value
    })
    setChecked(next)
  }

  function setSubjectForAllClasses(mapelID: string) {
    if (!o) return
    const next: Record<string, boolean> = {}
    o.kelas.forEach((kelas) => {
      next[assignmentKey(kelas.id, mapelID)] = true
    })
    setChecked(next)
  }

  async function submitSchema() {
    if (!o || !tutorID) {
      toast.error('Pilih tutor terlebih dahulu.')
      return
    }
    setSubmitting(true)
    try {
      const assignments = Object.entries(checked)
        .filter(([, value]) => value)
        .map(([key]) => {
          const [kelasId, mapelId] = key.split(':')
          return { kelasId, mapelId }
        })
      await request('/penugasan/skema', token, 'POST', {
        tutorId: tutorID,
        kelasIds: o.kelas.map((kelas) => kelas.id),
        assignments,
      })
      toast.success('Skema mengajar tutor berhasil disimpan.')
      setEditorOpen(false)
      await load()
    } catch (err: any) {
      toast.error(err.message || 'Gagal menyimpan skema mengajar tutor.')
    } finally {
      setSubmitting(false)
    }
  }

  async function confirmDelete() {
    if (!deletingRow) return
    setIsDeleting(true)
    try {
      await request('/penugasan/' + deletingRow.id, token, 'DELETE')
      toast.success('Penugasan tutor berhasil dihapus.')
      setDeletingRow(null)
      void load()
    } catch (err: any) {
      toast.error(err.message || 'Gagal menghapus penugasan.')
    } finally {
      setIsDeleting(false)
    }
  }

  return (
    <div className="space-y-4">
      <PageToolbar
        title="Penugasan Tutor"
        description="Ceklis mapel yang diajarkan setiap tutor. Wali kelas dapat memilih hampir semua mapel; guru PJOK dapat dipilih ke semua kelas untuk PJOK saja."
        actions={
          !readOnly && (
            <Button onClick={openEditor}>
              <ListChecks className="h-4 w-4" />
              Atur ceklis mengajar
            </Button>
          )
        }
      />
      {editorOpen && o && (
        <FormCard
          title="Skema mengajar tutor"
          description="Pilih tutor lalu ceklis mapel per kelas. Untuk guru PJOK lintas kelas, gunakan Ceklis semua lalu sisakan PJOK saja."
        >
          <div className="space-y-5">
            <Field label="Tutor">
              <Select value={tutorID} onChange={(e) => selectTutor(e.target.value)}>
                <option value="">Pilih tutor</option>
                {o.tutor.map((tutor) => <option key={tutor.id} value={tutor.id}>{String(tutor.nama)}</option>)}
              </Select>
            </Field>
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-brand-200 bg-brand-50 p-3 text-xs dark:border-brand-900 dark:bg-brand-950/30">
              <div>
                <div className="font-bold text-foreground">Daftar kelas & mata pelajaran</div>
                <div className="text-muted-foreground">Kelas tanpa pengaturan mapel menampilkan semua mapel aktif.</div>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button type="button" size="sm" variant="outline" onClick={() => setAll(!Object.values(checked).length || Object.values(checked).some((value) => !value))}>
                  <Users className="h-3.5 w-3.5" /> Ceklis semua
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    const pjok = o.mapel.find((mapel) => /pjok|jasmani/i.test(String(mapel.namaMapel)))
                    if (pjok) setSubjectForAllClasses(pjok.id)
                    else toast.error('Mapel PJOK belum tersedia di master mata pelajaran.')
                  }}
                >
                  PJOK semua kelas
                </Button>
              </div>
            </div>
            <div className="grid gap-3 lg:grid-cols-2">
              {o.kelas.map((kelas) => {
                const mapelIDs = availableMapelIDs(kelas.id)
                const allClassChecked = mapelIDs.length > 0 && mapelIDs.every((mapelID) => checked[assignmentKey(kelas.id, mapelID)])
                return (
                  <div key={kelas.id} className="rounded-xl border border-border bg-card p-4">
                    <div className="mb-3 flex items-center justify-between gap-2">
                      <div>
                        <div className="font-semibold text-foreground">Kelas {String(kelas.jenjang)}{String(kelas.namaRombel)}</div>
                        <div className="text-xs text-muted-foreground">Pilih mapel yang diajarkan di rombel ini.</div>
                      </div>
                      <Button type="button" size="sm" variant="ghost" onClick={() => setClassAll(kelas.id, !allClassChecked)}>
                        {allClassChecked ? 'Hapus semua' : 'Semua mapel'}
                      </Button>
                    </div>
                    <div className="grid gap-2 sm:grid-cols-2">
                      {mapelIDs.map((mapelID) => {
                        const mapel = o.mapel.find((row) => row.id === mapelID)
                        const key = assignmentKey(kelas.id, mapelID)
                        return (
                          <label key={key} className="flex cursor-pointer items-center gap-2 rounded-lg border border-border/70 px-3 py-2 text-sm hover:bg-secondary/40">
                            <Checkbox
                              checked={!!checked[key]}
                              onChange={(e) => setChecked((current) => ({ ...current, [key]: e.target.checked }))}
                            />
                            <span>{String(mapel?.namaMapel || mapelID)}</span>
                          </label>
                        )
                      })}
                    </div>
                  </div>
                )
              })}
            </div>
            <div className="flex gap-2">
              <Button type="button" disabled={submitting || !tutorID} onClick={() => void submitSchema()}>
                {submitting ? 'Menyimpan...' : 'Simpan skema mengajar'}
              </Button>
              <Button type="button" variant="outline" disabled={submitting} onClick={() => setEditorOpen(false)}>Batal</Button>
            </div>
          </div>
        </FormCard>
      )}
      <Card className="rounded-2xl border border-border bg-card shadow-2xs overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="border-b border-border">
              <TableHead>Tutor</TableHead>
              <TableHead>Kelas</TableHead>
              <TableHead>Mata Pelajaran</TableHead>
              {!readOnly && <TableHead className="text-right">Aksi</TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => {
              const preTutor = r.tutor as Row | undefined
              const preKelas = r.kelas as Row | undefined
              const preMapel = r.mapel as Row | undefined
              const tutor = preTutor?.nama ? preTutor : o?.tutor.find((t) => t.id === r.tutorId)
              const kelas = preKelas?.namaRombel != null ? preKelas : o?.kelas.find((k) => k.id === r.kelasId)
              const mapel = preMapel?.namaMapel ? preMapel : o?.mapel.find((m) => m.id === r.mapelId)
              return (
                <TableRow key={r.id}>
                  <TableCell className="font-medium text-foreground">
                    {tutor ? String(tutor.nama) : <span className="font-mono text-xs text-muted-foreground">{String(r.tutorId)}</span>}
                  </TableCell>
                  <TableCell>
                    {kelas ? `Kelas ${String(kelas.jenjang)}${String(kelas.namaRombel)}` : <span className="font-mono text-xs text-muted-foreground">{String(r.kelasId)}</span>}
                  </TableCell>
                  <TableCell className="text-muted-foreground text-sm">
                    {mapel ? String(mapel.namaMapel) : <span className="font-mono text-xs text-muted-foreground">{String(r.mapelId)}</span>}
                  </TableCell>
                  {!readOnly && (
                    <TableCell className="text-right">
                      <Button size="sm" variant="destructive" onClick={() => setDeletingRow(r)}>
                        <Trash2 className="h-3.5 w-3.5" />
                        Hapus
                      </Button>
                    </TableCell>
                  )}
                </TableRow>
              )
            })}
            {!rows.length && <EmptyState colSpan={readOnly ? 3 : 4} />}
          </TableBody>
        </Table>
      </Card>

      {/* Delete Assignment Modal Confirmation */}
      <AlertDialog open={!!deletingRow} onOpenChange={(open) => !open && setDeletingRow(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Hapus Penugasan Guru?</AlertDialogTitle>
            <AlertDialogDescription>
              Apakah Anda yakin ingin menghapus hak akses penugasan guru ini?
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={isDeleting}>Batal</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={confirmDelete}
              disabled={isDeleting}
            >
              {isDeleting ? 'Menghapus...' : 'Hapus Penugasan'}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

export function ArchiveView({ token }: { token: string }) {
  const [years, setYears] = useState<Row[]>([])
  const [selected, setSelected] = useState('')
  const [semester, setSemester] = useState('')
  const [data, setData] = useState<{ riwayatKelas: Row[]; presensi: Row[] }>({
    riwayatKelas: [],
    presensi: [],
  })

  useEffect(() => {
    void request('/tahun-ajaran', token).then(setYears)
  }, [token])

  function load() {
    void request(`/arsip?tahunAjaranId=${selected}&semester=${semester}`, token).then(setData).catch(() => setData({ riwayatKelas: [], presensi: [] }))
  }

  return (
    <div className="space-y-4">
      <PageToolbar title="Arsip Akademik" description="Pilih tahun ajaran dan semester untuk menampilkan data historis." />
      <Card>
        <CardHeader>
          <CardTitle>Filter Arsip Periode</CardTitle>
          <CardDescription>Tentukan tahun ajaran dan semester yang ingin ditinjau.</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 sm:grid-cols-3">
            <Field label="Tahun ajaran">
              <Select value={selected} onChange={(e) => setSelected(e.target.value)}>
                <option value="">Pilih tahun ajaran</option>
                {years.map((y) => (
                  <option key={y.id} value={y.id}>
                    {String(y.namaTahunAjaran)}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Semester">
              <Select value={semester} onChange={(e) => setSemester(e.target.value)}>
                <option value="">Pilih semester</option>
                <option>Ganjil</option>
                <option>Genap</option>
              </Select>
            </Field>
            <div className="flex items-end">
              <Button disabled={!selected || !semester} onClick={load}>
                Tampilkan
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>
      <div className="grid gap-4 sm:grid-cols-3">
        <Metric label="Riwayat peserta didik" value={data?.riwayatKelas?.length ?? 0} />
        <Metric label="Pertemuan presensi" value={data?.presensi?.length ?? 0} />
        <Metric label="Semester" value={semester || '-'} />
      </div>
      <Card className="rounded-2xl border border-border bg-card shadow-2xs overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow className="border-b border-border">
              <TableHead>Peserta didik</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Kelas</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {data?.riwayatKelas?.map((r) => (
              <TableRow key={r.id}>
                <TableCell className="font-mono text-xs">{String(r.pesertaDidikId)}</TableCell>
                <TableCell>
                  <Badge variant="outline">{String(r.status)}</Badge>
                </TableCell>
                <TableCell>
                  Kelas {String((r.kelas as Row)?.jenjang || '')}
                  {String((r.kelas as Row)?.namaRombel || '')}
                </TableCell>
              </TableRow>
            ))}
            {!data?.riwayatKelas?.length && (
              <EmptyState colSpan={3} label="Pilih periode untuk melihat arsip." />
            )}
          </TableBody>
        </Table>
      </Card>
    </div>
  )
}

function Picker({
  label,
  name,
  rows,
  field,
  optional = false,
}: {
  label: string
  name: string
  rows: Row[]
  field: string
  optional?: boolean
}) {
  return (
    <Field label={label}>
      <Select name={name} required={!optional}>
        <option value="">{optional ? 'Semua tahun ajaran' : `Pilih ${label.toLowerCase()}`}</option>
        {rows.map((r) => (
          <option key={r.id} value={r.id}>
            {field === 'namaRombel'
              ? `Kelas ${String(r.jenjang)}${String(r.namaRombel)}`
              : String(r[field])}
          </option>
        ))}
      </Select>
    </Field>
  )
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return <FormField label={label}>{children}</FormField>
}

function Metric({ label, value }: { label: string; value: string | number }) {
  return (
    <Card>
      <CardHeader className="pb-3">
        <CardDescription>{label}</CardDescription>
        <CardTitle className="text-2xl">{value}</CardTitle>
      </CardHeader>
    </Card>
  )
}

async function loadOptions(token: string): Promise<Options> {
  const [kelas, tutor, pokjar, years, parents, mapel, kelasMapel] = await Promise.all(
    ['/kelas', '/tutor', '/pokjar', '/tahun-ajaran', '/orang-tua', '/mapel', '/kelas-mapel'].map((p) =>
      request(p, token)
    )
  )
  return { kelas, tutor, pokjar, years, parents, mapel, kelasMapel }
}

async function request(path: string, token: string, method = 'GET', body?: unknown) {
  const r = await fetch(apiBase + path, {
    method,
    credentials: 'include',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: body ? JSON.stringify(body) : undefined,
  })
  const result = r.status === 204 ? null : await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(result?.error || 'Permintaan gagal')
  return result
}
