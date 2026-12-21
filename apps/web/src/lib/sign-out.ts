import { endSession } from "@/lib/api";
import { disablePush } from "@/lib/push";

/**
 * Signs out of this browser. Notifications go first, while the session can
 * still tell the API: the next person to use this browser must not be shown
 * this one's order news.
 *
 * It rejects when the API could not be told. The person is then still signed
 * in and must see that they are; see endSession.
 */
export async function signOut(): Promise<void> {
  try {
    await disablePush();
  } catch {
    // The browser would not unsubscribe. Signing out must still happen.
  }
  await endSession();
}
