import type { ReportGradeScale } from './report-narrative'

export type ReportGridCP = { id: string; sharedCpId?: string; label: string; urutan: number }
export type ReportGridScore = { cpId: string; studentId: string; value: number | null }
export type ReportNarrativeSource = 'default' | 'manual' | 'ai'
export type ReportNarrativeField = 'strength' | 'growth'
export type ReportGridNarrative = {
  studentId: string
  strength: string
  growth: string
  strengthSource?: ReportNarrativeSource
  growthSource?: ReportNarrativeSource
  reviewedRevision?: number
}
export type ReportNarrativePatch = { studentId: string; strength?: string; growth?: string; strengthSource?: ReportNarrativeSource; growthSource?: ReportNarrativeSource; reviewOnly?: boolean }
export type ReportGridPeriod = { id: string; revision: number }
export type ReportScoreGrid = {
  period: ReportGridPeriod
  cps: ReportGridCP[]
  cpSource: 'legacy' | 'shared' | 'pokjar' | 'rombel' | 'pending'
  cpPokjarId?: string
  cpPokjarGrade?: number
  cpRombelId?: string
  cpProtected?: boolean
  cpTeacher?: string
  gradeScale: ReportGradeScale
  scores: ReportGridScore[]
  narratives: ReportGridNarrative[]
  students: { id: string; nama: string; nis: string; nisn: string }[]
  lockedStudentIds?: string[]
}

type ScoreEdit = {
  kind: 'score'
  studentId: string
  studentName: string
  cpKey: string
  cpLabel: string
  previous: number | null
  value: number | null
  version: number
}

type NarrativeEdit = {
  kind: 'narrative'
  studentId: string
  studentName: string
  previous?: ReportGridNarrative
  value: ReportGridNarrative
  fields: ReportNarrativeField[]
  version: number
}

type GridEdit = ScoreEdit | NarrativeEdit
export type ReportGridDraft = Map<string, GridEdit>
export type ReportGridConflict = {
  key: string
  edit: GridEdit
  keep?: GridEdit
  current?: string
  reason?: string
}

const cpKey = (cp: ReportGridCP) => cp.sharedCpId || cp.id
const scoreKey = (studentId: string, cpId: string) => studentId + '/' + cpId
export const narrativeSourceKey = (field: ReportNarrativeField) => field === 'strength' ? 'strengthSource' : 'growthSource'
const sameField = (field: ReportNarrativeField, a?: ReportGridNarrative, b?: ReportGridNarrative) => {
  const key = narrativeSourceKey(field)
  const source = a ? a[key] : 'default'
  return source === (b ? b[key] : 'default') && (source === 'default' || a?.[field].trim() === b?.[field].trim())
}

export function recordScoreEdits(grid: ReportScoreGrid, draft: ReportGridDraft, values: ReportGridScore[], version: number) {
  const next = new Map(draft)
  const cps = new Map(grid.cps.map(cp => [cp.id, cp]))
  const scores = new Map(grid.scores.map(score => [scoreKey(score.studentId, score.cpId), score.value]))
  const students = new Map(grid.students.map(student => [student.id, student.nama]))
  for (const { studentId, cpId, value } of values) {
    const cp = cps.get(cpId)
    const studentName = students.get(studentId)
    if (!cp || studentName === undefined) continue
    const key = scoreKey(studentId, cpKey(cp))
    const existing = next.get(key)
    const previous = existing?.kind === 'score' ? existing.previous : scores.get(scoreKey(studentId, cpId)) ?? null
    next.set(key, { kind: 'score', studentId, studentName, cpKey: cpKey(cp), cpLabel: cp.label, previous, value, version })
  }
  return next
}

export function recordNarrativeEdit(grid: ReportScoreGrid, draft: ReportGridDraft, studentName: string, value: ReportGridNarrative, fields: ReportNarrativeField[], version: number) {
  const existing = draft.get(value.studentId)
  const previous = existing?.kind === 'narrative' ? existing.previous : grid.narratives.find(n => n.studentId === value.studentId)
  const editedFields = [...new Set([...(existing?.kind === 'narrative' ? existing.fields : []), ...fields])]
  return new Map(draft).set(value.studentId, { kind: 'narrative', studentId: value.studentId, studentName, previous, value, fields: editedFields, version })
}

export function displayGrid(grid: Pick<ReportScoreGrid, 'cps' | 'scores' | 'narratives'>, draft: ReportGridDraft) {
  const cps = new Map(grid.cps.map(cp => [cpKey(cp), cp]))
  const scores = new Map(grid.scores.map(score => [scoreKey(score.studentId, score.cpId), score]))
  const narratives = new Map(grid.narratives.map(narrative => [narrative.studentId, narrative]))
  for (const edit of draft.values()) {
    if (edit.kind === 'narrative') {
      const current = narratives.get(edit.studentId)
      const displayed = { ...edit.value, ...current }
      for (const field of edit.fields) {
        const key = narrativeSourceKey(field)
        displayed[field] = edit.value[field]
        displayed[key] = edit.value[key]
      }
      narratives.set(edit.studentId, displayed)
    }
    else {
      const cp = cps.get(edit.cpKey)
      if (cp?.label === edit.cpLabel) scores.set(scoreKey(edit.studentId, cp.id), { studentId: edit.studentId, cpId: cp.id, value: edit.value })
    }
  }
  return { scores: [...scores.values()], narratives: [...narratives.values()] }
}

