"use client";

/**
 * The last resort: shown when the outermost layout itself failed, so nothing
 * it provides is there. No language setting, no theme, no stylesheet, no
 * components. It is therefore written in all three languages at once and
 * styled by hand, like the offline page, and offers the one thing that can
 * help, which is to load the app again.
 */
export default function AppError({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return (
    <html lang="en">
      <body style={{ margin: 0, fontFamily: "system-ui, sans-serif", background: "#f2f6ff", color: "#0f274a" }}>
        <main style={{ minHeight: "100dvh", display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", padding: 24, textAlign: "center" }}>
          <h1 style={{ fontSize: 20, margin: 0 }}>MAACH could not be opened</h1>
          <p lang="bn" style={{ margin: "8px 0 0" }}>
            MAACH খোলা গেল না
          </p>
          <p lang="hi" style={{ margin: "4px 0 0" }}>
            MAACH खुल नहीं सका
          </p>
          <button
            type="button"
            onClick={reset}
            style={{ marginTop: 24, height: 48, padding: "0 24px", border: 0, borderRadius: 12, background: "#145DEB", color: "#FFFFFF", fontSize: 16 }}
          >
            Try again · আবার চেষ্টা করুন · फिर कोशिश करें
          </button>
        </main>
      </body>
    </html>
  );
}
