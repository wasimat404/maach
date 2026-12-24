"use client";

import * as React from "react";
import { CircleAlert } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { PhotoPicker, PhotoStrip, type ChosenPhoto } from "@/components/review-photos";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Textarea } from "@/components/ui/textarea";
import { api, describeError } from "@/lib/api";
import { useFormat, useT } from "@/lib/i18n/provider";
import { PhotoNotSent, sendPhoto } from "@/lib/photo-upload";
import { cn } from "@/lib/utils";

type Order = Schemas["Order"];
type Kind = Schemas["IssueKind"];

/** The kinds of problem, in the order they are offered: the commonest first. */
const KINDS: readonly Kind[] = [
  "short_weight",
  "not_fresh",
  "wrong_cut",
  "wrong_item",
  "missing_item",
  "damaged",
  "other",
];

/**
 * The problems a photograph shows. The API will not take a report of one
 * without a photograph (orders.photographed there); the form says so before
 * anything is sent.
 */
const PHOTOGRAPHED: ReadonlySet<Kind> = new Set<Kind>(["not_fresh", "wrong_item", "wrong_cut", "damaged"]);

/** How long after delivery a problem can be reported (orders.IssueWindow in the API). */
const WINDOW_MS = 24 * 60 * 60 * 1000;
const MAX_NOTE_LENGTH = 1000;

/**
 * What a delivered order says about problems with it: the report and its
 * answer if the customer has made one; otherwise, for a day after delivery,
 * the way to make one; after that, that the day has passed.
 */
function OrderIssue({ order, onReported }: { order: Order; onReported: (order: Order) => void }) {
  const t = useT().issues;
  const f = useFormat();
  const [open, setOpen] = React.useState(false);

  if (order.issue) {
    const issue = order.issue;
    return (
      <Card elevation="raised" className="mt-card-gap">
        <h3 className="font-heading text-text">{t.yours}</h3>
        <p className="mt-2 text-sm text-text">{t.kinds[issue.kind]}</p>
        {issue.note ? <p className="mt-1 text-sm text-text-secondary">{issue.note}</p> : null}
        <PhotoStrip photos={issue.photos} className="mt-3" />
        <p className="mt-3 text-xs text-text-muted">{t.reported(f.dateTime(issue.created_at))}</p>
        {issue.resolution ? (
          <div className="mt-3 rounded-card bg-success-soft p-3">
            <p className="text-sm font-heading text-text">{t.decided}</p>
            <p className="mt-1 text-sm text-text">{issue.resolution}</p>
          </div>
        ) : (
          <p className="mt-3 rounded-card bg-primary-soft p-3 text-sm text-text">{t.open}</p>
        )}
      </Card>
    );
  }

  if (order.status !== "delivered" || !order.delivered_at) {
    return null;
  }
  // The clock is read when the page is drawn. If the day runs out while the
  // form is open, the API says so when the report is sent.
  if (Date.now() >= new Date(order.delivered_at).getTime() + WINDOW_MS) {
    return <p className="mt-6 text-center text-xs text-text-secondary">{t.tooLate(order.store.name)}</p>;
  }
  if (!open) {
    return (
      <div className="mt-6 text-center">
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="inline-flex h-11 items-center gap-2 rounded-button px-3 text-sm font-heading text-primary transition-transform duration-200 ease-soft active:scale-95 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <CircleAlert className="size-4" aria-hidden="true" />
          {t.ask}
        </button>
        <p className="text-xs text-text-secondary">{t.window}</p>
      </div>
    );
  }
  return <IssueForm order={order} onReported={onReported} onClose={() => setOpen(false)} />;
}

interface IssueFormProps {
  order: Order;
  onReported: (order: Order) => void;
  onClose: () => void;
}

function IssueForm({ order, onReported, onClose }: IssueFormProps) {
  const { issues: t, errors, reviews } = useT();
  const [kind, setKind] = React.useState<Kind | null>(null);
  const [note, setNote] = React.useState("");
  const [photos, setPhotos] = React.useState<ChosenPhoto[]>([]);
  const [sending, setSending] = React.useState(false);
  // Which photograph is on its way, counted from one, while any is.
  const [uploading, setUploading] = React.useState(0);
  const [error, setError] = React.useState<string | null>(null);

  const needsPhoto = kind !== null && PHOTOGRAPHED.has(kind);
  const needsNote = kind === "other";
  const ready = kind !== null && (!needsPhoto || photos.length > 0) && (!needsNote || note.trim() !== "");

  const send = async () => {
    if (kind === null) {
      return;
    }
    setSending(true);
    setError(null);
    try {
      const keys: string[] = [];
      for (const [index, photo] of photos.entries()) {
        setUploading(index + 1);
        keys.push(await sendPhoto("issue", order.id, photo.file));
      }
      setUploading(0);

      const words = note.trim();
      const { data, error: failure, response } = await api.POST("/v1/orders/{id}/issue", {
        params: { path: { id: order.id } },
        body: { kind, ...(words ? { note: words } : {}), ...(keys.length > 0 ? { photos: keys } : {}) },
      });
      if (data) {
        photos.forEach((photo) => URL.revokeObjectURL(photo.preview));
        onReported(data);
      } else {
        setError(describeError(failure, response, errors));
      }
    } catch (reason) {
      setError(reason instanceof PhotoNotSent ? reviews.photos.notSent : errors.network);
    } finally {
      setUploading(0);
      setSending(false);
    }
  };

  return (
    <Card elevation="raised" className="mt-card-gap animate-rise">
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (ready && !sending) {
            void send();
          }
        }}
      >
        <h3 id="issue-heading" className="font-heading text-text">
          {t.heading}
        </h3>
        <div role="radiogroup" aria-labelledby="issue-heading" className="mt-3 flex flex-wrap gap-2">
          {KINDS.map((option) => (
            <button
              key={option}
              type="button"
              role="radio"
              aria-checked={kind === option}
              disabled={sending}
              onClick={() => setKind(option)}
              className={cn(
                "min-h-11 rounded-chip border px-4 py-2 text-left text-sm transition-colors duration-200 ease-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                kind === option
                  ? "border-primary bg-primary font-heading text-primary-foreground"
                  : "border-border bg-surface text-text hover:border-primary/40",
              )}
            >
              {t.kinds[option]}
            </button>
          ))}
        </div>

        {kind !== null ? (
          <div className="animate-fade">
            <label htmlFor="issue-note" className="mt-4 block text-sm font-heading text-text">
              {needsNote ? t.note : t.noteOptional}
            </label>
            <Textarea
              id="issue-note"
              className="mt-2"
              rows={3}
              maxLength={MAX_NOTE_LENGTH}
              required={needsNote}
              value={note}
              onChange={(event) => setNote(event.target.value)}
            />
            <div className="mt-4">
              <PhotoPicker
                photos={photos}
                onChange={setPhotos}
                disabled={sending}
                words={{
                  heading: t.photos.heading,
                  hint: needsPhoto ? t.photos.needed : t.photos.optional,
                  yours: t.photos.yours,
                }}
              />
            </div>
          </div>
        ) : null}

        {error ? (
          <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
            {error}
          </p>
        ) : null}
        <Button type="submit" fullWidth className="mt-4" disabled={!ready || sending}>
          {uploading > 0 ? reviews.photos.sending(uploading, photos.length) : sending ? t.sending : t.send}
        </Button>
        <Button type="button" variant="ghost" fullWidth className="mt-2" disabled={sending} onClick={onClose}>
          {t.cancel}
        </Button>
      </form>
    </Card>
  );
}

export { OrderIssue };
