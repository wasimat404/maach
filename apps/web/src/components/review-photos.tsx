"use client";

import * as React from "react";
import { ImagePlus, X } from "lucide-react";

import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { useT } from "@/lib/i18n/provider";
import { photoProblem, shrink, type PhotoProblem } from "@/lib/photo";
import { cn } from "@/lib/utils";

/** The most photographs one review may carry (orders.MaxReviewPhotos in the API). */
const MAX_PHOTOS = 3;

/** A photograph chosen for a review or a report and made ready, not yet sent. */
interface ChosenPhoto {
  /** The JPEG that will be uploaded. */
  file: Blob;
  /** An address for showing it on this page until then. */
  preview: string;
}

interface PhotoPickerProps {
  photos: ChosenPhoto[];
  onChange: (photos: ChosenPhoto[]) => void;
  disabled?: boolean;
  /**
   * What the picker says of itself, when the photographs are not a review's:
   * its heading, the line under it, and what a chosen photograph is called.
   */
  words?: { heading: string; hint: string; yours: (position: number) => string };
}

/**
 * Choosing up to three photographs, for a review or for a report of a
 * problem. Each is made smaller as soon as it is chosen, so what is shown
 * here is what will be sent.
 */
function PhotoPicker({ photos, onChange, disabled = false, words }: PhotoPickerProps) {
  const t = useT().reviews.photos;
  const said = words ?? t;
  const headingId = React.useId();
  const input = React.useRef<HTMLInputElement>(null);
  const [preparing, setPreparing] = React.useState(false);
  const [problem, setProblem] = React.useState<PhotoProblem | null>(null);

  const add = async (files: File[]) => {
    setProblem(null);
    setPreparing(true);
    const added: ChosenPhoto[] = [];
    try {
      // More than there is room for is cut to what fits, without comment.
      for (const file of files.slice(0, MAX_PHOTOS - photos.length)) {
        const ready = await shrink(file);
        added.push({ file: ready, preview: URL.createObjectURL(ready) });
      }
    } catch (reason) {
      setProblem(photoProblem(reason));
    } finally {
      setPreparing(false);
      if (added.length > 0) {
        onChange([...photos, ...added]);
      }
    }
  };

  const remove = (index: number) => {
    const gone = photos[index];
    if (gone) {
      URL.revokeObjectURL(gone.preview);
    }
    onChange(photos.filter((_, i) => i !== index));
  };

  return (
    <div>
      <p id={headingId} className="text-sm font-heading text-text">
        {said.heading}
      </p>
      <p className="mt-1 text-xs text-text-secondary">{said.hint}</p>
      <ul aria-labelledby={headingId} className="mt-3 flex flex-wrap gap-3">
        {photos.map((photo, index) => (
          <li key={photo.preview} className="relative animate-pop">
            {/* A picture held in this page's memory; there is nothing for next/image to fetch or resize. */}
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src={photo.preview} alt={said.yours(index + 1)} className="size-20 rounded-card object-cover" />
            <button
              type="button"
              aria-label={t.remove(index + 1)}
              disabled={disabled}
              onClick={() => remove(index)}
              className="absolute -right-2 -top-2 flex size-7 items-center justify-center rounded-chip bg-ink text-on-primary shadow-raised transition-transform duration-200 ease-soft active:scale-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:opacity-50"
            >
              <X className="size-4" aria-hidden="true" />
            </button>
          </li>
        ))}
        {photos.length < MAX_PHOTOS ? (
          <li>
            <button
              type="button"
              disabled={disabled || preparing}
              onClick={() => input.current?.click()}
              className="flex size-20 flex-col items-center justify-center gap-1 rounded-card border border-dashed border-primary/50 bg-primary-soft/50 text-center text-2xs font-heading text-primary transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
            >
              <ImagePlus className="size-5" aria-hidden="true" />
              {t.add}
            </button>
          </li>
        ) : null}
      </ul>
      {/* Any picture: whatever it is, it is redrawn and sent as a JPEG. */}
      <input
        ref={input}
        type="file"
        accept="image/*"
        multiple
        hidden
        onChange={(event) => {
          const files = Array.from(event.target.files ?? []);
          // Cleared so that choosing the same file again is still a change.
          event.target.value = "";
          if (files.length > 0) {
            void add(files);
          }
        }}
      />
      <p aria-live="polite" className={preparing || problem ? "mt-2 text-sm text-text-secondary" : "sr-only"}>
        {preparing ? t.preparing : problem ? <span className="text-danger">{t.problems[problem]}</span> : ""}
      </p>
    </div>
  );
}

interface StoredPhoto {
  url: string;
  width: number;
  height: number;
}

/**
 * The photographs of a review or a report, small, each opening larger. They are served
 * from the media bucket through links that last a quarter of an hour, so
 * there is nothing for next/image to cache or resize; they are already small.
 */
function PhotoStrip({ photos, className }: { photos: StoredPhoto[]; className?: string }) {
  const t = useT().reviews.photos;
  const [open, setOpen] = React.useState<number | null>(null);
  if (photos.length === 0) {
    return null;
  }
  const shown = open === null ? null : photos[open];
  return (
    <>
      <ul className={cn("flex flex-wrap gap-2", className)}>
        {photos.map((photo, index) => (
          <li key={photo.url}>
            <button
              type="button"
              aria-label={t.open(index + 1, photos.length)}
              onClick={() => setOpen(index)}
              className="block rounded-card transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={photo.url}
                alt=""
                width={photo.width}
                height={photo.height}
                loading="lazy"
                className="size-20 rounded-card bg-primary-soft object-cover"
              />
            </button>
          </li>
        ))}
      </ul>
      <Dialog open={shown !== null} onOpenChange={(next) => (next ? undefined : setOpen(null))}>
        <DialogContent className="p-3 sm:p-3">
          <DialogTitle className="sr-only">{open === null ? "" : t.large(open + 1, photos.length)}</DialogTitle>
          {shown ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={shown.url}
              alt={open === null ? "" : t.large(open + 1, photos.length)}
              width={shown.width}
              height={shown.height}
              className="max-h-[75dvh] w-full rounded-card object-contain"
            />
          ) : null}
          <button
            type="button"
            onClick={() => setOpen(null)}
            className="mt-3 h-11 w-full rounded-button bg-primary-soft text-sm font-heading text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {t.close}
          </button>
        </DialogContent>
      </Dialog>
    </>
  );
}

export { MAX_PHOTOS, PhotoPicker, PhotoStrip };
export type { ChosenPhoto };
