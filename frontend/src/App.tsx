import { Component, type ReactNode, useCallback, useEffect, useRef, useState, lazy, Suspense } from 'react'
import {
  Bell,
  CalendarCheck,
  CalendarClock,
  Contrast,
  School,
  Type,
  UserCheck,
  Users,
} from 'lucide-react'
import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { SessionRouter } from './components/SessionRouter'
import { UnsavedChangesProvider } from './context/UnsavedChanges'
import { Alert, AlertDescription } from './components/ui/alert'
import { Card, CardContent } from './components/ui/card'
import { Button } from './components/ui/button'
import { Toaster } from './components/ui/sonner'
import { AppShell } from './components/layout/AppShell'
import { NAV_ITEMS } from './components/layout/nav'
import { QuickActions } from './components/layout/PageContext'
import { LoginView } from './pages/Login'
import { InstallPrompt } from './components/InstallPrompt'
import { TutorEmailPrompt } from './components/TutorEmailPrompt'
import { GuruTaskReminder } from './components/GuruTaskReminder'
import { refreshSession, request, setOnTokenRefreshed, setOnUnauthorized } from './lib/api'
import { PAGE_IDS, pathFor, pathsFor } from './lib/router'
import { formatWibDate } from './lib/wib'
import { useLivePresence } from './lib/useLivePresence'
import { useAccessibility, type FontScale } from './context/AccessibilityContext'

class ErrorBoundary extends Component<{ children: ReactNode }, { error: string | null }> {
  state = { error: null as string | null }
  static getDerivedStateFromError(err: unknown) {
    return { error: err instanceof Error ? err.message : String(err) }
  }
  render() {
    if (this.state.error) {
      const failedToLoadPage = /dynamically imported module|importing a module script failed|unable to preload css/i.test(this.state.error)
      return (
        <div className="p-6">
          <div className="rounded-md bg-destructive/10 border border-destructive/30 p-4">
            <p className="text-sm font-medium text-destructive">{failedToLoadPage ? 'Berkas halaman gagal dimuat. Muat ulang untuk mengambil versi terbaru.' : 'Terjadi kesalahan saat menampilkan halaman.'}</p>
            {!import.meta.env.PROD && <p className="text-xs text-muted-foreground mt-1">{this.state.error}</p>}
            <button className="text-xs underline mt-2" onClick={() => failedToLoadPage ? window.location.reload() : this.setState({ error: null })}>{failedToLoadPage ? 'Muat ulang halaman' : 'Coba lagi'}</button>
          </div>
        </div>
      )
    }
    return this.props.children
  }
}

