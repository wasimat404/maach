"use client";

import * as React from "react";
import { Star } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Textarea } from "@/components/ui/textarea";
import { api, describeError } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";
import { cn } from "@/lib/utils";

type Order = Schemas["Order"];

const MAX_TEXT_LENGTH = 1000;
const STARS = [1, 2, 3, 4, 5] as const;
// What each rating means, read out to screen readers and shown once chosen,
// is in the dictionary under its number of stars (`orders.review.meaning`).
type Rating = (typeof STARS)[number];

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
  const { orders, errors } = useT();
  const t = orders.review;
  // Zero until a star is chosen.
  const [rating, setRating] = React.useState<Rating | 0>(0);
  const [text, setText] = React.useState("");
  const [sending, setSending] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  if (order.review) {
    return (
      <Card elevation="raised" className="mt-card-gap">
        <h3 className="font-heading text-text">{t.yours}</h3>
        <div className="mt-3">
          <Stars rating={order.review.rating} />
        </div>
        {order.review.text ? <p className="mt-2 text-sm text-text-secondary">{order.review.text}</p> : null}
      </Card>
    );
  }

  const send = async () => {
    setSending(true);
    setError(null);
    try {
      const words = text.trim();
      const { data, error: failure, response } = await api.POST("/v1/orders/{id}/review", {
        params: { path: { id: order.id } },
        body: words ? { rating, text: words } : { rating },
      });
      if (data) {
        onReviewed(data);
      } else {
        setError(describeError(failure, response, errors));
      }
    } catch {
      setError(errors.network);
    } finally {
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
        {error ? (
          <p role="alert" className="mt-3 rounded-card bg-danger-soft p-3 text-sm text-danger">
            {error}
          </p>
        ) : null}
        <Button type="submit" fullWidth className="mt-4" disabled={rating === 0 || sending}>
          {sending ? t.sending : t.send}
        </Button>
      </form>
    </Card>
  );
}

export { OrderReview };
