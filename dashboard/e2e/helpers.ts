import { expect, type BrowserContext, type Locator, type Page } from "@playwright/test";

export const baseURL = process.env.PLAYWRIGHT_BASE_URL ?? "http://localhost:3000";

export const credentials = {
  organizationSlug: "nus",
  password: "forsetti-demo",
  analyst: "analyst@example.test",
  supervisor: "supervisor@example.test",
  admin: "admin@example.test",
} as const;

export const fixtureIds = {
  providerAccountId: "11111111-1111-4111-8111-111111111101",
  bankAccountId: "11111111-1111-4111-8111-111111111102",
  expectedPaymentId: "11111111-1111-4111-8111-111111111103",
  exceptionId: "11111111-1111-4111-8111-111111111104",
  periodId: "11111111-1111-4111-8111-111111111105",
  keyboardExceptionId: "11111111-1111-4111-8111-111111111106",
} as const;

export const sessionTokens = {
  analyst: "e2e-analyst-session-token-forsetti-0001",
  supervisor: "e2e-supervisor-session-token-forsetti-0002",
  admin: "e2e-admin-session-token-forsetti-0003",
} as const;

export type SeedRole = keyof typeof sessionTokens;

export async function loginAsRole(context: BrowserContext, role: SeedRole): Promise<void> {
  await context.addCookies([
    {
      name: "forsetti_session",
      value: sessionTokens[role],
      url: baseURL,
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
}

export async function loginViaUi(page: Page, email: string): Promise<void> {
  await page.goto("/login");
  await page.getByLabel("Slug organisasi").fill(credentials.organizationSlug);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(credentials.password);
  await page.getByRole("button", { name: "Masuk" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
}

export async function tabUntilFocused(page: Page, target: Locator, maxTabs = 120): Promise<void> {
  for (let index = 0; index < maxTabs; index += 1) {
    await page.keyboard.press("Tab");
    const focused = await target.evaluate((element) => element === document.activeElement);
    if (focused) {
      return;
    }
  }
  throw new Error("Target tidak dapat difokuskan dengan Tab dalam batas langkah");
}