// Code-splitting: semua halaman kerja di-lazy-load agar bundle awal ringan.
// Tiap halaman jadi chunk terpisah yang baru diunduh saat pertama dibuka.
const Accounts = lazy(() => import('./Accounts').then((m) => ({ default: m.Accounts })))
const AttendanceWorkspace = lazy(() => import('./Attendance').then((m) => ({ default: m.AttendanceWorkspace })))
const AuditLogs = lazy(() => import('./AuditLogs').then((m) => ({ default: m.AuditLogs })))
const LiveUsersView = lazy(() => import('./pages/LiveUsersView').then((m) => ({ default: m.LiveUsersView })))
const ClassSubjects = lazy(() => import('./ClassSubjects').then((m) => ({ default: m.ClassSubjects })))
const MasterData = lazy(() => import('./MasterData').then((m) => ({ default: m.MasterData })))
const Nilai = lazy(() => import('./Nilai').then((m) => ({ default: m.Nilai })))
const PengaturanNilai = lazy(() => import('./PengaturanNilai').then((m) => ({ default: m.PengaturanNilai })))
const PromotionWizard = lazy(() => import('./Promotion').then((m) => ({ default: m.PromotionWizard })))
const ScheduleSettings = lazy(() => import('./ScheduleSettings').then((m) => ({ default: m.ScheduleSettings })))
const ArchiveView = lazy(() => import('./OperationalViews').then((m) => ({ default: m.ArchiveView })))
const AssignmentsView = lazy(() => import('./OperationalViews').then((m) => ({ default: m.AssignmentsView })))
const ClassesView = lazy(() => import('./OperationalViews').then((m) => ({ default: m.ClassesView })))
const StudentsView = lazy(() => import('./OperationalViews').then((m) => ({ default: m.StudentsView })))
const BukuKelasView = lazy(() => import('./pages/BukuKelasView').then((m) => ({ default: m.BukuKelasView })))
const JurnalMengajarView = lazy(() => import('./pages/JurnalMengajarView').then((m) => ({ default: m.JurnalMengajarView })))
const PerkembanganBelajarView = lazy(() => import('./pages/PerkembanganBelajarView').then((m) => ({ default: m.PerkembanganBelajarView })))
const KelasVirtualView = lazy(() => import('./pages/KelasVirtualView').then((m) => ({ default: m.KelasVirtualView })))
const MateriView = lazy(() => import('./pages/MateriView').then((m) => ({ default: m.MateriView })))
const RppView = lazy(() => import('./pages/RppView').then((m) => ({ default: m.RppView })))
const PeminjamanBuku = lazy(() => import('./pages/PeminjamanBuku').then((m) => ({ default: m.PeminjamanBuku })))
const PengumumanView = lazy(() => import('./pages/PengumumanView').then((m) => ({ default: m.PengumumanView })))
const RekapBuku = lazy(() => import('./pages/RekapBuku').then((m) => ({ default: m.RekapBuku })))
const TugasView = lazy(() => import('./pages/TugasView').then((m) => ({ default: m.TugasView })))
const UjianView = lazy(() => import('./pages/UjianView').then((m) => ({ default: m.UjianView })))
const BankSoalView = lazy(() => import('./pages/BankSoalView').then((m) => ({ default: m.BankSoalView })))
const SertifikatView = lazy(() => import('./pages/SertifikatView').then((m) => ({ default: m.SertifikatView })))
const KartuPelajarView = lazy(() => import('./pages/KartuPelajarView').then((m) => ({ default: m.KartuPelajarView })))
const PerilakuView = lazy(() => import('./pages/PerilakuView').then((m) => ({ default: m.PerilakuView })))
const RaporView = lazy(() => import('./pages/RaporView').then((m) => ({ default: m.RaporView })))
const SumberNilaiView = lazy(() => import('./pages/SumberNilaiView').then((m) => ({ default: m.SumberNilaiView })))
const ModulBelajarView = lazy(() => import('./pages/ModulBelajarView').then((m) => ({ default: m.ModulBelajarView })))
const KompetensiView = lazy(() => import('./pages/KompetensiView').then((m) => ({ default: m.KompetensiView })))
const NilaiKompetensiView = lazy(() => import('./pages/NilaiKompetensiView').then((m) => ({ default: m.NilaiKompetensiView })))
const LaporanView = lazy(() => import('./pages/LaporanView').then((m) => ({ default: m.LaporanView })))
const ImportView = lazy(() => import('./pages/ImportView').then((m) => ({ default: m.ImportView })))
const TutorDocumentsView = lazy(() => import('./pages/TutorDocumentsView').then((m) => ({ default: m.TutorDocumentsView })))
const SuratSiswaView = lazy(() => import('./pages/SuratSiswaView').then((m) => ({ default: m.SuratSiswaView })))
const IdentitasSiswaView = lazy(() => import('./pages/IdentitasSiswaView').then((m) => ({ default: m.IdentitasSiswaView })))
const RelasiOrangTua = lazy(() => import('./pages/RelasiOrangTua').then((m) => ({ default: m.RelasiOrangTua })))
const BackupView = lazy(() => import('./pages/BackupView').then((m) => ({ default: m.BackupView })))
const UjianOnlineView = lazy(() => import('./pages/UjianOnlineView').then((m) => ({ default: m.UjianOnlineView })))
const UjianMonitorView = lazy(() => import('./pages/UjianMonitorView').then((m) => ({ default: m.UjianMonitorView })))
const SimulasiView = lazy(() => import('./pages/SimulasiView').then((m) => ({ default: m.SimulasiView })))
const SimulasiPreviewView = lazy(() => import('./pages/SimulasiView').then((m) => ({ default: m.SimulasiPreviewView })))
const SimulasiSiswaView = lazy(() => import('./pages/SimulasiSiswaView').then((m) => ({ default: m.SimulasiSiswaView })))
const NotifikasiView = lazy(() => import('./pages/NotifikasiView').then((m) => ({ default: m.NotifikasiView })))
const KalenderView = lazy(() => import('./pages/KalenderView').then((m) => ({ default: m.KalenderView })))
const AnalyticsView = lazy(() => import('./pages/AnalyticsView').then((m) => ({ default: m.AnalyticsView })))
const KepatuhanPembelajaranView = lazy(() => import('./pages/KepatuhanPembelajaranView').then((m) => ({ default: m.KepatuhanPembelajaranView })))
const DashboardCharts = lazy(() =>
  import('./DashboardCharts').then((m) => ({ default: m.DashboardCharts }))
)

