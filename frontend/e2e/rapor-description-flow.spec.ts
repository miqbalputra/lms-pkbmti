import { readFileSync } from 'node:fs'
import { expect, test } from '@playwright/test'
import { saveFixtureGradeCP } from './report-grade-cp-fixture'

test.use({ serviceWorkers: 'block' })

test('CP descriptions: 1/4/5 boundaries, server parity, and stored tutor text', async ({ page, request, context }) => {
  test.skip(process.env.E2E_RAPOR_ISOLATED !== '1', 'Requires a fresh TestReportBrowserServer in-memory fixture.')
  test.setTimeout(60_000)
  expect(await (await request.get('/__report-audit')).json()).toMatchObject({ isolated: true, storage: 'memory' })
  await page.route('**/api/rapor-sumatif/ai/settings', route => route.request().method() === 'GET'
    ? route.fulfill({ json: { provider: 'compatible', model: 'test-model', compatibleConfigured: true, endpoint: 'https://model.example.test/v1' } })
    : route.continue())
  await context.addInitScript(() => localStorage.setItem('pkbmti-lms-install-prompt:last-dismissed-at', String(Date.now())))
  const cases = JSON.parse(readFileSync(new URL('../../backend/cmd/server/testdata/report_narrative_cases.json', import.meta.url), 'utf8'))
  const example = cases.find((row: { name: string }) => row.name === 'five CP selects two each')
  await page.goto('/')
  await page.getByPlaceholder('Masukkan username atau email').fill('admin')
  await page.getByPlaceholder('Masukkan password').fill('Admin123')
  const loginResponse = page.waitForResponse(response => response.url().endsWith('/api/auth/login') && response.request().method() === 'POST')
  await page.getByRole('button', { name: 'Masuk', exact: true }).click()
  const { accessToken } = await (await loginResponse).json()
  await expect(page).toHaveURL(/dashboard/)
  await page.getByRole('navigation', { name: 'Menu aplikasi', exact: true }).getByRole('link', { name: 'Input Nilai Rapor', exact: true }).click()
  await expect(page.getByLabel('Kelas rapor')).toHaveValue('')
  await page.getByRole('button', { name: 'Bantuan AI', exact: true }).click()
  await expect(page.getByLabel('Kelas rapor')).toHaveCount(0)
  await page.getByLabel('ID model').fill('test-model')
  await page.getByLabel('API key').fill('isolated-test-key')
  const aiSettingsSaved = page.waitForResponse(res => res.url().endsWith('/rapor-sumatif/ai/settings') && res.request().method() === 'PUT')
  await page.getByRole('button', { name: 'Simpan pengaturan AI' }).click()
  expect((await aiSettingsSaved).status()).toBe(200)
  await expect(page.getByLabel('API key')).toHaveValue('')
  await page.getByRole('button', { name: 'Kembali ke rapor', exact: true }).click()
  await expect(page.getByLabel('Kelas rapor')).toHaveValue('')
  async function selectClass() {
    await page.getByLabel('Kelas rapor').selectOption({ label: 'Kelas 1 R' })
    await page.getByLabel('Mata pelajaran rapor').selectOption({ label: 'Bahasa Indonesia' })
  }
  await selectClass()
  const classId = await page.getByLabel('Kelas rapor').inputValue()
  const mapelId = await page.getByLabel('Mata pelajaran rapor').inputValue()
  async function save() {
    const response = page.waitForResponse(res => res.url().includes('/rapor-sumatif/grid?') && res.request().method() === 'PUT')
    await page.getByRole('button', { name: 'Simpan nilai', exact: true }).click()
    expect((await response).status()).toBe(200)
    await expect(page.getByText('Perubahan belum disimpan', { exact: true })).toHaveCount(0)
  }
  await saveFixtureGradeCP(request, accessToken, classId, mapelId, example.labels)
  await page.reload()
  await selectClass()
  for (const [i, value] of (example.values as number[]).entries()) await page.getByLabel(`Siswa A CP ${i + 1}`, { exact: true }).fill(String(value))
  await expect(page.getByLabel('Capaian Siswa A', { exact: true })).toHaveValue(example.strength)
  await expect(page.getByLabel('Penguatan Siswa A', { exact: true })).toHaveValue(example.growth)
  await save()
  const qs = `?kelasId=${classId}&semester=Ganjil&mapelId=${mapelId}`
  const headers = { Authorization: `Bearer ${accessToken}` }
  async function getGrid() {
    const response = await request.get('/api/rapor-sumatif/grid' + qs, { headers })
    expect(response.status()).toBe(200)
    return response.json()
  }
  let grid = await getGrid()
  const studentA = grid.students.find((student: { nama: string }) => student.nama === 'Siswa A')
  const docResponse = await request.get(`/api/rapor-sumatif/document/${studentA.id}${qs}`, { headers })
  expect(docResponse.status()).toBe(200)
  const subject = (await docResponse.json()).document.subjects.find((row: { mapelId: string }) => row.mapelId === mapelId)
  expect(subject).toMatchObject({ strength: example.strength, growth: example.growth, score: 83 })
  const custom = 'Deskripsi manual lama: Ananda sangat baik dalam membaca Indonesia, sesuai catatan tutor.'
  const customGrowth = 'Pendampingan lama tetap disimpan persis.'
  await page.getByRole('button', { name: 'Edit manual Capaian Siswa A', exact: true }).click()
  await page.getByLabel('Capaian Siswa A', { exact: true }).fill(custom)
  await page.getByRole('button', { name: 'Edit manual Penguatan Siswa A', exact: true }).click()
  await page.getByLabel('Penguatan Siswa A', { exact: true }).fill(customGrowth)
  await save()
  await page.reload()
  await selectClass()
  await expect(page.getByLabel('Capaian Siswa A', { exact: true })).toHaveValue(custom)
  await page.getByLabel('Siswa A CP 5', { exact: true }).fill('100')
  await save()
  await expect(page.getByLabel('Capaian Siswa A', { exact: true })).toHaveValue(custom)
  await expect(page.getByLabel('Penguatan Siswa A', { exact: true })).toHaveValue(customGrowth)

  await page.getByRole('button', { name: 'Default Capaian Siswa A', exact: true }).click()
  await expect(page.getByLabel('Capaian Siswa A', { exact: true })).toHaveValue('Ananda menunjukkan penguasaan yang baik dalam hal membaca huruf, suku kata, dan kata dan menggambar benda.')
  await expect(page.getByLabel('Penguatan Siswa A', { exact: true })).toHaveValue(customGrowth)
  grid = await getGrid()
  expect(grid.narratives[0]).toMatchObject({ studentId: studentA.id, strength: custom, growth: customGrowth })
  // Discard the regenerated draft; the old stored text must still return.
  page.once('dialog', dialog => dialog.accept())
  await page.reload()
  await selectClass()
  await expect(page.getByLabel('Capaian Siswa A', { exact: true })).toHaveValue(custom)
  await expect(page.getByLabel('Penguatan Siswa A', { exact: true })).toHaveValue(customGrowth)

  // The fifth CP exists, but its empty score must not make four scored CPs use two per section.
  for (let i = 0; i < 4; i++) await page.getByLabel(`Siswa B CP ${i + 1}`, { exact: true }).fill(String(example.values[i]))
  await expect(page.getByLabel('Capaian Siswa B', { exact: true })).toHaveValue('Ananda menunjukkan penguasaan yang baik dalam hal membaca huruf, suku kata, dan kata.')
  await expect(page.getByLabel('Penguatan Siswa B', { exact: true })).toHaveValue('Perlu peningkatan dalam hal menulis kalimat.')
  await page.getByLabel('Siswa B CP 5', { exact: true }).fill(String(example.values[4]))
  await expect(page.getByLabel('Capaian Siswa B', { exact: true })).toHaveValue(example.strength)
  await expect(page.getByLabel('Penguatan Siswa B', { exact: true })).toHaveValue(example.growth)
  for (let i = 1; i < 5; i++) await page.getByLabel(`Siswa B CP ${i + 1}`, { exact: true }).fill('')
  await expect(page.getByLabel('Capaian Siswa B', { exact: true })).toHaveValue('Ananda menunjukkan penguasaan yang baik dalam hal membaca huruf, suku kata, dan kata.')
  await expect(page.getByLabel('Penguatan Siswa B', { exact: true })).toHaveCount(0)
  for (const [i, value] of [90, 100, 87, 88].entries()) await page.getByLabel(`Siswa B CP ${i + 1}`, { exact: true }).fill(String(value))
  const budiStrength = 'Ananda menunjukkan penguasaan yang baik dalam hal menulis kalimat.'
  await expect(page.getByLabel('Capaian Siswa B', { exact: true })).toHaveValue(budiStrength)
  await expect(page.getByLabel('Penguatan Siswa B', { exact: true })).toHaveCount(0)
  await save()
  grid = await getGrid()
  expect(grid.narratives).toHaveLength(1)
  expect(grid.narratives[0]).toMatchObject({ studentId: studentA.id, strength: custom, growth: customGrowth })
  const studentB = grid.students.find((student: { nama: string }) => student.nama === 'Siswa B')
  const budiResponse = await request.get(`/api/rapor-sumatif/document/${studentB.id}${qs}`, { headers })
  expect(budiResponse.status()).toBe(200)
  expect((await budiResponse.json()).document.subjects).toContainEqual(expect.objectContaining({ mapelId, strength: budiStrength, growth: '', score: 91 }))

  await page.getByRole('button', { name: 'Rentang nilai', exact: true }).click()
  const mathB = page.getByLabel('Batas bawah B Matematika', { exact: true })
  const otherB = page.getByLabel('Batas bawah B Non-Matematika', { exact: true })
  await expect(mathB).toHaveValue('68')
  await expect(otherB).toHaveValue('78')
  await otherB.fill('89')
  const savedConfig = page.waitForResponse(res => res.url().includes('/rapor-sumatif/grade-scales?') && res.request().method() === 'PUT')
  await page.getByRole('button', { name: 'Simpan rentang nilai', exact: true }).click()
  expect((await savedConfig).status()).toBe(200)
  await page.getByRole('button', { name: 'Nilai & deskripsi', exact: true }).click()
  const budiGrowth = 'Perlu peningkatan dalam hal mengenal bilangan.'
  await expect(page.getByLabel('Penguatan Siswa B', { exact: true })).toHaveValue(budiGrowth)
  const updatedBudi = await request.get(`/api/rapor-sumatif/document/${studentB.id}${qs}`, { headers })
  expect(updatedBudi.status()).toBe(200)
  expect((await updatedBudi.json()).document.subjects).toContainEqual(expect.objectContaining({ mapelId, strength: budiStrength, growth: budiGrowth, score: 91 }))

  await page.getByRole('button', { name: 'Rentang nilai', exact: true }).click()
  const scope = page.getByLabel('Terapkan ke', { exact: true })
  const saveRules = page.getByRole('button', { name: 'Simpan rentang nilai', exact: true })
  await scope.selectOption('selected')
  await expect(saveRules).toBeDisabled()
  await page.getByRole('checkbox', { name: /^Kelas 1 S/ }).check()
  await otherB.fill('81')
  async function applyRules() {
    const saved = page.waitForResponse(res => res.url().includes('/rapor-sumatif/grade-scales?') && res.request().method() === 'PUT')
    await saveRules.click()
    const response = await saved
    expect(response.status()).toBe(200)
    return (await response.json()).updated
  }
  expect(await applyRules()).toBe(1)
  await expect(otherB).toHaveValue('89')
  await page.getByLabel('Kelas rapor').selectOption({ label: 'Kelas 1 S' })
  await expect(otherB).toHaveValue('81')

  // Open bulk settings straight from the landing view with no rombel selected.
  await page.reload()
  await page.getByRole('button', { name: 'Rentang nilai', exact: true }).click()
  await expect(page.getByLabel('Kelas rapor')).toHaveValue('')
  await expect(scope).toHaveValue('all')
  await expect(otherB).toHaveValue('78')
  await otherB.fill('83')
  expect(await applyRules()).toBeGreaterThanOrEqual(2)
  await expect(otherB).toHaveValue('83')
  await expect(page.getByLabel('Kelas rapor')).toHaveValue('')

  await page.getByLabel('Kelas rapor').selectOption({ label: 'Kelas 1 R' })
  await expect(otherB).toHaveValue('83')
  await page.getByLabel('Kelas rapor').selectOption({ label: 'Kelas 1 S' })
  await expect(otherB).toHaveValue('83')

  await page.getByRole('button', { name: 'Nilai & deskripsi', exact: true }).click()
  await selectClass()
  const beforeAI = await getGrid()
  const aiStrength = 'Ananda membaca dengan lancar dan memahami isi teks.'
  let attempts = 0
  let releaseFirstResponse = () => {}
  const firstResponse = new Promise<void>(resolve => { releaseFirstResponse = resolve })
  await page.route('**/api/rapor-sumatif/ai/suggest?*', async route => {
    attempts += 1
    if (attempts === 1) await firstResponse
    if (attempts === 2) {
      await route.fulfill({ status: 503, json: { error: 'Layanan AI sementara tidak tersedia.' } })
      return
    }
    await route.fulfill({
      json: { strength: aiStrength, growth: 'Saran ini tidak boleh mengganti penguatan.', revision: beforeAI.period.revision },
    })
  })
  const aiButton = page.getByRole('button', { name: 'Generate AI Capaian Siswa A', exact: true })
  const progress = page.getByRole('progressbar', { name: 'Progres AI Capaian Siswa A', exact: true })
  await aiButton.click()
  try {
    await expect(aiButton).toBeDisabled()
    await expect(progress).toBeVisible()
    await expect.poll(async () => Number(await progress.getAttribute('aria-valuenow'))).toBeGreaterThan(0)
    await expect(progress).not.toHaveAttribute('aria-valuenow', '100')
  } finally {
    releaseFirstResponse()
  }
  const reviewDialog = page.getByRole('dialog', { name: 'Tinjau saran AI' })
  await expect(reviewDialog.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '100')
  await page.getByRole('button', { name: 'Batal', exact: true }).click()
  await expect(page.getByLabel('Capaian Siswa A', { exact: true })).toHaveValue(custom)
  await aiButton.click()
  await expect(page.getByRole('alert').filter({ hasText: 'Layanan AI sementara tidak tersedia.' })).toBeVisible()
  await expect(progress).toHaveCount(0)
  const retryAI = page.getByRole('button', { name: 'Coba lagi Generate AI Capaian Siswa A', exact: true })
  await expect(retryAI).toHaveText('Coba lagi')
  await expect(page.getByLabel('Capaian Siswa A', { exact: true })).toHaveValue(custom)
  await retryAI.click()
  await expect(reviewDialog.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '100')
  await expect(reviewDialog.getByLabel('Penguatan', { exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Terapkan pada draf' }).click()
  await save()
  expect((await getGrid()).narratives).toContainEqual(expect.objectContaining({
    studentId: studentA.id, strength: aiStrength, strengthSource: 'ai', growth: customGrowth,
  }))
  await page.getByRole('button', { name: 'Default Capaian Siswa A', exact: true }).click()
  await save()
  const afterDefault = await getGrid()
  expect(afterDefault.narratives).toContainEqual(expect.objectContaining({
    studentId: studentA.id, strength: aiStrength, strengthSource: 'default', growth: customGrowth,
  }))
  expect(afterDefault.scores).toEqual(beforeAI.scores)

  await page.getByRole('button', { name: 'Pemeriksaan & cetak', exact: true }).click()
  await page.getByLabel('Peserta didik rapor').selectOption(studentA.id)
  await page.getByRole('button', { name: 'Edit manual Capaian Bahasa Indonesia', exact: true }).click()
  await expect(page.getByLabel('Capaian Siswa A', { exact: true })).toBeEditable()
})
