"use client";

import * as React from "react";
import Link from "next/link";
import { LocateFixed, MapPin } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";
import {
  choosePlace,
  CURRENT_LOCATION,
  currentPosition,
  LOCALITIES,
  locatingProblem,
  placeFromAddress,
  type LocatingProblem,
  type Place,
} from "@/lib/place";
import { usePlaceName } from "@/lib/use-place-name";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";

interface LocationPickerProps {
  /** The place in use now, to mark it in the lists. */
  current?: Place;
  /** Called after a place has been chosen and stored. */
  onChosen?: () => void;
}

/**
 * Three ways to say where to deliver: the device's own position, one of the
 * customer's saved addresses, or a neighbourhood from a list. The last needs
 * neither a permission nor an account, so anyone can look around first.
 */
function LocationPicker({ current, onChosen }: LocationPickerProps) {
  const session = useSession();
  const [locating, setLocating] = React.useState(false);
  // Kept as the reason and not the sentence, so that it follows the language
  // if that is changed while it is showing.
  const [problem, setProblem] = React.useState<LocatingProblem | null>(null);
  const t = useT().place;
  const placeName = usePlaceName();
  const [addresses, setAddresses] = React.useState<Schemas["Address"][]>([]);

  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (!signedIn) {
      setAddresses([]);
      return;
    }
    let cancelled = false;
    // A failure here only hides the saved addresses; the other two ways remain.
    api
      .GET("/v1/me/addresses")
      .then(({ data }) => {
        if (data && !cancelled) {
          setAddresses(data.items);
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [signedIn]);

  const choose = (place: Place) => {
    choosePlace(place);
    onChosen?.();
  };

  const locate = async () => {
    setLocating(true);
    setProblem(null);
    try {
      const position = await currentPosition();
      choose({ label: CURRENT_LOCATION, ...position });
    } catch (reason) {
      setProblem(locatingProblem(reason));
    } finally {
      setLocating(false);
    }
  };

  const optionClass = (selected: boolean) =>
    cn(
      "relative flex w-full items-start gap-3 rounded-button border px-4 py-3 text-left text-sm transition-[transform,background-color,border-color] duration-200 ease-soft active:scale-[0.98] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
      selected ? "border-primary bg-primary-soft" : "border-border bg-surface hover:bg-primary-soft",
    );

  return (
    <div>
      <Button type="button" variant="secondary" fullWidth disabled={locating} onClick={() => void locate()}>
        <LocateFixed aria-hidden="true" />
        {locating ? t.finding : t.useCurrent}
      </Button>
      {problem ? (
        <p role="alert" className="mt-3 text-sm text-danger">
          {t.locating[problem]}
        </p>
      ) : null}

      {addresses.length > 0 ? (
        <section aria-labelledby="picker-saved" className="mt-6">
          <div className="flex items-baseline justify-between">
            <h3 id="picker-saved" className="text-sm font-heading text-text">
              {t.yourAddresses}
            </h3>
            <Link href="/account/addresses" className="text-sm font-heading text-primary">
              {t.manage}
            </Link>
          </div>
          <ul className="mt-2 grid gap-2">
            {addresses.map((address) => (
              <li key={address.id}>
                <button
                  type="button"
                  className={optionClass(current?.addressId === address.id)}
                  aria-pressed={current?.addressId === address.id}
                  data-ripple=""
                  onClick={() => choose(placeFromAddress(address))}
                >
                  <MapPin className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                  <span>
                    <span className="block font-heading text-text">{address.label}</span>
                    <span className="block text-text-secondary">
                      {address.line1}, {address.city} {address.pincode}
                    </span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <section aria-labelledby="picker-areas" className="mt-6">
        <h3 id="picker-areas" className="text-sm font-heading text-text">
          {t.pickArea}
        </h3>
        <ul className="mt-2 flex flex-wrap gap-2">
          {LOCALITIES.map((area) => {
            const selected = !current?.addressId && current?.label === area.label;
            return (
              <li key={area.label}>
                <button
                  type="button"
                  aria-pressed={selected}
                  data-ripple=""
                  onClick={() => choose(area)}
                  className={cn(
                    "relative h-10 rounded-chip border px-4 text-sm font-heading transition-[transform,background-color,border-color] duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                    selected
                      ? "border-primary bg-primary text-primary-foreground [--ripple:var(--color-on-primary)]"
                      : "border-border bg-surface text-text hover:border-primary/40 hover:bg-primary-soft",
                  )}
                >
                  {placeName(area)}
                </button>
              </li>
            );
          })}
        </ul>
      </section>

      {session.status === "signed-out" ? (
        <p className="mt-6 text-sm text-text-secondary">
          {t.signInToSave.before}
          <Link href="/login" className="font-heading text-primary">
            {t.signInToSave.link}
          </Link>
          {t.signInToSave.after}
        </p>
      ) : null}
    </div>
  );
}

export { LocationPicker };