export type User = { id: string; username: string; role: string; tutorId?: string; pesertaDidikId?: string; email?: string; nama?: string }

function PageFallback() {
  return (
    <div className="grid place-items-center py-20 text-sm text-muted-foreground">
      <div className="flex items-center gap-2 font-medium">
        <div className="h-4 w-4 rounded-full border-2 border-primary border-t-transparent animate-spin" />
        Memuat halaman...
      </div>
    </div>
  )
}

// Access-token TTL dapat berbeda antar environment (misalnya 5 menit di
// produksi, 15 menit di lokal). Jadwal refresh harus mengikuti klaim `exp`,
// bukan interval tetap, agar sesi username/password tidak habis lebih dahulu.
function refreshDelayForAccessToken(token: string) {
  try {
    const encoded = token.split('.')[1]
    if (!encoded) throw new Error('JWT payload missing')
    const padded = encoded.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(encoded.length / 4) * 4, '=')
    const payload = JSON.parse(atob(padded)) as { exp?: unknown }
    const expiresAt = Number(payload.exp) * 1000
    if (!Number.isFinite(expiresAt) || expiresAt <= 0) throw new Error('JWT exp missing')
    // Sisakan satu menit untuk respons jaringan. Jika token sudah sangat dekat
    // dengan kedaluwarsa, tunggu minimum 5 detik supaya tidak membuat loop.
    return Math.max(5_000, expiresAt - Date.now() - 60_000)
  } catch {
    // Fallback aman untuk token lama/non-JWT; request terpusat tetap akan
    // melakukan refresh ulang ketika menerima 401.
    return 10 * 60 * 1000
  }
}

