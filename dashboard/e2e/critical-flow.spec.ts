import { expect, test } from "@playwright/test";

import { fixtureIds, loginAsRole, loginViaUi } from "./helpers";

test.describe("alur kritis dashboard", () => {
  test.describe.configure({ mode: "serial" });

  test("analyst: dashboard, filter queue, detail, dan request approval", async ({ page, context }) => {
    await loginViaUi(page, "analyst@example.test");

    await expect(page.getByRole("heading", { name: "Ringkasan operasional" })).toBeVisible();
    const kpiStrip = page.getByRole("region", { name: "Lima angka utama" });
    for (const metric of ["Expected", "Matched", "Pending", "Exception", "Bank awaiting"]) {
      await expect(kpiStrip.getByText(metric, { exact: true })).toBeVisible();
    }
    await expect(page.getByRole("heading", { name: "Perlu perhatian" })).toBeVisible();
    await expect(page.getByText("exception high menunggu penyelesaian")).toBeVisible();

    await page.getByRole("link", { name: "Lihat exception", exact: false }).first().click();
    await expect(page).toHaveURL(/\/exceptions/);

    await page.goto(`/exceptions?severity=high&layer=payment`);
    const exceptionLink = page.getByRole("link", { name: "missing_provider_record" });
    await expect(exceptionLink).toBeVisible();
    await expect(page.getByRole("link", { name: "bank_fee" })).toHaveCount(0);

    await exceptionLink.click();
    await expect(page).toHaveURL(new RegExp(`/exceptions/${fixtureIds.exceptionId}$`));
    await expect(page.getByText("ORD-E2E-1001", { exact: false }).first()).toBeVisible();
    await expect(page.getByRole("heading", { name: "Merchant", exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Provider", exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Bank", exact: true })).toBeVisible();

    await page.getByRole("button", { name: "Ambil exception" }).click();
    await expect(page.getByText("Exception di-assign ke Anda.")).toBeVisible();

    await page.getByLabel("Resolution type").click();
    await page.getByRole("option", { name: "Accept variance" }).click();
    await page.getByLabel("Reason code").click();
    await page.getByRole("option", { name: "MISSING_PROVIDER_RECORD" }).click();
    await page.getByLabel("Catatan", { exact: true }).fill("Selisih sudah diverifikasi analyst");
    await page.getByLabel("Evidence (JSON object)").fill('{"merchant_order_ref":"ORD-E2E-1001"}');
    await page.getByRole("button", { name: "Minta approval" }).click();

    await expect(page.getByText("Resolusi dikirim dan menunggu approval supervisor.")).toBeVisible();
    await expect(page.getByText("Exception menunggu keputusan approval supervisor.")).toBeVisible();
    await expect(page.locator("body")).toContainText("Menunggu approval");

    // Session tetap valid untuk halaman berikutnya.
    await page.goto("/exceptions");
    await expect(page.getByRole("heading", { name: "Queue exception" })).toBeVisible();
    await context.storageState();
  });

  test("supervisor: approve exception dan close period", async ({ page, context }) => {
    await loginAsRole(context, "supervisor");
    await page.goto("/approvals");

    await expect(page.getByRole("heading", { name: "Approval queue" })).toBeVisible();
    const exceptionApprovalCard = page
      .locator("article")
      .filter({ has: page.locator(`a[href="/exceptions/${fixtureIds.exceptionId}"]`) });
    await expect(exceptionApprovalCard).toBeVisible();
    await exceptionApprovalCard
      .getByLabel("Catatan keputusan (opsional)")
      .fill("Disetujui supervisor");
    await exceptionApprovalCard.getByRole("button", { name: "Approve" }).click();
    await expect(page.getByText("Approval disetujui.")).toBeVisible();

    await page.goto(`/exceptions/${fixtureIds.exceptionId}`);
    await expect(page.getByText("Closed").first()).toBeVisible();
    await expect(page.getByRole("heading", { name: "Resolusi tercatat" })).toBeVisible();
    await expect(page.getByText("Selisih sudah diverifikasi analyst").first()).toBeVisible();

    await page.goto("/periods");
    await expect(page.getByRole("heading", { name: "Periods", level: 2 })).toBeVisible();
    await page.getByRole("button", { name: "Tutup periode" }).first().click();

    const closeDialog = page.getByRole("dialog", { name: "Tutup periode" });
    await expect(closeDialog).toBeVisible();
    await closeDialog
      .getByLabel("Catatan (wajib jika ada exception medium/low terbuka)")
      .fill("Semua exception critical/high sudah closed");
    await closeDialog.getByRole("button", { name: "Tutup periode" }).click();

    await expect(page.getByText("Periode ditutup.")).toBeVisible();
    await expect(closeDialog).toBeHidden();
    const periodRow = page.getByRole("row").filter({ hasText: "GMT+7" }).first();
    await expect(periodRow.getByText("Closed")).toBeVisible();
  });
});
