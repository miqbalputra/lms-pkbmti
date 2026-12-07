import { useEffect, useRef, useState, type RefObject } from 'react'
import { Button } from './ui/button'
import { Card } from './ui/card'
import { Input } from './ui/input'
import { Label } from './ui/label'
import { Select } from './ui/select'
import { request, type ApiError } from '../lib/api'
import { validReportGradeScale, type ReportGradeScale } from '../lib/report-narrative'

type Scales = { mathGradeScale: ReportGradeScale; otherGradeScale: ReportGradeScale }
type Target = Scales & { kelasId: string; revision: number; jenjang: number; namaRombel: string; pokjar: string }
type Scope = 'single' | 'selected' | 'all'
export type ReportGradeScalesActions = { save: () => Promise<number>; discard: () => void }

const scaleError = 'Gunakan bilangan bulat dengan urutan 0 ≤ KKM < batas B < batas A ≤ 100. Kategori di bawah KKM memerlukan KKM lebih dari 0.'

function targetLabel(target: Target) {
  return `Kelas ${target.jenjang} ${target.namaRombel}${target.pokjar ? ` · ${target.pokjar}` : ''}`
}

export function ReportGradeScalesPanel({ token, year, semester, kelasId, busy, disabled, dirty, setDirty, actionsRef, onSave }: {
  token: string
  year: string
  semester: string
  kelasId: string
  busy: boolean
  disabled: boolean
  dirty: boolean
  setDirty: (value: boolean) => void
  actionsRef: RefObject<ReportGradeScalesActions | null>
  onSave: () => void
}) {
  const [targets, setTargets] = useState<Target[]>([])
  const [scales, setScales] = useState<Scales | null>(null)
  const [scope, setScope] = useState<Scope>('single')
  const [checked, setChecked] = useState<string[]>([])
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [conflict, setConflict] = useState(false)
  const [reload, setReload] = useState(0)
  const latestToken = useRef(token)
  latestToken.current = token
  const path = '/rapor-sumatif/grade-scales?' + new URLSearchParams({ tahunAjaranId: year, semester })
  const current = targets.find(target => target.kelasId === kelasId)
  const selected = scope === 'all' ? targets : targets.filter(target => scope === 'single' ? target.kelasId === kelasId : checked.includes(target.kelasId))
  const valid = !!scales && [scales.mathGradeScale, scales.otherGradeScale].every(validReportGradeScale)

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true); setLoadError('')
    void request(path, latestToken.current, 'GET', undefined, controller.signal).then((rows: Target[]) => {
      if (controller.signal.aborted) return
      setTargets(rows)
      const source = rows.find(target => target.kelasId === kelasId)
      setScales(source ? { mathGradeScale: source.mathGradeScale, otherGradeScale: source.otherGradeScale } : null)
    }).catch(error => {
      if (!controller.signal.aborted) setLoadError(error instanceof Error ? error.message : 'Daftar rombel gagal dimuat')
    }).finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [kelasId, path, reload])

  function discard() {
    setScales(current ? { mathGradeScale: current.mathGradeScale, otherGradeScale: current.otherGradeScale } : null)
    setScope('single'); setChecked([]); setConflict(false)
    setDirty(false)
  }

  async function save() {
    if (disabled || loading || loadError || conflict) throw new Error('Muat ulang aturan sebelum menyimpan.')
    if (!scales || !valid) throw new Error(scaleError)
    if (selected.length === 0) throw new Error('Centang minimal satu rombel tujuan.')
    const ids = new Set(selected.map(target => target.kelasId))
    try {
      const result: { updated: number } = await request(path, token, 'PUT', {
        scope, targets: selected.map(({ kelasId, revision }) => ({ kelasId, revision })), ...scales,
      })
      setTargets(rows => rows.map(row => ids.has(row.kelasId) ? { ...row, ...scales, revision: row.revision + 1 } : row))
      const source = current && (ids.has(current.kelasId) ? scales : current)
      setScales(source ? { mathGradeScale: source.mathGradeScale, otherGradeScale: source.otherGradeScale } : null)
      setScope('single'); setChecked([]); setDirty(false)
      return result.updated
    } catch (error) {
      if ((error as ApiError).status === 409) setConflict(true)
      throw error
    }
  }

  useEffect(() => {
    actionsRef.current = { save, discard }
    return () => { actionsRef.current = null }
  })

  return <Card className="space-y-4 p-4" aria-label="Rentang nilai deskripsi">
    <h3 className="font-bold">Rentang nilai deskripsi</h3>
    {loading && <p role="status">Memuat aturan rombel…</p>}
    {!loading && !scales && !loadError && <p role="status">Rombel ini tidak tersedia pada tahun ajaran yang dipilih.</p>}
    {loadError && <p role="alert" className="text-sm text-destructive">{loadError}</p>}
    {conflict && <p role="status" className="text-sm text-muted-foreground">Muat ulang aturan untuk mendapatkan versi terbaru. Isian rentang dan pilihan rombel akan direset.</p>}
    {(loadError || conflict) && <Button variant="outline" disabled={busy || loading} onClick={() => { discard(); setReload(value => value + 1) }}>Muat ulang aturan</Button>}
    {scales && !loading && !loadError && <fieldset disabled={disabled || busy || conflict} className="space-y-4">
      <div className="max-w-md">
        <Label htmlFor="report-grade-scope">Terapkan ke</Label>
        <Select id="report-grade-scope" value={scope} onChange={event => { setScope(event.target.value as Scope); setDirty(true) }}>
          <option value="single">Rombel ini</option>
          <option value="selected">Rombel yang dicentang</option>
          <option value="all">Semua rombel tahun ajaran ini</option>
        </Select>
      </div>
      {scope === 'single' && current && <p className="text-sm text-muted-foreground">{targetLabel(current)} · Semester {semester}</p>}
      {scope === 'selected' && <fieldset className="max-h-52 space-y-2 overflow-auto rounded-lg border p-3">
        <legend className="px-1 font-medium">Rombel tujuan</legend>
        {targets.map(target => <label key={target.kelasId} className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={checked.includes(target.kelasId)} onChange={event => {
            const include = event.target.checked
            setChecked(previous => include ? [...previous, target.kelasId] : previous.filter(id => id !== target.kelasId))
            setDirty(true)
          }} />{targetLabel(target)}
        </label>)}
      </fieldset>}
      {scope !== 'single' && <p className="text-sm text-muted-foreground">Semester {semester}. Aturan di bawah akan menggantikan batas nilai dan kategori pemicu di {selected.length} rombel tujuan.</p>}
      <p className="text-sm text-muted-foreground">Deskripsi peningkatan pada draf muncul jika ada nilai CP dalam kategori yang dipilih.</p>
      {([['mathGradeScale', 'Matematika'], ['otherGradeScale', 'Non-Matematika']] as const).map(([group, title]) => {
        const scale = scales[group]
        const update = (changes: Partial<ReportGradeScale>) => {
          setScales(previous => previous && { ...previous, [group]: { ...previous[group], ...changes } })
          setDirty(true)
        }
        return <fieldset key={group} className="grid gap-3 rounded-lg border p-3 sm:grid-cols-2 lg:grid-cols-4">
          <legend className="px-1 font-medium">{title}</legend>
          {([['kkm', 'KKM / batas bawah C'], ['bMin', 'Batas bawah B'], ['aMin', 'Batas bawah A']] as const).map(([key, label]) => <div key={key}>
            <Label htmlFor={`${group}-${key}`}>{label}</Label>
            <Input id={`${group}-${key}`} aria-label={`${label} ${title}`} type="number" min="0" max="100" step="1" value={Number.isNaN(scale[key]) ? '' : scale[key]} onChange={event => update({ [key]: event.target.valueAsNumber })} />
          </div>)}
          <div>
            <Label htmlFor={`${group}-growth`}>Kategori peningkatan</Label>
            <Select id={`${group}-growth`} aria-label={`Kategori peningkatan ${title}`} value={scale.growthCategory} onChange={event => update({ growthCategory: event.target.value as ReportGradeScale['growthCategory'] })}>
              <option value="C">C</option><option value="B">B</option><option value="A">A</option><option value="belowKKM">Di bawah KKM</option>
            </Select>
          </div>
        </fieldset>
      })}
      {!valid && <p role="alert" className="text-sm text-destructive">{scaleError}</p>}
      <Button disabled={!dirty || !valid || selected.length === 0} onClick={onSave}>Simpan rentang nilai</Button>
    </fieldset>}
  </Card>
}
