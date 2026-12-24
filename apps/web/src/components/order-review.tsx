"use client";

import * as React from "react";
import { Star } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { PhotoPicker, PhotoStrip, type ChosenPhoto } from "@/components/review-photos";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Textarea } from "@/components/ui/textarea";
import { api, describeError } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";
import { PHOTO_TYPE } from "@/lib/photo";
import { cn } from "@/lib/utils";

type Order = Schemas["Order"];

const MAX_TEXT_LENGTH = 1000;
const STARS = [1, 2, 3, 4, 5] as const;
// What each rating means, read out to screen readers and shown once chosen,
// is in the dictionary under its number of stars (`orders.review.meaning`).
type Rating = (typeof STARS)[number];

// The two things a customer may rate on their own, beside the order as a whole.
const PARTS = ["fish", "delivery"] as const;
type Part = (typeof PARTS)[number];

/** What sending a review failed at, when it was not the API refusing. */
class PhotoNotSent extends Error {}

/**
 * Sends one photograph to the bucket and returns the key the review names it
 * by. The API says where to send it; the file itself never passes through
 * the API on its way in.
 */
async function upload(orderId: string, photo: Blob): Promise<string> {
  const { data } = await api.POST("/v1/orders/{id}/review/photos", {
    params: { path: { id: orderId } },
    body: { size_bytes: photo.size },
  });
  if (!data) {
    throw new PhotoNotSent();
  }
  const sent = await fetch(data.upload_url, { method: "PUT", headers: { "Content-Type": PHOTO_TYPE }, body: photo });
  if (!sent.ok) {
    throw new PhotoNotSent();
  }
  return data.key;
}

function Stars({ rating }: { rating: number }) {
  const t = useT().orders.review;
  return (
    <span className="inline-flex gap-1" role="img" aria-label={t.outOf5(rating)}>
      {STARS.map((star) => (
        <Star
          key={star}
          className={cn("size-5", star <= rating ? "fill-current text-warning" : "text-border")}
          aria-hidden="true"
        />
      ))}
    </span>
  );
}

/**
 * The review of a delivered order: the form until the customer has sent one,
 * and what they said from then on. A review is sent once and cannot be edited.
 */