export default function App() {
  const [token, setToken] = useState('')
  const [user, setUser] = useState<User | null>(null)
  const [ready, setReady] = useState(false)
  const [tutorAccountOpen, setTutorAccountOpen] = useState(false)
  const leaveLivePresence = useLivePresence(token, user?.id)

  useEffect(() => {
    void refreshSession()
      .then((r) => {
        setToken(r.accessToken)
        setUser(r.user as User)
      })
      .catch(() => undefined)
      .finally(() => setReady(true))
  }, [])

  const handleLogout = useCallback(() => {
    leaveLivePresence()
    void request('/auth/logout', token, 'POST').catch(() => undefined)
    setToken('')
    setUser(null)
    setTutorAccountOpen(false)
  }, [token, leaveLivePresence])

  useEffect(() => {
    setOnTokenRefreshed((session) => {
      setToken(session.accessToken)
      setUser(session.user as User)
    })
    if (token) {
      setOnUnauthorized(handleLogout)
    } else {
      setOnUnauthorized(null)
    }
    return () => {
      setOnUnauthorized(null)
      setOnTokenRefreshed(null)
    }
  }, [handleLogout, token])

  // Keep-alive mengikuti `exp` token (bukan asumsi 15 menit). refreshSession
  // bersifat single-flight sehingga beberapa request/tab tidak merotasi cookie
  // yang sama secara bersamaan.
  useEffect(() => {
    if (!token) return
    let retryTimer: ReturnType<typeof setTimeout> | undefined
    const timer = setTimeout(() => {
      void refreshSession()
        .then((r) => {
          setToken(r.accessToken)
          setUser(r.user as User)
        })
        // Keep the current session on a transient network error. A later API
        // call will retry refresh; retry shortly as well because a token may
        // use a TTL shorter than the historical fixed 10-minute interval.
        .catch(() => {
          retryTimer = setTimeout(() => {
            void refreshSession()
              .then((r) => {
                setToken(r.accessToken)
                setUser(r.user as User)
              })
              .catch(() => undefined)
          }, 30_000)
        })
    }, refreshDelayForAccessToken(token))

    return () => {
      clearTimeout(timer)
      if (retryTimer) clearTimeout(retryTimer)
    }
  }, [token])

  const isCBTSSOLaunch = window.location.pathname === '/cbt-sso/launch'

  return (
    <>
      <InstallPrompt />
      {!ready ? (
        <div className="grid min-h-screen place-items-center bg-background text-sm text-muted-foreground">
          <div className="flex items-center gap-2 font-medium">
            <div className="h-4 w-4 rounded-full border-2 border-primary border-t-transparent animate-spin" />
            Memulihkan sesi aman...
          </div>
        </div>
      ) : !token || !user ? (
        <>
          <Toaster position="top-right" />
          <LoginView
            onLogin={(t, u) => {
              setToken(t)
              setUser(u)
            }}
            requestFn={request}
          />
        </>
      ) : isCBTSSOLaunch ? (
        <CBTSSOLaunch token={token} />
      ) : user.role === 'siswa' ? (
        <>
          <Toaster position="top-right" />
          <AccessibilityFloatingControls />
          <Suspense fallback={<PageFallback />}>
          <SimulasiSiswaView token={token} onLogout={handleLogout} />
          </Suspense>
        </>
      ) : window.location.pathname.startsWith('/simulasi/preview/') ? (
        <>
          <Toaster position="top-right" />
          <Suspense fallback={<PageFallback />}>
            <SimulasiPreviewView token={token} />
          </Suspense>
        </>
      ) : (
        <SessionRouter><UnsavedChangesProvider>
          <Toaster position="top-right" />
          <AuthenticatedApp
            user={user}
            token={token}
            onLogout={handleLogout}
            onOpenTutorAccount={() => setTutorAccountOpen(true)}
          />
          <GuruTaskReminder token={token} user={user} />
          <TutorEmailPrompt
            token={token}
            user={user}
            required={user.role === 'guru' && !String(user.email || '').trim()}
            open={tutorAccountOpen || (user.role === 'guru' && !String(user.email || '').trim())}
            onOpenChange={setTutorAccountOpen}
            onSaved={(email) => {
              setUser((current) => (current ? { ...current, email } : current))
              setTutorAccountOpen(false)
            }}
          />
        </UnsavedChangesProvider></SessionRouter>
      )}
    </>
  )
}

function CBTSSOLaunch({ token }: { token: string }) {
  const [error, setError] = useState('')
  const started = useRef(false)
  useEffect(() => {
    if (started.current) return
    started.current = true
    const state = new URLSearchParams(window.location.search).get('state') || ''
    if (!state) {
      setError('Permintaan masuk CBT tidak lengkap. Mulai kembali dari menu CBT di LMS.')
      return
    }
    void request('/auth/cbt-sso/ticket', token, 'POST', { state })
      .then((result: { ticket: string }) => {
        const { ticket } = result
        const destination = `https://ujian.pkbmtunasilmu.sch.id/sso/callback#ticket=${encodeURIComponent(ticket)}`
        window.location.replace(destination)
      })
      .catch((reason) => setError(reason instanceof Error ? reason.message : 'Sesi LMS tidak dapat diteruskan ke CBT.'))
  }, [token])
  return <main className="grid min-h-screen place-items-center bg-background p-4"><section className="w-full max-w-lg rounded-2xl border bg-card p-6 text-center shadow-sm"><div className="mx-auto mb-4 h-8 w-8 animate-spin rounded-full border-2 border-primary border-t-transparent" role="status" aria-label="Memverifikasi akun"/><h1 className="text-xl font-bold">Menghubungkan akun LMS ke CBT</h1><p className="mt-2 text-sm text-muted-foreground">Identitas dan peran diperiksa oleh LMS. Password tidak dikirim ke aplikasi CBT.</p>{error && <div role="alert" className="mt-4 rounded-xl border border-destructive/40 bg-destructive/5 p-3 text-sm text-destructive">{error}<a className="mt-3 inline-block font-semibold underline" href="/">Kembali ke LMS</a></div>}</section></main>
}

