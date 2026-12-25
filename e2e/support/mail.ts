import { MAIL } from "./env";

// In development the API "texts" a sign-in code by sending mail to
// <number>@sms.maach.local, which the mail catcher keeps. A code is always
// looked up by the number it was sent to, never as "the newest message", so
// what else is in the catcher does not matter.

const inbox = (phone: string) => `${MAIL}/api/v1/search?query=${encodeURIComponent(`to:${phone.replace("+", "")}@sms.maach.local`)}`;

/** Throws away the codes already sent to phone, so the next one read is the next one sent. */
export async function forgetCodes(phone: string): Promise<void> {
  const res = await fetch(inbox(phone), { method: "DELETE" });
  if (!res.ok) throw new Error(`mail catcher: could not clear the codes for ${phone}: ${res.status}`);
}

/** Waits for the code sent to phone and returns it. */
export async function codeFor(phone: string, timeoutMs = 15_000): Promise<string> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const list = (await (await fetch(inbox(phone))).json()) as { messages: { ID: string }[] };
    const newest = list.messages[0];
    if (newest) {
      const message = (await (await fetch(`${MAIL}/api/v1/message/${newest.ID}`)).json()) as { Text: string };
      const code = message.Text.match(/\b(\d{6})\b/)?.[1];
      if (code) return code;
    }
    if (Date.now() > deadline) throw new Error(`no sign-in code arrived for ${phone}`);
    await new Promise((r) => setTimeout(r, 200));
  }
}

/** How many messages the catcher holds for phone. */
export async function codesSentTo(phone: string): Promise<number> {
  const list = (await (await fetch(inbox(phone))).json()) as { messages: unknown[] };
  return list.messages.length;
}
