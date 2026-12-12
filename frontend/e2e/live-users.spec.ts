import { expect, test, type Page } from '@playwright/test'

test('admin can switch monitoring on, see a teacher, and switch it off', async ({ page, browser, request }) => {
  test.skip(process.env.E2E_RAPOR_ISOLATED !== '1', 'Requires the isolated LMS browser harness.')
  expect(await (await request.get('/__report-audit')).json()).toMatchObject({ isolated: true, storage: 'memory' })

  async function login(target: Page, username: string, password: string) {
    await target.context().addInitScript(() => localStorage.setItem('pkbmti-lms-install-prompt:last-dismissed-at', String(Date.now())))
    await target.goto('/')
    await target.getByPlaceholder('Masukkan username atau email').fill(username)
    await target.getByPlaceholder('Masukkan password').fill(password)
    await target.getByRole('button', { name: 'Masuk', exact: true }).click()
    await expect(target).toHaveURL(/dashboard/)
  }

  await login(page, 'admin', 'Admin123')
  const menu = page.getByRole('navigation', { name: 'Menu aplikasi', exact: true })
  await menu.getByRole('link', { name: 'Live User', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Live User', exact: true })).toBeVisible()
  const toggle = page.getByRole('switch', { name: 'Pemantauan Live User' })
  await expect(toggle).not.toBeChecked()
  await expect(page.getByRole('button', { name: 'Muat ulang', exact: true })).toHaveCount(0)

  const teacherContext = await browser.newContext()
  try {
    const teacher = await teacherContext.newPage()
    const stream = teacher.waitForResponse(response => response.url().includes('/api/notifikasi/stream?') && response.ok())
    await login(teacher, 'guru-rapor', 'Guru12345')
    await stream
    await expect(teacher.getByRole('link', { name: 'Live User', exact: true })).toHaveCount(0)
    await toggle.click()
    await expect(toggle).toBeChecked()
    const teacherRow = page.getByRole('row').filter({ hasText: '@guru-rapor' })
    await expect(teacherRow).toBeVisible({ timeout: 12_000 })
    await expect(teacherRow.getByRole('cell', { name: 'Guru', exact: true })).toBeVisible()
    await teacher.close({ runBeforeUnload: true })
    await expect(teacherRow).toHaveCount(0, { timeout: 12_000 })
    await toggle.click()
    await expect(toggle).not.toBeChecked()
    await expect(page.getByRole('heading', { name: 'Pengguna terdeteksi', exact: true })).toHaveCount(0)
  } finally {
    await teacherContext.close()
  }
})
