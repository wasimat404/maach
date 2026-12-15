import { api } from "@/lib/api";

/**
 * Notifications on this browser, by Web Push.
 *
 * The browser asks its maker's push service for a subscription, tied to the
 * API's public key, and the API is told about it. From then on the API can
 * reach this browser through that service even when no MAACH tab is open; the
 * service worker in /sw.js turns each message into a notification.
 *
 * - "unsupported": this browser has no Web Push.
 * - "unavailable": the API has not been set up to send any.
 * - "blocked": the person has refused notifications for this site.
 * - "off" and "on": whether this browser is subscribed.
 */
export type PushState = "unsupported" | "unavailable" | "blocked" | "off" | "on";

const WORKER = "/sw.js";

function supported(): boolean {
  return typeof window !== "undefined" && "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
}

let key: Promise<string | null> | null = null;

/** The API's public key, or null when it sends no push. Asked for once. */
function serverKey(): Promise<string | null> {
  key ??= api
    .GET("/v1/push/key")
    .then(({ data }) => data?.public_key ?? null)
    .catch(() => {
      // Could not ask. Do not remember the failure: the next caller asks again.
      key = null;
      return null;
    });
  return key;
}

/** PushManager wants the key as bytes; the API serves it as unpadded base64url. */
function keyBytes(base64url: string): Uint8Array<ArrayBuffer> {
  const base64 = base64url.replace(/-/g, "+").replace(/_/g, "/");
  const raw = atob(base64 + "=".repeat((4 - (base64.length % 4)) % 4));
  const bytes = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i += 1) {
    bytes[i] = raw.charCodeAt(i);
  }
  return bytes;
}

async function currentSubscription(): Promise<PushSubscription | null> {
  const registration = await navigator.serviceWorker.getRegistration(WORKER);
  return (await registration?.pushManager.getSubscription()) ?? null;
}

/** Tells the API that this browser is the signed-in person's. */
async function register(subscription: PushSubscription): Promise<boolean> {
  const { endpoint, keys } = subscription.toJSON();
  if (!endpoint || !keys?.p256dh || !keys.auth) {
    return false;
  }
  const { response } = await api.POST("/v1/me/push-subscriptions", {
    body: { endpoint, keys: { p256dh: keys.p256dh, auth: keys.auth } },
  });
  return response.ok;
}

/** Where notifications stand on this browser. */
export async function pushState(): Promise<PushState> {
  if (!supported()) {
    return "unsupported";
  }
  if ((await serverKey()) === null) {
    return "unavailable";
  }
  if (Notification.permission === "denied") {
    return "blocked";
  }
  return (await currentSubscription()) ? "on" : "off";
}

/**
 * Subscribes this browser for the signed-in person. Call it from a tap: a
 * browser only shows its permission prompt in answer to one. Returns the
 * state afterwards, and throws if the browser or the API would not subscribe.
 */
export async function enablePush(): Promise<PushState> {
  const publicKey = supported() ? await serverKey() : null;
  if (publicKey === null) {
    return pushState();
  }
  const permission = await Notification.requestPermission();
  if (permission !== "granted") {
    return permission === "denied" ? "blocked" : "off";
  }
  await navigator.serviceWorker.register(WORKER);
  const registration = await navigator.serviceWorker.ready;

  const options = { userVisibleOnly: true, applicationServerKey: keyBytes(publicKey) };
  let subscription: PushSubscription;
  try {
    subscription = await registration.pushManager.subscribe(options);
  } catch (error) {
    // A subscription made against another key, from an installation whose
    // key has since changed, cannot be reused. Replace it.
    const old = await registration.pushManager.getSubscription();
    if (!old) {
      throw error;
    }
    await old.unsubscribe();
    subscription = await registration.pushManager.subscribe(options);
  }
  if (!(await register(subscription))) {
    // The API does not know this browser, so nothing would ever arrive.
    // Leave it visibly off rather than silently on.
    await subscription.unsubscribe();
    throw new Error("the API refused the subscription");
  }
  return "on";
}

/** Unsubscribes this browser, here and at the API. */
export async function disablePush(): Promise<void> {
  if (!supported()) {
    return;
  }
  const subscription = await currentSubscription();
  if (!subscription) {
    return;
  }
  try {
    await api.DELETE("/v1/me/push-subscriptions", { params: { query: { endpoint: subscription.endpoint } } });
  } catch {
    // Offline, or the session has gone. Unsubscribing below is what stops
    // the notifications: the push service then tells the API the browser
    // has left, and the API forgets it.
  }
  await subscription.unsubscribe();
}

/**
 * Tells the API again about a subscription this browser already has. Run when
 * a signed-in session starts: it keeps the subscription from going stale at
 * the API, and repairs one the API has lost.
 */
export async function confirmPush(): Promise<void> {
  if (!supported() || Notification.permission !== "granted") {
    return;
  }
  const subscription = await currentSubscription();
  if (subscription) {
    await register(subscription);
  }
}
