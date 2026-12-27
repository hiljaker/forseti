import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

import { credentials, loginAsRole } from "./helpers";

async function fillLoginForm(page: import("@playwright/test").Page, email: string, password: string): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("Slug organisasi").fill(credentials.organizationSlug);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Masuk" }).click();
}

test.describe("registrasi dan onboarding", () => {
  test("daftar workspace baru, selesaikan onboarding, dan tidak muncul lagi setelah reload", async ({
    page,
  }) => {
    const suffix = Date.now().toString(36);
    const email = `owner-${suffix}@example.test`;

    await page.goto("/register");
    await expect(page.getByRole("heading", { name: "Daftar", exact: true })).toBeVisible();
    await page.getByLabel("Nama organisasi").fill(`Workspace ${suffix}`);
    await page.getByLabel("Slug organisasi").fill(`ws-${suffix}`);
    await page.getByLabel("Nama Anda").fill("Owner Baru");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill("rahasia-panjang");
    await page.getByRole("button", { name: "Buat workspace" }).click();

    await expect(page).toHaveURL(/\/dashboard$/);
    const tour = page.getByRole("alertdialog");
    await expect(tour).toBeVisible();
    await expect(tour.getByRole("heading", { name: "Selamat datang di FORSETTI" })).toBeVisible();

    const axe = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa"]).analyze();
    const blocking = axe.violations.filter(
      (violation) => violation.impact === "critical" || violation.impact === "serious",
    );
    expect(
      blocking,
      JSON.stringify(
        blocking.map((violation) => ({
          id: violation.id,
          impact: violation.impact,
          nodes: violation.nodes.map((node) => node.target),
        })),
        null,
        2,
      ),
    ).toEqual([]);

    await tour.getByRole("button", { name: "Lanjut" }).click();
    await expect(tour.getByRole("heading", { name: "Papan posisi" })).toBeVisible();
    await tour.getByRole("button", { name: "Lanjut" }).click();
    await expect(tour.getByRole("heading", { name: "Antrian exception" })).toBeVisible();
    await tour.getByRole("button", { name: "Lanjut" }).click();
    await expect(tour.getByRole("heading", { name: "Pindah modul" })).toBeVisible();
    await tour.getByRole("button", { name: "Selesai" }).click();
    await expect(page.getByRole("alertdialog")).toHaveCount(0);

    const me = await page.request.get("/api/proxy/v1/me");
    expect(me.ok()).toBeTruthy();
    const meBody = (await me.json()) as { onboarding?: { completed?: boolean } };
    expect(meBody.onboarding?.completed).toBe(true);

    await page.reload();
    await expect(page.getByRole("heading", { name: "Ringkasan operasional" })).toBeVisible();
    await page.waitForTimeout(800);
    await expect(page.getByRole("alertdialog")).toHaveCount(0);
  });

  test("permintaan bergabung diproses admin lalu anggota bisa login", async ({
    page,
    browser,
  }) => {
    const suffix = Date.now().toString(36);
    const email = `join-${suffix}@example.test`;

    await page.goto("/register");
    await page.getByRole("tab", { name: "Gabung organisasi" }).click();
    await page.getByLabel("Slug organisasi").fill("nus");
    await page.getByLabel("Nama Anda").fill("Anggota Baru");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill("rahasia-panjang");
    await page.getByRole("button", { name: "Kirim permintaan bergabung" }).click();
    await expect(page.getByText("sudah dikirim")).toBeVisible();

    await fillLoginForm(page, email, "rahasia-panjang");
    await expect(
      page.getByText("Permintaan bergabung Anda menunggu persetujuan Admin organisasi."),
    ).toBeVisible();

    const adminContext = await browser.newContext();
    await loginAsRole(adminContext, "admin");
    const adminPage = await adminContext.newPage();
    await adminPage.goto("/settings?tab=users");
    await expect(adminPage.getByRole("heading", { name: "Pengguna" })).toBeVisible();
    const row = adminPage.locator("li").filter({ hasText: email });
    await expect(row).toBeVisible();
    await row.getByLabel(`Role untuk ${email}`).click();
    await adminPage.getByRole("option", { name: "Supervisor" }).click();
    await row.getByRole("button", { name: "Setujui" }).click();
    await expect(
      adminPage.getByText(`Permintaan ${email} disetujui sebagai Supervisor.`),
    ).toBeVisible();
    await expect(adminPage.locator("li").filter({ hasText: email })).toHaveCount(0);
    await adminContext.close();

    await fillLoginForm(page, email, "rahasia-panjang");
    await expect(page).toHaveURL(/\/dashboard$/);
    const tour = page.getByRole("alertdialog");
    await expect(tour).toBeVisible();
    await tour.getByRole("button", { name: "Lewati" }).click();
    await expect(page.getByRole("alertdialog")).toHaveCount(0);

    const me = await page.request.get("/api/proxy/v1/me");
    const meBody = (await me.json()) as {
      roles?: string[];
      onboarding?: { completed?: boolean };
    };
    expect(meBody.roles).toEqual(["supervisor"]);
    expect(meBody.onboarding?.completed).toBe(true);
  });
});
