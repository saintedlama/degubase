import { test } from "./test";
import { expect } from "@playwright/test";

// Verify installable PWA manifest, icons, offline banner, and install prompt UX.
test.describe("PWA installability", () => {
  test("manifest and icons are valid and reachable", async ({ page, request }) => {
    await page.goto("/");

    const manifestHref = await page
      .locator('head link[rel="manifest"]')
      .getAttribute("href");
    expect(manifestHref).toBe("/site.webmanifest");

    const res = await request.get("/site.webmanifest");
    expect(res.status()).toBe(200);
    const manifest = await res.json();

    expect(manifest.id).toBe("/");
    expect(manifest.start_url).toBe("/");
    expect(manifest.scope).toBe("/");
    expect(manifest.display).toBe("standalone");
    expect(Array.isArray(manifest.icons)).toBe(true);

    const purposes = manifest.icons.map((i: { purpose?: string }) => i.purpose);
    expect(purposes).toContain("any");
    expect(purposes).toContain("maskable");

    for (const icon of manifest.icons) {
      const iconRes = await request.get(icon.src);
      expect(iconRes.status()).toBe(200);
    }
  });

  test("shows offline banner when browser goes offline", async ({ page, context }) => {
    await page.goto("/");
    const banner = page.getByRole("status").filter({ hasText: "You are offline" });
    await expect(banner).not.toBeVisible();

    await context.setOffline(true);
    await expect(banner).toBeVisible();

    await context.setOffline(false);
    await expect(banner).not.toBeVisible();
  });

  test("exposes Install app menu item when beforeinstallprompt fires", async ({ page }) => {
    await page.goto("/");

    await page.evaluate(() => {
      const ev = new Event("beforeinstallprompt", { cancelable: true }) as Event & {
        prompt?: () => Promise<void>;
        userChoice?: Promise<{ outcome: string }>;
      };
      ev.prompt = async () => {};
      ev.userChoice = Promise.resolve({ outcome: "dismissed" });
      window.dispatchEvent(ev);
    });

    await page.locator("header button").last().click();
    await expect(page.getByRole("button", { name: "Install app" })).toBeVisible();
  });
});
