// Listening for a spoken search, through the browser's own speech recognition.
//
// The Web Speech API is not in every browser (Firefox has none), and where it
// exists the browser decides how speech becomes text: Chrome and Safari send
// the audio to their maker's service. MAACH never receives the audio, only
// the words that come back, and only after the person taps the microphone.

/** The parts of the Web Speech API used here; TypeScript's DOM library does not describe it. */
interface Recognition extends EventTarget {
  lang: string;
  interimResults: boolean;
  maxAlternatives: number;
  continuous: boolean;
  start(): void;
  abort(): void;
  onresult: ((event: RecognitionEvent) => void) | null;
  onerror: ((event: { error: string }) => void) | null;
  onend: (() => void) | null;
}

interface RecognitionEvent {
  resultIndex: number;
  results: ArrayLike<ArrayLike<{ transcript: string }> & { isFinal: boolean }>;
}

type RecognitionConstructor = new () => Recognition;

function constructor(): RecognitionConstructor | undefined {
  if (typeof window === "undefined") {
    return undefined;
  }
  const scope = window as unknown as { SpeechRecognition?: RecognitionConstructor; webkitSpeechRecognition?: RecognitionConstructor };
  return scope.SpeechRecognition ?? scope.webkitSpeechRecognition;
}

/** Whether this browser can listen at all. Without it the microphone is not offered. */
export function canListen(): boolean {
  return constructor() !== undefined;
}

/** Why listening stopped without words, in terms a person can act on. */
export type ListenProblem =
  // The site may not use the microphone: refused once, or switched off in settings.
  | "blocked"
  // There is no microphone, or something else has it.
  | "no-microphone"
  // Nothing was said, or nothing that could be made out.
  | "nothing-heard"
  // The browser could not reach whatever turns its audio into text.
  | "offline";

const PROBLEMS: Record<string, ListenProblem> = {
  "not-allowed": "blocked",
  "service-not-allowed": "blocked",
  "audio-capture": "no-microphone",
  "no-speech": "nothing-heard",
  network: "offline",
};

interface ListenHandlers {
  /** What has been made out so far; called as the person speaks. */
  onHearing: (words: string) => void;
  /** Called once, when listening is over: with the words, or with why there are none. */
  onDone: (result: { words: string } | { problem: ListenProblem } | { cancelled: true }) => void;
}

/**
 * Starts listening for one utterance in a language ("en-IN", "bn-IN",
 * "hi-IN"). Returns the function that stops it. The caller has checked
 * canListen().
 */
export function listen(lang: string, { onHearing, onDone }: ListenHandlers): () => void {
  const Recognition = constructor();
  if (!Recognition) {
    onDone({ problem: "no-microphone" });
    return () => undefined;
  }
  const recognition = new Recognition();
  recognition.lang = lang;
  recognition.interimResults = true;
  recognition.maxAlternatives = 1;
  recognition.continuous = false;

  let heard = "";
  let problem: ListenProblem | null = null;
  let cancelled = false;

  recognition.onresult = (event) => {
    // The results are the utterance so far, piece by piece; the whole of it
    // is wanted each time, not only the piece that changed.
    heard = Array.from(event.results, (result) => result[0]?.transcript ?? "")
      .join(" ")
      .trim();
    onHearing(heard);
  };
  recognition.onerror = (event) => {
    // "aborted" is our own abort(), reported back.
    if (event.error !== "aborted") {
      problem = PROBLEMS[event.error] ?? "nothing-heard";
    }
  };
  // "end" always comes last, after a result, after an error and after an
  // abort, so it is the one place the outcome is reported from.
  recognition.onend = () => {
    if (cancelled) {
      onDone({ cancelled: true });
    } else if (heard) {
      onDone({ words: heard });
    } else {
      onDone({ problem: problem ?? "nothing-heard" });
    }
  };

  try {
    recognition.start();
  } catch {
    // start() throws if the page somehow has a recognition running already.
    onDone({ problem: "nothing-heard" });
    return () => undefined;
  }
  return () => {
    cancelled = true;
    recognition.abort();
  };
}
