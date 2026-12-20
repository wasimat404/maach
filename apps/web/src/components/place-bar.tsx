"use client";

import * as React from "react";
import { ChevronDown, MapPin } from "lucide-react";

import { LocationPicker } from "@/components/location-picker";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import type { Place } from "@/lib/place";
import { cn } from "@/lib/utils";

/**
 * "Delivering to Gariahat ▾": shows the place in use and opens the picker to
 * change it. `onWater` is for the home screen's blue header, where it is white.
 */
function PlaceBar({ place, onWater = false }: { place: Place; onWater?: boolean }) {
  const [open, setOpen] = React.useState(false);
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className={cn(
          "flex max-w-full items-center gap-3 rounded-button text-left transition-transform duration-200 ease-soft active:scale-[0.97] focus-visible:outline-none focus-visible:ring-2",
          onWater ? "focus-visible:ring-surface" : "focus-visible:ring-ring",
        )}
      >
        <span
          className={cn(
            "flex size-10 shrink-0 items-center justify-center rounded-chip",
            onWater ? "bg-surface/15 text-surface" : "bg-primary-soft text-primary",
          )}
        >
          <MapPin className="size-5" aria-hidden="true" />
        </span>
        <span className="min-w-0">
          <span className={cn("block text-sm", onWater ? "text-surface/75" : "text-text-secondary")}>Delivering to</span>
          <span className={cn("flex items-center gap-1 font-heading", onWater ? "text-surface" : "text-text")}>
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
