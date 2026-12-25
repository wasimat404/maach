import net from "node:net";
import { REDIS_URL } from "./env";

// The API allows a phone number five sign-in codes an hour and an address
// twenty. Every spec signs in from this one machine, several of them as the
// same shop owner, so a run would be refused part-way through. The counters
// live in Redis under rl:otp:, and are cleared before each test.
//
// That is all the suite asks of Redis, so it speaks the protocol itself
// instead of bringing in a client library: a command is an array of strings,
// and a reply is one of five simple shapes.

type Reply = string | number | null | Reply[];

/** Reads one reply from the front of buf; undefined if it has not all arrived. */
function parse(buf: Buffer, at = 0): { value: Reply; next: number } | undefined {
  const end = buf.indexOf("\r\n", at);
  if (end < 0) return undefined;
  const line = buf.toString("utf8", at + 1, end);
  const next = end + 2;
  switch (String.fromCharCode(buf[at]!)) {
    case "+":
      return { value: line, next };
    case "-":
      throw new Error("redis: " + line);
    case ":":
      return { value: Number(line), next };
    case "$": {
      const length = Number(line);
      if (length < 0) return { value: null, next };
      if (buf.length < next + length + 2) return undefined;
      return { value: buf.toString("utf8", next, next + length), next: next + length + 2 };
    }
    case "*": {
      const items: Reply[] = [];
      let cursor = next;
      for (let i = 0; i < Number(line); i++) {
        const item = parse(buf, cursor);
        if (!item) return undefined;
        items.push(item.value);
        cursor = item.next;
      }
      return { value: items, next: cursor };
    }
    default:
      throw new Error("redis: unexpected reply " + JSON.stringify(line));
  }
}

async function withRedis<T>(work: (command: (...args: string[]) => Promise<Reply>) => Promise<T>): Promise<T> {
  const url = new URL(REDIS_URL);
  const socket = net.connect({ host: url.hostname, port: Number(url.port || 6379) });
  await new Promise<void>((resolve, reject) => socket.once("connect", resolve).once("error", reject));

  let buf: Buffer = Buffer.alloc(0);
  let waiting: { resolve: (value: Reply) => void; reject: (err: Error) => void } | undefined;
  const deliver = () => {
    if (!waiting) return;
    try {
      const reply = parse(buf);
      if (!reply) return;
      buf = buf.subarray(reply.next);
      waiting.resolve(reply.value);
    } catch (err) {
      waiting.reject(err as Error);
    }
    waiting = undefined;
  };
  socket.on("data", (chunk) => {
    buf = Buffer.concat([buf, chunk]);
    deliver();
  });
  socket.on("error", (err) => waiting?.reject(err));

  const command = (...args: string[]) =>
    new Promise<Reply>((resolve, reject) => {
      waiting = { resolve, reject };
      socket.write(`*${args.length}\r\n` + args.map((a) => `$${Buffer.byteLength(a)}\r\n${a}\r\n`).join(""));
    });

  try {
    if (url.password) await command("AUTH", ...(url.username ? [decodeURIComponent(url.username)] : []), decodeURIComponent(url.password));
    const index = url.pathname.replace("/", "");
    if (index && index !== "0") await command("SELECT", index);
    return await work(command);
  } finally {
    socket.destroy();
  }
}

/** Forgets how many sign-in codes have been asked for, by any number and from any address. */
export async function clearSignInLimits(): Promise<void> {
  await withRedis(async (command) => {
    let cursor = "0";
    do {
      const [next, keys] = (await command("SCAN", cursor, "MATCH", "rl:otp:*", "COUNT", "1000")) as [string, string[]];
      if (keys.length > 0) await command("DEL", ...keys);
      cursor = next;
    } while (cursor !== "0");
  });
}
