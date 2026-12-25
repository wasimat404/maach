// A stand-in for this site's own origin. Where the app is really served does
// not matter here: what is asked is whether a path stays on whatever origin
// it is resolved against, and any origin answers that.
const HERE = "https://maach.invalid";

/**
 * Where to go after signing in, from the `next` a link carried.
 *
 * Only a path on this site is accepted, so that a crafted link to our own
 * sign-in page cannot send someone who has just entered their code on to
 * another site made to look like ours.
 *
 * The check is made by resolving the value the way the browser will and
 * looking at where it lands, not by inspecting its characters. A URL parser
 * drops tabs and line breaks and reads a backslash as a slash, so "/\t/evil.example"
 * looks like a path and resolves to another host; any list of forbidden
 * spellings would sooner or later miss one.
 */
export function safeNext(raw: string | null): string {
  if (!raw || !raw.startsWith("/")) {
    return "/";
  }
  let resolved: URL;
  try {
    resolved = new URL(raw, HERE);
  } catch {
    return "/";
  }
  if (resolved.origin !== HERE) {
    return "/";
  }
  // Staying on this site is not yet enough. Removing dot segments can leave a
  // path that begins with two slashes ("/.//evil.example" resolves to the
  // path "//evil.example"), and it is this string, not the one that came in,
  // that the router is handed. So it is asked the same question again.
  const path = resolved.pathname + resolved.search + resolved.hash;
  if (new URL(path, HERE).origin !== HERE) {
    return "/";
  }
  return path;
}
