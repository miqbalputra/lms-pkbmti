import { writeFile } from 'node:fs/promises'
import { expect, test } from '@playwright/test'
import { saveFixtureGradeCP } from './report-grade-cp-fixture'

test('input rapor menjaga nilai dan deskripsi saat dua pengguna menyimpan', async ({ page, request, context }) => {
  test.skip(process.env.E2E_RAPOR_ISOLATED !== '1', 'Requires a fresh in-memory report fixture.')
  test.setTimeout(60_000)
  expect(await (await request.get('/__report-audit')).json()).toMatchObject({ isolated: true, storage: 'memory' })
  await context.addInitScript(() => localStorage.setItem('pkbmti-lms-install-prompt:last-dismissed-at', String(Date.now())))
  await page.goto('/')
  await page.getByPlaceholder('Masukkan username atau email').fill('admin')
  await page.getByPlaceholder('Masukkan password').fill('Admin123')
  const login = page.waitForResponse(r => r.url().endsWith('/api/auth/login') && r.request().method() === 'POST')
  await page.getByRole('button', { name: 'Masuk', exact: true }).click()
  const { accessToken } = await (await login).json()
  const headers = { Authorization: 'Bearer ' + accessToken }
  const otherLogin = await request.post('/api/auth/login', { data: { login: 'guru-rapor', password: 'Guru12345' } })
  expect(otherLogin.status()).toBe(200)
  const otherHeaders = { Authorization: 'Bearer ' + (await otherLogin.json()).accessToken }

  const menu = page.getByRole('navigation', { name: 'Menu aplikasi', exact: true })
  await menu.getByRole('link', { name: 'Nilai Kompetensi', exact: true }).click()
  await page.getByRole('link', { name: 'Buka Input Nilai Rapor', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Input Nilai Rapor', exact: true })).toBeVisible()
  const kelas = page.getByLabel('Kelas rapor')
  const mapel = page.getByLabel('Mata pelajaran rapor')
  const selectMapel = async () => {
    await kelas.selectOption({ label: 'Kelas 1 R' })
    await mapel.selectOption({ label: 'Bahasa Indonesia' })
  }
  await selectMapel()
  await expect(page.getByText('CP belum tersedia untuk Bahasa Indonesia · Semester Ganjil.')).toBeVisible()
  await expect(page.getByText('Belum ada penyusun CP aktif untuk mapel ini.')).toBeVisible()
  const classId = await kelas.inputValue()
  const mapelId = await mapel.inputValue()
  const qs = '?kelasId=' + classId + '&semester=Ganjil'
  const path = '/api/rapor-sumatif/grid' + qs + '&mapelId=' + mapelId
  await saveFixtureGradeCP(request, accessToken, classId, mapelId, ['membaca kata', 'menulis kalimat'])
  await page.reload()
  await selectMapel()
  const semester = page.getByLabel('Semester rapor')
  await semester.selectOption('Genap')
  await mapel.selectOption({ label: 'Bahasa Indonesia' })
  await expect(page.getByText('CP belum tersedia untuk Bahasa Indonesia · Semester Genap.')).toBeVisible()
  await expect(page.getByText('Guru penyusun CP · Tutor Rapor')).toBeVisible()
  await semester.selectOption('Ganjil')
  await mapel.selectOption({ label: 'Bahasa Indonesia' })

  const studentA = page.getByLabel('Siswa A CP 1', { exact: true })
  const studentB = page.getByLabel('Siswa B CP 1', { exact: true })
  await expect(studentA).toHaveValue('')
  const grid = await (await request.get(path, { headers })).json()
  const idA = grid.students.find((s: { nama: string }) => s.nama === 'Siswa A').id
  const idB = grid.students.find((s: { nama: string }) => s.nama === 'Siswa B').id
  const narrative = { studentId: idB, strength: 'Deskripsi lama yang ditulis guru.', growth: 'Penguatan lama.' }
  async function saveFromOtherUser(values: { studentId: string; value: number }[], narratives = [] as typeof narrative[]) {
    const data = await (await request.get(path, { headers: otherHeaders })).json()
    const result = await request.put(path, {
      headers: otherHeaders,
      data: { revision: data.period.revision, cps: data.cps, scores: values.map(row => ({ ...row, cpId: data.cps[0].id })), narratives },
    })
    expect(result.status(), await result.text()).toBe(200)
  }
  const choose = page.locator('#report-grid-conflicts')
  await saveFromOtherUser([{ studentId: idB, value: 74 }], [narrative])
  await studentA.fill('87')
  await expect(studentB).toHaveValue('74')
  await expect(choose).toHaveCount(0)
  await expect(page.getByLabel('Capaian Siswa B', { exact: true })).toHaveValue(narrative.strength)

  await saveFromOtherUser([{ studentId: idA, value: 93 }])
  await studentA.fill('89')
  await expect(choose.getByText('Isian Anda · 89')).toBeVisible()
  await expect(choose.getByText('Data terbaru · 93')).toBeVisible()
  await choose.getByRole('button', { name: 'Pakai data terbaru' }).click()
  await expect(studentA).toHaveValue('93')

  await saveFromOtherUser([{ studentId: idA, value: 95 }])
  await studentA.fill('91')
  await expect(choose.getByText('Data terbaru · 95')).toBeVisible()
  await choose.getByRole('button', { name: 'Pakai isian saya' }).click()
  await expect(page.getByRole('button', { name: 'Simpan nilai', exact: true })).toBeDisabled()
  const saved = await (await request.get(path, { headers })).json()
  expect(saved.scores).toEqual(expect.arrayContaining([expect.objectContaining({ studentId: idA, value: 91 }), expect.objectContaining({ studentId: idB, value: 74 })]))
  expect(saved.narratives).toContainEqual(expect.objectContaining(narrative))

  // The review is available in the same period, with an explicit partial score and draft export.
  await page.getByRole('button', { name: 'Periksa rapor siswa', exact: true }).click()
  await page.getByLabel('Peserta didik rapor').selectOption({ label: 'Siswa A · Draf' })
  await expect(page.getByText('1 dari 2 CP terisi', { exact: true })).toBeVisible()
  const printing = page.waitForResponse(r => r.url().includes('/rapor-sumatif/print?'))
  await page.getByRole('button', { name: 'Pratinjau draf', exact: true }).click()
  const pdf = await printing
  expect(pdf.status()).toBe(200)
  expect(pdf.headers()['content-disposition']).toContain('draf-rapor-rapor.pdf')
  await expect(page.getByRole('link', { name: 'Unduh PDF draf', exact: true })).toBeVisible()
  if (process.env.E2E_REPORT_OUTPUT) await writeFile(process.env.E2E_REPORT_OUTPUT + '/sample-draf-rapor.pdf', await pdf.body())
  await page.getByRole('button', { name: 'Tutup', exact: true }).click()
  await page.getByRole('button', { name: 'Siap diperiksa', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Finalkan rapor', exact: true })).toBeDisabled()
})
