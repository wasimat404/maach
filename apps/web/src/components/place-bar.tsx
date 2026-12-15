"use client";

import * as React from "react";
import { ChevronDown, MapPin } from "lucide-react";

import { LocationPicker } from "@/components/location-picker";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import type { Place } from "@/lib/place";

/** "Delivering to Gariahat ▾": shows the place in use and opens the picker to change it. */
function PlaceBar({ place }: { place: Place }) {
  const [open, setOpen] = React.useState(false);
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex max-w-full items-center gap-2 rounded-button text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <MapPin className="size-5 shrink-0 text-primary" aria-hidden="true" />
        <span className="min-w-0">
          <span className="block text-sm text-text-secondary">Delivering to</span>
          <span className="flex items-center gap-1 font-heading text-text">
            <span className="truncate">{place.label}</span>
            <ChevronDown className="size-4 shrink-0" aria-hidden="true" />
          </span>
        </span>
      </button>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[85dvh] overflow-y-auto">
          <DialogTitle>Where should we deliver?</DialogTitle>
          <DialogDescription>Stores and prices are shown for this place.</DialogDescription>
          <div className="mt-4">
            <LocationPicker current={place} onChosen={() => setOpen(false)} />
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}

export { PlaceBar };
