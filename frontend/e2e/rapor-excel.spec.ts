import { readFile } from 'node:fs/promises'
import { expect, test, type Page } from '@playwright/test'
import { saveFixtureGradeCP } from './report-grade-cp-fixture'

test('admin mengunci CP dan guru memakai template Excel dari mapel yang dia ampu', async ({ page, request, context, browser, baseURL }) => {
  test.skip(process.env.E2E_RAPOR_ISOLATED !== '1', 'Requires a fresh in-memory report fixture.')
  test.setTimeout(60_000)
  expect(await (await request.get('/__report-audit')).json()).toMatchObject({ isolated: true, storage: 'memory' })
  await context.addInitScript(() => localStorage.setItem('pkbmti-lms-install-prompt:last-dismissed-at', String(Date.now())))
  async function login(actor: Page, username: string, password: string) {
    await actor.goto('/')
    await actor.getByPlaceholder('Masukkan username atau email').fill(username)
    await actor.getByPlaceholder('Masukkan password').fill(password)
    const response = actor.waitForResponse(r => r.url().endsWith('/api/auth/login') && r.request().method() === 'POST')
    await actor.getByRole('button', { name: 'Masuk', exact: true }).click()
    const { accessToken } = await (await response).json()
    await expect(actor).toHaveURL(/dashboard/)
    return accessToken
  }
  async function openScores(actor: Page) {
    await actor.getByRole('navigation', { name: 'Menu aplikasi', exact: true }).getByRole('link', { name: 'Input Nilai Rapor', exact: true }).click()
    await actor.getByLabel('Kelas rapor').selectOption({ label: 'Kelas 1 R' })
    await actor.getByLabel('Mata pelajaran rapor').selectOption({ label: 'Bahasa Indonesia' })
  }

  const token = await login(page, 'admin', 'Admin123')
  await openScores(page)
  const panel = page.getByRole('region', { name: 'Input nilai dari Excel' })
  const lock = panel.getByRole('button', { name: 'Kunci CP semua mapel', exact: true })
  await expect(lock).toBeDisabled()
  await expect(panel.getByText('CP belum lengkap di Bahasa Indonesia.')).toBeVisible()
  const kelas = await page.getByLabel('Kelas rapor').inputValue()
  const mapel = await page.getByLabel('Mata pelajaran rapor').inputValue()
  await saveFixtureGradeCP(request, token, kelas, mapel, ['membaca cerita pendek', 'menulis kalimat'])
  await panel.getByRole('button', { name: 'Cek ulang status CP', exact: true }).click()
  await expect(lock).toBeEnabled()
  await expect(panel.getByRole('button', { name: 'Unduh template Excel', exact: true })).toHaveCount(0)
  await lock.click()
  await expect(panel.getByText('CP semua mapel sudah dikunci admin.')).toBeVisible()

  const teacherContext = await browser.newContext({ baseURL })
  try {
    await teacherContext.addInitScript(() => localStorage.setItem('pkbmti-lms-install-prompt:last-dismissed-at', String(Date.now())))
    const teacher = await teacherContext.newPage()
    await login(teacher, 'guru-rapor', 'Guru12345')
    await openScores(teacher)
    const teacherPanel = teacher.getByRole('region', { name: 'Input nilai dari Excel' })
    await expect(teacherPanel.getByRole('button', { name: /kunci CP semua mapel|Buka kunci CP/i })).toHaveCount(0)
    const downloaded = teacher.waitForEvent('download')
    await teacherPanel.getByRole('button', { name: 'Unduh template Excel', exact: true }).click()
    const file = await downloaded
    expect(file.suggestedFilename()).toMatch(/\.xlsx$/)
    const workbook = { name: file.suggestedFilename(), mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', buffer: await readFile(await file.path()) }
    const fileInput = teacherPanel.getByLabel('Template yang sudah diisi', { exact: true })
    const upload = teacherPanel.getByRole('button', { name: 'Unggah dan simpan nilai', exact: true })
    await fileInput.setInputFiles(workbook)
    await upload.click()
    await expect(teacher.getByText('Tidak ada perubahan nilai dari template.', { exact: true })).toBeVisible()

    await panel.getByRole('button', { name: 'Buka kunci CP', exact: true }).click()
    await expect(panel.getByText('Admin perlu mengunci ulang CP semua mapel.', { exact: true })).toBeVisible()
    await fileInput.setInputFiles(workbook)
    await upload.click()
    await expect(teacher.getByRole('alert').filter({ hasText: 'Template sudah tidak berlaku' })).toBeVisible()
    await expect(teacherPanel.getByRole('button', { name: 'Unduh template Excel', exact: true })).toHaveCount(0)
  } finally {
    await teacherContext.close()
  }
})
