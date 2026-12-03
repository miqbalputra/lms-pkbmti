import { expect, test, type Page } from '@playwright/test'

async function signIn(page: Page, username: string, password: string) {
  await page.addInitScript(() => localStorage.setItem('pkbmti-lms-install-prompt:last-dismissed-at', String(Date.now())))
  await page.goto('/')
  await page.getByPlaceholder('Masukkan username atau email').fill(username)
  await page.getByPlaceholder('Masukkan password').fill(password)
  const login = page.waitForResponse(response => response.url().endsWith('/api/auth/login') && response.request().method() === 'POST')
  await page.getByRole('button', { name: 'Masuk', exact: true }).click()
  await expect(page).toHaveURL(/dashboard/)
  return (await (await login).json()).accessToken as string
}

test('admin mengaktifkan CP khusus dan guru Pokjar menyusun CP dari daftar nilai', async ({ page, browser, baseURL, request }) => {
  test.skip(process.env.E2E_RAPOR_ISOLATED !== '1', 'Requires the in-memory report browser harness.')
  expect(await (await request.get('/__report-audit')).json()).toMatchObject({ isolated: true, storage: 'memory' })
  const adminToken = await signIn(page, 'admin', 'Admin123')
  const headers = { Authorization: `Bearer ${adminToken}` }
  const classes = await (await request.get('/api/rapor-sumatif/classes', { headers })).json()
  const { tahunAjaranId, waliKelasId } = classes.find((row: { namaRombel: string }) => row.namaRombel === 'R')
  const pokjars = await (await request.get('/api/pokjar', { headers })).json()
  const pokjar = pokjars.find((row: { tipe: string }) => row.tipe === 'binaan')
  const newClass = await request.post('/api/kelas', { headers, data: { jenjang: 2, namaRombel: 'P', tahunAjaranId, pokjarId: pokjar.id, waliKelasId } })
  expect(newClass.ok(), await newClass.text()).toBe(true)
  const { id: kelasId } = await newClass.json()
  const newMapel = await request.post('/api/mapel', { headers, data: { namaMapel: 'Bahasa Arab Pokjar Uji', kodeMapel: 'ARB-PKJ', isActive: true } })
  expect(newMapel.ok(), await newMapel.text()).toBe(true)
  const { id: mapelId } = await newMapel.json()
  const link = await request.put(`/api/kelas/${kelasId}/mapel`, { headers, data: { mapelIds: [mapelId] } })
  expect(link.status(), await link.text()).toBe(204)

  await page.goto('/rapor')
  await page.getByRole('button', { name: 'Penugasan CP', exact: true }).click()
  await page.getByLabel('Cakupan CP', { exact: true }).selectOption(pokjar.id)
  await page.getByLabel('Jenjang', { exact: true }).selectOption('2')
  await page.getByLabel('Mata pelajaran CP', { exact: true }).selectOption(mapelId)
  const teachers = page.getByLabel('Guru penyusun CP', { exact: true })
  await expect(teachers.getByRole('option', { name: 'Tutor Mapel Rapor', exact: true })).toHaveCount(0)
  await teachers.selectOption({ label: 'Tutor Rapor' })
  await page.getByRole('button', { name: 'Aktifkan CP khusus Pokjar', exact: true }).click()
  await expect(page.getByText('Penugasan tersimpan.', { exact: true })).toBeVisible()

  const teacherContext = await browser.newContext({ baseURL })
  try {
    const teacher = await teacherContext.newPage()
    await signIn(teacher, 'wali-rapor', 'Guru12345')
    await teacher.goto('/rapor')
    await teacher.getByLabel('Kelas rapor').selectOption(kelasId)
    await teacher.getByRole('button', { name: 'Nilai & deskripsi', exact: true }).click()
    await teacher.getByLabel('Mata pelajaran rapor').selectOption(mapelId)
    await expect(teacher.getByText('CP khusus Pokjar belum tersedia untuk Bahasa Arab Pokjar Uji · Semester Ganjil.')).toBeVisible()
    await teacher.getByRole('button', { name: 'Tambah CP 1', exact: true }).click()
    await expect(teacher.getByLabel('Cakupan CP')).toHaveValue(pokjar.id)
    await teacher.getByLabel('CP 1', { exact: true }).fill('Membaca kosakata sesuai modul Pokjar')
    await expect(teacher.getByText('Tersimpan otomatis.', { exact: true })).toBeVisible()
    await teacher.getByRole('button', { name: 'Kembali ke nilai per rombel', exact: true }).click()
    await expect(teacher.getByText('membaca kosakata sesuai modul Pokjar', { exact: true })).toBeVisible()
  } finally {
    await teacherContext.close()
  }
})
