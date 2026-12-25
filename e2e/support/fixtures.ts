import { test as base } from "@playwright/test";
import { newPhone, removeAccounts, type Phone } from "./accounts";
import { demoDay, notAcrossMidnight, shopsAreAsTheDatabaseSays } from "./demo";
import { clearSignInLimits } from "./redis";

interface Fixtures {
  /** Runs before every test; see below. */
  morning: void;
  /**
   * Gives the test a phone number nobody has. Whoever signs in with it, and
   * everything they go on to make, is removed when the test ends, pass or fail.
   */
  newPerson: () => Phone;
}

export const test = base.extend<Fixtures>({
  morning: [
    async ({}, use, testInfo) => {
      await notAcrossMidnight(testInfo.timeout);
      await clearSignInLimits();
      // Shown in the report as steps of their own: the second is where a test
      // that seems slow to start has been waiting.
      await base.step("the demo shops are set up for the day", () => demoDay(), { box: true });
      await base.step("the API shows the demo shops as the database has them", () => shopsAreAsTheDatabaseSays(), { box: true });
      await use();
    },
    // Its own allowance, apart from the test's: it may have to wait for the
    // API to catch up with the database, or, once a day, for midnight.
    { auto: true, timeout: 15 * 60_000 },
  ],

  newPerson: async ({}, use) => {
    const made: Phone[] = [];
    await use(() => {
      const phone = newPhone();
      made.push(phone);
      return phone;
    });
    await removeAccounts(made.map((p) => p.e164));
  },
});

export { expect } from "@playwright/test";
