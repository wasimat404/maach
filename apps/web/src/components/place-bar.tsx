"use client";

import * as React from "react";
import { ChevronDown, MapPin } from "lucide-react";

import { LocationPicker } from "@/components/location-picker";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { useT } from "@/lib/i18n/provider";
import type { Place } from "@/lib/place";
import { usePlaceName } from "@/lib/use-place-name";

/**
 * "DELIVER TO ⌄ / Gariahat": shows the place in use, as the approved home
 * screen does, and opens the picker to change it.
 */
function PlaceBar({ place }: { place: Place }) {
  const [open, setOpen] = React.useState(false);
  const t = useT().place;
  const placeName = usePlaceName();
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="block max-w-full rounded-button text-left transition-transform duration-200 ease-soft active:scale-[0.98] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span className="flex items-center gap-1 text-2xs font-heading uppercase tracking-wide text-text-secondary">
          {t.deliverTo}
          <ChevronDown className="size-3.5" aria-hidden="true" />
        </span>
        <span className="mt-1.5 flex items-center gap-2 text-sm font-medium text-text">
          <MapPin className="size-4 shrink-0 text-primary" aria-hidden="true" />
          <span className="truncate">{placeName(place)}</span>
        </span>
      </button>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[85dvh] overflow-y-auto">
          <DialogTitle>{t.pickerTitle}</DialogTitle>
          <DialogDescription>{t.pickerLine}</DialogDescription>
          <div className="mt-4">
            <LocationPicker current={place} onChosen={() => setOpen(false)} />
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}

export { PlaceBar };
