import { defineConfig } from "@playwright/test";
import { PHONE, WEB } from "./support/env";

export default defineConfig({
  globalSetup: "./support/global-setup.ts",
  globalTeardown: "./support/global-teardown.ts",

  // One at a time. Every spec orders from the same demo shop, signs in as its
  // one owner or the one admin, and several change the shop's stock, prices
  // and hours; two of them running together would see each other's changes.
  // To go faster, give each shard a stack of its own, as CI does.
  workers: 1,
  fullyParallel: false,
  forbidOnly: !!process.env.CI,

  // A walkthrough is one long journey through many screens. The longest wait
  // for the worker, which looks for regular orders that are due once a minute.
  timeout: 5 * 60_000,
  expect: { timeout: 15_000 },

  outputDir: "test-results",
  reporter: process.env.CI
    ? [["list"], ["github"], ["html", { open: "never" }]]
    : [["list"], ["html", { open: "never" }]],

  use: {
    baseURL: WEB,
    ...PHONE,
    // The shops, their hours and their customers are in India.
    timezoneId: "Asia/Kolkata",
    actionTimeout: 30_000,
    navigationTimeout: 30_000,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },

  projects: [
    { name: "walkthroughs", testDir: "./walkthroughs" },
    { name: "a11y", testDir: "./a11y" },
    {
      name: "low-end",
      testDir: "./low-end",
      // Everything is slow on purpose, so everything is given longer.
      timeout: 10 * 60_000,
      expect: { timeout: 120_000 },
      use: {
        viewport: { width: 360, height: 640 },
        actionTimeout: 120_000,
        navigationTimeout: 180_000,
        // A service worker fetches for itself, outside what the page is held
        // to. Without one, every request goes through the slow network.
        serviceWorkers: "block",
      },
    },
  ],
});