function CBTLaunchRedirect() {
  const destination = 'https://ujian.pkbmtunasilmu.sch.id/sso/start'
  useEffect(() => { window.location.assign(destination) }, [])
  return <section className="mx-auto max-w-2xl rounded-2xl border bg-card p-6"><h1 className="text-xl font-bold">Membuka CBT & Asesmen</h1><p className="mt-2 text-sm text-muted-foreground">Sesi LMS akan digunakan untuk masuk ke CBT dengan aman.</p><a className="mt-4 inline-flex min-h-11 items-center rounded-xl bg-primary px-4 font-semibold text-primary-foreground" href={destination}>Lanjut ke CBT</a></section>
}

function AccessibilityFloatingControls() {
  const { fontScale, highContrast, setFontScale, setHighContrast } = useAccessibility()
  return <details className="fixed bottom-4 right-3 z-[100] text-slate-900" style={{ fontSize: '1rem' }}>
    <summary className="grid min-h-11 min-w-11 cursor-pointer list-none place-items-center rounded-full border bg-white p-2 shadow-lg outline-none focus-visible:ring-2 focus-visible:ring-primary dark:bg-slate-900 dark:text-white" aria-label="Pengaturan tampilan aksesibilitas"><Type className="h-5 w-5" /></summary>
    <div className="mt-2 w-64 rounded-2xl border bg-white p-3 shadow-xl dark:bg-slate-900 dark:text-white">
      <p className="text-xs font-bold uppercase tracking-wide text-primary">Tampilan</p>
      <div className="mt-2 grid grid-cols-4 gap-1">{([1, 1.1, 1.25, 1.5] as FontScale[]).map((scale) => <button key={scale} type="button" onClick={() => setFontScale(scale)} aria-pressed={fontScale === scale} className={`min-h-11 rounded-lg border text-xs font-semibold ${fontScale === scale ? 'border-primary bg-primary/10 text-primary' : 'border-slate-200'}`}>{Math.round(scale * 100)}%</button>)}</div>
      <button type="button" onClick={() => setHighContrast(!highContrast)} className="mt-3 flex min-h-11 w-full items-center gap-2 rounded-lg border px-3 text-left text-sm"><Contrast className="h-4 w-4" />Kontras tinggi<span className="ml-auto text-xs">{highContrast ? 'Aktif' : 'Mati'}</span></button>
    </div>
  </details>
}

// Navigasi berbasis router: setiap halaman punya path sendiri (lihat lib/router),
// jadi URL berubah & halaman bisa dibuka/dibagikan langsung lewat link.
function AuthenticatedApp({
  user,
  token,
  onLogout,
  onOpenTutorAccount,
}: {
  user: User
  token: string
  onLogout: () => void
  onOpenTutorAccount: () => void
}) {
  const location = useLocation()
  const readOnly = user.role !== 'admin'
  const attendanceReadOnly = user.role === 'kepala_sekolah'

  return (
    <AppShell
      user={user}
      token={token}
      onLogout={onLogout}
      onOpenTutorAccount={onOpenTutorAccount}
    >
      <Suspense fallback={<PageFallback />}>
        <ErrorBoundary key={location.pathname}>
          <Routes>
            {PAGE_IDS.flatMap((id) =>
              pathsFor(id).map((path) => (
                <Route
                  key={path}
                  path={path}
                  element={
                    <Workspace
                      page={id}
                      token={token}
                      user={user}
                      readOnly={readOnly}
                      attendanceReadOnly={attendanceReadOnly}
                    />
                  }
                />
              ))
            )}
            <Route path="*" element={<Navigate to={pathFor('dashboard')} replace />} />
          </Routes>
        </ErrorBoundary>
      </Suspense>
    </AppShell>
  )
}

