// Following an order live.
//
// The API sends an order's history as server-sent events. The browser's own
// EventSource cannot send an Authorization header, and the access token is
// deliberately kept out of cookies and URLs, so the stream is read with fetch
// and parsed here. The format is small: blocks separated by a blank line,
// each with "id:" and "data:" lines; lines starting with ":" are keep-alives.
import type { Schemas } from "@maach/api-client";

import { openStream } from "@/lib/api";

export type OrderEvent = Schemas["OrderEvent"];

const FINAL: ReadonlySet<string> = new Set(["delivered", "declined", "cancelled", "payment_failed"]);

/** Whether an order in this status can still change. */
export function isFinal(status: string): boolean {
  return FINAL.has(status);
}

// How long to wait before reconnecting after the stream drops, and the most
// that wait grows to when it keeps dropping.
const RETRY_FIRST_MS = 1_000;
const RETRY_MAX_MS = 15_000;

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
 * Calls onEvent for each step of the order after afterId, in order, for as
 * long as the order is in flight. The server ends the stream every ten
 * minutes and whenever it restarts; this reconnects from the last event seen.
 * It stops when the order reaches a final status or the returned function is
 * called.
 */
export function followOrder(orderId: string, afterId: number, onEvent: (event: OrderEvent) => void): () => void {
  const abort = new AbortController();
  let lastId = afterId;
  let finished = false;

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
        // The id check drops anything a reconnect might replay.
        if (event && event.id > lastId) {
          lastId = event.id;
          finished = isFinal(event.to_status);
          onEvent(event);
        }
      }
    }
  };

  void (async () => {
    let wait = RETRY_FIRST_MS;
    while (!finished && !abort.signal.aborted) {
      try {
        await readOnce();
        wait = RETRY_FIRST_MS; // a clean end: the server closed a healthy stream
      } catch {
        wait = Math.min(wait * 2, RETRY_MAX_MS);
      }
      if (finished || abort.signal.aborted) {
        return;
      }
      await new Promise((resolve) => window.setTimeout(resolve, wait));
    }
  })();

  return () => abort.abort();
}
