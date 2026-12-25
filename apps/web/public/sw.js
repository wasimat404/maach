// The MAACH service worker. It does two things. It shows the notifications
// the API pushes to this browser and opens the right screen when one is
// tapped. And when a page is asked for with no connection, it shows a page
// that says so, kept on the device, in place of the browser's own error.
//
// It keeps nothing else. A shop's prices and stock are only worth showing
// fresh, and an order or an address is somebody's own: neither belongs in a
// cache that outlives the tab.

// The name carries a version: a change to offline.html needs a new one, and
// the old cache is dropped when the new worker takes over.
const OFFLINE_CACHE = "maach-offline-v2";
const OFFLINE_PAGE = "/offline.html";

self.addEventListener("install", (event) => {
  event.waitUntil(
    (async () => {
      const cache = await caches.open(OFFLINE_CACHE);
      // "reload" goes past the browser's own cache, so what is kept is what the server has now.
      await cache.add(new Request(OFFLINE_PAGE, { cache: "reload" }));
      // Nothing of the last version is in use by a page, so this one can take over at once.
      await self.skipWaiting();
    })(),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    (async () => {
      for (const name of await caches.keys()) {
        if (name !== OFFLINE_CACHE) {
          await caches.delete(name);
        }
      }
      await self.clients.claim();
    })(),
  );
});

self.addEventListener("fetch", (event) => {
  // Only a page being opened. Everything else (scripts, pictures, the API)
  // goes to the network untouched, and fails as it would have.
  if (event.request.mode !== "navigate") {
    return;
  }
  event.respondWith(
    (async () => {
      try {
        return await fetch(event.request);
      } catch {
        // No connection, or none that reached us.
        const kept = await caches.match(OFFLINE_PAGE);
        return kept ?? Response.error();
      }
    })(),
  );
});

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

// The screen a notification is about. A message is a notification as the
// inbox serves it; `data.audience` says which side of an order it was written
// for, and each side has its own order page and its own inbox. The same
// choice is made for a notification tapped inside the app
// (components/notification-list.tsx); the two must agree.
function screenFor(message) {
  const data = message.data ?? {};
  const order = UUID.test(data.order_id ?? "") ? data.order_id : null;
  if (data.audience === "store") {
    // A shopkeeper tapping "new order" has ten minutes to accept it. They
    // are taken to the order, in the shop's app, not to a customer's inbox.
    return order ? `/vendor/orders/${order}` : "/vendor/notifications";
  }
  if (data.audience === "customer" && order) {
    return `/orders/${order}`;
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
