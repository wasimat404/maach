// The MAACH service worker. It does one thing: show the notifications the API
// pushes to this browser, and open the right screen when one is tapped. It
// caches nothing and answers no requests.

self.addEventListener("install", () => {
  // There is no cache to migrate, so a new version can take over at once.
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(self.clients.claim());
});

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

// The screen a notification is about. A message is a notification as the
// inbox serves it; `data.audience` says which side of an order it was written
// for. Only the customer's side has an order page so far.
function screenFor(message) {
  const data = message.data ?? {};
  if (data.audience === "customer" && UUID.test(data.order_id ?? "")) {
    return `/orders/${data.order_id}`;
  }
  return "/notifications";
}

self.addEventListener("push", (event) => {
  // Every push must end in a visible notification: a browser withdraws the
  // permission of a site that takes pushes and shows nothing. So a message
  // that cannot be read is still announced, in general terms.
  let message = { title: "MAACH", body: "You have a new notification.", data: {} };
  try {
    const sent = event.data?.json();
    if (sent && typeof sent.title === "string" && typeof sent.body === "string") {
      message = sent;
    }
  } catch {
    // Not JSON. Keep the general message.
  }
  event.waitUntil(
    self.registration.showNotification(message.title, {
      body: message.body,
      // A retried delivery of the same notification replaces the first
      // instead of stacking under it.
      tag: message.id,
      data: { url: screenFor(message) },
    }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const url = new URL(event.notification.data?.url ?? "/notifications", self.location.origin).href;
  event.waitUntil(
    (async () => {
      const windows = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
      const open = windows.find((client) => client.url === url);
      if (open) {
        await open.focus();
        return;
      }
      await self.clients.openWindow(url);
    })(),
  );
});