function OrderReview({ order, onReviewed }: { order: Order; onReviewed: (order: Order) => void }) {
  const { orders, errors, reviews } = useT();
  const t = orders.review;
  // Zero until a star is chosen.
  const [rating, setRating] = React.useState<Rating | 0>(0);
  // The parts are optional: zero is "did not say", and a second tap on a
  // chosen star takes the rating back.
  const [parts, setParts] = React.useState<Record<Part, Rating | 0>>({ fish: 0, delivery: 0 });
  const [photos, setPhotos] = React.useState<ChosenPhoto[]>([]);
  const [text, setText] = React.useState("");
  const [sending, setSending] = React.useState(false);
  // Which photograph is on its way, counted from one, while any is.
  const [uploading, setUploading] = React.useState(0);
  const [error, setError] = React.useState<string | null>(null);

  if (order.review) {
    return (
      <Card elevation="raised" className="mt-card-gap">
        <h3 className="font-heading text-text">{t.yours}</h3>
        <div className="mt-3">
          <Stars rating={order.review.rating} />
        </div>
        <PartRatings fish={order.review.fish_rating} delivery={order.review.delivery_rating} className="mt-2" />
        {order.review.text ? <p className="mt-2 text-sm text-text-secondary">{order.review.text}</p> : null}
        <PhotoStrip photos={order.review.photos} className="mt-3" />
        {order.review.hidden_at ? (
          <p className="mt-3 rounded-card bg-warning-soft p-3 text-sm text-warning">{reviews.hidden}</p>
        ) : null}
      </Card>
    );
  }

  const send = async () => {
    setSending(true);
    setError(null);
    try {
      // The photographs go first, one at a time, so that the count on screen
      // is true and a slow connection is not asked to carry three at once.
      const keys: string[] = [];
      for (const [index, photo] of photos.entries()) {
        setUploading(index + 1);
        keys.push(await upload(order.id, photo.file));
      }
      setUploading(0);

      const words = text.trim();
      const { data, error: failure, response } = await api.POST("/v1/orders/{id}/review", {
        params: { path: { id: order.id } },
        body: {
          rating,
          ...(parts.fish ? { fish_rating: parts.fish } : {}),
          ...(parts.delivery ? { delivery_rating: parts.delivery } : {}),
          ...(words ? { text: words } : {}),
          ...(keys.length > 0 ? { photos: keys } : {}),
        },
      });
      if (data) {
        photos.forEach((photo) => URL.revokeObjectURL(photo.preview));
        onReviewed(data);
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
          if (rating > 0 && !sending) {
            void send();
          }
        }}
      >
        <h3 id="review-heading" className="font-heading text-text">
          {t.question(order.store.name)}
        </h3>
        <div role="radiogroup" aria-labelledby="review-heading" className="mt-3 flex items-center gap-1">
          {STARS.map((star) => (
            <button
              key={star}
              type="button"
              role="radio"
              aria-checked={rating === star}
              aria-label={t.rate(star, t.meaning[star])}
              onClick={() => setRating(star)}
              className="flex size-11 items-center justify-center rounded-button transition-transform duration-200 ease-spring active:scale-125 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Star className={cn("size-7", star <= rating ? "fill-current text-warning" : "text-text-muted")} aria-hidden="true" />
            </button>
          ))}
          {rating !== 0 ? <span className="ml-2 text-sm text-text-secondary">{t.meaning[rating]}</span> : null}
        </div>
        <fieldset className="mt-4">
          <legend className="text-sm text-text-secondary">{reviews.partsHint}</legend>
          {PARTS.map((part) => (
            <div key={part} className="mt-2 flex items-center justify-between gap-3">
              <span id={`review-${part}`} className="text-sm font-heading text-text">
                {reviews.parts[part]}
              </span>
              <div role="radiogroup" aria-labelledby={`review-${part}`} className="flex">
                {STARS.map((star) => (
                  <button
                    key={star}
                    type="button"
                    role="radio"
                    aria-checked={parts[part] === star}
                    aria-label={reviews.ratePart(reviews.parts[part], star)}
                    onClick={() => setParts((current) => ({ ...current, [part]: current[part] === star ? 0 : star }))}
                    className="flex size-9 items-center justify-center rounded-button transition-transform duration-200 ease-spring active:scale-125 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <Star
                      className={cn("size-5", star <= parts[part] ? "fill-current text-warning" : "text-text-muted")}
                      aria-hidden="true"
                    />
                  </button>
                ))}
              </div>
            </div>
          ))}
        </fieldset>
        <label htmlFor="review-text" className="mt-4 block text-sm font-heading text-text">
          {t.add}
        </label>
        <Textarea
          id="review-text"
          className="mt-2"
          rows={3}
          maxLength={MAX_TEXT_LENGTH}
          value={text}
          onChange={(event) => setText(event.target.value)}
        />
        <div className="mt-4">
          <PhotoPicker photos={photos} onChange={setPhotos} disabled={sending} />
        </div>
        {error ? (
          <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
            {error}
          </p>
        ) : null}
        <Button type="submit" fullWidth className="mt-4" disabled={rating === 0 || sending}>
          {uploading > 0 ? reviews.photos.sending(uploading, photos.length) : sending ? t.sending : t.send}
        </Button>
      </form>
    </Card>
  );
}

/** "The fish 5/5 · The delivery 3/5", for whichever of the two was rated. */
function PartRatings({ fish, delivery, className }: { fish: number | null; delivery: number | null; className?: string }) {
  const t = useT().reviews;
  const said = [
    fish === null ? null : t.partRating(t.parts.fish, fish),
    delivery === null ? null : t.partRating(t.parts.delivery, delivery),
  ].filter((part) => part !== null);
  if (said.length === 0) {
    return null;
  }
  return <p className={cn("tabular text-sm text-text-secondary", className)}>{said.join(" · ")}</p>;
}

export { OrderReview, PartRatings, Stars };