function Workspace({
  page,
  token,
  user,
  readOnly,
  attendanceReadOnly,
}: {
  page: string
  token: string
  user: User
  readOnly: boolean
  attendanceReadOnly: boolean
}) {
  const menuItem = NAV_ITEMS.find(item => item.id === page)
  if (menuItem && !menuItem.roles.includes(user.role)) return <Restricted />
  if (page === 'dashboard') return <Dashboard token={token} role={user.role} />
  if (page === 'arsip') return <ArchiveView token={token} />
  if (page === 'kenaikan-kelas') return readOnly ? <Restricted /> : <PromotionWizard token={token} />
  if (page === 'akun') return readOnly ? <Restricted /> : <Accounts token={token} />
  if (page === 'pengaturan-jadwal') return readOnly ? <Restricted /> : <ScheduleSettings token={token} />
  if (page === 'audit-log') return readOnly ? <Restricted /> : <AuditLogs token={token} />
  if (page === 'live-users') return user.role === 'admin' ? <LiveUsersView token={token} currentUserId={user.id} /> : <Restricted />
  if (page === 'kelas-mapel') return readOnly ? <Restricted /> : <ClassSubjects token={token} />
  if (page === 'kelas') return <ClassesView token={token} readOnly={readOnly} />
  if (page === 'peserta-didik') return <StudentsView token={token} readOnly={readOnly} user={user} />
  if (page === 'relasi-orang-tua') return <RelasiOrangTua token={token} readOnly={readOnly} />
  if (page === 'penugasan') return <AssignmentsView token={token} readOnly={readOnly} />
  if (page === 'presensi') return <AttendanceWorkspace token={token} readOnly={attendanceReadOnly} userName={user?.username} />
  if (page === 'nilai') return <Nilai token={token} readOnly={user.role === 'kepala_sekolah'} isAdmin={user.role === 'admin'} />
  if (page === 'pengaturan-nilai') return readOnly ? <Restricted /> : <PengaturanNilai token={token} />
  if (page === 'buku-kelas') return readOnly ? <Restricted /> : <BukuKelasView token={token} readOnly={readOnly} />
  if (page === 'peminjaman-buku') return user.role === 'guru' ? <PeminjamanBuku token={token} readOnly={false} user={user} /> : <Restricted />
  if (page === 'rekap-buku') return <RekapBuku token={token} />
  if (page === 'pengumuman') return <PengumumanView token={token} user={user} readOnly={user.role !== 'admin' && user.role !== 'guru'} />
  if (page === 'jurnal-mengajar') return <JurnalMengajarView token={token} user={user} readOnly={user.role !== 'admin' && user.role !== 'guru'} />
  if (page === 'perkembangan-belajar') return <PerkembanganBelajarView token={token} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'tugas') return <TugasView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'materi') return <MateriView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'rpp') return <RppView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'kelas-virtual') return <KelasVirtualView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'bank-soal') return <SimulasiView token={token} user={user} />
  if (page === 'cbt') return user.role === 'admin' || user.role === 'guru' || user.role === 'kepala_sekolah' ? <CBTLaunchRedirect /> : <Restricted />
  if (page === 'bank-soal-ujian') return user.role === 'admin' || user.role === 'guru' || user.role === 'kepala_sekolah'
    ? <BankSoalView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
    : <Restricted />
  if (page === 'ujian') return <UjianView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'sertifikat') return <SertifikatView token={token} readOnly={user.role !== 'admin'} />
  if (page === 'kartu-pelajar') return <KartuPelajarView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'perilaku') return <PerilakuView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'rapor') return <RaporView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'sumber-nilai') return <SumberNilaiView token={token} readOnly={user.role !== 'admin'} />
  if (page === 'modul-belajar') return <ModulBelajarView token={token} readOnly={user.role !== 'admin'} />
  if (page === 'kompetensi') return user.role === 'guru' ? <KompetensiView token={token} user={user} readOnly={false} /> : <Restricted />
  if (page === 'nilai-kompetensi') return <NilaiKompetensiView token={token} user={user} readOnly={user.role === 'kepala_sekolah'} />
  if (page === 'laporan') return <LaporanView token={token} role={user.role} />
  if (page === 'import') return user.role === 'admin' || user.role === 'guru' ? <ImportView token={token} user={user} /> : <Restricted />
  if (page === 'dokumen-tutor') return user.role === 'admin' || user.role === 'guru' ? <TutorDocumentsView token={token} role={user.role} /> : <Restricted />
  if (page === 'surat-siswa') return user.role === 'admin' ? <SuratSiswaView token={token} /> : <Restricted />
  if (page === 'identitas-siswa') return user.role === 'admin' ? <IdentitasSiswaView token={token} /> : <Restricted />
  if (page === 'backup') return user.role === 'admin' ? <BackupView token={token} /> : <Restricted />
  if (page === 'ujian-online') return <UjianOnlineView token={token} />
  if (page === 'ujian-monitor') return <UjianMonitorView token={token} />
  if (page === 'simulasi') return <SimulasiView token={token} user={user} />
  if (page === 'notifikasi') return <NotifikasiView token={token} />
  if (page === 'kalender') return <KalenderView token={token} readOnly={user.role === 'kepala_sekolah' || user.role === 'guru'} />
  if (page === 'analytics') return <AnalyticsView token={token} />
  if (page === 'kepatuhan-pembelajaran') return user.role === 'admin' || user.role === 'kepala_sekolah' ? <KepatuhanPembelajaranView token={token} user={user} /> : <Restricted />
  if (page === 'portal-ortu') {
    return <Card className="space-y-3 p-5"><h1 className="text-xl font-bold">Portal Orang Tua</h1><p>Halaman masuk orang tua dibuka pada tab baru. Akun staf Anda tetap terbuka di sini.</p><a href="/orangtua" target="_blank" rel="noopener noreferrer" className="inline-flex min-h-11 items-center rounded-lg bg-primary px-4 text-primary-foreground">Buka Portal Orang Tua</a></Card>
  }
  return <MasterData resource={page} token={token} readOnly={readOnly} />
}

