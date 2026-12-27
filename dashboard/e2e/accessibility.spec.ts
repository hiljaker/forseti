import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

import { fixtureIds, loginAsRole } from "./helpers";

type PageCase = {
  path: string;
  readyText: string;
};

async function assertAccessible(
  page: import("@playwright/test").Page,
  pageCase: PageCase,
  setup?: () => Promise<void>,
): Promise<void> {
  await page.goto(pageCase.path);
  await expect(page.getByText(pageCase.readyText).first()).toBeVisible();
  if (setup) {
    await setup();
  }
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa"])
    .analyze();
  const blocking = results.violations.filter(
    (violation) => violation.impact === "critical" || violation.impact === "serious",
  );
  expect(
    blocking,
    JSON.stringify(
      blocking.map((violation) => ({
        id: violation.id,
        impact: violation.impact,
        help: violation.help,
        nodes: violation.nodes.map((node) => node.target),
      })),
      null,
      2,
    ),
  ).toEqual([]);
}

test.describe("aksesibilitas halaman utama", () => {
  test("login page tidak memiliki pelanggaran axe critical/serious", async ({ browser }) => {
    const context = await browser.newContext();
    const page = await context.newPage();
    await assertAccessible(page, { path: "/login", readyText: "Masuk ke workspace" });
    await context.close();
  });

  test("register page tidak memiliki pelanggaran axe critical/serious", async ({ browser }) => {
    const context = await browser.newContext();
    const page = await context.newPage();
    await assertAccessible(page, { path: "/register", readyText: "Mulai dari workspace sendiri." });
    await assertAccessible(
      page,
      { path: "/register", readyText: "Mulai dari workspace sendiri." },
      async () => {
        await page.getByRole("tab", { name: "Gabung organisasi" }).click();
        await expect(page.getByText("Minta slug ini dari Admin")).toBeVisible();
      },
    );
    await context.close();
  });

  test("halaman analyst lulus axe dan tanpa console error", async ({ browser }) => {
    const context = await browser.newContext();
    await loginAsRole(context, "analyst");
    const page = await context.newPage();
    const pageErrors: string[] = [];
    page.on("pageerror", (error) => pageErrors.push(error.message));

    const cases: PageCase[] = [
      { path: "/dashboard", readyText: "Ringkasan operasional" },
      { path: "/exceptions", readyText: "Queue exception" },
      { path: `/exceptions/${fixtureIds.exceptionId}`, readyText: "missing_provider_record" },
      { path: "/ingestion", readyText: "Ingestion" },
      { path: "/runs", readyText: "Reconciliation runs" },
      { path: "/periods", readyText: "Periods" },
      { path: "/reports", readyText: "Reports" },
      { path: "/audit", readyText: "Audit trail" },
      { path: "/settings", readyText: "Provider accounts" },
    ];
    for (const pageCase of cases) {
      await assertAccessible(page, pageCase);
    }
    expect(pageErrors).toEqual([]);
    await context.close();
  });

  test("halaman supervisor dan admin lulus axe", async ({ browser }) => {
    const supervisorContext = await browser.newContext();
    await loginAsRole(supervisorContext, "supervisor");
    const supervisorPage = await supervisorContext.newPage();
    await assertAccessible(supervisorPage, { path: "/approvals", readyText: "Approval queue" });
    await assertAccessible(supervisorPage, { path: "/settings?tab=rules", readyText: "Matching rules" });
    await supervisorContext.close();

    const adminContext = await browser.newContext();
    await loginAsRole(adminContext, "admin");
    const adminPage = await adminContext.newPage();
    await assertAccessible(adminPage, { path: "/settings?tab=accounts", readyText: "Provider accounts" });
    await assertAccessible(adminPage, { path: "/settings?tab=api-keys", readyText: "API keys" });
    await assertAccessible(adminPage, {
      path: "/settings?tab=organization",
      readyText: "Organisasi",
    });
    await assertAccessible(adminPage, {
      path: "/settings?tab=users",
      readyText: "Permintaan bergabung memerlukan",
    });
    await adminContext.close();
  });
});
