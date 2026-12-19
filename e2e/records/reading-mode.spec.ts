import { test } from "../test";
import { expect } from "@playwright/test";
import { createWorkspace, createTable, seedRow, cleanup } from "../fixtures";

test.describe("Record Reading Mode & View-Aware Navigation", () => {
  let workspaceCode = "";
  let tableCode = "";
  let viewCode = "";
  let rowIds: number[] = [];

  test.beforeAll(async ({ request }) => {
    workspaceCode = await createWorkspace(request, "Reading Mode WS");
    const tbl = await createTable(request, workspaceCode, "Articles", [
      { name: "Title", type: "text" },
      { name: "Rank", type: "number" },
      { name: "Include", type: "checkbox" },
      { name: "Overview", type: "markdown" },
    ]);
    tableCode = tbl.code;

    // Seed 4 rows: 3 included (ranks 10, 30, 20), 1 excluded (rank 99)
    const r1 = await seedRow(request, workspaceCode, tableCode, {
      title: "First Rank 10",
      rank: 10,
      include: true,
      overview: "## First\n\nRead [Example](https://example.com) here.",
    });
    const rExcluded = await seedRow(request, workspaceCode, tableCode, {
      title: "Excluded Rank 99",
      rank: 99,
      include: false,
      overview: "Should not appear in filtered navigation.",
    });
    const r2 = await seedRow(request, workspaceCode, tableCode, {
      title: "Second Rank 20",
      rank: 20,
      include: true,
      overview: "## Second\n\nBody two.",
    });
    const r3 = await seedRow(request, workspaceCode, tableCode, {
      title: "Third Rank 30",
      rank: 30,
      include: true,
      overview: "## Third\n\nBody three.",
    });
    rowIds = [r3, r2, r1, rExcluded]; // desc order of included: r3 (30), r2 (20), r1 (10)

    const viewRes = await request.post(
      `/api/workspaces/${workspaceCode}/tables/${tableCode}/views`,
      {
        data: {
          name: "Filtered Desc",
          type: "tabular",
          config: {
            filters: [{ col: "include", op: "is_true", value: "" }],
            sort: [{ col: "rank", dir: "desc" }],
          },
        },
      },
    );
    const view = await viewRes.json();
    viewCode = view.code;
  });

  test.afterAll(async ({ request }) => {
    await cleanup(request, workspaceCode);
  });

  test("defaults to Edit mode, supports Read mode with zero PATCHes, view-ordered j/k, and Esc back", async ({
    page,
  }) => {
    const patchRequests: string[] = [];
    page.on("request", (req) => {
      if (req.method() === "PATCH") patchRequests.push(req.url());
    });

    await page.goto(
      `/workspaces/${workspaceCode}/tables/${tableCode}/rows/${rowIds[0]}?view=${viewCode}`,
    );

    // Edit mode is default (modifying actions visible)
    await expect(page.locator('.tiptap[contenteditable="true"]')).toBeVisible();
    await expect(page.getByTestId("record-nav-position")).toHaveText("1 of 3");
    await expect(page.locator('button[title="New record"]')).toBeVisible();
    await expect(page.locator('button[title="Duplicate record"]')).toBeVisible();
    await expect(page.locator('button[title="Delete record"]')).toBeVisible();

    // Switch to Read mode (modifying actions hidden; Copy link + Prev/Next stay visible)
    await page.getByTestId("record-mode-read").click();
    await expect(
      page.locator('.tiptap[contenteditable="true"]'),
    ).not.toBeVisible();
    await expect(page.locator('button[title="New record"]')).not.toBeVisible();
    await expect(page.locator('button[title="Duplicate record"]')).not.toBeVisible();
    await expect(page.locator('button[title="Delete record"]')).not.toBeVisible();
    await expect(page.locator('button[title="Copy link to this record"]')).toBeVisible();
    await expect(page.getByText("Third Rank 30").first()).toBeVisible();

    // Focusing a markdown field in Read mode does not display an Edit button
    await page.getByTestId("focus-field-overview").click();
    await expect(page.getByTestId("focused-edit-toggle")).not.toBeVisible();
    await page.getByTestId("exit-focus-btn").click();

    // Navigate forward via j in descending rank order: 30 -> 20 -> 10 (skipping Excluded 99)
    await page.keyboard.press("j");
    await page.waitForURL(new RegExp(`/rows/${rowIds[1]}`));
    await expect(page.getByTestId("record-nav-position")).toHaveText("2 of 3");
    await expect(page.getByText("Second Rank 20").first()).toBeVisible();

    await page.keyboard.press("j");
    await page.waitForURL(new RegExp(`/rows/${rowIds[2]}`));
    await expect(page.getByTestId("record-nav-position")).toHaveText("3 of 3");
    await expect(page.getByText("First Rank 10").first()).toBeVisible();

    // Link in Read mode is rendered with target="_blank" and brand underline
    const link = page.locator('.annotation-md a[href="https://example.com"]');
    await expect(link).toBeVisible();
    await expect(link).toHaveAttribute("target", "_blank");

    // Zero PATCH requests during Read mode browsing
    expect(patchRequests).toEqual([]);

    // Esc from Read mode returns to originating view
    await page.keyboard.press("Escape");
    await page.waitForURL(
      new RegExp(`/workspaces/${workspaceCode}/tables/${tableCode}/views/${viewCode}`),
    );
  });

  test("focus mode collapses other fields, persists across j navigation, and editor typing ignores j", async ({
    page,
  }) => {
    await page.goto(
      `/workspaces/${workspaceCode}/tables/${tableCode}/rows/${rowIds[0]}?view=${viewCode}`,
    );

    // Focus the Overview markdown field
    await page.getByTestId("focus-field-overview").click();
    await expect(page.getByTestId("collapsed-fields-summary")).toBeVisible();
    await expect(page.locator(".annotation-md").getByText("Body three.")).toBeVisible();
    await expect(
      page.locator('.tiptap[contenteditable="true"]'),
    ).not.toBeVisible();

    // Navigate with j: focus stays on Overview on next row
    await page.keyboard.press("j");
    await page.waitForURL(new RegExp(`/rows/${rowIds[1]}`));
    await expect(page.getByTestId("collapsed-fields-summary")).toBeVisible();
    await expect(page.locator(".annotation-md").getByText("Body two.")).toBeVisible();

    // Press e to edit the focused field inline; typing 'j' inserts 'j' without navigating
    await page.keyboard.press("e");
    const editor = page.locator('.tiptap[contenteditable="true"]');
    await expect(editor).toBeVisible();
    await editor.click();
    await editor.type("j");
    await expect(editor).toContainText("j");
    expect(page.url()).toContain(`/rows/${rowIds[1]}`);

    // First Esc exits inline editing back to rendered focus view; second Esc exits focus
    await page.keyboard.press("Escape");
    await expect(
      page.locator('.tiptap[contenteditable="true"]'),
    ).not.toBeVisible();
    await expect(page.getByTestId("collapsed-fields-summary")).toBeVisible();

    await page.keyboard.press("Escape");
    await expect(page.getByTestId("collapsed-fields-summary")).not.toBeVisible();
  });

  test("keeps mode toggle and prev/next buttons inside viewport on small displays", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 664 });
    await page.goto(
      `/workspaces/${workspaceCode}/tables/${tableCode}/rows/${rowIds[0]}?view=${viewCode}`,
    );

    await expect(page.getByTestId("record-mode-read")).toBeInViewport();
    await expect(page.getByTestId("record-mode-edit")).toBeInViewport();
    await expect(page.locator('button[title="Previous record"]')).toBeInViewport();
    await expect(page.locator('button[title="Next record"]')).toBeInViewport();
  });
});