export function gridEditText(edit: GridEdit) {
  return edit.kind === 'score' ? String(edit.value ?? 'Kosong') : narrativeText(edit.value)
}

function narrativeText(value?: ReportGridNarrative) {
  return value ? [value.strength, value.growth].filter(Boolean).join('\n') || 'Kosong' : 'Otomatis dari CP'
}

export function prepareGridSave(grid: ReportScoreGrid, draft: ReportGridDraft) {
  const cps = new Map(grid.cps.map(cp => [cpKey(cp), cp]))
  const storedScores = new Map(grid.scores.map(score => [scoreKey(score.studentId, score.cpId), score.value]))
  const storedNarratives = new Map(grid.narratives.map(narrative => [narrative.studentId, narrative]))
  const students = new Set(grid.students.map(student => student.id))
  const locked = new Set(grid.lockedStudentIds)
  const scores: ReportGridScore[] = []
  const narratives: ReportNarrativePatch[] = []
  const conflicts: ReportGridConflict[] = []

  for (const [key, edit] of draft) {
    if (!students.has(edit.studentId) || locked.has(edit.studentId)) {
      conflicts.push({ key, edit, reason: locked.has(edit.studentId) ? 'Rapor siswa sudah dikunci.' : 'Siswa sudah keluar dari daftar rombel ini.' })
      continue
    }
    if (edit.kind === 'score') {
      const cp = cps.get(edit.cpKey)
      if (!cp || cp.label !== edit.cpLabel) {
        conflicts.push({ key, edit, reason: 'Daftar CP berubah. Salin isian ini bila masih diperlukan sebelum melepaskannya.' })
        continue
      }
      const current = storedScores.get(scoreKey(edit.studentId, cp.id)) ?? null
      if (current === edit.value) continue
      if (current !== edit.previous) {
        conflicts.push({ key, edit, keep: { ...edit, previous: current }, current: String(current ?? 'Kosong') })
        continue
      }
      scores.push({ studentId: edit.studentId, cpId: cp.id, value: edit.value })
    } else {
      const current = storedNarratives.get(edit.studentId)
      if (edit.fields.some(field => !sameField(field, current, edit.previous) && !sameField(field, current, edit.value))) {
        conflicts.push({ key, edit, keep: { ...edit, previous: current }, current: narrativeText(current) })
        continue
      }
      const patch: ReportNarrativePatch = { studentId: edit.studentId }
      for (const field of edit.fields) {
        const key = narrativeSourceKey(field)
        if (edit.value[key] && !sameField(field, current, edit.value)) {
          patch[key] = edit.value[key]
          if (patch[key] !== 'default') patch[field] = edit.value[field].trim()
        }
      }
      if (!patch.strengthSource && !patch.growthSource) {
        if (current?.reviewedRevision !== -1) continue
        patch.reviewOnly = true
      }
      narratives.push(patch)
    }
  }
  return { scores, narratives, conflicts }
}

export function advanceGridDraft(current: ReportGridDraft, submitted: ReportGridDraft) {
  const remaining = new Map(current)
  for (const [key, saved] of submitted) {
    const draft = current.get(key)
    if (!draft || draft.version <= saved.version) remaining.delete(key)
    else if (saved.kind === 'score' && draft.kind === 'score') remaining.set(key, { ...draft, previous: saved.value })
    else if (saved.kind === 'narrative' && draft.kind === 'narrative') remaining.set(key, { ...draft, previous: saved.value })
  }
  return remaining
}

export function applySavedGrid(grid: ReportScoreGrid, saved: Pick<ReportScoreGrid, 'period' | 'cps'>, scores: ReportGridScore[], narratives: ReportNarrativePatch[]) {
  const currentCPs = new Map(saved.cps.map(cp => [cpKey(cp), cp.id]))
  const newIDs = new Map(grid.cps.map(cp => [cp.id, currentCPs.get(cpKey(cp)) ?? cp.id]))
  const scoreRows = new Map<string, ReportGridScore>()
  for (const score of [...grid.scores, ...scores]) {
    const cpId = newIDs.get(score.cpId) ?? score.cpId
    scoreRows.set(scoreKey(score.studentId, cpId), { ...score, cpId })
  }
  const changedStudents = new Set(scores.map(score => score.studentId))
  const narrativeRows = new Map(grid.narratives.map(n => [n.studentId, changedStudents.has(n.studentId) ? { ...n, reviewedRevision: -1 } : n]))
  for (const { studentId, strength, growth, strengthSource, growthSource } of narratives) {
    const narrative = { studentId, strength, growth, strengthSource, growthSource }
    const existing = narrativeRows.get(narrative.studentId)
    narrativeRows.set(narrative.studentId, {
      ...existing, studentId, strength: strength ?? existing?.strength ?? '', growth: growth ?? existing?.growth ?? '',
      strengthSource: strengthSource ?? (existing ? existing.strengthSource : 'default'),
      growthSource: growthSource ?? (existing ? existing.growthSource : 'default'), reviewedRevision: saved.period.revision,
    })
  }
  return { ...grid, ...saved, scores: [...scoreRows.values()], narratives: [...narrativeRows.values()] }
}
