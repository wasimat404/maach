"use client";

import * as React from "react";
import { Mic, Square } from "lucide-react";

import { haptic } from "@/lib/haptics";
import { spokenQuery } from "@/lib/spoken";
import { cn } from "@/lib/utils";
import { canListen, listen, type ListenProblem } from "@/lib/voice";

const PROBLEMS: Record<ListenProblem, string> = {
  blocked: "The microphone is switched off for MAACH in this browser. Allow it in the site's settings, or type the name.",
  "no-microphone": "No microphone was found. Type the name of the fish instead.",
  "nothing-heard": "We did not catch that. Tap the microphone and say the name of a fish.",
  offline: "Voice search needs a connection. Check yours and try again, or type the name.",
};

interface VoiceSearchProps {
  /** The language to listen in, as a BCP 47 tag such as "en-IN". */
  lang: string;
  /** Called with what is being heard, as it is heard, and with null when listening stops. */
  onHearing: (words: string | null) => void;
  /** Called with the search the sentence asks for. */
  onQuery: (query: string) => void;
  /** Called with a sentence to show when there are no words, and with null to take it away. */
  onProblem: (message: string | null) => void;
  className?: string;
}

/**
 * The microphone in the search field. A tap starts listening for one
 * sentence; another stops it. It renders nothing in a browser that cannot
 * listen, so nobody is offered a button that does not work.
 */
function VoiceSearch({ lang, onHearing, onQuery, onProblem, className }: VoiceSearchProps) {
  // Known only in the browser, after the first paint.
  const [supported, setSupported] = React.useState(false);
  React.useEffect(() => setSupported(canListen()), []);

  const [listening, setListening] = React.useState(false);
  const stop = React.useRef<(() => void) | null>(null);
  // Leaving the screen mid-sentence must let go of the microphone.
  React.useEffect(() => () => stop.current?.(), []);

  if (!supported) {
    return null;
  }

  const start = () => {
    haptic("tap");
    onProblem(null);
    setListening(true);
    stop.current = listen(lang, {
      onHearing,
      onDone: (result) => {
        stop.current = null;
        setListening(false);
        onHearing(null);
        if ("words" in result) {
          haptic("success");
          onQuery(spokenQuery(result.words));
        } else if ("problem" in result) {
          onProblem(PROBLEMS[result.problem]);
        }
      },
    });
  };

  return (
    <button
      type="button"
      aria-label={listening ? "Stop listening" : "Search by voice"}
      aria-pressed={listening}
      onClick={() => (listening ? stop.current?.() : start())}
      className={cn(
        "flex size-10 items-center justify-center rounded-chip transition-[transform,background-color,color] duration-200 ease-soft [--pulse-reach:1.7] active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        listening ? "pulse relative bg-primary text-primary-foreground" : "text-primary hover:bg-primary-soft",
        className,
      )}
    >
      {listening ? <Square className="size-4 fill-current" aria-hidden="true" /> : <Mic className="size-5" aria-hidden="true" />}
    </button>
  );
}

export { VoiceSearch };
