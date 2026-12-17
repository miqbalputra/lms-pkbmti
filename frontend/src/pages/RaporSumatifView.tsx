import { useEffect, useMemo, useRef, useState } from 'react'
import { CheckCircle2, Download, FileText, LoaderCircle, LockKeyhole, Pencil, Printer, RefreshCw, RotateCcw, Sparkles } from 'lucide-react'
import { toast } from 'sonner'
import { ReportClassOverview } from '../components/ReportClassOverview'
import { Button } from '../components/ui/button'
import { Card } from '../components/ui/card'
import { Input } from '../components/ui/input'
import { Label } from '../components/ui/label'
import { Select } from '../components/ui/select'
import { downloadFile, NetworkError, request, type ApiError } from '../lib/api'
import { advanceGridDraft, applySavedGrid, displayGrid, gridEditText, narrativeSourceKey, prepareGridSave, recordNarrativeEdit, recordScoreEdits, type ReportGridConflict, type ReportGridDraft, type ReportGridNarrative, type ReportGridScore, type ReportNarrativeField, type ReportScoreGrid } from '../lib/report-grid-draft'
import { automaticReportNarrative, type ReportGradeScale } from '../lib/report-narrative'
import { useReportAutosave } from '../lib/useReportAutosave'
import { ReportAttendancePanel, type ReportAttendanceActions } from '../components/ReportAttendancePanel'
import { ReportGradeCPPanel, maxReportCPs, type ReportCPAssignments, type ReportGradeCPActions, type ReportGradeCPEntry } from '../components/ReportGradeCPPanel'
import { useUnsavedChanges } from '../context/useUnsavedChanges'
import { ReportWorkflowGuide } from '../components/ReportWorkflowGuide'
import { ReportExcelPanel, type ReportExcelState } from '../components/ReportExcelPanel'
import { ReportClassExcelPanel, type ClassExcelResult } from '../components/ReportClassExcelPanel'
import { ReportGradeScalesPanel, type ReportGradeScalesActions } from '../components/ReportGradeScalesPanel'
import { StudentIdentitySheet } from '../components/StudentIdentitySheet'
import { ReportDateSettings } from '../components/ReportDateSettings'
import { ReportSubjectOrderSettings } from '../components/ReportSubjectOrderSettings'
import { useNavigate } from 'react-router-dom'

type Student = { id: string; nama: string; nis: string; nisn: string; kelasId?: string }
type ClassRow = { id: string; jenjang: number; namaRombel: string; tahunAjaranId: string; waliKelasId?: string; pokjar?: { namaPokjar: string; tipe: string }; tahunAjaran: { id: string; namaTahunAjaran: string; isAktif: boolean } }
type Subject = { mapelId: string; name: string; group: string }
type ReportSuggestion = { studentId: string; strength: string; growth?: string; field?: ReportNarrativeField }
type NarrativeAction = 'manual' | 'ai' | 'default'
type NarrativeTarget = { studentId: string; field: ReportNarrativeField }
type NarrativeRequest = NarrativeTarget & ({ status: 'running' } | { status: 'error'; message: string })
const narrativeLabel = { strength: 'Capaian', growth: 'Penguatan' }
const narrativeInputId = (id: string, field: ReportNarrativeField) => 'report-description-' + field + '-' + id