test.describe("Reading Mode rich field transforms", () => {
  let workspaceCode = "";
  let tableCode = "";
  let rowId = 0;

  test.beforeAll(async ({ request }) => {
    workspaceCode = await createWorkspace(request, "Rich Read WS");
    const tbl = await createTable(request, workspaceCode, "RichRead", [
      { name: "Notes", type: "long-text" },
      { name: "Due", type: "date" },
      { name: "Progress", type: "percent" },
      { name: "Budget", type: "currency" },
      { name: "Tasks", type: "checklist" },
      { name: "Diagram", type: "mermaid" },
    ]);
    tableCode = tbl.code;
    rowId = await seedRow(request, workspaceCode, tableCode, {
      notes: "See https://example.com/docs for details",
      due: "2026-12-19",
      progress: 75,
      budget: 1250.5,
      tasks: [
        { text: "Alpha", checked: true },
        { text: "Beta", checked: false },
      ],
      diagram: "graph LR\n  A-->B",
    });
  });

  test.afterAll(async ({ request }) => {
    await cleanup(request, workspaceCode);
  });

  test("transforms date, percent, currency, checklist, long-text links, and mermaid in Read mode", async ({
    page,
  }) => {
    await page.goto(
      `/workspaces/${workspaceCode}/tables/${tableCode}/rows/${rowId}?mode=read`,
    );

    const longTextLink = page.locator('a[href="https://example.com/docs"]');
    await expect(longTextLink).toBeVisible();
    await expect(longTextLink).toHaveAttribute("target", "_blank");

    await expect(page.getByText("75%", { exact: true })).toBeVisible();
    await expect(page.getByText(/\$1,?250\.50/)).toBeVisible();
    await expect(page.getByText("1 / 2")).toBeVisible();
    await expect(page.getByText("2026-12-19")).not.toBeVisible();
    await expect(page.locator(".annotation-md .mermaid-block svg")).toBeVisible();
    await expect(page.getByTestId("focus-field-diagram")).toBeVisible();
    await expect(page.getByTestId("focus-field-notes")).toBeVisible();
  });
});

