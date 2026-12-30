import { expect, test, type Browser, type Page } from '@playwright/test'

type DemoRole = 'Karyawan' | 'Teknisi' | 'Admin'

async function loginAs(browser: Browser, role: DemoRole, viewport = { width: 1280, height: 860 }): Promise<Page> {
  const context = await browser.newContext({ viewport })
  const page = await context.newPage()
  await page.goto('/masuk')
  await expect(page.getByText('Ini demo. Data di-reset setiap malam.')).toBeVisible()
  await page.getByRole('button', { name: new RegExp(`Masuk sebagai ${role}`) }).click()
  await expect(page.getByRole('button', { name: 'Keluar' })).toBeVisible()
  return page
}

async function reportProblem(page: Page, title: string): Promise<void> {
  await page.getByRole('link', { name: 'Laporkan masalah' }).first().click()
  await page.getByLabel('Apa masalahnya?').fill(title)
  await page.getByLabel('Keterangan').fill('Muncul pesan galat saat membuka aplikasi.')
  await page.getByLabel('Seberapa mendesak?').selectOption('tinggi')
  await page.getByRole('button', { name: 'Kirim laporan' }).click()
  await expect(page.getByRole('heading', { level: 1, name: title })).toBeVisible()
}

test('demo teknisi closes a ticket and karyawan sees it selesai', async ({ browser }) => {
  const title = `Printer macet ${Date.now()}`
  const karyawan = await loginAs(browser, 'Karyawan')
  await reportProblem(karyawan, title)
  const ticketURL = karyawan.url()
  await expect(karyawan.locator('.page-head').getByText('Baru', { exact: true })).toBeVisible()

  const teknisi = await loginAs(browser, 'Teknisi')
  await teknisi.goto('/tiket')
  await teknisi.getByLabel('Cari judul').fill(title)
  await teknisi.getByRole('link', { name: title }).click()
  await expect(teknisi).toHaveURL(ticketURL)
  await teknisi.getByRole('button', { name: 'Tandai selesai' }).click()
  await expect(teknisi.locator('.page-head').getByText('Selesai', { exact: true })).toBeVisible()

  // The karyawan's open page updates live, without a reload.
  await expect(karyawan.locator('.page-head').getByText('Selesai', { exact: true })).toBeVisible()
  await expect(karyawan.getByText(/mengubah status dari Baru ke Selesai/)).toBeVisible()

  await karyawan.getByRole('link', { name: 'PC & tiket saya' }).click()
  const row = karyawan.getByRole('row').filter({ hasText: title })
  await expect(row.getByText('Selesai', { exact: true })).toBeVisible()
})

test('karyawan reports a problem and it appears on teknisi dashboard live', async ({ browser }) => {
  const title = `Outlook tidak bisa dibuka ${Date.now()}`
  const teknisi = await loginAs(browser, 'Teknisi')
  await expect(teknisi.getByRole('heading', { name: 'Ringkasan' })).toBeVisible()
  await expect(teknisi.getByRole('heading', { name: 'Tiket terbaru' })).toBeVisible()
  await expect(teknisi.getByText(title)).toHaveCount(0)

  const karyawan = await loginAs(browser, 'Karyawan')
  await reportProblem(karyawan, title)

  await expect(teknisi.getByRole('link', { name: title })).toBeVisible()
})

test('dashboard usable at 360px', async ({ browser }) => {
  const page = await loginAs(browser, 'Teknisi', { width: 360, height: 740 })
  await expect(page.getByRole('heading', { name: 'Peta perangkat' })).toBeVisible()
  await expect(page.getByRole('link', { name: /PC-KEU-01/ }).first()).toBeVisible()

  const overflow = () => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(await overflow()).toBeLessThanOrEqual(0)

  for (const name of ['Perangkat', 'Tiket']) {
    await page.getByRole('navigation', { name: 'Menu utama' }).getByRole('link', { name }).click()
    await expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
    await expect(page.locator('tbody tr').first()).toBeVisible()
    expect(await overflow()).toBeLessThanOrEqual(0)
  }

  await page.locator('tbody tr a').first().click()
  await expect(page.getByRole('button', { name: 'Tandai selesai' }).or(page.getByRole('button', { name: 'Buka kembali' }))).toBeVisible()
  expect(await overflow()).toBeLessThanOrEqual(0)
})