function Restricted() {
  return (
    <Alert>
      <AlertDescription>Akses ini hanya tersedia untuk Admin.</AlertDescription>
    </Alert>
  )
}

function Dashboard({ token, role }: { token: string; role: string }) {
  const [data, setData] = useState<Record<string, unknown>>({})
  const [tutorsCount, setTutorsCount] = useState<number>(0)
  const [loading, setLoading] = useState<boolean>(true)
  const [loadError, setLoadError] = useState('')
  const [reloadKey, setReloadKey] = useState(0)

  useEffect(() => {
    const ctrl = new AbortController()
    setLoading(true)
    setLoadError('')
    Promise.all([
      request('/dashboard', token, 'GET', undefined, ctrl.signal)
        .then(setData)
        .catch(() => {
          setLoadError('Dashboard belum dapat dimuat. Periksa koneksi, lalu coba lagi.')
        }),
      (role === 'guru' ? Promise.resolve([]) : request('/tutor', token, 'GET', undefined, ctrl.signal))
        .then((res) => {
          if (Array.isArray(res)) setTutorsCount(res.length)
        })
        .catch(() => setTutorsCount(0)),
    ])
      .finally(() => setLoading(false))
    return () => ctrl.abort()
  }, [token, role, reloadKey])

  const upcomingEvents = (data.upcomingEvents as { id: string; judul: string; jenis: string; tanggal_mulai: string; tanggal_selesai: string }[]) || []
  const unreadNotif = Number(data.unreadNotif) || 0

  const kpis = [
    {
      label: 'Peserta Didik Aktif',
      value: Number(data.pesertaDidik) || 0,
      icon: Users,
    },
    {
      label: 'Rombel Terdaftar',
      value: Number(data.kelas) || 0,
      icon: School,
    },
    {
      label: 'Tutor Terdaftar',
      value: tutorsCount,
      icon: UserCheck,
    },
    {
      label: 'Kehadiran Tercatat',
      value: Number(data.hadir) || 0,
      icon: CalendarCheck,
    },
    {
      label: 'Notifikasi Belum Dibaca',
      value: unreadNotif,
      icon: Bell,
    },
    {
      label: 'Acara Mendatang',
      value: upcomingEvents.length,
      icon: CalendarClock,
    },
  ].filter(kpi => role !== 'guru' || kpi.label !== 'Tutor Terdaftar')

  const eventColors: Record<string, string> = {
    ujian: 'bg-orange-100 text-orange-700',
    libur: 'bg-red-100 text-red-700',
    kegiatan: 'bg-blue-100 text-blue-700',
    ppdb: 'bg-green-100 text-green-700',
  }

  return (
    <div className="space-y-6">
      <QuickActions role={role} />
      {loadError && (
        <Alert variant="destructive" className="flex items-center justify-between gap-3">
          <AlertDescription>{loadError}</AlertDescription>
          <Button variant="outline" size="sm" onClick={() => setReloadKey((value) => value + 1)}>
            Coba lagi
          </Button>
        </Alert>
      )}
      {/* Stat Cards Grid */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 md:gap-6">
        {loading
          ? Array.from({ length: 6 }).map((_, i) => (
              <Card key={i} className="rounded-2xl border border-border bg-card p-6 shadow-2xs">
                <div className="h-12 w-12 bg-muted animate-pulse rounded-full" />
                <div className="h-8 w-20 bg-muted animate-pulse rounded mt-4" />
                <div className="h-4 w-28 bg-muted animate-pulse rounded mt-2" />
              </Card>
            ))
          : kpis.map((kpi) => {
              const Icon = kpi.icon
              return (
                <Card
                  key={kpi.label}
                  className="rounded-2xl border border-border bg-card p-6 shadow-2xs transition-all hover:shadow-md"
                >
                  <div className="flex h-12 w-12 items-center justify-center rounded-full bg-secondary/80 text-primary shadow-xs">
                    <Icon className="h-6 w-6" />
                  </div>
                  <div className="mt-4 flex items-end justify-between">
                    <div>
                      <h4 className="text-2xl md:text-3xl font-extrabold text-foreground tracking-tight">
                        {kpi.value}
                      </h4>
                      <span className="text-xs font-semibold text-muted-foreground block mt-0.5">
                        {kpi.label}
                      </span>
                    </div>
                  </div>
                </Card>
              )
            })}
      </div>

      {/* Upcoming Events Section */}
      {!loading && upcomingEvents.length > 0 && (
        <Card className="rounded-2xl border border-border bg-card shadow-2xs">
          <div className="px-6 py-4 border-b border-border/60">
            <div className="flex items-center gap-2.5">
              <div className="p-2 rounded-xl bg-primary/10 text-primary">
                <CalendarClock className="h-4 w-4" />
              </div>
              <div>
                <h3 className="text-base font-bold text-foreground">Acara Mendatang (30 Hari)</h3>
                <p className="text-xs text-muted-foreground">Kalender akademik yang akan datang</p>
              </div>
            </div>
          </div>
          <CardContent className="p-4">
            <div className="space-y-2">
              {upcomingEvents.map((evt) => (
                <div
                  key={evt.id}
                  className="flex items-center justify-between rounded-xl border border-border/60 px-4 py-3 hover:bg-muted/50 transition-colors"
                >
                  <div className="flex items-center gap-3">
                    <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-semibold ${eventColors[evt.jenis] || 'bg-gray-100 text-gray-700'}`}>
                      {evt.jenis}
                    </span>
                    <span className="text-sm font-medium text-foreground">{evt.judul}</span>
                  </div>
                  <span className="text-xs text-muted-foreground whitespace-nowrap">
                    {formatWibDate(evt.tanggal_mulai)}
                    {evt.tanggal_selesai && evt.tanggal_selesai !== evt.tanggal_mulai && (
                      <> — {formatWibDate(evt.tanggal_selesai)}</>
                    )}
                  </span>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      )}

      {/* Charts */}
      <Suspense
        fallback={
          <Card className="rounded-2xl border p-6">
            <CardContent className="p-6 text-sm text-muted-foreground">
              Memuat grafik...
            </CardContent>
          </Card>
        }
      >
        <DashboardCharts
          perPokjar={(data.perPokjar as { label: string; total: number }[]) || []}
          perKelas={(data.perKelas as { label: string; total: number }[]) || []}
          perRombel={(data.perRombel as { label: string; lakiLaki: number; perempuan: number; total: number }[]) || []}
          jenisKelamin={(data.jenisKelamin as { label: string; total: number }[]) || []}
          loading={loading}
        />
      </Suspense>
    </div>
  )
}
