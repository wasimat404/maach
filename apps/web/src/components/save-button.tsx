"use client";

import * as React from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Heart } from "lucide-react";

import { haptic } from "@/lib/haptics";
import { useNames, useT } from "@/lib/i18n/provider";
import { setFishSaved, setShopSaved, type SavedFish, type SavedShop, type SaveProblem } from "@/lib/saved";
import { useSaved } from "@/lib/use-saved";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";

type SaveButtonProps = { className?: string } & (
  | { fish: SavedFish; shop?: undefined }
  | { shop: SavedShop; fish?: undefined }
);

const PROBLEM_SHOWN_MS = 3000;

/**
 * The heart on a fish or a shop. Filled when it is saved; a tap saves or
 * unsaves it. Someone who is not signed in is taken to sign in and brought
 * back, since a list has to be somebody's.
 */
function SaveButton({ fish, shop, className }: SaveButtonProps) {
  const session = useSession();
  const saved = useSaved();
  const router = useRouter();
  const pathname = usePathname();
  const search = useSearchParams().toString();
  const words = useT();
  const t = words.saved;
  const named = useNames();
  const [problem, setProblem] = React.useState<SaveProblem | null>(null);

  React.useEffect(() => {
    if (!problem) {
      return;
    }
    const timer = window.setTimeout(() => setProblem(null), PROBLEM_SHOWN_MS);
    return () => window.clearTimeout(timer);
  }, [problem]);

  const name = fish ? named(fish.names).name : shop.name;
  const isSaved =
    saved.status === "ready" &&
    (fish ? saved.fish.some((f) => f.id === fish.id) : saved.shops.some((s) => s.id === shop.id));

  const toggle = async () => {
    if (session.status !== "signed-in") {
      router.push(`/login?next=${encodeURIComponent(search ? `${pathname}?${search}` : pathname)}`);
      return;
    }
    haptic("tap");
    setProblem(null);
    setProblem(fish ? await setFishSaved(fish, !isSaved) : await setShopSaved(shop, !isSaved));
  };

  return (
    <span className={cn("relative inline-flex", className)}>
      <button
        type="button"
        aria-pressed={isSaved}
        aria-label={isSaved ? t.remove(name) : t.save(name)}
        onClick={() => void toggle()}
        className="flex size-9 items-center justify-center rounded-chip bg-card/90 text-text-secondary shadow-card backdrop-blur transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring aria-pressed:text-danger"
      >
        <Heart
          key={isSaved ? "saved" : "not"}
          className={cn("size-5", isSaved && "animate-pop fill-current")}
          aria-hidden="true"
        />
      </button>
      {problem ? (
        <span
          role="alert"
          className="absolute right-0 top-full z-10 mt-1 w-48 animate-fade rounded-card bg-ink px-3 py-2 text-xs text-on-primary shadow-float"
        >
          {problem === "network" ? words.errors.network : t.problems[problem]}
        </span>
      ) : null}
    </span>
  );
}

export { SaveButton };