function NarrativeProgress({ label, complete = false }: { label: string; complete?: boolean }) {
  const [estimate, setEstimate] = useState(0)
  useEffect(() => {
    if (complete) return
    const started = performance.now()
    const timer = window.setInterval(() => {
      const elapsed = performance.now() - started
      setEstimate(Math.min(95, Math.round(95 * (1 - Math.exp(-elapsed / 5500)))))
    }, 180)
    return () => window.clearInterval(timer)
  }, [complete])
  const progress = complete ? 100 : estimate
  const labelText = complete ? 'Saran AI siap ditinjau' : estimate >= 90 ? 'Menunggu hasil dari AI…' : 'AI sedang menyusun deskripsi…'

  return <div className={`space-y-2 rounded-lg border p-3 ${complete
    ? 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-800 dark:bg-emerald-950/40 dark:text-emerald-200'
    : 'border-violet-200 bg-violet-50 text-violet-900 dark:border-violet-800 dark:bg-violet-950/40 dark:text-violet-100'}`}>
    <div className="flex items-center justify-between gap-2 text-xs font-semibold">
      <span className="flex items-center gap-2" role="status">
        {complete ? <CheckCircle2 className="h-4 w-4" aria-hidden="true" /> : <LoaderCircle className="h-4 w-4 motion-safe:animate-spin" aria-hidden="true" />}
        {labelText}
      </span>
      <span className="shrink-0 tabular-nums" aria-hidden="true">{progress}%</span>
    </div>
    <div role="progressbar" aria-label={`Progres AI ${label}`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={progress}
      aria-valuetext={complete ? '100% · Saran siap ditinjau' : `Perkiraan ${progress}%`}
      className={`h-2.5 overflow-hidden rounded-full ${complete ? 'bg-emerald-200 dark:bg-emerald-900' : 'bg-violet-200 dark:bg-violet-900'}`}>
      <div className={`h-full rounded-full motion-safe:transition-[width] motion-safe:duration-200 ${complete ? 'bg-emerald-600' : 'bg-violet-600'}`}
        style={{ width: `${progress}%` }} />
    </div>
    {!complete && <p className="text-xs text-violet-700 dark:text-violet-300">Perkiraan progres</p>}
  </div>
}

function NarrativeActions({ label, disabled = false, disableAI, disableDefault, aiHint, aiRequest, onAction }: {
  label: string; disabled?: boolean; disableAI: boolean; disableDefault?: boolean; aiHint?: string
  aiRequest?: NarrativeRequest | null; onAction: (action: NarrativeAction) => void
}) {
  const generating = aiRequest?.status === 'running'
  const failed = aiRequest?.status === 'error'
  return <div className="space-y-2">
    <div className="flex flex-wrap gap-1.5">
      <Button size="sm" variant="outline" type="button" aria-label={'Edit manual ' + label} disabled={disabled} onClick={() => onAction('manual')}
        className="bg-sky-50 font-semibold text-sky-900 ring-sky-200 hover:bg-sky-100 dark:bg-sky-950/50 dark:text-sky-100 dark:ring-sky-800 dark:hover:bg-sky-950">
        <Pencil className="h-3.5 w-3.5" aria-hidden="true" /> Edit manual
      </Button>
      <Button size="sm" type="button" aria-label={(failed ? 'Coba lagi Generate AI ' : 'Generate AI ') + label}
        disabled={disabled || disableAI || generating} onClick={() => onAction('ai')}
        className="bg-violet-700 font-semibold text-white hover:bg-violet-800 disabled:bg-violet-700 dark:bg-violet-600 dark:hover:bg-violet-500">
        {generating ? <LoaderCircle className="h-3.5 w-3.5 motion-safe:animate-spin" aria-hidden="true" /> : <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />}
        {generating ? 'Membuat…' : failed ? 'Coba lagi' : 'Generate AI'}
      </Button>
      <Button size="sm" variant="outline" type="button" aria-label={'Default ' + label} disabled={disabled || disableDefault} onClick={() => onAction('default')}
        className="bg-amber-50 font-semibold text-amber-900 ring-amber-200 hover:bg-amber-100 dark:bg-amber-950/50 dark:text-amber-100 dark:ring-amber-800 dark:hover:bg-amber-950">
        <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" /> Default CP
      </Button>
    </div>
    {generating ? <NarrativeProgress label={label} /> : failed
      ? <p role="alert" className="rounded-md border border-red-200 bg-red-50 px-2 py-1.5 text-xs text-red-800 dark:border-red-800 dark:bg-red-950/40 dark:text-red-200">{aiRequest.message}</p>
      : aiHint && !disabled && <p className="text-xs text-muted-foreground">{aiHint}</p>}
  </div>
}
type Config = { globalDate?: boolean; subjects: Subject[]; program: string; phase: string; city: string; date: string; teacher: string; teacherNip: string; principal: string; principalNip: string; principalSignature?: string; extrasEnabled?: boolean; extraActivities?: string[]; attendanceMode?: string; attendanceSourceSelected?: boolean; mathGradeScale: ReportGradeScale; otherGradeScale: ReportGradeScale }
type Period = { id: string; revision: number }
type PeriodState = { period: Period; config: Config; students: Student[]; records: RecordRow[]; promotionRules: PromotionRules; semesterArchived: boolean; configLocked: boolean; canManage: boolean; canInput: string[]; canViewGrid?: string[]; excel?: ReportExcelState }
type PromotionRules = { completion: boolean; nextClass: string; validGrade: boolean }
type Details = { note: string; promotion: string; nextClass: string; extras: { name: string; description: string }[] }
type DocumentSubject = Subject & { score: number | null; strength: string; growth: string; stale: boolean; complete: boolean; cpCount?: number; filledCpCount?: number }
type ReportDocument = { student: Student; subjects: DocumentSubject[]; attendance: { sakit: number; izin: number; alpa: number }; attendanceSource?: string; details: Details; issues: string[] }
type ReportPrintCheck = { studentId: string; name: string; issues: string[] | null }
type RecordRow = { studentId: string; status: string; version: number }
type ImportStudent = { row: number; name: string; nis: string; nisn: string; studentId: string }
type ImportSubject = { sheet: string; name: string; mapelId: string; labels: string[]; issues: string[] }
type ImportPreview = { id: string; preview: { students: ImportStudent[]; subjects: ImportSubject[]; issues: string[]; source?: Record<string, string> }; students: Student[]; subjects: Subject[] }
const base = import.meta.env.VITE_API_BASE_URL || '/api'
const textClass = 'min-h-24 w-full rounded-lg border border-input bg-background p-3 text-sm disabled:opacity-60'
const requiredClass = 'border-l-4 border-l-primary bg-primary/5 focus-visible:ring-primary/30'
const scoreRowId = (id: string) => 'report-score-row-' + id
const statusLabels: Record<string, string> = { draft: 'Draf · masih dapat dilengkapi', ready: 'Siap diperiksa wali kelas', final: 'Final · versi terkunci', published: 'Terbit · tersedia untuk orang tua' }
const statusNames: Record<string, string> = { draft: 'Draf', ready: 'Siap diperiksa', final: 'Final', published: 'Terbit' }
const nextReportStatus: Record<string, string | undefined> = { draft: 'final', ready: 'final', final: 'published' }
const reportStatusActionLabels: Record<string, string> = { ready: 'Siap diperiksa', final: 'Finalkan rapor', published: 'Terbitkan untuk orang tua' }
const reportPrintKinds = [['rapor', 'rapor'], ['cover', 'cover'], ['identitas', 'identitas'], ['lengkap', 'lengkap']]
const reportCheckGroups = [
  { label: 'Mata pelajaran dan nilai CP', matches: /^(Belum ada mapel kelas|Admin perlu mengunci ulang CP)|: nilai CP belum lengkap$/ },
  { label: 'Deskripsi capaian', matches: /: (tinjau kembali deskripsi|deskripsi capaian kosong)$/ },
  { label: 'Presensi', matches: /^(Lengkapi rekap presensi|Konflik presensi)/ },
  { label: 'Tanggal dan penandatangan', matches: /^Lengkapi tanggal dan nama penandatangan/ },
  { label: 'Keputusan kenaikan atau kelulusan', matches: /^Lengkapi keputusan/ },
  { label: 'Catatan wali kelas (opsional)', matches: /^Catatan wali/ },
  { label: 'Ekstrakurikuler (jika diikuti)', matches: /^Lengkapi nama dan keterangan ekstrakurikuler/ },
]

function ReportPrintChecklist({ issues, semester, busy, onIssue }: { issues: string[]; semester: string; busy: boolean; onIssue: (issue: string) => void }) {
  const groups = reportCheckGroups
    .map(({ label, matches }) => ({ label, issues: issues.filter(issue => matches.test(issue)) }))
    .filter(group => group.label !== 'Keputusan kenaikan atau kelulusan' || semester === 'Genap' || group.issues.length > 0)
  const otherIssues = issues.filter(issue => !reportCheckGroups.some(group => group.matches.test(issue)))
  if (otherIssues.length > 0) groups.push({ label: 'Isian lain', issues: otherIssues })
  return <section id="report-print-checklist" tabIndex={-1} aria-label="Ceklis kelengkapan rapor" className="space-y-2 rounded-lg border p-3 text-sm">
    <h4 className="font-semibold">Ceklis kelengkapan rapor</h4>
    <ul className="grid gap-2 sm:grid-cols-2">
      {groups.map(group => <li key={group.label}>
        <span className={group.issues.length ? 'font-medium text-amber-800' : 'text-green-800'}>
          <span aria-hidden="true">{group.issues.length ? '! ' : '✓ '}</span>{group.label} · {group.issues.length ? 'Perlu diperbaiki' : 'OK'}
        </span>
        {group.issues.length > 0 && <ul className="mt-1 space-y-1">
          {group.issues.map(issue => <li key={issue}><button type="button" className="min-h-8 text-left text-primary underline underline-offset-4 disabled:opacity-60" disabled={busy} onClick={() => onIssue(issue)}>{issue} →</button></li>)}
        </ul>}
      </li>)}
    </ul>
  </section>
}
const emptyDetails: Details = { note: '', promotion: '', nextClass: '', extras: [] }
const emptyGrid: Omit<ReportScoreGrid, 'gradeScale'> = { period: { id: '', revision: 0 }, cps: [], cpSource: 'pending', scores: [], narratives: [], students: [] }

function validScore(value: number | null) {
  return value === null || Number.isFinite(value) && value >= 0 && value <= 100
}

function validActivityNames(names: string[]) {
  const keys = names.map(name => name.trim().toLowerCase())
  return keys.every(Boolean) && new Set(keys).size === keys.length
}

export function RaporSumatifView({ token, readOnly, isAdmin, nilaiOnly = false }: { token: string; readOnly: boolean; isAdmin: boolean; nilaiOnly?: boolean }) {
  const navigate = useNavigate()
  const [classes, setClasses] = useState<ClassRow[]>([])
  const [classesLoading, setClassesLoading] = useState(true)
  const [classesError, setClassesError] = useState('')
  const [classesRetry, setClassesRetry] = useState(0)
  const [years, setYears] = useState<{ id: string; namaTahunAjaran: string; isAktif: boolean }[]>([])
  const [year, setYear] = useState('')
  const [kelasId, setKelasId] = useState('')
  const [semester, setSemester] = useState('Ganjil')
  const [period, setPeriod] = useState<Period>({ id: '', revision: 0 })
  const [config, setConfig] = useState<Config | null>(null)
  const [periodError, setPeriodError] = useState('')
  const [periodRetry, setPeriodRetry] = useState(0)
  const [students, setStudents] = useState<Student[]>([])
  const [records, setRecords] = useState<RecordRow[]>([])
  const [mapelId, setMapelId] = useState('')
  const [studentId, setStudentId] = useState('')
  const [identityId, setIdentityId] = useState('')
  const [grid, setGrid] = useState<ReportScoreGrid | null>(null)
  const gridRef = useRef<ReportScoreGrid | null>(null)
  const [gridDraft, setGridDraft] = useState<ReportGridDraft>(new Map())
  const draftRef = useRef<ReportGridDraft>(gridDraft)
  const gridNeedsVerification = useRef(false)
  const [gridConflicts, setGridConflicts] = useState<ReportGridConflict[]>([])
  const [doc, setDoc] = useState<ReportDocument | null>(null)
  const [record, setRecord] = useState<RecordRow | null>(null)
  const [details, setDetails] = useState<Details>(emptyDetails)
  const [promotionRules, setPromotionRules] = useState<PromotionRules | null>(null)
  const [promotionEdited, setPromotionEdited] = useState(false)
  const [tab, setTab] = useState(nilaiOnly ? 'nilai' : 'rapor')
  const inHomeroom = useRef(false)
  const activeTabRef = useRef(tab)
  activeTabRef.current = tab
  const [busy, setBusy] = useState(false)
  const [dirty, setDirty] = useState(false)
  const [aiDirty, setAIDirty] = useState(false)
  const [saved, setSaved] = useState<'manual' | 'automatic' | false>(false)
  const [saving, setSaving] = useState<'manual' | 'automatic' | null>(null)
  const [editVersion, setEditVersion] = useState(0)
  const formEdit = useRef(0)
  const aiEdit = useRef(0)
  const saveInFlight = useRef<Promise<void> | null>(null)
  const [saveError, setSaveError] = useState('')
  const [semesterArchived, setSemesterArchived] = useState(false)
  const [periodConfigLocked, setPeriodConfigLocked] = useState(false)
  const [excel, setExcel] = useState<ReportExcelState>()
  const [docLoading, setDocLoading] = useState(false)
  const [docError, setDocError] = useState('')
  const [printReadiness, setPrintReadiness] = useState<{ key: string; students?: ReportPrintCheck[]; error?: string }>()
  const [printCheckRetry, setPrintCheckRetry] = useState(0)
  const [gridLoading, setGridLoading] = useState(false)
  const [gridError, setGridError] = useState('')
  const [focusTarget, setFocusTarget] = useState('')
  const [canManage, setCanManage] = useState(false)
  const [canInput, setCanInput] = useState<string[]>([])
  const [canViewGrid, setCanViewGrid] = useState<string[]>([])
  const [cpAssignments, setCPAssignments] = useState<ReportCPAssignments | null>(null)
  const [cpAssignmentError, setCPAssignmentError] = useState(false)
  const [cpEntry, setCPEntry] = useState<ReportGradeCPEntry>()
  const [previewURL, setPreviewURL] = useState('')
  const [previewName, setPreviewName] = useState('')
  const previewRef = useRef('')
  const [ai, setAI] = useState({ provider: '', model: '', endpoint: '', geminiConfigured: false, openaiConfigured: false, compatibleConfigured: false })
  const [aiKey, setAIKey] = useState('')
  const [aiConnectionStatus, setAIConnectionStatus] = useState<{ kind: 'checking' | 'success' | 'error'; message: string } | null>(null)
  const [aiSettingsStatus, setAISettingsStatus] = useState<'loading' | 'ready' | 'error'>('loading')
  const [aiSettingsRetry, setAISettingsRetry] = useState(0)
  const previousReportTab = useRef(nilaiOnly ? 'nilai' : 'rapor')
  const [editingNarrative, setEditingNarrative] = useState<NarrativeTarget | null>(null)
  const [pendingNarrative, setPendingNarrative] = useState<(NarrativeTarget & { mapelId: string; action: NarrativeAction }) | null>(null)
  const [suggestion, setSuggestion] = useState<ReportSuggestion | null>(null)
  const [suggestionQueue, setSuggestionQueue] = useState<ReportSuggestion[]>([])
  const [aiProgress, setAIProgress] = useState<{ done: number; total: number } | null>(null)
  const [narrativeRequest, setNarrativeRequest] = useState<NarrativeRequest | null>(null)
  const aiController = useRef<AbortController | null>(null)
  const narrativeController = useRef<AbortController | null>(null)
  const [importData, setImportData] = useState<ImportPreview | null>(null)
  const [importStudents, setImportStudents] = useState<Record<number, string>>({})
  const [importSubjects, setImportSubjects] = useState<Record<string, string>>({})
  const [ledger, setLedger] = useState<{ student: Student; subjects: DocumentSubject[]; total: number | null; rank: number | null }[]>([])
  const generation = useRef(0)
  const tokenRef = useRef(token)
  tokenRef.current = token
  const attendanceActions = useRef<ReportAttendanceActions | null>(null)
  const gradeCPActions = useRef<ReportGradeCPActions | null>(null)
  const gradeScalesActions = useRef<ReportGradeScalesActions | null>(null)
  const documentRequest = useRef(0)
  const documentController = useRef<AbortController | null>(null)
  const qs = new URLSearchParams({ kelasId, semester, tahunAjaranId: year }).toString()
  const printCheckKey = `${qs}&revision=${period.revision}&retry=${printCheckRetry}`
  const wali = !!config && canManage && !isAdmin && !readOnly && !nilaiOnly
  const extraTab = wali && tab === 'pelengkap'
  const documentOpen = tab === 'rapor' || extraTab
  const checkClassPrint = (tab === 'rapor' || tab === 'ringkasan') && !!config && (canManage || readOnly) && students.length > 0
  const classPrintCheck = printReadiness?.key === printCheckKey ? printReadiness : undefined
  const classPrintIssues = classPrintCheck?.students?.filter(student => student.issues?.length)
  const classPrintTotal = classPrintCheck?.students?.length ?? 0
  const classPrintComplete = classPrintTotal - (classPrintIssues?.length ?? 0)
  const canPrintClass = !!classPrintCheck?.students?.length && classPrintIssues?.length === 0
  const scopeRef = useRef(qs)
  scopeRef.current = qs
  const { cps, cpSource, cpTeacher, cpPokjarId, cpPokjarGrade, cpRombelId, cpProtected } = grid || emptyGrid
  const scoreStudents = grid?.students ?? students
  const { scores, narratives } = useMemo(() => displayGrid(grid || emptyGrid, gridDraft), [grid, gridDraft])
  const locked = (id: string) => tab === 'nilai' && grid?.lockedStudentIds
    ? grid.lockedStudentIds.includes(id)
    : records.some(r => r.studentId === id && ['final', 'published'].includes(r.status))
  const canWrite = !readOnly && canInput.includes(mapelId)
  const canReview = canManage || readOnly
  const availableClasses = classes.filter(k => k.tahunAjaranId === year)
  const selectedClass = availableClasses.find(k => k.id === kelasId)
  const writableSubjects = config?.subjects.filter(m => canInput.includes(m.mapelId)) || []
  const viewableSubjects = config?.subjects.filter(m => canViewGrid.includes(m.mapelId) && !canInput.includes(m.mapelId)) || []
  const activeReportYear = !year || years.some(y => y.id === year && y.isAktif)
  const isArchived = semesterArchived || !activeReportYear
  const canOpenRevision = canManage && !readOnly && !isArchived
  const canEditGradeScales = isAdmin && !readOnly && !!year
  const gradeScalesOpen = tab === 'rentang' && canEditGradeScales
  const canEditAISettings = isAdmin && !readOnly
  const aiSettingsOpen = canEditAISettings && tab === 'ai'
  const canUseAI = !!ai.model && (ai.provider === 'gemini' && ai.geminiConfigured || ai.provider === 'openai' && ai.openaiConfigured || ai.provider === 'compatible' && ai.compatibleConfigured)
  const settingsLocked = periodConfigLocked || records.some(r => ['final', 'published'].includes(r.status))
  const hasChanges = dirty || aiDirty
  const inputsBusy = busy && saving !== 'automatic'
  const settingsDisabled = readOnly || !canManage || inputsBusy || isArchived
  const leave = useUnsavedChanges({ dirty: hasChanges, busy, save: saveCurrent, discard: discardCurrent })
  const gradeCPOpen = tab === 'cp'
  const hasGradeCPTab = !readOnly && (gradeCPOpen || isAdmin || cpAssignmentError || !!cpAssignments?.isAdmin || !!cpAssignments?.grades.length || !!cpAssignments?.pokjars?.length || !!cpAssignments?.rombels?.length)
  const cpPokjar = cpAssignments?.pokjars?.find(row => row.id === cpPokjarId)
  const cpRombel = cpAssignments?.rombels?.find(row => row.id === cpRombelId)
  const eligibleCPAssignments = !readOnly && !isArchived && cpAssignments?.year.id === year && !cpAssignments.isAdmin
  const cpGrade = cpPokjarId ? cpPokjar?.grades.find(row => row.jenjang === cpPokjarGrade)
    : cpAssignments?.grades.find(row => row.jenjang === selectedClass?.jenjang)
  const scopedCPOwners = cpRombelId ? cpRombel?.owners : cpGrade?.pokjarOwners
  const assignedCPSubjects = eligibleCPAssignments
    ? (cpPokjarId || cpRombelId ? scopedCPOwners?.filter(row => row.semester === semester).map(row => row.mapelId) : cpGrade?.subjects.map(subject => subject.id))
    : undefined
  const canDraftGradeCP = !!assignedCPSubjects?.includes(mapelId)
  const hasOtherCPSubjects = !!assignedCPSubjects?.some(id => id !== mapelId)
  const currentStep = !config ? 'report-scope' : tab === 'nilai' ? cps.length ? 'report-scores' : 'report-cp' : ['ready', 'final', 'published'].includes(record?.status || '') ? 'report-status' : 'report-student'
  const scoresByStudent = useMemo(() => {
    const result = new Map<string, Map<string, number | null>>()
    for (const row of scores) {
      const values = result.get(row.studentId) || new Map<string, number | null>()
      values.set(row.cpId, row.value)
      result.set(row.studentId, values)
    }
    return result
  }, [scores])
  const completedScores = cps.length ? scoreStudents.filter(student => cps.every(cp => scoreValue(student.id, cp.id) !== null)).length : 0
  const pendingReviews = narratives.filter(n => narrativeNeedsReview(n)).length
  const scoresOpen = tab === 'nilai'
  const formValidation = !dirty ? '' : scoresOpen && scores.some(score => !validScore(score.value))
    ? 'Nilai harus berupa angka 0–100.'
    : documentOpen && !validActivityNames(details.extras.map(extra => extra.name))
      ? 'Isi nama ekstrakurikuler. Setiap nama harus berbeda.'
      : tab === 'pengaturan' && !settingsLocked && config && (!config.subjects.every(subject => subject.name.trim()) || !validActivityNames(config.extraActivities || []))
        ? 'Lengkapi nama mapel dan kegiatan. Nama kegiatan harus berbeda.' : ''
  const canSaveForm = dirty && !formValidation && (
    scoresOpen && canWrite && !gridLoading && !gridError && !gridConflicts.length && cps.length > 0 ||
    documentOpen && canManage && !!doc && !locked(studentId) ||
    tab === 'pengaturan' && canManage && !!config && !settingsLocked
  )
  const aiValidation = aiDirty && (ai.model.length > 100 || /[\s?#\\]/.test(ai.model) || ai.provider !== 'compatible' && ai.model.includes('/'))
    ? 'ID model AI tidak valid.' : ''
  useReportAutosave(!readOnly && !isArchived && !busy && !saveError && canSaveForm, editVersion,
    () => saveCurrent(true, 'form'))
  const saveStatus = saving ? 'Menyimpan perubahan…' : busy ? 'Sedang memproses…'
    : hasChanges ? saveError ? 'Belum disimpan' : formValidation || aiValidation || (tab === 'rentang' ? 'Ada aturan yang belum tersimpan.' : tab === 'presensi' ? 'Ada rekap yang belum tersimpan.' : 'Menunggu simpan otomatis…')
    : saved === 'automatic' ? 'Tersimpan otomatis' : saved ? 'Tersimpan' : 'Belum ada perubahan'

  useEffect(() => {
    const controller = new AbortController()
    setClassesLoading(true); setClassesError('')
    void request('/rapor-sumatif/classes', tokenRef.current, 'GET', undefined, controller.signal)
      .then((rows: ClassRow[]) => {
        if (controller.signal.aborted) return
        const schoolYears = [...new Map(rows.map(c => [c.tahunAjaranId, c.tahunAjaran])).values()]
        setClasses(rows); setYears(schoolYears); setYear(schoolYears.find(r => r.isAktif)?.id || schoolYears[0]?.id || '')
      })
      .catch(e => { if (!controller.signal.aborted) setClassesError(e.message) })
      .finally(() => { if (!controller.signal.aborted) setClassesLoading(false) })
    return () => controller.abort()
  }, [classesRetry])
  useEffect(() => {
    const controller = new AbortController()
    if (!readOnly) {
      void request('/rapor-sumatif/cp-assignments', tokenRef.current, 'GET', undefined, controller.signal)
        .then(data => { if (!controller.signal.aborted) { setCPAssignments(data); setCPAssignmentError(false) } })
        .catch(() => { if (!controller.signal.aborted) setCPAssignmentError(true) })
    }
    return () => controller.abort()
  }, [readOnly, gradeCPOpen])
  useEffect(() => {
    const controller = new AbortController()
    void request('/rapor-sumatif/ai/settings', tokenRef.current, 'GET', undefined, controller.signal)
      .then(data => { if (!controller.signal.aborted) { setAI(data); setAISettingsStatus('ready') } })
      .catch(() => { if (!controller.signal.aborted) setAISettingsStatus('error') })
    return () => controller.abort()
  }, [aiSettingsRetry])
  useEffect(() => () => { if (previewRef.current) URL.revokeObjectURL(previewRef.current); aiController.current?.abort(); documentController.current?.abort() }, [])
  useEffect(() => {
    if (!focusTarget) return
    const scoreRow = focusTarget.startsWith('report-score-row-')
    if (scoreRow && gridLoading) return
    const target = document.getElementById(focusTarget) ?? (scoreRow && (grid || gridError) ? document.getElementById('report-cp') : null)
    if (target) { target.scrollIntoView({ behavior: 'smooth', block: 'center' }); target.focus(); setFocusTarget('') }
  }, [tab, focusTarget, config, cps, doc, grid, gridError, gridLoading])

  function applyPeriod(data: PeriodState) {
    setPeriod(data.period); setConfig(data.config); setStudents(data.students); setRecords(data.records)
    setExcel(data.excel)
    setPromotionRules(data.promotionRules)
    setSemesterArchived(!!data.semesterArchived); setPeriodConfigLocked(!!data.configLocked)
    setCanManage(data.canManage); setCanInput(data.canInput)
    setCanViewGrid(data.canViewGrid ?? (data.canManage || readOnly ? data.config.subjects.map(m => m.mapelId) : data.canInput))
    if (!data.canManage && !readOnly) setTab(current => current === 'cp' ? current : 'nilai')
  }
  async function refreshPeriod(afterEdit?: number) {
    const data = await request('/rapor-sumatif/period?' + qs, token)
    if (scopeRef.current === qs && (afterEdit === undefined || formEdit.current === afterEdit)) applyPeriod(data)
    return data
  }
  useEffect(() => {
    const current = ++generation.current
    setFocusTarget(''); setConfig(null); setDoc(null); resetGrid(); setMapelId(''); setStudentId(''); setDirty(false); setImportData(null); setLedger([])
    setPromotionRules(null); setPromotionEdited(false)
    setSemesterArchived(false); setPeriodConfigLocked(false); setSaved(false); setSaveError(''); setPeriodError('')
    if (!kelasId) { inHomeroom.current = false; return }
    void request('/rapor-sumatif/period?' + qs, tokenRef.current).then(data => {
      if (current !== generation.current) return
      applyPeriod(data)
      // Start on the overview, then keep the current task when switching classes.
      const homeroom = data.canManage && !isAdmin && !readOnly && !nilaiOnly
      if (homeroom && !inHomeroom.current) setTab(current => current === 'cp' ? current : 'ringkasan')
      inHomeroom.current = homeroom
    }).catch(e => { if (current === generation.current) setPeriodError(e.message) })
  }, [kelasId, semester, year, periodRetry]) // eslint-disable-line react-hooks/exhaustive-deps -- token refresh must not erase unsaved inputs

  function applyGrid(data: ReportScoreGrid) {
    gridRef.current = data
    setGrid(data); setPeriod(data.period)
  }
  function updateGridDraft(next: ReportGridDraft) {
    draftRef.current = next
    setGridDraft(next)
  }
  function resetGrid() {
    gridNeedsVerification.current = false
    gridRef.current = null
    setGrid(null); updateGridDraft(new Map()); setGridConflicts([]); setEditingNarrative(null)
  }
  async function loadGrid(discard = false) {
    if (!mapelId) return
    setGridLoading(true); setGridError('')
    try {
      const data = await request('/rapor-sumatif/grid?' + qs + '&mapelId=' + mapelId, token)
      if (scopeRef.current !== qs) return
      applyGrid(data)
      gridNeedsVerification.current = false
      if (discard) {
        updateGridDraft(new Map()); setGridConflicts([]); setDirty(false)
      } else {
        setGridConflicts(prepareGridSave(data, draftRef.current).conflicts)
      }
    } catch (e) { setGridError(e instanceof Error ? e.message : 'Nilai gagal dimuat'); throw e }
    finally { if (scopeRef.current === qs) setGridLoading(false) }
  }
  useEffect(() => {
    setNarrativeRequest(null)
    if (!scoresOpen) return
    let cancelled = false
    const controller = new AbortController()
    resetGrid(); setSuggestion(null)
    setGridError(''); setGridLoading(!!mapelId)
    if (!mapelId) return
    void request('/rapor-sumatif/grid?' + qs + '&mapelId=' + mapelId, tokenRef.current, 'GET', undefined, controller.signal).then(data => {
      if (cancelled) return
      applyGrid(data)
    }).catch(e => { if (!cancelled) setGridError(e.message) }).finally(() => { if (!cancelled) setGridLoading(false) })
    return () => { cancelled = true; controller.abort(); narrativeController.current?.abort() }
  }, [mapelId, qs, scoresOpen])

  useEffect(() => {
    if (!pendingNarrative || pendingNarrative.mapelId !== mapelId || !scoresOpen) return
    if (!grid && !gridError || gridLoading) return
    setPendingNarrative(null)
    if (grid && canWrite && !isArchived && !locked(pendingNarrative.studentId)) {
      actOnNarrative(pendingNarrative.studentId, pendingNarrative.field, pendingNarrative.action)
    }
  }, [pendingNarrative, mapelId, scoresOpen, grid, gridLoading, gridError, canWrite, isArchived]) // eslint-disable-line react-hooks/exhaustive-deps -- run once for the requested, loaded grid

  async function loadDocument(afterEdit?: number) {
    if (!studentId || !canManage && !readOnly) return
    const current = ++documentRequest.current
    documentController.current?.abort()
    const controller = new AbortController(); documentController.current = controller
    if (afterEdit === undefined) { setDoc(null); setDocError(''); setDocLoading(true) }
    try {
      const data = await request('/rapor-sumatif/document/' + studentId + '?' + qs, tokenRef.current, 'GET', undefined, controller.signal)
      if (current !== documentRequest.current || scopeRef.current !== qs || afterEdit !== undefined && formEdit.current !== afterEdit) return
      setDoc(data.document); setRecord(data.record); setPeriod(data.period); setDetails({ ...emptyDetails, ...data.document.details, extras: data.document.details.extras || [] })
      setPromotionEdited(false)
    } catch (e) {
      if (afterEdit === undefined && current === documentRequest.current && !controller.signal.aborted) setDocError(e instanceof Error ? e.message : 'Pemeriksaan gagal dimuat')
      throw e
    } finally { if (current === documentRequest.current) setDocLoading(false) }
  }
  useEffect(() => {
    setDoc(null); setRecord(null); setDocError(''); setDocLoading(false)
    if (documentOpen) void loadDocument().catch(() => undefined)
    return cancelDocumentRequest
  }, [studentId, qs, canManage, readOnly, tab]) // eslint-disable-line react-hooks/exhaustive-deps -- refresh on entry, not access-token rotation

  useEffect(() => {
    if (!checkClassPrint) return
    const controller = new AbortController()
    setPrintReadiness(undefined)
    void request('/rapor-sumatif/print-readiness?' + qs, tokenRef.current, 'GET', undefined, controller.signal)
      .then((students: ReportPrintCheck[]) => {
        if (!controller.signal.aborted) setPrintReadiness({ key: printCheckKey, students })
      })
      .catch(error => {
        if (!controller.signal.aborted) setPrintReadiness({ key: printCheckKey, error: error.message || 'Ceklis rombel gagal dimuat.' })
      })
    return () => controller.abort()
  }, [checkClassPrint, printCheckKey, qs])

  useEffect(() => {
    if (!checkClassPrint) return
    const recheck = () => setPrintCheckRetry(retry => retry + 1)
    window.addEventListener('focus', recheck)
    return () => window.removeEventListener('focus', recheck)
  }, [checkClassPrint])

  async function run(action: () => Promise<void>) {
    setBusy(true)
    setSaveError('')
    try {
      await action()
      return true
    } catch (e) {
      const message = e instanceof Error ? e.message : 'Permintaan gagal'
      setSaveError(message); toast.error(message)
      return false
    } finally { setBusy(false) }
  }
  function changeFilter(action: () => void) {
    leave(() => { setDirty(false); setSaved(false); setPendingNarrative(null); action() })
  }
  function cancelDocumentRequest() { ++documentRequest.current; documentController.current?.abort() }
  function invalidateReport() {
    ++documentRequest.current; documentController.current?.abort(); setDoc(null); setLedger([])
    if (previewRef.current) URL.revokeObjectURL(previewRef.current)
    previewRef.current = ''; setPreviewURL('')
  }
  function openCP(entry?: ReportGradeCPEntry) {
    leave(() => { setCPEntry(entry); setTab('cp'); setFocusTarget('report-grade-cp') })
  }
  function closeCP() {
    leave(() => {
      invalidateReport()
      setSaved(false)
      setTab('nilai')
      setFocusTarget(config ? 'report-cp' : 'report-scope')
      if (config) void refreshPeriod().catch(() => undefined)
    })
  }
  function goTo(nextTab: string, target: string) {
    const show = () => {
      if (nextTab) setTab(nextTab)
      if (target === 'report-scores' && !cps.length) setFocusTarget('report-cp')
      else if (target === 'report-status' && (!studentId || readOnly || isArchived)) setFocusTarget('report-student')
      else setFocusTarget(target)
    }
    if (!nextTab || nextTab === tab) show()
    else leave(show)
  }
  function reviewStudent(id: string) {
    changeFilter(() => { setStudentId(id); setTab('rapor'); setFocusTarget('report-print-checklist') })
  }
  function openIssue(issue: string, id = studentId) {
    const fromSummary = tab === 'ringkasan'
    if (fromSummary) setStudentId(id)
    const dataTab = wali ? 'pelengkap' : 'rapor'
    if (wali && !isArchived && issue.startsWith('Lengkapi rekap presensi dari template')) {
      goTo('nilai', 'report-class-excel')
      return
    }
    if (issue.startsWith('Admin perlu mengunci ulang CP')) {
      goTo('nilai', 'report-excel')
      return
    }
    if (issue === 'Belum ada mapel kelas') {
      if (isAdmin) leave(() => navigate('/kelas-mapel'))
      else toast.info('Minta admin menetapkan mata pelajaran untuk kelas ini melalui menu Mapel Kelas.')
      return
    }
    if (issue.startsWith('Konflik presensi')) { leave(() => navigate('/presensi')); return }
    if (issue.startsWith('Lengkapi tanggal dan nama penandatangan')) { goTo('pengaturan', !config?.date ? 'report-config-date' : !config.teacher ? 'report-config-teacher' : semester === 'Genap' && !config.principal ? 'report-config-principal' : 'report-config'); return }
    if (issue.startsWith('Lengkapi rekap presensi')) { goTo('presensi', 'report-attendance'); return }
    if (issue.startsWith('Lengkapi keputusan')) { goTo(dataTab, 'report-promotion'); return }
    if (issue.startsWith('Catatan wali')) { goTo(dataTab, 'report-note'); return }
    if (issue.startsWith('Lengkapi nama dan keterangan ekstrakurikuler')) { goTo(dataTab, 'report-extras'); return }
    const subjectName = issue.slice(0, issue.lastIndexOf(': '))
    const subject = (fromSummary ? config?.subjects : doc?.subjects)?.find(m => m.name === subjectName)
    if (subject) {
      if (!canViewGrid.includes(subject.mapelId)) {
        if (isAdmin) leave(() => navigate('/kelas-mapel'))
        else toast.info('Mapel ini belum terdaftar untuk rombel tersebut. Minta admin memeriksa Mapel per Kelas.')
        return
      }
      leave(() => {
        if (wali) { resetGrid(); setGridLoading(true) }
        setMapelId(subject.mapelId); setTab('nilai'); setFocusTarget(wali ? scoreRowId(id) : 'report-cp')
      })
    } else if (fromSummary) reviewStudent(id)
  }
  async function saveDetails(version: number) {
    const next: Period = await request('/rapor-sumatif/document/' + studentId + '?' + qs, token, 'PUT', { revision: period.revision, updatePromotion: promotionEdited, details: { note: details.note, promotion: details.promotion, nextClass: details.nextClass, extras: details.extras } })
    setPeriod(next); setLedger([])
    setRecords(rows => rows.map(row => row.studentId === studentId ? { ...row, status: 'draft' } : row))
    setRecord(row => row ? { ...row, status: 'draft' } : row)
    if (formEdit.current !== version) return
    setDirty(false); setPromotionEdited(false)
    await loadDocument(version).catch(() => undefined)
  }
  async function saveConfig(version: number) {
    const next: Period = await request('/rapor-sumatif/config?' + qs, token, 'PUT', { revision: period.revision, config })
    setPeriod(next); invalidateReport()
    if (formEdit.current !== version) return
    setDirty(false)
    await refreshPeriod(version).catch(() => undefined)
  }
  async function saveAI(version: number) {
    const updated: typeof ai = await request('/rapor-sumatif/ai/settings', token, 'PUT', { provider: ai.provider, model: ai.model, endpoint: ai.endpoint, apiKey: aiKey })
    if (aiEdit.current === version) { setAI(updated); setAIKey(''); setAIDirty(false) }
  }
  function saveCurrent(automatic = false, section: 'form' | 'ai' | 'all' = 'all') {
    if (!saveInFlight.current) {
      saveInFlight.current = persistCurrent(automatic, section).finally(() => { saveInFlight.current = null })
    }
    return saveInFlight.current
  }
  async function persistCurrent(automatic: boolean, section: 'form' | 'ai' | 'all') {
    const version = formEdit.current
    const aiVersion = aiEdit.current
    const saveKind = automatic ? 'automatic' : 'manual'
    setSaving(saveKind)
    setBusy(true); setSaveError('')
    try {
      if (section !== 'ai' && (dirty || gradeScalesOpen && section === 'form')) {
        if (formValidation) throw new Error(formValidation)
        if (tab === 'nilai') {
          try { await saveGrid(version) }
          catch (error) {
            if (error instanceof NetworkError) throw new Error('Penyimpanan nilai belum terkonfirmasi. Isian masih ada di halaman ini. Jangan tutup atau segarkan halaman. Periksa koneksi lalu coba simpan lagi.')
            throw error
          }
          if (!automatic) toast.success('Nilai dan deskripsi tersimpan.')
        }
        else if (documentOpen) { await saveDetails(version); if (!automatic) toast.success('Catatan tersimpan') }
        else if (tab === 'pengaturan') { await saveConfig(version); if (!automatic) toast.success('Pengaturan rapor tersimpan') }
        else if (gradeScalesOpen && gradeScalesActions.current) {
          const updated = await gradeScalesActions.current.save()
          invalidateReport()
          if (kelasId) await refreshPeriod().catch(() => undefined)
          toast.success(`Rentang nilai tersimpan untuk ${updated} rombel`)
        }
        else if (tab === 'presensi' && attendanceActions.current) await attendanceActions.current.save()
        else if (gradeCPOpen && gradeCPActions.current) await gradeCPActions.current.save()
        else throw new Error('Isian belum siap disimpan')
      }
      if (section !== 'form' && aiDirty) {
        if (aiValidation) throw new Error(aiValidation)
        await saveAI(aiVersion)
        if (!automatic) toast.success('Pengaturan AI tersimpan')
      }
      setSaved(saveKind)
    } catch (e) { setSaveError(e instanceof Error ? e.message : 'Penyimpanan gagal. Isian tetap ada.'); throw e }
    finally { setBusy(false); setSaving(null) }
  }
  async function discardCurrent() {
    if (dirty) {
      if (tab === 'nilai') await loadGrid(true)
      else if (documentOpen) await loadDocument()
      else if (tab === 'pengaturan') await refreshPeriod()
      else if (tab === 'rentang') gradeScalesActions.current?.discard()
      else if (tab === 'presensi') await attendanceActions.current?.discard()
      else if (gradeCPOpen) await gradeCPActions.current?.discard()
    }
    if (aiDirty) { setAI(await request('/rapor-sumatif/ai/settings', token)); setAIKey(''); setAIDirty(false) }
    setDirty(false); setSaveError('')
  }
  function markEdited() {
    const version = ++formEdit.current
    setEditVersion(value => value + 1); setDirty(true); setSaveError('')
    return version
  }
  function markAIEdited() {
    ++aiEdit.current
    setAIConnectionStatus(null)
    setEditVersion(value => value + 1); setAIDirty(true); setSaveError('')
  }
  async function checkAIConnection() {
    setAIConnectionStatus({ kind: 'checking', message: 'Menguji koneksi AI…' })
    try {
      const result = await request('/rapor-sumatif/ai/test', token, 'POST', {
        provider: ai.provider, model: ai.model, endpoint: ai.endpoint, apiKey: aiKey,
      })
      setAIConnectionStatus({ kind: 'success', message: result.message || 'Koneksi AI berhasil.' })
    } catch (e) {
      setAIConnectionStatus({ kind: 'error', message: e instanceof Error ? e.message : 'Koneksi AI gagal.' })
    }
  }
  function updateScores(values: ReportGridScore[]) {
    if (!grid) return
    updateGridDraft(recordScoreEdits(grid, draftRef.current, values, markEdited()))
  }
  function scoreValue(id: string, cpId: string) { return scoresByStudent.get(id)?.get(cpId) ?? null }
  function updateScore(id: string, cpId: string, raw: string) {
    const value = raw.trim() === '' ? null : Number(raw)
    updateScores([{ studentId: id, cpId, value }])
  }
  function changeNarrative(id: string, changes: Partial<Omit<ReportGridNarrative, 'studentId'>> = {}) {
    const student = grid?.students.find(row => row.id === id)
    if (!grid || !student) return
    const pending = draftRef.current.get(id)
    const existing = pending?.kind === 'narrative' ? pending.value : grid.narratives.find(row => row.studentId === id)
    const next: ReportGridNarrative = { ...(existing ?? { studentId: id, strength: '', growth: '', strengthSource: 'default', growthSource: 'default' }), ...changes }
    const fields = (['strength', 'growth'] as const).filter(field => !!changes[narrativeSourceKey(field)])
    updateGridDraft(recordNarrativeEdit(grid, draftRef.current, student.nama, next, fields, markEdited()))
  }
  function editNarrative(id: string, field: 'strength' | 'growth', value: string) {
    changeNarrative(id, { [field]: value, [narrativeSourceKey(field)]: 'manual' })
  }
  function narrativeNeedsReview(n: ReportGridNarrative) {
    return n.reviewedRevision === -1 && !gridDraft.has(n.studentId) && (n.strengthSource !== 'default' || n.growthSource !== 'default' && !!n.growth)
  }
  function actOnNarrative(id: string, field: ReportNarrativeField, action: NarrativeAction) {
    setEditingNarrative(action === 'manual' ? { studentId: id, field } : null)
    setFocusTarget(narrativeInputId(id, field))
    if (action !== 'ai') setNarrativeRequest(current => current?.studentId === id && current.field === field ? null : current)
    if (action === 'default') changeNarrative(id, { [narrativeSourceKey(field)]: 'default' })
    if (action === 'ai' && !narrativeController.current) void run(() => suggest(id, field))
  }
  function actFromReport(id: string, subject: string, field: ReportNarrativeField, action: NarrativeAction) {
    leave(() => {
      resetGrid()
      setMapelId(subject)
      setTab('nilai')
      setPendingNarrative({ studentId: id, mapelId: subject, field, action })
    })
  }
  function automaticNarrative(id: string) {
    return grid ? automaticReportNarrative(cps, scores.filter(score => score.studentId === id), grid.gradeScale) : { strength: '', growth: '' }
  }
  async function suggestClass() {
    if (dirty) throw new Error('Simpan perubahan sebelum meminta saran AI')
    const queue: ReportSuggestion[] = []
    const targets = students.filter(s => !locked(s.id) && cps.some(cp => scoreValue(s.id, cp.id) !== null))
    const controller = new AbortController(); aiController.current = controller; setAIProgress({ done: 0, total: targets.length })
    for (const student of targets) {
      if (controller.signal.aborted) break
      try { const result = await request('/rapor-sumatif/ai/suggest?' + qs + '&mapelId=' + mapelId, token, 'POST', { studentId: student.id }, controller.signal); queue.push({ studentId: student.id, strength: result.strength, growth: result.growth || undefined }); setAIProgress({ done: queue.length, total: targets.length }) }
      catch (e) { toast.error(e instanceof Error ? e.message : 'Layanan AI gagal'); break }
    }
    aiController.current = null; setAIProgress(null)
    if (queue.length) { setSuggestion(queue[0]); setSuggestionQueue(queue.slice(1)) }
  }
  async function saveGrid(version: number) {
    let current = gridRef.current
    if (!current) throw new Error('Daftar CP belum tersedia')
    if (gridConflicts.length) throw new Error('Selesaikan pilihan nilai sebelum menyimpan.')
    const path = '/rapor-sumatif/grid?' + qs + '&mapelId=' + mapelId
    const submitted = draftRef.current
    // A lost response may hide a committed write, even if the user has since
    // changed the cell back to its original value. Verify before treating it as unchanged.
    let retriedNetwork = false
    // A retry still uses the server's revision check. Only the fields edited
    // locally are sent and each is compared with its original value first.
    for (let attempt = 0; attempt < 3; attempt++) {
      if (gridNeedsVerification.current) {
        current = await request(path, tokenRef.current, 'GET') as ReportScoreGrid
        invalidateReport()
      }
      const { scores, narratives, conflicts } = prepareGridSave(current, submitted)
      if (conflicts.length) {
        applyGrid(current)
        setGridConflicts(prepareGridSave(current, draftRef.current).conflicts)
        setFocusTarget('report-grid-conflicts')
        throw new Error('Data terbaru sudah dimuat. Periksa isian yang perlu dipilih di bawah.')
      }
      try {
        if (scores.length || narratives.length) {
          const result: Pick<ReportScoreGrid, 'period' | 'cps'> = await request(path, tokenRef.current, 'PUT', {
            revision: current.period.revision, cps: current.cps, scores, narratives,
          })
          current = applySavedGrid(current, result, scores, narratives)
          invalidateReport()
        }
      } catch (error) {
        if (error instanceof NetworkError) {
          gridNeedsVerification.current = true
          if (retriedNetwork || attempt === 2) throw error
          retriedNetwork = true
          await new Promise(resolve => window.setTimeout(resolve, 700))
        } else {
          if ((error as ApiError).status !== 409 || attempt === 2) throw error
          gridNeedsVerification.current = true
        }
        continue
      }
      gridNeedsVerification.current = false
      setGridError('')
      const remaining = advanceGridDraft(draftRef.current, submitted)
      updateGridDraft(remaining)
      applyGrid(current)
      setDirty(remaining.size > 0)
      if (!remaining.size && (scores.length || narratives.length)) {
        const latest: ReportScoreGrid | null = await request(path, token).catch(() => null)
        if (latest && formEdit.current === version) applyGrid(latest)
      }
      return
    }
  }
  function resolveGridConflict(conflict: ReportGridConflict, useMine: boolean) {
    const next = new Map(draftRef.current)
    if (useMine && conflict.keep) next.set(conflict.key, conflict.keep)
    else next.delete(conflict.key)
    updateGridDraft(next)
    setGridConflicts(rows => rows.filter(row => row.key !== conflict.key))
    setSaveError('')
    setDirty(next.size > 0)
    setEditVersion(value => value + 1)
  }
  async function suggest(id: string, field: ReportNarrativeField) {
    const controller = new AbortController()
    narrativeController.current = controller
    const target = { studentId: id, field }
    setNarrativeRequest({ ...target, status: 'running' })
    try {
      if (dirty) throw new Error('Simpan perubahan sebelum meminta saran AI.')
      const result = await request('/rapor-sumatif/ai/suggest?' + qs + '&mapelId=' + mapelId, token, 'POST', { studentId: id }, controller.signal)
      if (controller.signal.aborted || scopeRef.current !== qs) return
      if (result.revision !== gridRef.current?.period.revision) throw new Error('Nilai sudah berubah. Muat ulang kisi sebelum meminta saran AI.')
      if (!result[field]?.trim()) throw new Error('Belum ada nilai CP yang sesuai untuk deskripsi ini.')
      setNarrativeRequest(null)
      setSuggestion({ ...target, strength: result.strength, growth: result.growth || undefined })
    } catch (e) {
      if (!controller.signal.aborted) {
        setNarrativeRequest({ ...target, status: 'error', message: e instanceof Error ? e.message : 'AI gagal membuat saran. Coba lagi.' })
      }
    } finally {
      if (narrativeController.current === controller) narrativeController.current = null
    }
  }
  async function showPDF(kind: string, all = false, version = 0, download = false) {
    if (hasChanges) throw new Error('Simpan perubahan sebelum membuka cetakan')
    if (!all && !studentId) throw new Error('Pilih siswa yang akan dicetak')
    const path = '/rapor-sumatif/print?' + qs + '&kind=' + kind + (!all ? '&studentId=' + encodeURIComponent(studentId) : '') + (version ? '&version=' + version : '')
    if (download) {
      try {
        await downloadFile(path, token, 'rapor-' + kind + '.pdf')
      } catch (error) {
        if ((error as ApiError).status === 409) await refreshPrintChecks(all)
        throw error
      }
      return
    }
    const r = await fetch(base + path, { credentials: 'include', headers: { Authorization: 'Bearer ' + token } })
    if (!r.ok) {
      const e = await r.json().catch(() => ({}))
      if (r.status === 409) await refreshPrintChecks(all)
      throw new Error(e.message || e.error || 'Gagal membuat PDF')
    }
    const filename = r.headers.get('content-disposition')?.match(/filename="?([\w-]+\.pdf)/)?.[1]
    setPreviewName(filename || 'rapor-' + kind + '.pdf')
    const url = URL.createObjectURL(await r.blob()); if (previewRef.current) URL.revokeObjectURL(previewRef.current); previewRef.current = url; setPreviewURL(url)
  }
  async function refreshPrintChecks(all: boolean) {
    setPrintCheckRetry(retry => retry + 1)
    setFocusTarget(all ? 'report-class-print' : 'report-print-checklist')
    if (!all) await loadDocument().catch(() => undefined)
  }
  async function exportLedger(format: string) {
    const r = await fetch(base + '/rapor-sumatif/leger?' + qs + '&format=' + format, { credentials: 'include', headers: { Authorization: 'Bearer ' + token } })
    if (!r.ok) throw new Error('Gagal mengunduh leger')
    const url = URL.createObjectURL(await r.blob()); const a = document.createElement('a'); a.href = url; a.download = 'leger.' + format; a.click(); setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
  async function upload(file?: File) {
    if (!file) return
    const form = new FormData(); form.append('file', file)
    const r = await fetch(base + '/rapor-sumatif/import/preview?' + qs, { method: 'POST', credentials: 'include', headers: { Authorization: 'Bearer ' + token }, body: form })
    const data = await r.json(); if (!r.ok) throw new Error(data.message || data.error || 'Impor gagal')
    setImportData(data); setImportStudents(Object.fromEntries(data.preview.students.map((s: ImportStudent) => [s.row, s.studentId]))); setImportSubjects(Object.fromEntries(data.preview.subjects.map((s: ImportSubject) => [s.sheet, s.mapelId])))
  }

  function setExcelLock(locked: boolean) {
    return run(async () => {
      try {
        const next: Period = await request('/rapor-sumatif/excel-lock?' + qs, token, 'PUT', { locked, revision: period.revision })
        setPeriod(next)
      } catch (error) {
        if ((error as ApiError).status === 409) await refreshPeriod().catch(() => undefined)
        throw error
      }
      invalidateReport()
      await refreshPeriod().catch(() => undefined)
      toast.success(locked ? 'CP semua mapel dikunci' : 'Kunci CP dibuka')
    })
  }

  function downloadExcelTemplate() {
    return run(async () => {
      try {
        await downloadFile('/rapor-sumatif/excel-template?' + qs + '&mapelId=' + encodeURIComponent(mapelId), token, 'template-nilai-rapor.xlsx')
      } catch (error) {
        await refreshPeriod().catch(() => undefined)
        throw error
      }
    })
  }

  function checkExcelStatus() {
    return run(async () => {
      await refreshPeriod()
      if (mapelId) await loadGrid()
    })
  }

  function uploadExcelTemplate(file: File) {
    return run(async () => {
      const body = new FormData()
      body.append('file', file)
      const path = '/rapor-sumatif/excel-upload?' + qs + '&mapelId=' + encodeURIComponent(mapelId)
      const response = await fetch(base + path, { method: 'POST', credentials: 'include', headers: { Authorization: 'Bearer ' + token }, body })
      const result = await response.json().catch(() => ({}))
      if (!response.ok) {
        if (response.status === 409) await refreshPeriod().catch(() => undefined)
        throw new Error(result.error || result.message || 'Template Excel gagal diunggah')
      }
      invalidateReport()
      await refreshPeriod().catch(() => undefined)
      await loadGrid().catch(() => undefined)
      toast.success(result.saved ? `${result.saved} nilai dari Excel tersimpan.` : 'Tidak ada perubahan nilai dari template.')
    })
  }

  async function afterClassExcelImport(result: ClassExcelResult) {
    invalidateReport()
    await refreshPeriod().catch(() => undefined)
    if (mapelId) await loadGrid().catch(() => undefined)
    const total = result.scores + result.attendance + result.extras
    toast.success(total
      ? `${result.scores} nilai CP, ${result.attendance} rekap presensi, dan ekstrakurikuler ${result.extras} peserta didik tersimpan.`
      : 'Tidak ada perubahan pada isian rapor.')
  }

  async function finalizeClass() {
    if (!window.confirm('Finalkan seluruh rapor rombel ini? Semua isian wajib harus lengkap. Rapor yang sudah final atau terbit tetap memakai versi tersimpan.')) return
    const result = await request('/rapor-sumatif/finalize-class?' + qs, token, 'POST', { revision: period.revision })
    await refreshPeriod()
    if (studentId) await loadDocument()
    toast.success(`${result.finalized} rapor berhasil difinalkan`)
  }
  async function updateReportStatus(status: string) {
    await request('/rapor-sumatif/document/' + studentId + '/status?' + qs, token, 'POST', { revision: period.revision, status })
    await refreshPeriod(); await loadDocument(); toast.success('Status rapor diperbarui')
  }

  function openRevision(id: string, source: 'nilai' | 'rapor') {
    if (!canOpenRevision || busy || hasChanges || !locked(id)) return
    if (canManage && !isAdmin) {
      const name = students.find(student => student.id === id)?.nama || 'siswa ini'
      const message = records.find(row => row.studentId === id)?.status === 'published'
        ? 'Orang tua tidak dapat membuka rapor ini sampai Anda memfinalkan dan menerbitkannya kembali.'
        : 'Rapor kembali menjadi draf dan perlu difinalkan lagi setelah diperbaiki.'
      if (!window.confirm(`Buka revisi rapor ${name}?\n\n${message}`)) return
    }
    void run(async () => {
      let next: Period
      try {
        next = await request('/rapor-sumatif/document/' + id + '/status?' + qs, token, 'POST', {
          revision: period.revision, status: 'draft', reason: 'Akses edit dibuka melalui tombol Revisi',
        })
      } catch (error) {
        if ((error as ApiError).status === 409 && scopeRef.current === qs) await refreshPeriod().catch(() => undefined)
        throw error
      }
      if (scopeRef.current !== qs) return
      setPeriod(next)
      setRecords(rows => rows.map(row => row.studentId === id ? { ...row, status: 'draft' } : row))
      setLedger([])
      toast.success('Akses edit sudah terbuka.')
      await Promise.allSettled([refreshPeriod(), source === 'nilai' ? loadGrid() : loadDocument()])
      if (scopeRef.current === qs) setFocusTarget(source === 'nilai' ? scoreRowId(id) : 'report-revision-notice')
    })
  }

  function editStudentScores(id: string) {
    leave(() => {
      const subject = canInput.includes(mapelId) ? mapelId : writableSubjects[0]?.mapelId || ''
      resetGrid()
      setGridLoading(!!subject)
      setMapelId(subject)
      setTab('nilai')
      setFocusTarget(subject ? scoreRowId(id) : 'report-cp')
    })
  }

  const reportStatus = record?.status || 'draft'
  const nextStatus = nextReportStatus[reportStatus]
  const finalStudent = studentId && locked(studentId)
  const classHasDrafts = students.some(student => !locked(student.id))
  const classLabel = (row: ClassRow) => {
    const label = `Kelas ${row.jenjang} ${row.namaRombel}`
    return row.pokjar?.namaPokjar && availableClasses.some(other => other.id !== row.id && other.jenjang === row.jenjang && other.namaRombel === row.namaRombel)
      ? `${label} · ${row.pokjar.namaPokjar}` : label
  }

  return <div className="space-y-4">
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div><h2 className="text-xl font-bold">{nilaiOnly ? 'Input Nilai Rapor' : 'Rapor Semester'}</h2><p className="text-sm text-muted-foreground">{nilaiOnly ? 'Isi nilai per Capaian Pembelajaran (CP) dan tinjau deskripsi yang masuk ke rapor semester.' : 'Periksa kelengkapan, finalkan, lalu terbitkan rapor untuk orang tua.'}</p></div>
      <div className="flex flex-wrap gap-2">
        {isAdmin && !readOnly && !nilaiOnly && <ReportSubjectOrderSettings token={token} disabled={busy} />}
        {isAdmin && !readOnly && !nilaiOnly && <ReportDateSettings token={token} disabled={busy} />}
        {isAdmin && !readOnly && !nilaiOnly && !gradeCPOpen && !aiSettingsOpen && <ReportDateSettings
          key={year + semester} token={token} disabled={busy || !year || isArchived || dirty || !!saving}
          period={{ year, name: years.find(y => y.id === year)?.namaTahunAjaran || '', semester, onSaved: date => {
            setConfig(current => current && { ...current, date, globalDate: true })
            if (tab === 'rapor' && studentId) void loadDocument().catch(() => undefined)
          } }}
        />}
        {canEditAISettings && <Button variant="outline" disabled={busy} onClick={() => leave(() => {
          if (aiSettingsOpen) setTab(previousReportTab.current)
          else { previousReportTab.current = tab; setTab('ai'); setSaved(false); setSaveError('') }
        })}>{aiSettingsOpen ? 'Kembali ke rapor' : 'Bantuan AI'}</Button>}
        {!aiSettingsOpen && hasGradeCPTab && <Button variant="outline" disabled={busy} onClick={gradeCPOpen ? closeCP : () => openCP()}>
          {gradeCPOpen ? 'Kembali ke nilai per rombel' : isAdmin || cpAssignments?.isAdmin ? 'Penugasan CP' : activeReportYear ? 'Kelola CP' : 'Kelola CP tahun aktif'}
        </Button>}
      </div>
    </div>
    {!nilaiOnly && !wali && <p className="rounded-lg bg-muted/50 p-3 text-sm text-muted-foreground">Peserta didik berstatus pindah disembunyikan dari daftar rapor. Nilai, presensi, dan riwayatnya tetap tersimpan.</p>}
    {gradeCPOpen ? <ReportGradeCPPanel token={token} initialGrade={activeReportYear ? cpPokjarGrade || selectedClass?.jenjang : undefined} initialSubject={activeReportYear && cpEntry !== 'other-subject' ? mapelId : undefined} initialSemester={semester} initialPokjar={activeReportYear ? cpPokjarId : undefined} initialRombel={activeReportYear ? cpRombelId : undefined} entry={cpEntry} busy={busy} actionsRef={gradeCPActions} setBusy={setBusy} setDirty={setDirty} leave={leave} /> : <>
    {!aiSettingsOpen && <>
    {!gradeScalesOpen && (wali ? <details className="text-sm">
      <summary className="cursor-pointer font-semibold text-primary">Panduan pengisian dan cetak</summary>
      <p className="my-2">Isi nilai dan periksa presensi. Buka Data pelengkap untuk catatan, ekstrakurikuler, dan keputusan akhir tahun. Siswa yang pindah tidak ditampilkan. Riwayatnya tetap tersimpan.</p>
      <ReportWorkflowGuide current={tab === 'ringkasan' ? '' : currentStep} ready canReview canScore={!isArchived && writableSubjects.length > 0} readOnly={isArchived} busy={busy} onStep={goTo} />
    </details> : <ReportWorkflowGuide current={currentStep} ready={!!config} canReview={!!config && canReview} canScore={!readOnly && !isArchived && (!config || writableSubjects.length > 0)} readOnly={readOnly || isArchived} busy={busy} onStep={goTo} />)}
    {aiProgress && <div className="flex items-center gap-3 rounded-lg border p-3 text-sm" role="status">Membuat saran AI: {aiProgress.done}/{aiProgress.total} siswa<Button variant="outline" onClick={() => aiController.current?.abort()}>Hentikan</Button></div>}
    <Card id="report-scope" tabIndex={-1} className="grid gap-3 p-4 sm:grid-cols-3">
      <div><Label>Tahun ajaran <span className="text-xs text-primary">Wajib</span></Label><Select aria-label="Tahun ajaran rapor" aria-required="true" value={year} disabled={busy || classesLoading} onChange={e => { const value = e.target.value; changeFilter(() => { setYear(value); setKelasId('') }) }}><option value="">Pilih tahun</option>{years.map(y => <option key={y.id} value={y.id}>{y.namaTahunAjaran}{y.isAktif ? '' : ' (arsip)'}</option>)}</Select></div>
      <div><Label>Kelas {gradeScalesOpen ? <span className="text-xs text-muted-foreground">Opsional</span> : <span className="text-xs text-primary">Wajib</span>}</Label><Select aria-label="Kelas rapor" aria-required={!gradeScalesOpen} value={kelasId} disabled={busy || classesLoading || availableClasses.length === 0} onChange={e => { const value = e.target.value; changeFilter(() => setKelasId(value)) }}><option value="">Pilih kelas</option>{availableClasses.map(k => <option key={k.id} value={k.id}>{classLabel(k)}</option>)}</Select></div>
      <div><Label>Semester <span className="text-xs text-primary">Wajib</span></Label><Select aria-label="Semester rapor" aria-required="true" value={semester} disabled={busy} onChange={e => { const value = e.target.value; changeFilter(() => setSemester(value)) }}><option>Ganjil</option><option>Genap</option></Select></div>
    </Card>
    {classesLoading && <p role="status" className="text-sm text-muted-foreground">Memuat daftar kelas…</p>}
    {classesError && <p role="alert" className="text-sm text-destructive">Daftar kelas gagal dimuat. <Button variant="outline" size="sm" onClick={() => setClassesRetry(v => v + 1)}>Muat ulang daftar kelas</Button></p>}
    {!classesLoading && !classesError && classes.length === 0 && <p className="rounded-lg border bg-muted/50 p-3 text-sm">Belum ada kelas yang tersedia untuk akun ini. Jika Anda bertugas mengisi nilai atau memeriksa rapor, minta admin memeriksa penugasan mapel atau wali kelas.</p>}
    {kelasId && !config && !periodError && <p role="status" className="text-sm text-muted-foreground">Memuat pengaturan dan data rombel…</p>}
    {periodError && <p role="alert" className="text-sm text-destructive">{periodError} <Button variant="outline" size="sm" onClick={() => setPeriodRetry(v => v + 1)}>Muat ulang periode</Button></p>}
    {(config || canEditGradeScales) && <div className="flex flex-wrap gap-2" role="tablist" aria-label="Bagian rapor">{[
      ...(wali ? [['ringkasan', 'Ringkasan']] : []),
      ...(config || gradeScalesOpen ? [['nilai', 'Nilai & deskripsi']] : []),
      ...(wali ? [['presensi', 'Presensi rapor'], ['pelengkap', 'Data pelengkap'], ['rapor', 'Pemeriksaan & cetak'], ['leger', 'Leger'], ['pengaturan', 'Pengaturan']] : config && canReview ? [['rapor', 'Pemeriksaan & cetak'], ['presensi', 'Presensi rapor'], ['leger', 'Leger'], ['pengaturan', 'Pengaturan']] : []),
      ...(canEditGradeScales ? [['rentang', 'Rentang nilai']] : []),
      ...(config && isAdmin && !readOnly ? [['impor', 'Impor workbook']] : []),
    ].map(([id, label]) => <Button key={id} aria-pressed={tab === id} variant={tab === id ? 'default' : 'outline'} disabled={busy} onClick={() => { if (id !== tab) leave(() => setTab(id)) }}>{label}</Button>)}</div>}
    </>}
    {(config || gradeScalesOpen || aiSettingsOpen) && <>
      {(!wali || tab !== 'ringkasan') && <div role="status" aria-live="polite" className={`flex flex-wrap items-center justify-between gap-3 rounded-xl border p-3 text-sm ${hasChanges ? 'border-amber-300 bg-amber-50 text-amber-950' : 'border-primary/20 bg-primary/5'}`}><strong>{saveStatus}</strong>{hasChanges && !aiSettingsOpen && <Button size="sm" disabled={busy || gridConflicts.length > 0} onClick={() => void saveCurrent().catch(() => {})}>Simpan perubahan</Button>}</div>}
      {saveError && <p role="alert" className="rounded-lg border border-red-300 bg-red-50 p-3 text-sm text-red-800">{saveError}</p>}
      {!aiSettingsOpen && isArchived && <p role="status" className="rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-950">{semesterArchived ? 'Semester ini sudah diarsipkan.' : 'Tahun ajaran ini sudah diarsipkan.'} Nilai, CP, catatan, dan pengaturan hanya dapat dilihat. Admin dapat mengimpor data historis melalui pratinjau.</p>}
    </>}
        {aiSettingsOpen && <Card className="space-y-3 p-4">
          <h3 className="font-bold">Bantuan AI</h3>
          <p className="text-sm text-muted-foreground">Pengaturan ini berlaku untuk seluruh rombel.</p>
          {aiSettingsStatus === 'loading' && <p role="status">Memuat pengaturan AI…</p>}
          {aiSettingsStatus === 'error' && <p role="alert">Pengaturan AI gagal dimuat. <Button size="sm" variant="outline" onClick={() => { setAISettingsStatus('loading'); setAISettingsRetry(value => value + 1) }}>Muat ulang pengaturan AI</Button></p>}
          <Label htmlFor="report-ai-provider">Penyedia</Label>
          <Select id="report-ai-provider" value={ai.provider} disabled={busy || aiConnectionStatus?.kind === 'checking' || aiSettingsStatus !== 'ready'} onChange={e => { setAI({ ...ai, provider: e.target.value }); setAIKey(''); markAIEdited() }}>
            <option value="">Nonaktif</option><option value="gemini">Gemini</option><option value="openai">OpenAI</option><option value="compatible">OpenAI-compatible</option>
          </Select>
          {ai.provider && <><Label htmlFor="report-ai-model">ID model</Label>
            <Input id="report-ai-model" value={ai.model} disabled={busy || aiConnectionStatus?.kind === 'checking' || aiSettingsStatus !== 'ready'} onChange={e => { setAI({ ...ai, model: e.target.value }); markAIEdited() }} placeholder="ID dari penyedia AI" /></>}
          {ai.provider === 'compatible' && <>
            <Label htmlFor="report-ai-endpoint">URL endpoint AI</Label>
            <Input id="report-ai-endpoint" type="url" value={ai.endpoint} disabled={busy || aiConnectionStatus?.kind === 'checking' || aiSettingsStatus !== 'ready'} onChange={e => { setAI({ ...ai, endpoint: e.target.value }); markAIEdited() }} placeholder="https://api.penyedia.com/v1" />
            <Label htmlFor="report-ai-key">API key</Label>
            <Input id="report-ai-key" type="password" autoComplete="new-password" value={aiKey} disabled={busy || aiConnectionStatus?.kind === 'checking' || aiSettingsStatus !== 'ready'} onChange={e => { setAIKey(e.target.value); markAIEdited() }} placeholder={ai.compatibleConfigured ? 'Kosongkan untuk memakai key tersimpan' : 'Masukkan API key penyedia'} />
          </>}
          {(ai.provider === 'gemini' || ai.provider === 'openai') && <p className="text-sm text-muted-foreground">API key server {ai.provider === 'gemini' ? ai.geminiConfigured ? 'tersedia' : 'belum tersedia' : ai.openaiConfigured ? 'tersedia' : 'belum tersedia'}.</p>}
          <p className="text-xs text-muted-foreground">Cek koneksi mengirim permintaan singkat ke model dan dapat memakai sedikit kuota.</p>
          {aiConnectionStatus && <p role={aiConnectionStatus.kind === 'error' ? 'alert' : 'status'} aria-live="polite" className={`text-sm ${aiConnectionStatus.kind === 'success' ? 'text-green-700' : aiConnectionStatus.kind === 'error' ? 'text-red-700' : 'text-muted-foreground'}`}>{aiConnectionStatus.message}</p>}
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" disabled={busy || aiConnectionStatus?.kind === 'checking' || aiSettingsStatus !== 'ready' || !ai.provider || !ai.model || !!aiValidation} onClick={() => void checkAIConnection()}>{aiConnectionStatus?.kind === 'checking' ? 'Menguji koneksi…' : 'Cek koneksi AI'}</Button>
            <Button disabled={busy || aiConnectionStatus?.kind === 'checking' || aiSettingsStatus !== 'ready' || !aiDirty} onClick={() => void saveCurrent(false, 'ai').catch(() => {})}>Simpan pengaturan AI</Button>
          </div>
        </Card>}
    {gradeScalesOpen && <ReportGradeScalesPanel key={qs} token={token} year={year} semester={semester} kelasId={kelasId}
      busy={busy} disabled={isArchived} dirty={dirty} setDirty={value => { setDirty(value); setSaveError('') }} actionsRef={gradeScalesActions}
      onSave={() => void saveCurrent(false, 'form').catch(() => {})} />}
    {!aiSettingsOpen && config && <>
      {wali && tab === 'ringkasan' && <ReportClassOverview key={qs}
        title={`${selectedClass ? classLabel(selectedClass) : 'Rapor kelas'} · Semester ${semester}`}
        checks={students.length ? classPrintCheck?.students : []} error={classPrintCheck?.error}
        groups={reportCheckGroups} busy={busy} archived={isArchived}
        retry={() => setPrintCheckRetry(value => value + 1)} review={reviewStudent} openIssue={openIssue}
        print={() => goTo('rapor', 'report-class-print')} />}
      {tab === 'presensi' && (canManage || readOnly) && <div id="report-attendance" tabIndex={-1}><ReportAttendancePanel key={qs} selectedStudent={wali && studentId ? studentId : undefined} classNameLabel={selectedClass ? classLabel(selectedClass) : 'kelas ini'} semester={semester} actionsRef={attendanceActions} token={token} qs={qs} students={students} canEdit={canManage && !readOnly && !isArchived} setDirty={setDirty} setParentBusy={setBusy} onSaved={async kind => { invalidateReport(); await refreshPeriod().catch(() => undefined); setSaveError(''); setSaved(kind) }} /></div>}
      {tab === 'nilai' && <>
        {!!gridConflicts.length && <Card id="report-grid-conflicts" tabIndex={-1} className="space-y-3 border-amber-300 bg-amber-50 p-4 text-amber-950">
          <h3 className="font-semibold">Periksa perubahan saat menyimpan</h3>
          <p className="text-sm">Isian Anda masih tersedia. Pilih nilai yang akan dipakai jika sel yang sama berubah.</p>
          <ul className="space-y-3">{gridConflicts.map(conflict => <li key={conflict.key} className="space-y-2 rounded-lg border border-amber-300 bg-white p-3 text-sm">
            <p className="font-semibold">{conflict.edit.studentName} · {conflict.edit.kind === 'score' ? conflict.edit.cpLabel : 'Deskripsi capaian'}</p>
            <p className="whitespace-pre-wrap">Isian Anda · {gridEditText(conflict.edit)}</p>
            {conflict.reason ? <p>{conflict.reason}</p> : <p className="whitespace-pre-wrap">Data terbaru · {conflict.current}</p>}
            <div className="flex flex-wrap gap-2">
              {conflict.keep && <Button size="sm" disabled={busy} onClick={() => resolveGridConflict(conflict, true)}>Pakai isian saya</Button>}
              <Button size="sm" variant="outline" disabled={busy} onClick={() => resolveGridConflict(conflict, false)}>{conflict.keep ? 'Pakai data terbaru' : 'Lepaskan isian ini'}</Button>
            </div>
          </li>)}</ul>
        </Card>}
        {canManage && !isAdmin && !readOnly && !isArchived && <ReportClassExcelPanel key={qs} attendanceMode={config.attendanceMode} sourceSelected={config.attendanceSourceSelected} qs={qs} token={token}
          disabled={busy || hasChanges} onBusy={setBusy} onImported={afterClassExcelImport} />}
        <Card id="report-cp" tabIndex={-1} className="space-y-3 p-4"><Label>Mata pelajaran <span className="text-xs text-primary">Wajib</span></Label>
          <Select id="report-mapel" aria-label="Mata pelajaran rapor" aria-required="true" value={mapelId} disabled={busy || writableSubjects.length + viewableSubjects.length === 0} onChange={e => { const value = e.target.value; changeFilter(() => setMapelId(value)) }}>
            <option value="">Pilih mapel</option>
            {isArchived || readOnly ? [...writableSubjects, ...viewableSubjects].map(m => <option value={m.mapelId} key={m.mapelId}>{m.name}</option>) : <>
              {writableSubjects.length > 0 && <optgroup label="Bisa diisi">{writableSubjects.map(m => <option value={m.mapelId} key={m.mapelId}>{m.name}</option>)}</optgroup>}
              {viewableSubjects.length > 0 && <optgroup label="Hanya lihat">{viewableSubjects.map(m => <option value={m.mapelId} key={m.mapelId}>{m.name}</option>)}</optgroup>}
            </>}
          </Select>
          {(config.subjects.length === 0 || canReview && canViewGrid.length === 0) ? <div className="rounded-lg bg-muted/50 p-3 text-sm"><p>Belum ada mata pelajaran untuk rombel ini. {!isAdmin && 'Minta admin menyiapkannya di Mapel per Kelas.'}</p>{isAdmin && <Button size="sm" variant="outline" className="mt-2" onClick={() => leave(() => navigate('/kelas-mapel'))}>Atur mapel kelas</Button>}</div> : !canReview && !isArchived && writableSubjects.length === 0 && <p className="rounded-lg bg-muted/50 p-3 text-sm">Belum ada mapel yang dapat diisi untuk akun Anda di rombel ini. Minta admin memeriksa penugasan.</p>}
          {canManage && !isAdmin && !isArchived && writableSubjects.length > 0 && <p className="text-sm text-muted-foreground">Sebagai wali kelas, Anda bisa mengisi nilai semua mapel di rombel ini.</p>}
          {gridLoading && <p role="status">Memuat CP dan nilai tersimpan…</p>}
          {gridError && <p role="alert" className="text-red-700">{gridError} <Button variant="outline" disabled={busy || gridLoading} onClick={() => void run(loadGrid)}>Muat ulang nilai</Button></p>}
          {mapelId && !canWrite && !readOnly && !isArchived && !gridLoading && !gridError && <p className="rounded-lg bg-muted/50 p-3 text-sm">Nilai mapel ini tersedia untuk diperiksa.</p>}
          {mapelId && !gridLoading && !gridError && <section className="space-y-3 border-t pt-3" aria-labelledby="report-cp-list-title">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h3 id="report-cp-list-title" className="font-semibold">Capaian Pembelajaran (CP)</h3>
              <div className="flex flex-wrap gap-2">
                {canDraftGradeCP && cpSource !== 'legacy' && !excel?.hasLock && <>
                  {cps.length > 0 && <Button size="sm" variant="outline" disabled={busy} onClick={() => openCP('edit')}>Edit CP</Button>}
                  {cps.length < maxReportCPs && <Button size="sm" disabled={busy} onClick={() => openCP('add')}>Tambah CP {cps.length + 1}</Button>}
                </>}
                {hasOtherCPSubjects && <Button size="sm" variant="outline" disabled={busy} onClick={() => openCP('other-subject')}>Tambah CP mapel lain</Button>}
                {cpSource === 'pending' && !isArchived && isAdmin && <Button size="sm" variant="outline" disabled={busy} onClick={() => openCP()}>Buka penugasan CP</Button>}
              </div>
            </div>
            {cpSource === 'pending' && <div role="status" className="space-y-1 rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-950">
              <p className="font-semibold">{cpRombelId ? 'CP khusus rombel' : cpPokjarId ? 'CP khusus Pokjar' : 'CP'} belum tersedia untuk {config.subjects.find(subject => subject.mapelId === mapelId)?.name} · Semester {semester}.</p>
              {cpTeacher ? <p>Guru penyusun CP · {cpTeacher}</p> : <p>Belum ada penyusun CP aktif untuk mapel ini.</p>}
              {!isArchived && !readOnly && <p>{canDraftGradeCP ? 'Tambahkan CP pertama agar nilai bisa diisi.' : cpTeacher ? 'Guru penyusun perlu menyiapkan CP sebelum nilai bisa diisi.' : isAdmin ? 'Tetapkan guru melalui Penugasan CP.' : 'Hubungi admin untuk menetapkan guru penyusun.'}</p>}
            </div>}
            {cpSource === 'legacy' && <p className="rounded-lg bg-muted/50 p-3 text-sm">Rombel ini memakai daftar CP lama untuk menjaga keterkaitan nilai dan deskripsi yang sudah tersimpan.</p>}
            {cpProtected && <p className="rounded-lg bg-muted/50 p-3 text-sm">Mapel ini tetap memakai CP bersama untuk menjaga data rapor yang sudah tersimpan.</p>}
            {cpSource === 'shared' && !cpProtected && !isArchived && !readOnly && !canDraftGradeCP && <p className="text-sm text-muted-foreground">CP mapel ini dikelola oleh guru yang ditugaskan admin untuk mata pelajaran ini pada jenjang tersebut.</p>}
            {cpSource === 'pokjar' && <p className="text-sm text-muted-foreground">CP khusus Pokjar{cpPokjar ? ` · ${cpPokjar.nama}` : ''}.</p>}
            {cpSource === 'rombel' && <p className="text-sm text-muted-foreground">CP khusus rombel{cpRombel ? ` · ${cpRombel.nama}` : ''}.</p>}
            {cps.length > 0 && <dl className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">{cps.map((cp, i) => <div key={cp.id} className="rounded-md border p-3 text-sm"><dt className="font-semibold">CP {i + 1}</dt><dd className="break-words">{cp.label}</dd></div>)}</dl>}
          </section>}
          {mapelId && cps.length > 0 && <><p className="text-sm text-muted-foreground">Nilai rapor adalah rata-rata CP yang terisi, dibulatkan. Tempel blok angka dari Excel ke sel nilai pertama.</p>
            <details className="rounded-lg border bg-muted/30 p-3 text-sm"><summary className="cursor-pointer font-semibold">Bantuan deskripsi otomatis dan manual</summary><p className="mt-2 text-sm text-muted-foreground">Capaian otomatis memakai nilai CP tertinggi. Penguatan mengikuti kategori nilai yang dipilih admin. Tinjau deskripsi setelah mengisi nilai.</p>
            <p className="text-sm text-muted-foreground">Pilih Edit manual untuk mengubah teks, Generate AI untuk meninjau saran, atau Default untuk mengikuti nilai CP. Perubahan draf disimpan otomatis.</p></details>
            {canWrite && !isArchived && !canUseAI && aiSettingsStatus !== 'loading' && <p className="text-sm text-muted-foreground">
              {canEditAISettings ? 'AI belum tersedia. Periksa pengaturan Bantuan AI.' : 'AI belum tersedia. Hubungi admin.'}
            </p>}
            {canUseAI && canWrite && !isArchived && !gridLoading && !gridError && <Button variant="outline" disabled={busy || dirty || scores.every(score => score.value === null)} onClick={() => void run(suggestClass)}>Bantu AI satu kelas</Button>}
          </>}
        </Card>
        {excel && <ReportExcelPanel singleSubject={wali} key={qs + '&' + mapelId} state={excel} isAdmin={isAdmin} readOnly={readOnly} archived={isArchived}
          canWrite={canWrite} subject={config.subjects.find(subject => subject.mapelId === mapelId)?.name} disabled={busy || hasChanges}
          onLock={setExcelLock} onCheck={checkExcelStatus}
          onDownload={downloadExcelTemplate} onUpload={uploadExcelTemplate} />}
        {mapelId && cps.length > 0 && <Card id="report-scores" tabIndex={-1} className="overflow-auto p-3"><p className="mb-3 text-sm text-muted-foreground">Nilai CP <strong className="text-primary">Wajib sebelum finalisasi</strong>. Kolom kosong dapat disimpan sebagai draf; isi 0 hanya jika nilainya memang nol.</p>
          {!isArchived && scoreStudents.some(student => locked(student.id)) && <p className="mb-3 rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-950">
            {canOpenRevision ? 'Klik Revisi di baris siswa untuk membuka akses edit. Rapor yang sudah terbit perlu diterbitkan ulang agar bisa dilihat orang tua.' : 'Nilai rapor final atau terbit terkunci. Minta wali kelas atau admin membuka revisi.'}
          </p>}
          <table className="w-full text-sm"><thead><tr><th className="min-w-44 p-2 text-left">Peserta didik</th>{cps.map((cp, i) => <th key={cp.id || i} className="min-w-24 p-2">CP {i + 1}</th>)}<th className="p-2">Nilai rapor</th><th className="min-w-80 p-2">Deskripsi akhir</th></tr></thead><tbody>{scoreStudents.map((student, ri) => {
          const values = cps.map(cp => scoreValue(student.id, cp.id)).filter((v): v is number => v !== null)
          const savedNarrative = narratives.find(n => n.studentId === student.id)
          const automatic = automaticNarrative(student.id)
          const isLocked = locked(student.id)
          const showGrowth = isLocked ? !!savedNarrative?.growth : !!automatic.growth
          const needsReview = savedNarrative && narrativeNeedsReview(savedNarrative)
          const editable = canWrite && !isArchived && !gridLoading && !gridError && gridConflicts.length === 0 && !isLocked
          const disabled = !editable || inputsBusy
          return <tr key={student.id} id={scoreRowId(student.id)} tabIndex={-1} className="border-t align-top focus-visible:outline-2 focus-visible:outline-primary">
            <td className="space-y-1 p-2 font-medium">
              <div>{student.nama}</div>
              <div className="text-xs text-muted-foreground">NIS {student.nis}{isLocked ? ' · Terkunci' : ''}</div>
              {isLocked && canOpenRevision && <Button type="button" size="sm" variant="outline" aria-label={'Revisi nilai ' + student.nama}
                disabled={busy || hasChanges || gridLoading || !!gridError} onClick={() => openRevision(student.id, 'nilai')}><Pencil className="size-3.5" aria-hidden="true" /> Revisi</Button>}
            </td>
            {cps.map((cp, ci) => <td key={ci} className="p-1"><Input aria-required="true" className={scoreValue(student.id, cp.id) === null ? requiredClass + ' bg-amber-50 dark:bg-amber-950/20' : 'border-l-4 border-l-primary/25'} aria-label={`${student.nama} CP ${ci + 1}`} type="number" min="0" max="100" step="0.01" disabled={disabled} value={scoreValue(student.id, cp.id) ?? ''} onChange={e => { if (!e.target.validity.badInput) updateScore(student.id, cp.id, e.target.value) }} onPaste={e => {
            const raw = e.clipboardData.getData('text/plain'); if (!raw.includes('\t') && !raw.includes('\n')) return
            e.preventDefault(); const rows = raw.trimEnd().split(/\r?\n/); const updates: ReportGridScore[] = []
            let invalid = false
            rows.forEach((row, r) => row.split('\t').forEach((cell, c) => { const st = scoreStudents[ri + r], target = cps[ci + c]; if (!st || !target || locked(st.id)) return; const value = cell.trim() === '' ? null : Number(cell.replace(',', '.')); if (value !== null && (!Number.isFinite(value) || value < 0 || value > 100)) { invalid = true; return }; updates.push({ studentId: st.id, cpId: target.id, value }) }))
            if (invalid) { setSaveError('Blok berisi nilai tidak valid. Gunakan angka 0–100; isian sebelumnya tetap ada.'); return }
            if (updates.length) updateScores(updates)
          }} /></td>)}<td className="p-2 text-center font-semibold">{values.length ? Math.round(values.reduce((a, b) => a + b, 0) / values.length) : '—'}<div className="text-xs font-normal">{values.length}/{cps.length} CP</div></td><td className="space-y-2 p-2">
            {(['strength', 'growth'] as const).filter(field => field === 'strength' || showGrowth).map(field => {
              const label = narrativeLabel[field] + ' ' + student.nama
              const source = savedNarrative?.[narrativeSourceKey(field)]
              const isDefault = !savedNarrative || source === 'default' || field === 'growth' && !savedNarrative.growth
              const editing = editingNarrative?.studentId === student.id && editingNarrative.field === field
              const aiRequest = narrativeRequest?.studentId === student.id && narrativeRequest.field === field ? narrativeRequest : null
              const aiHint = canUseAI && !automatic[field] ? 'Isi nilai CP agar AI bisa membuat saran.' : undefined
              const value = editing && source === 'manual' ? savedNarrative![field]
                : isLocked ? savedNarrative?.[field] || '' : isDefault ? automatic[field] : savedNarrative?.[field] || ''
              return <div key={field} className="space-y-1">
                <Label htmlFor={narrativeInputId(student.id, field)}>{narrativeLabel[field]}</Label>
                <textarea id={narrativeInputId(student.id, field)} aria-label={label} placeholder="Deskripsi otomatis muncul setelah nilai diisi"
                  className={textClass + (editing ? ' border-sky-500 ring-2 ring-sky-500/20' : ' read-only:bg-muted/50')}
                  readOnly={disabled || !editing} maxLength={2000} value={value} onChange={e => editNarrative(student.id, field, e.target.value)} />
                {editable && <NarrativeActions label={label} disabled={inputsBusy} disableAI={!canUseAI || busy || dirty || !automatic[field]}
                  disableDefault={isDefault && !editing} aiHint={aiHint} aiRequest={aiRequest}
                  onAction={action => actOnNarrative(student.id, field, action)} />}
              </div>
            })}
            {needsReview && <p className="text-amber-700">Nilai atau CP berubah. Tinjau kembali deskripsi yang tersimpan.</p>}
            {needsReview && editable && <Button size="sm" variant="outline" disabled={inputsBusy} onClick={() => changeNarrative(student.id)}
              className="bg-emerald-50 font-semibold text-emerald-900 ring-emerald-200 hover:bg-emerald-100 dark:bg-emerald-950/50 dark:text-emerald-100 dark:ring-emerald-800 dark:hover:bg-emerald-950">
              <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" /> Tandai ditinjau
            </Button>}
          </td></tr>
        })}</tbody></table></Card>}
        {mapelId && cps.length > 0 && !gridLoading && !gridError && <Card className="sticky bottom-2 z-10 flex flex-wrap items-center justify-between gap-3 p-3">
          <div className="text-sm"><p className="font-semibold">{completedScores} dari {scoreStudents.length} siswa sudah lengkap nilai CP</p>
            {pendingReviews > 0 && <p className="text-muted-foreground">{pendingReviews} deskripsi perlu ditinjau.</p>}
            {canWrite && !isArchived && <p className="text-muted-foreground">{hasChanges || busy || saved ? saveStatus : 'Nilai dan deskripsi disimpan otomatis.'}</p>}
            {canWrite && !isArchived && !canManage && saved && !dirty && <p className="text-muted-foreground">Wali kelas sudah bisa melihat nilai tersimpan. {completedScores < scoreStudents.length ? 'Lengkapi CP yang masih kosong.' : pendingReviews ? 'Tinjau deskripsi yang ditandai.' : 'Lanjutkan ke mapel lain jika masih ada.'}</p>}
          </div>
          {canWrite && !isArchived && <Button disabled={busy || !dirty || gridConflicts.length > 0} onClick={() => void saveCurrent(false, 'form').catch(() => {})}>Simpan nilai</Button>}
          {canManage && saved && !dirty && <Button variant="outline" disabled={busy} onClick={() => goTo('rapor', 'report-student')}>Periksa rapor siswa</Button>}
          {!canManage && canWrite && saved && !dirty && writableSubjects.length > 1 && <Button variant="outline" disabled={busy} onClick={() => goTo('nilai', 'report-mapel')}>Pilih mapel lain</Button>}
        </Card>}
      </>}
      {documentOpen && <>
        {!canManage && !readOnly ? <p>Pengisian nilai tersedia pada tab Nilai & deskripsi. Pemeriksaan rapor dilakukan wali kelas atau admin.</p> : <>
          {!wali && students.length > 0 && <section aria-label="Panduan cetak rapor" className="rounded-xl border bg-background p-4">
            <h3 className="mb-3 font-bold">Cara mencetak rapor</h3>
            <ol className="grid gap-4 text-sm md:grid-cols-3 md:gap-6">
              <li className="flex gap-3">
                <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-sky-100 text-sky-800"><FileText aria-hidden="true" className="size-5" /></span>
                <div>
                  <p className="font-semibold">1. Pilih cakupan cetak</p>
                  <div className="flex flex-wrap gap-x-3 text-primary">
                    <button type="button" className="min-h-9 font-medium underline underline-offset-4" onClick={() => setFocusTarget('report-class-print')}>Satu kelas</button>
                    <button type="button" className="min-h-9 font-medium underline underline-offset-4" onClick={() => setFocusTarget('report-student')}>Per siswa</button>
                  </div>
                </div>
              </li>
              <li className="flex gap-3">
                <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-emerald-100 text-emerald-800"><CheckCircle2 aria-hidden="true" className="size-5" /></span>
                <div>
                  <p className="font-semibold">2. Cek kelengkapan</p>
                  <p className="mt-1 text-muted-foreground">Jika ada yang kurang, pilih nama siswa. Ikuti ceklis, lalu simpan perbaikan.</p>
                </div>
              </li>
              <li className="flex gap-3">
                <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-violet-100 text-violet-800"><Printer aria-hidden="true" className="size-5" /></span>
                <div>
                  <p className="font-semibold">3. Unduh atau cetak PDF</p>
                  <p className="mt-1 text-muted-foreground">Pilih dokumen, lalu cetak dari pratinjau atau file PDF. Rapor bisa dicetak sebelum finalisasi.</p>
                </div>
              </li>
            </ol>
          </section>}
          {!extraTab && students.length > 0 && <Card id="report-class-print" tabIndex={-1} aria-labelledby="report-class-print-title" className="space-y-4 border-primary/35 bg-primary/5 p-4 sm:p-5">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="flex items-start gap-3">
                <span className="rounded-lg bg-primary p-2.5 text-primary-foreground"><FileText aria-hidden="true" className="size-5" /></span>
                <div><h3 id="report-class-print-title" className="text-lg font-bold">Cetak satu kelas</h3>
                  <p className="text-sm text-muted-foreground">{selectedClass ? `${classLabel(selectedClass)} · ` : ''}Semester {semester}</p>
                </div>
              </div>
              <Button size="sm" variant="outline" disabled={busy || !classPrintCheck} onClick={() => setPrintCheckRetry(retry => retry + 1)}><RefreshCw aria-hidden="true" className="size-4" /> Periksa ulang</Button>
            </div>
            {classPrintCheck?.error ? <p role="alert" className="rounded-lg border bg-background p-3 text-sm">{classPrintCheck.error}</p>
              : !classPrintCheck?.students ? <p role="status" className="text-sm">Memeriksa kelengkapan rapor rombel…</p>
              : canPrintClass ? <div role="status" className="flex items-start gap-2 rounded-lg border border-green-300 bg-green-50 p-3 text-sm text-green-900">
                <CheckCircle2 aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
                <div><p className="font-semibold">{classPrintComplete} dari {classPrintTotal} rapor lengkap</p><p>PDF siap diunduh tanpa menunggu finalisasi.</p></div>
              </div>
              : classPrintIssues && classPrintIssues.length > 0 ? <div className="space-y-2 rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-950">
                <p role="status" className="font-semibold">{classPrintComplete} dari {classPrintTotal} rapor lengkap</p>
                <p>Pilih nama siswa untuk melihat isian yang kurang. Setelah menyimpan perbaikan, klik Periksa ulang.</p>
                <details open><summary className="cursor-pointer font-medium">{classPrintIssues.length} siswa perlu melengkapi rapor</summary>
                <ul className="mt-1 flex flex-wrap gap-x-4 gap-y-1">{classPrintIssues.map(student => <li key={student.studentId}>
                  <button type="button" className="min-h-8 text-primary underline underline-offset-4 disabled:opacity-60" disabled={busy} onClick={() => changeFilter(() => {
                    setStudentId(student.studentId); setFocusTarget('report-print-checklist')
                  })}>{student.name} →</button>
                </li>)}</ul>
                </details>
              </div> : <p className="text-sm">Belum ada rapor untuk dicetak.</p>}
            {hasChanges && <p role="status" className="rounded-lg bg-amber-50 p-3 text-sm text-amber-950">Simpan perubahan sebelum mencetak atau mengunduh PDF.</p>}
            <div className="grid gap-3 lg:grid-cols-2">
              <section className="space-y-2 rounded-xl border bg-background p-4">
                <h4 className="font-bold">Paket lengkap</h4>
                <p className="text-sm text-muted-foreground">Sampul, identitas, dan rapor setiap siswa dalam satu PDF.</p>
                <div className="flex flex-wrap gap-2">
                  <Button aria-label="Unduh PDF lengkap satu rombel" disabled={busy || hasChanges || !canPrintClass} onClick={() => void run(() => showPDF('lengkap', true, 0, true))}><Download aria-hidden="true" className="size-4" /> Unduh PDF lengkap</Button>
                  <Button aria-haspopup="dialog" variant="outline" disabled={busy || hasChanges || !canPrintClass} onClick={() => void run(() => showPDF('lengkap', true))}><Printer aria-hidden="true" className="size-4" /> Pratinjau & cetak</Button>
                </div>
              </section>
              <section className="space-y-2 rounded-xl border bg-background p-4">
                <h4 className="font-bold">Rapor saja</h4>
                <p className="text-sm text-muted-foreground">Pilih ini jika sampul dan identitas sudah dicetak.</p>
                <Button aria-label="Unduh PDF rapor satu rombel" className="bg-sky-700 text-white hover:bg-sky-800" disabled={busy || hasChanges || !canPrintClass} onClick={() => void run(() => showPDF('rapor', true, 0, true))}><Download aria-hidden="true" className="size-4" /> Unduh PDF rapor</Button>
              </section>
            </div>
            {canManage && !readOnly && <div className="space-y-2 border-t border-primary/20 pt-3">
              <h4 className="text-sm font-semibold">Dokumen terpisah</h4>
              {wali && <p className="text-sm text-muted-foreground">Bisa diunduh meskipun nilai belum lengkap.</p>}
              <div className="flex flex-wrap gap-2">
                <Button className="h-auto min-h-10 whitespace-normal" variant="outline" disabled={busy || hasChanges} onClick={() => void run(() => showPDF('identitas', true, 0, true))}><Download aria-hidden="true" className="size-4" /> Unduh PDF identitas semua peserta didik</Button>
                <Button className="h-auto min-h-10 whitespace-normal" variant="outline" disabled={busy || hasChanges} onClick={() => void run(() => showPDF('cover', true, 0, true))}><Download aria-hidden="true" className="size-4" /> Unduh PDF cover semua peserta didik</Button>
                <Button className="h-auto min-h-10 whitespace-normal" variant="outline" disabled={busy || hasChanges} onClick={() => void run(() => showPDF('label-map', true, 0, true))}><Download aria-hidden="true" className="size-4" /> Unduh PDF label map rapor semua peserta didik</Button>
              </div>
              <p className="text-sm text-muted-foreground">Satu lembar A4 memuat hingga 14 label nama, NIS, dan NISN. Cetak pada skala 100% (ukuran sebenarnya) lalu gunting mengikuti garis abu-abu agar setiap label berukuran 8,5 × 4 cm.</p>
            </div>}
            {canManage && !readOnly && !isArchived && <details className="border-t pt-3 text-sm">
              <summary className="cursor-pointer font-semibold">Finalisasi kelas (opsional untuk cetak)</summary>
              <p className="my-2">Finalisasi mengunci rapor. {wali && "Agar orang tua bisa melihatnya, pilih siswa di bawah lalu klik Terbitkan untuk orang tua. "}Untuk mengubahnya kembali, buka revisi pada siswa terkait.</p>
              <Button variant="outline" disabled={busy || hasChanges || !canPrintClass || !classHasDrafts} onClick={() => void run(finalizeClass)}>Finalkan rapor satu rombel</Button>
            </details>}
          </Card>}
          <Card id="report-student" tabIndex={-1} className="space-y-3 p-4">
            <h3 className="text-lg font-bold">{extraTab ? 'Data pelengkap per siswa' : 'Cetak per siswa'}</h3>
            {extraTab && <p className="text-sm text-muted-foreground">Catatan wali kelas bersifat opsional. Isi ekstrakurikuler jika diikuti.{semester === 'Genap' && ' Keputusan kenaikan atau kelulusan wajib diisi.'} {!isArchived && 'Perubahan tersimpan otomatis.'}</p>}
            <Label htmlFor="print-student">{extraTab ? 'Pilih siswa untuk melihat data pelengkap' : 'Pilih siswa untuk memeriksa rapor'}</Label>
            <Select id="print-student" aria-label="Peserta didik rapor" value={studentId} disabled={busy || students.length === 0} onChange={e => { const value = e.target.value; changeFilter(() => setStudentId(value)) }}><option value="">Pilih siswa</option>{students.map(s => <option key={s.id} value={s.id}>{s.nama} · {statusNames[records.find(r => r.studentId === s.id)?.status || 'draft']}</option>)}</Select>
            {!students.length && <p className="text-sm text-muted-foreground">Belum ada peserta didik di rombel ini.</p>}
            {!!students.length && !studentId && <p className="text-sm text-muted-foreground">{canOpenRevision ? 'Pilih siswa untuk memeriksa rapor atau membuka revisi.' : 'Pilih siswa untuk melihat nilai, presensi, dan apa yang perlu dilengkapi.'}</p>}
            {doc?.student.id === studentId && canOpenRevision && finalStudent && (
              <div id="report-revision-notice" tabIndex={-1} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-amber-300 bg-amber-50 p-3 text-amber-950">
                <div className="flex items-start gap-2">
                  <LockKeyhole className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                  <div><p className="font-semibold">Akses edit terkunci</p>
                    <p className="text-sm">{wali ? 'Pilih Revisi nilai atau data, lalu konfirmasi untuk membuka akses edit.' : 'Klik Revisi untuk langsung membuka akses edit nilai dan data rapor siswa ini.'}</p>
                    {reportStatus === 'published' && <p className="mt-1 text-sm">Rapor ini perlu diterbitkan ulang agar bisa dilihat orang tua setelah revisi.</p>}
                  </div>
                </div>
                <Button type="button" disabled={busy || hasChanges || docLoading} onClick={() => openRevision(doc.student.id, 'rapor')}>
                  <Pencil className="size-4" aria-hidden="true" /> Revisi nilai atau data
                </Button>
              </div>
            )}
            {doc?.student.id === studentId && canOpenRevision && reportStatus === 'draft' && !!record?.version && (
              <div id="report-revision-notice" tabIndex={-1} className="space-y-2 rounded-lg border border-emerald-300 bg-emerald-50 p-3 text-emerald-950">
                <p className="flex items-center gap-2 font-semibold"><CheckCircle2 className="size-4" aria-hidden="true" /> Akses edit sudah terbuka</p>
                <div className="flex flex-wrap gap-2">
                  <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => editStudentScores(studentId)}>Edit nilai</Button>
                  <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => goTo(wali ? 'pelengkap' : 'rapor', 'report-note')}>Edit data rapor</Button>
                </div>
              </div>
            )}
            {!extraTab && <>
            {doc?.student.id === studentId && <ReportPrintChecklist issues={doc.issues || []} semester={semester} busy={busy} onIssue={openIssue} />}
            {doc?.student.id === studentId && !docLoading && <p role="status" className="text-sm font-medium">
              {hasChanges ? 'Simpan perubahan sebelum mencetak.' : doc.issues?.length ? 'Klik isian yang perlu diperbaiki pada ceklis untuk melengkapinya.' : 'Pilih dokumen untuk membuka pratinjau PDF. Cetak lengkap mencakup sampul, identitas, dan rapor.'}
            </p>}
            <div className="flex flex-wrap gap-2">
              {studentId && students.some(student => student.id === studentId && student.kelasId === kelasId) && (
                <Button variant="outline" aria-haspopup="dialog" disabled={busy || hasChanges} onClick={() => setIdentityId(studentId)}>Buka identitas A4</Button>
              )}
              {doc?.student.id === studentId && reportPrintKinds.map(([kind, label]) => <Button key={kind} variant={kind === 'rapor' ? 'default' : 'outline'} aria-haspopup="dialog" disabled={busy || hasChanges || docLoading || doc.issues?.length > 0} onClick={() => void run(() => showPDF(kind))}><Printer aria-hidden="true" className="size-4" /> Cetak {label}</Button>)}
            </div>
            </>}
          </Card>
          {docLoading && <p role="status" className="rounded-lg border p-4">Memuat nilai dan deskripsi terbaru untuk pemeriksaan…</p>}
          {docError && <div role="alert" className="space-y-2 rounded-lg border border-red-300 p-4 text-sm"><p>{docError}</p><Button variant="outline" disabled={busy} onClick={() => void run(loadDocument)}>Muat ulang pemeriksaan</Button></div>}
          {doc && <Card className="space-y-4 p-4"><div><h3 className="font-bold">{doc.student.nama}</h3><p className="mt-1 text-sm font-semibold text-primary">{statusLabels[reportStatus] || 'Draf'}</p>{record && record.version > 0 && <details className="mt-2"><summary className="cursor-pointer text-sm">Riwayat versi final · Versi {record.version}</summary><div className="mt-2 flex flex-wrap gap-2">{Array.from({ length: record.version }, (_, i) => <Button key={i} variant="outline" size="sm" disabled={busy || dirty} onClick={() => void run(() => showPDF('rapor', false, i + 1))}>Lihat versi {i + 1}</Button>)}</div></details>}</div>
            {!extraTab && <>
            <table className="w-full text-sm"><thead><tr><th className="text-left">Mata pelajaran</th><th>Nilai</th><th className="text-left">Capaian kompetensi</th></tr></thead><tbody>{doc.subjects.map(m => <tr key={m.mapelId} className="border-t"><td className="p-2">{m.name}</td><td className="p-2 text-center">{m.score ?? '—'}{!finalStudent && !m.complete && <div className="whitespace-nowrap text-xs text-amber-700">{m.cpCount ? `${m.filledCpCount ?? 0} dari ${m.cpCount} CP terisi` : 'CP belum lengkap'}</div>}</td><td className="space-y-2 p-2">
              {(['strength', 'growth'] as const).filter(field => !!m[field]).map(field => <div key={field} className="space-y-1">
                <p>{m[field]}</p>
                {!busy && !finalStudent && !isArchived && !readOnly && canInput.includes(m.mapelId) && <NarrativeActions
                  label={narrativeLabel[field] + ' ' + m.name} disableAI={!canUseAI} onAction={action => actFromReport(studentId, m.mapelId, field, action)} />}
              </div>)}
              {m.stale && <p className="text-amber-700">Perlu ditinjau</p>}
            </td></tr>)}</tbody></table>
            {wali && doc.issues?.some(issue => issue.startsWith('Lengkapi rekap presensi'))
              ? <p className="text-sm text-amber-800">Ketidakhadiran belum diisi. Lengkapi presensi melalui ceklis di atas.</p>
              : <p className="text-sm">Ketidakhadiran: Sakit {doc.attendance.sakit} hari · Izin {doc.attendance.izin} hari · Tanpa keterangan {doc.attendance.alpa} hari</p>}
            <p className="text-xs text-muted-foreground">Sumber presensi: {['final', 'published'].includes(record?.status || '') ? 'versi rapor yang sudah dibekukan' : doc.attendanceSource === 'manual' ? 'rekap manual' : doc.attendanceSource === 'historical' ? 'rekap historis hasil impor Excel' : doc.attendanceSource === 'excel' ? 'rekap dari template rapor' : 'otomatis dari presensi aplikasi'}. {doc.attendanceSource === 'manual' && canManage && !locked(studentId) && <Button size="sm" variant="outline" disabled={busy || dirty} onClick={() => setTab('presensi')}>Isi / periksa rekap presensi</Button>}</p>
            {wali && <Button variant="outline" disabled={busy} onClick={() => goTo('pelengkap', 'report-student')}>Lihat catatan dan ekstrakurikuler{semester === 'Genap' && ' serta keputusan'}</Button>}
            </>}
            {(!wali || extraTab) && <fieldset disabled={readOnly || !canManage || inputsBusy || isArchived || locked(studentId)} className="space-y-3"><Label htmlFor="report-note">Catatan wali kelas <span className="text-xs text-muted-foreground">Opsional</span></Label><textarea id="report-note" aria-label="Catatan wali kelas" className={textClass} value={details.note} onChange={e => { setDetails({ ...details, note: e.target.value }); markEdited() }} />
              {semester === 'Genap' && promotionRules && <div id="report-promotion" tabIndex={-1} className="space-y-3 rounded-lg border border-primary/25 bg-primary/5 p-4">
                <div><Label>{promotionRules.completion ? 'Keputusan kelulusan' : 'Keputusan kenaikan'} <span className="text-xs text-primary">Wajib</span></Label><Select aria-required="true" aria-label={promotionRules.completion ? 'Keputusan kelulusan' : 'Keputusan kenaikan'} value={details.promotion} disabled={!promotionRules.validGrade} onChange={e => { setDetails({ ...details, promotion: e.target.value, nextClass: e.target.value === 'naik' ? promotionRules.nextClass : '' }); setPromotionEdited(true); markEdited() }}>
                  <option value="">Belum ditentukan</option>
                  {promotionRules.completion ? <><option value="lulus">Lulus</option><option value="belum_lulus">Belum lulus</option>{['naik', 'tinggal'].includes(details.promotion) && <option value={details.promotion} disabled>{details.promotion === 'naik' ? 'Naik kelas' : 'Tinggal kelas'} (keputusan lama)</option>}</> : <><option value="naik">Naik kelas</option><option value="tinggal">Tinggal kelas</option>{['lulus', 'belum_lulus'].includes(details.promotion) && <option value={details.promotion} disabled>{details.promotion === 'lulus' ? 'Lulus' : 'Belum lulus'} (keputusan lama)</option>}</>}
                </Select></div>
                {!promotionRules.validGrade ? <p className="text-sm text-amber-700">Jenjang kelas belum valid. Hubungi admin untuk memeriksa data kelas.</p> : promotionRules.completion ? <p className="text-sm text-muted-foreground">Kelas 6, 9, dan 12 merupakan kelas akhir program. Pilih keputusan kelulusan sesuai hasil penetapan; tidak ada kelas tujuan kenaikan otomatis.</p> : <p className="text-sm text-muted-foreground">Cukup pilih keputusan. Jika naik kelas, kelas tujuan terisi otomatis berdasarkan kelas pada rapor ini.</p>}
                {details.promotion === 'naik' && <div className="rounded-lg bg-muted/50 p-3 text-sm"><span>{promotionRules.completion ? 'Kelas tujuan pada isian lama' : 'Naik ke kelas'}: </span><output aria-label="Kelas tujuan kenaikan" className="font-semibold">{details.nextClass || promotionRules.nextClass || '—'}</output>
                  {!promotionRules.completion && details.nextClass && details.nextClass !== promotionRules.nextClass && !locked(studentId) && <div className="mt-2 space-y-2"><p className="text-muted-foreground">Tujuan lama tetap tersimpan. Kelas tujuan otomatis untuk rapor ini adalah {promotionRules.nextClass}.</p><Button size="sm" variant="outline" onClick={() => { setDetails({ ...details, nextClass: promotionRules.nextClass }); setPromotionEdited(true); markEdited() }}>Gunakan kelas tujuan otomatis</Button></div>}
                </div>}
                {promotionRules.completion && ['naik', 'tinggal'].includes(details.promotion) && !locked(studentId) && <p className="text-sm text-amber-700">Keputusan lama tetap tersimpan. Sebelum finalisasi, pilih Lulus atau Belum lulus untuk kelas akhir program.</p>}
              </div>}
              <section id="report-extras" tabIndex={-1} className="space-y-3 rounded-xl border p-4" aria-label="Ekstrakurikuler siswa">
                <h4 className="font-semibold">Ekstrakurikuler</h4>
                {config.extrasEnabled === false ? <p className="text-sm text-muted-foreground">Ekstrakurikuler tidak diaktifkan untuk kelas dan semester ini. Pengaturannya ada pada tab Pengaturan. Isian lama tetap tersimpan.</p> : <>
                  <p className="text-sm text-muted-foreground">Tambahkan kegiatan yang diikuti siswa, lalu isi keterangan perkembangannya. Siswa yang tidak mengikuti kegiatan boleh dikosongkan.</p>
                  {details.extras.length === 0 && <p className="text-sm">Belum ada kegiatan untuk siswa ini.</p>}
                  {details.extras.map((extra, i) => <div key={i} className="space-y-2 rounded-lg bg-muted/40 p-3">
                    <div className="flex items-center justify-between gap-2"><Label htmlFor={'extra-name-' + i}>Kegiatan {i + 1}</Label><Button variant="ghost" aria-label={'Hapus ekstrakurikuler ' + (i + 1)} onClick={() => { setDetails({ ...details, extras: details.extras.filter((_, j) => i !== j) }); markEdited() }}>Hapus</Button></div>
                    {config.extraActivities?.length ? <Select id={'extra-name-' + i} aria-label={'Nama ekstrakurikuler ' + (i + 1)} value={extra.name} onChange={e => { setDetails({ ...details, extras: details.extras.map((v, j) => i === j ? { ...v, name: e.target.value } : v) }); markEdited() }}><option value="">Pilih kegiatan...</option>{extra.name && !config.extraActivities.includes(extra.name) && <option value={extra.name}>{extra.name} (isian sebelumnya)</option>}{config.extraActivities.map(name => <option key={name} value={name} disabled={details.extras.some((v, j) => j !== i && v.name === name)}>{name}</option>)}</Select> : <Input id={'extra-name-' + i} aria-label={'Nama ekstrakurikuler ' + (i + 1)} maxLength={100} placeholder="Contoh: Pramuka" value={extra.name} onChange={e => { setDetails({ ...details, extras: details.extras.map((v, j) => i === j ? { ...v, name: e.target.value } : v) }); markEdited() }} />}
                    <Label htmlFor={'extra-description-' + i}>Keterangan perkembangan</Label><textarea id={'extra-description-' + i} aria-label={'Keterangan ekstrakurikuler ' + (i + 1)} className={textClass} maxLength={1000} placeholder="Contoh: Aktif mengikuti latihan dan mampu bekerja sama dalam regu." value={extra.description} onChange={e => { setDetails({ ...details, extras: details.extras.map((v, j) => i === j ? { ...v, description: e.target.value } : v) }); markEdited() }} /><p className="text-right text-xs text-muted-foreground">{extra.description.length}/1.000 karakter</p>
                  </div>)}
                  <Button variant="outline" disabled={details.extras.length >= 10} onClick={() => { setDetails({ ...details, extras: [...details.extras, { name: '', description: '' }] }); markEdited() }}>Tambah ekstrakurikuler</Button>
                </>}
              </section>
              <Button disabled={busy || !dirty} onClick={() => void saveCurrent(false, 'form').catch(() => {})}>Simpan catatan</Button>
            </fieldset>}
            {extraTab && <Button disabled={busy} onClick={() => goTo('rapor', 'report-print-checklist')}>Periksa rapor siswa</Button>}
            {!extraTab && canManage && !isArchived && <div id="report-status" tabIndex={-1} className="space-y-2 rounded-lg border p-3">
              {wali && <h4 className="font-semibold">Finalisasi dan publikasi</h4>}
              <p className="text-sm text-muted-foreground">{reportStatus === 'draft' || reportStatus === 'ready' ? wali ? 'Finalisasi mengunci isian. Setelah itu, terbitkan rapor agar orang tua bisa membukanya.' : 'Periksa isian wajib, lalu langsung finalkan rapor.' : reportStatus === 'final' ? 'Setelah terbit, rapor bisa dibuka oleh orang tua.' : 'Rapor sudah tersedia untuk orang tua. Gunakan tombol cetak untuk membuat PDF.'}</p>
              <div className="flex flex-wrap gap-2">
                {nextStatus && <Button disabled={busy || hasChanges || nextStatus === 'final' && doc.issues?.length > 0} onClick={() => void run(() => updateReportStatus(nextStatus))}>{reportStatusActionLabels[nextStatus]}</Button>}
                {reportStatus === 'ready' && <Button variant="outline" disabled={busy || hasChanges} onClick={() => void run(() => updateReportStatus('draft'))}>Kembalikan ke draf</Button>}
              </div>
            </div>}
          </Card>}
        </>}
      </>}
      {tab === 'leger' && <Card className="space-y-3 overflow-auto p-4">{wali && <h3 className="font-semibold">Leger · Rekap nilai seluruh siswa</h3>}<div className="flex gap-2"><Button disabled={busy} onClick={() => void run(async () => setLedger(await request('/rapor-sumatif/leger?' + qs, token)))}>Muat leger</Button><Button variant="outline" disabled={busy} onClick={() => void run(() => exportLedger('xlsx'))}>Unduh Excel</Button><Button variant="outline" disabled={busy} onClick={() => void run(() => exportLedger('pdf'))}>Unduh PDF</Button></div><table className="w-full text-sm"><thead><tr><th>Nama</th>{config.subjects.map(m => <th key={m.mapelId} className="p-2">{m.name}</th>)}<th>Jumlah</th><th>Peringkat</th></tr></thead><tbody>{ledger.map(row => <tr key={row.student.id} className="border-t"><td className="p-2">{row.student.nama}</td>{row.subjects.map(m => <td key={m.mapelId} className="p-2 text-center">{m.score ?? '—'}</td>)}<td>{row.total ?? '—'}</td><td>{row.rank ?? '—'}</td></tr>)}</tbody></table></Card>}
      {tab === 'pengaturan' && <>
        <Card id="report-config" tabIndex={-1} className="space-y-4 p-4"><h3 className="font-bold">Identitas dan cetak rapor</h3><p className="text-sm text-muted-foreground">Lembar rapor semester 1 ditandatangani orang tua/wali dan wali kelas. Semester 2 ditambah tanda tangan Kepala PKBM tersendiri di bagian paling akhir tengah, di bawah orang tua/wali dan wali kelas.</p>{settingsLocked && <div role="status" className="space-y-2 rounded-lg border border-amber-300 bg-amber-50 p-3 text-sm text-amber-950"><strong>Pengaturan kelas dikunci</strong><p>Identitas dan pengaturan ekstrakurikuler dikunci karena sudah ada rapor final atau terbit. Wali kelas atau admin dapat membuka revisi rapor yang terkait untuk mengoreksi data tersebut.</p><Button variant="outline" disabled={busy} onClick={() => leave(() => { setStudentId(records.find(r => ['final', 'published'].includes(r.status))?.studentId || ''); setTab('rapor') })}>Lihat rapor yang terkunci</Button></div>}<p className="text-sm text-muted-foreground">Kolom bertanda Wajib harus lengkap sebelum finalisasi. Draf pengaturan dapat disimpan bertahap.</p><fieldset disabled={settingsDisabled || settingsLocked} className="grid gap-3 sm:grid-cols-2">{[['program', 'Program'], ['phase', 'Fase'], ['city', 'Tempat penetapan'], ['date', 'Tanggal rapor'], ['teacher', 'Nama wali kelas'], ['teacherNip', 'NIP wali kelas'], ['principal', 'Nama kepala PKBM'], ['principalNip', 'NIP kepala PKBM']].map(([key, label]) => { const mandatory = key === 'date' || key === 'teacher' || key === 'principal' && semester === 'Genap'; return <div key={key}><Label htmlFor={'report-config-' + key}>{label} {mandatory ? <span className="text-xs font-semibold text-primary">Wajib</span> : key.endsWith('Nip') ? <span className="text-xs text-muted-foreground">Opsional</span> : null}</Label><Input id={'report-config-' + key} disabled={key === 'date' && config.globalDate} className={mandatory ? requiredClass : undefined} required={mandatory} aria-required={mandatory} aria-label={label} type={key === 'date' ? 'date' : 'text'} value={String(config[key as keyof Config] || '')} onChange={e => { setConfig({ ...config, [key]: e.target.value }); markEdited() }} />{key === 'date' && config.globalDate && <p className="mt-1 text-xs text-muted-foreground">Ditetapkan admin untuk semua kelas dan rombel semester ini.</p>}</div> })}
          <div><Label>Tanda tangan kepala PKBM (semester 2, opsional, PNG)</Label><Input aria-label="Gambar tanda tangan kepala PKBM" type="file" accept="image/png" onChange={e => { const file = e.target.files?.[0]; if (!file) return; if (file.size > 300000) { toast.error('Gambar maksimal 300 KB'); return }; const reader = new FileReader(); const targetScope = qs; reader.onload = () => { if (scopeRef.current !== targetScope || activeTabRef.current !== 'pengaturan') return; setConfig(current => current ? { ...current, principalSignature: String(reader.result) } : current); markEdited() }; reader.readAsDataURL(file) }} />{config.principalSignature && <Button variant="ghost" onClick={() => { setConfig({ ...config, principalSignature: '' }); markEdited() }}>Hapus gambar tanda tangan</Button>}</div>
          </fieldset>
          <fieldset disabled={settingsDisabled || settingsLocked} className="space-y-2" aria-labelledby="report-subject-names">
            <h4 id="report-subject-names" className="font-semibold">Nama mata pelajaran di rapor rombel ini</h4>
            <p className="text-sm text-muted-foreground">Urutan dan kelompok di PDF mengikuti pengaturan <strong>Urutan mapel semua kelas</strong> yang ditetapkan admin.</p>
            <div className="grid gap-2 sm:grid-cols-2">{config.subjects.map((m, i) => <Input key={m.mapelId} aria-label={'Nama cetak ' + m.name} value={m.name} onChange={e => {
                setConfig({ ...config, subjects: config.subjects.map((v, j) => i === j ? { ...v, name: e.target.value } : v) }); markEdited()
              }} />)}</div>
          </fieldset>
          <fieldset disabled={settingsDisabled || settingsLocked}>
          <section className="space-y-3 rounded-xl border p-4 sm:col-span-2" aria-label="Pengaturan ekstrakurikuler kelas">
            <h4 className="font-semibold">Ekstrakurikuler kelas ini</h4><p className="text-sm text-muted-foreground">Berlaku hanya untuk kelas, tahun ajaran, dan semester yang dipilih. Keterangan diisi per siswa pada Pemeriksaan &amp; cetak.</p>
            <label className="flex items-center gap-2"><input type="checkbox" checked={config.extrasEnabled !== false} onChange={e => { setConfig({ ...config, extrasEnabled: e.target.checked }); markEdited() }} />Kelas ini memiliki ekstrakurikuler</label>
            {config.extrasEnabled !== false && <><p className="text-sm">Daftar kegiatan menjadi pilihan saat mengisi rapor siswa. Jika daftar kosong, nama kegiatan dapat ditulis langsung per siswa.</p>{(config.extraActivities || []).map((name, i) => <div key={i} className="flex gap-2"><Input aria-label={'Kegiatan kelas ' + (i + 1)} maxLength={100} placeholder="Contoh: Pramuka, Seni Tari, Futsal" value={name} onChange={e => { setConfig({ ...config, extraActivities: config.extraActivities!.map((v, j) => i === j ? e.target.value : v) }); markEdited() }} /><Button variant="ghost" aria-label={'Hapus kegiatan kelas ' + (i + 1)} onClick={() => { setConfig({ ...config, extraActivities: config.extraActivities!.filter((_, j) => i !== j) }); markEdited() }}>Hapus</Button></div>)}<Button variant="outline" disabled={(config.extraActivities?.length || 0) >= 20} onClick={() => { setConfig({ ...config, extraActivities: [...(config.extraActivities || []), ''] }); markEdited() }}>Tambah kegiatan kelas</Button></>}
          </section>
          </fieldset>
          <Button disabled={settingsDisabled || busy || !canSaveForm} onClick={() => void saveCurrent(false, 'form').catch(() => {})}>Simpan pengaturan</Button>
        </Card>
      </>}
      {tab === 'impor' && isAdmin && <Card className="space-y-4 p-4"><h3 className="font-bold">Impor workbook semester lalu</h3><p className="text-sm">Pilih kelas dan semester tujuan di atas. Data baru disimpan setelah pencocokan dan konfirmasi. Data yang sudah ada tidak ditimpa.</p><Input aria-label="Workbook rapor" type="file" accept=".xlsm,.xlsx" disabled={busy} onChange={e => void run(() => upload(e.target.files?.[0]))} />
        {importData && <><p className="text-sm">Sumber: {importData.preview.source?.year || 'tahun tidak dicantumkan'} · Semester {importData.preview.source?.semester || '—'} · Kelas {importData.preview.source?.class || '—'}</p><p>{importData.preview.students.length} siswa · {importData.preview.subjects.length} sheet mapel</p>{importData.preview.issues.map((v, i) => <p className="text-red-700" key={i}>{v}</p>)}<div className="space-y-2">{importData.preview.students.map(s => <div key={s.row} className="grid gap-2 sm:grid-cols-2"><span>{s.name} · NIS {s.nis} · NISN {s.nisn}</span><Select value={importStudents[s.row] || ''} onChange={e => setImportStudents({ ...importStudents, [s.row]: e.target.value })}><option value="">Cocokkan siswa...</option><option value="skip">Lewati siswa ini</option>{importData.students.map(pd => <option key={pd.id} value={pd.id}>{pd.nama} · {pd.nis}</option>)}</Select></div>)}</div><div className="space-y-2">{importData.preview.subjects.map(s => <div key={s.sheet}><Label>{s.sheet} · {s.labels.length} CP</Label><Select value={importSubjects[s.sheet] || ''} onChange={e => setImportSubjects({ ...importSubjects, [s.sheet]: e.target.value })}><option value="">Cocokkan mapel...</option><option value="skip">Lewati sheet ini</option>{importData.subjects.map(mp => <option key={mp.mapelId} value={mp.mapelId}>{mp.name}</option>)}</Select>{s.issues.map((v, i) => <p key={i} className="text-sm text-red-700">{v}</p>)}</div>)}</div><Button disabled={busy || dirty} onClick={() => void run(async () => { await request('/rapor-sumatif/import/' + importData.id + '/confirm?' + qs, token, 'POST', { revision: period.revision, students: importStudents, subjects: importSubjects }); setImportData(null); await refreshPeriod(); toast.success('Data historis berhasil diimpor') })}>Konfirmasi dan simpan impor</Button></>}
      </Card>}
    </>}
    </>}
    {identityId && <StudentIdentitySheet key={identityId} studentId={identityId} token={token} onClose={() => setIdentityId('')} />}
    {suggestion && <div role="dialog" aria-modal="true" aria-label="Tinjau saran AI" className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"><Card className="max-h-[calc(100dvh-2rem)] w-full max-w-xl space-y-4 overflow-y-auto p-5">
      <p className="text-xs">{suggestionQueue.length + 1} saran menunggu tinjauan</p><h3 className="font-bold">Tinjau saran AI · {students.find(s => s.id === suggestion.studentId)?.nama}</h3>
      {suggestion.field && <NarrativeProgress label={`${narrativeLabel[suggestion.field]} ${students.find(s => s.id === suggestion.studentId)?.nama || ''}`.trim()} complete />}
      {suggestion.field !== 'growth' && <><Label>Capaian yang dikuasai</Label><textarea aria-label="Capaian yang dikuasai" className={textClass} maxLength={2000} value={suggestion.strength} onChange={e => setSuggestion({ ...suggestion, strength: e.target.value })} /></>}
      {suggestion.field !== 'strength' && suggestion.growth !== undefined && <><Label>Penguatan</Label><textarea aria-label="Penguatan" className={textClass} maxLength={2000} value={suggestion.growth} onChange={e => setSuggestion({ ...suggestion, growth: e.target.value })} /></>}
      <p className="text-xs text-muted-foreground">Periksa isinya sebelum menerapkan. Deskripsi draf disimpan otomatis setelah diterapkan.</p><div className="flex gap-2"><Button onClick={() => {
        changeNarrative(suggestion.studentId, {
          ...(suggestion.field === 'growth' ? {} : { strength: suggestion.strength, strengthSource: 'ai' }),
          ...(suggestion.field === 'strength' || suggestion.growth === undefined ? {} : { growth: suggestion.growth, growthSource: 'ai' }),
        })
        setSuggestion(suggestionQueue[0] || null); setSuggestionQueue(rows => rows.slice(1))
      }}>Terapkan pada draf</Button><Button variant="outline" onClick={() => { setSuggestion(null); setSuggestionQueue([]) }}>Batal</Button></div>
    </Card></div>}
    {previewURL && <div role="dialog" aria-modal="true" aria-label="Pratinjau cetak rapor" className="fixed inset-0 z-50 flex flex-col bg-background p-4"><div className="mb-3 flex flex-wrap items-center gap-3">
      <div className="mr-auto"><strong>Pratinjau PDF</strong><p className="text-sm text-muted-foreground">Gunakan ikon printer di pratinjau atau unduh PDF untuk dicetak.</p></div>
      <a href={previewURL} download={previewName} className="inline-flex items-center gap-2 rounded-lg bg-primary px-4 py-2 text-primary-foreground"><Download className="size-4" aria-hidden="true" /> Unduh PDF</a><Button className="ml-auto" variant="outline" onClick={() => setPreviewURL('')}>Tutup</Button></div><iframe title="PDF rapor" src={previewURL} className="w-full flex-1 rounded-lg border" /></div>}
  </div>
}
