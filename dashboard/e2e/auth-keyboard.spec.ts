import { expect, test } from "@playwright/test";

import { credentials, fixtureIds, loginAsRole, tabUntilFocused } from "./helpers";

test.describe("login dan keyboard navigation", () => {
  test("guard redirect, pesan login gagal, dan login sukses via keyboard", async ({ page }) => {
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(error.message));

    await page.goto("/dashboard");
    await expect(page).toHaveURL(/\/login\?next=%2Fdashboard$/);

    await page.getByLabel("Slug organisasi").fill(credentials.organizationSlug);
    await page.getByLabel("Email").fill(credentials.analyst);
    await page.getByLabel("Password").fill("password-salah");
    await page.getByRole("button", { name: "Masuk" }).click();
    await expect(
      page.getByText("Slug organisasi, email, atau password tidak sesuai."),
    ).toBeVisible();
    await expect(page).toHaveURL(/\/login/);

    await page.goto("/login");
    const slugInput = page.getByLabel("Slug organisasi");
    await tabUntilFocused(page, slugInput);
    await page.keyboard.type(credentials.organizationSlug);
    await page.keyboard.press("Tab");
    await page.keyboard.type(credentials.analyst);
    await page.keyboard.press("Tab");
    await page.keyboard.type(credentials.password);
    await page.keyboard.press("Tab");
    const activeElement = await page.evaluate(() => document.activeElement?.textContent ?? "");
    expect(activeElement).toContain("Masuk");
    await page.keyboard.press("Enter");

    await expect(page).toHaveURL(/\/dashboard$/);
    await expect(page.getByRole("heading", { name: "Ringkasan operasional" })).toBeVisible();
    await expect(page.getByRole("region", { name: "Lima angka utama" })).toBeVisible();

    const sessionCookie = (await page.context().cookies()).find(
      (cookie) => cookie.name === "forsetti_session",
    );
    expect(sessionCookie).toBeTruthy();
    expect(sessionCookie?.domain).toBe("localhost");
    expect(sessionCookie?.path).toBe("/");
    expect(sessionCookie?.httpOnly).toBe(true);
    expect(sessionCookie?.sameSite).toBe("Lax");

    const skipLink = page.getByRole("link", { name: "Lewati ke konten utama" });
    await page.goto("/dashboard");
    await tabUntilFocused(page, skipLink);
    const skipBox = await skipLink.boundingBox();
    expect(skipBox?.x ?? -1).toBeGreaterThanOrEqual(0);
    const outlineStyle = await skipLink.evaluate((element) => getComputedStyle(element).outlineStyle);
    expect(outlineStyle).not.toBe("none");

    const exceptionsLink = page.getByRole("link", { name: "Exceptions", exact: true });
    await tabUntilFocused(page, exceptionsLink);
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/exceptions$/);
    await expect(page.getByRole("heading", { name: "Queue exception" })).toBeVisible();

    const exceptionLink = page.getByRole("link", {
      name: "missing_provider_record",
    });
    await tabUntilFocused(page, exceptionLink);
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(new RegExp(`/exceptions/${fixtureIds.exceptionId}$`));
    await expect(page.getByRole("heading", { name: "missing_provider_record" })).toBeVisible();

    expect(pageErrors).toEqual([]);
  });

  test("resolusi exception dapat diselesaikan dengan keyboard", async ({ page, context }) => {
    await loginAsRole(context, "analyst");
    await page.goto(`/exceptions/${fixtureIds.keyboardExceptionId}`);
    await expect(page.getByRole("heading", { name: "bank_fee" })).toBeVisible();

    const assignButton = page.getByRole("button", { name: "Ambil exception" });
    await tabUntilFocused(page, assignButton);
    await page.keyboard.press("Enter");
    await expect(page.getByText("Exception di-assign ke Anda.")).toBeVisible();

    const noteField = page.getByLabel("Catatan", { exact: true });
    await tabUntilFocused(page, noteField);
    await page.keyboard.type("Diselesaikan lewat keyboard");

    const evidenceField = page.getByLabel("Evidence (JSON object)");
    await tabUntilFocused(page, evidenceField);
    await page.keyboard.type('{"ref":"keyboard"}');

    const submitButton = page.getByRole("button", { name: "Kirim resolusi" });
    await tabUntilFocused(page, submitButton);
    await page.keyboard.press("Enter");

    await expect(page.getByText("Resolusi dikirim dan menunggu approval supervisor.")).toBeVisible();
    await expect(
      page.getByText("Exception menunggu keputusan approval supervisor."),
    ).toBeVisible();
  });
});