test.describe("Reading Mode >200 rows navigation", () => {
  let workspaceCode = "";
  let tableCode = "";
  let row200Id = 0;
  let row201Id = 0;
  let row202Id = 0;

  test.beforeAll(async ({ request }) => {
    workspaceCode = await createWorkspace(request, "Large Nav WS");
    const tbl = await createTable(request, workspaceCode, "ManyRows", [
      { name: "Seq", type: "number" },
    ]);
    tableCode = tbl.code;

    // Seed 205 rows via API in parallel batches
    for (let start = 1; start <= 205; start += 25) {
      const end = Math.min(start + 24, 205);
      const batch = [];
      for (let i = start; i <= end; i++) {
        batch.push(seedRow(request, workspaceCode, tableCode, { seq: i }));
      }
      await Promise.all(batch);
    }

    const p1 = await (
      await request.get(
        `/api/workspaces/${workspaceCode}/tables/${tableCode}/rows?page=1&pageSize=200`,
      )
    ).json();
    const p2 = await (
      await request.get(
        `/api/workspaces/${workspaceCode}/tables/${tableCode}/rows?page=2&pageSize=200`,
      )
    ).json();
    expect(p1.total).toBe(205);
    row200Id = p1.data[199].id;
    row201Id = p2.data[0].id;
    row202Id = p2.data[1].id;
  });

  test.afterAll(async ({ request }) => {
    await cleanup(request, workspaceCode);
  });

  test("continues navigation past row 200", async ({ page }) => {
    await page.goto(
      `/workspaces/${workspaceCode}/tables/${tableCode}/rows/${row200Id}`,
    );

    await expect(page.getByTestId("record-nav-position")).toHaveText(
      "200 of 205",
    );

    await page.keyboard.press("j");
    await page.waitForURL(new RegExp(`/rows/${row201Id}`));
    await expect(page.getByTestId("record-nav-position")).toHaveText(
      "201 of 205",
    );

    await page.keyboard.press("j");
    await page.waitForURL(new RegExp(`/rows/${row202Id}`));
    await expect(page.getByTestId("record-nav-position")).toHaveText(
      "202 of 205",
    );
  });
});
