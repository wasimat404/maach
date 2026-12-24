// Following an order live.
//
// The API sends an order's history as server-sent events. The browser's own
// EventSource cannot send an Authorization header, and the access token is
// deliberately kept out of cookies and URLs, so the stream is read with fetch
// and parsed here. The format is small: blocks separated by a blank line,
// each with "id:" and "data:" lines; lines starting with ":" are keep-alives.
import type { Schemas } from "@maach/api-client";

import { api, openStream } from "@/lib/api";
import { retryWait } from "@/lib/backoff";

export type OrderEvent = Schemas["OrderEvent"];

const FINAL: ReadonlySet<string> = new Set(["delivered", "declined", "cancelled", "payment_failed"]);

/** Whether an order in this status can still change. */
export function isFinal(status: string): boolean {
  return FINAL.has(status);
}

// After this many failures in a row the stream is taken to be not getting
// through (some networks hold back a response that never ends), and the order
// is asked for plainly each time round until the stream works again.
const ASK_PLAINLY_AFTER = 2;

function parseBlock(block: string): OrderEvent | null {
  const data = block
    .split("\n")
    .filter((line) => line.startsWith("data:"))
    .map((line) => line.slice(5).trimStart())
    .join("\n");
  if (!data) {
    return null;
  }
  try {
    return JSON.parse(data) as OrderEvent;
  } catch {
    return null;
  }
}

/**
 * Waits ms, or less: it ends early when the phone comes back online or the
 * tab is brought to the front, which are the moments someone is looking at
 * the order again after a gap.
 */
function waitOrWake(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const done = () => {
      window.clearTimeout(timer);
      window.removeEventListener("online", done);
      document.removeEventListener("visibilitychange", onVisible);
      signal.removeEventListener("abort", done);
      resolve();
    };
    const onVisible = () => {
      if (document.visibilityState === "visible") {
        done();
      }
    };
    const timer = window.setTimeout(done, ms);
    window.addEventListener("online", done);
    document.addEventListener("visibilitychange", onVisible);
    signal.addEventListener("abort", done);
  });
}

/**
 * Calls onEvent for each step of the order after afterId, in order, for as
 * long as the order is in flight. It stops when the order reaches a final
 * status or the returned function is called.
 *
 * The steps come over a stream. The server ends the stream every ten minutes
 * and whenever it restarts, and a phone loses it in a lift; each time, this
 * reconnects from the last step seen, after a wait that grows and is never
 * the same for two people (lib/backoff.ts). If the stream keeps failing, the
 * order is also asked for in the ordinary way each time round, so the page
 * still moves, a little behind, on a network a stream cannot cross.
 */
export function followOrder(orderId: string, afterId: number, onEvent: (event: OrderEvent) => void): () => void {
  const abort = new AbortController();
  let lastId = afterId;
  let finished = false;

  // One step, from either source. The id check drops anything seen already:
  // a reconnect may replay, and the stream and the plain answer overlap.
  const take = (event: OrderEvent) => {
    if (event.id > lastId) {
      lastId = event.id;
      finished = isFinal(event.to_status);
      onEvent(event);
    }
  };

  const readOnce = async () => {
    const response = await openStream(`/v1/orders/${encodeURIComponent(orderId)}/events?after=${lastId}`, abort.signal);
    if (!response.ok || !response.body) {
      // 404 and 401 will not get better by asking again; anything else might.
      if (response.status === 404 || response.status === 401) {
        finished = true;
      }
      throw new Error(`order stream answered ${response.status}`);
    }
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = "";
    for (;;) {
      const { value, done } = await reader.read();
      if (done) {
        return;
      }
      buffer += value;
      let end: number;
      while ((end = buffer.indexOf("\n\n")) >= 0) {
        const event = parseBlock(buffer.slice(0, end));
        buffer = buffer.slice(end + 2);
        if (event) {
          take(event);
        }
      }
    }
  };

  // The order as the API has it now, for its steps. A failure here is one
  // more thing that did not get through; the loop comes round again.
  const askPlainly = async () => {
    try {
      const { data, response } = await api.GET("/v1/orders/{id}", { params: { path: { id: orderId } }, signal: abort.signal });
      if (data) {
        (data.events ?? []).forEach(take);
      } else if (response.status === 404 || response.status === 401) {
        finished = true;
      }
    } catch {
      // Offline, or stopped.
    }
  };

  void (async () => {
    let failures = 0;
    while (!finished && !abort.signal.aborted) {
      try {
        await readOnce();
        failures = 0; // a clean end: the server closed a healthy stream
      } catch {
        failures++;
      }
      if (finished || abort.signal.aborted) {
        return;
      }
      if (failures >= ASK_PLAINLY_AFTER) {
        await askPlainly();
        if (finished || abort.signal.aborted) {
          return;
        }
      }
      // After a clean end the reconnect is prompt, but still not on the dot.
      await waitOrWake(retryWait(Math.max(1, failures), Math.random()), abort.signal);
    }
  })();

  return () => abort.abort();
}
