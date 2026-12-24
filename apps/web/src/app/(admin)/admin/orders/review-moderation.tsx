"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { dateTime } from "@/lib/format";

type Review = Schemas["Review"];

/**
 * A customer's review as an admin sees it on its order: everything in it, and
 * the one thing an admin may do to it, which is to take it down or put it
 * back. A review that is down is not shown on the shop's page and does not
 * count towards its rating; the customer still sees their own.
 */
function ReviewModeration({ review, onChanged }: { review: Review; onChanged: (review: Review) => void }) {
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const hidden = review.hidden_at !== null;

  const change = async () => {
    setBusy(true);
    setError(null);
    try {
      const { data, error: failure, response } = await api.POST(
        hidden ? "/v1/admin/reviews/{id}/unhide" : "/v1/admin/reviews/{id}/hide",
        { params: { path: { id: review.id } } },
      );
      if (data) {
        onChanged(data);
      } else {
        setError(describeError(failure, response));
      }
    } catch {
      setError(NETWORK_ERROR);
    } finally {
      setBusy(false);
    }
  };

  return (
    <section>
      <h3 className="font-heading text-text">Review</h3>
      <p className="tabular mt-2">
        {review.rating}/5 overall
        {review.fish_rating !== null ? ` · fish ${review.fish_rating}/5` : ""}
        {review.delivery_rating !== null ? ` · delivery ${review.delivery_rating}/5` : ""}
        <span className="text-text-secondary"> · {dateTime(review.created_at)}</span>
      </p>
      {review.text ? <p className="mt-1 text-text-secondary">{review.text}</p> : null}
      {review.photos.length > 0 ? (
        <ul className="mt-2 flex flex-wrap gap-2">
          {review.photos.map((photo, index) => (
            <li key={photo.url}>
              <a href={photo.url} target="_blank" rel="noreferrer">
                {/* Served from the media bucket through a short-lived link; nothing for next/image to cache. */}
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={photo.url}
                  alt={`Photograph ${index + 1} of the review`}
                  width={photo.width}
                  height={photo.height}
                  className="size-24 rounded-card object-cover"
                />
              </a>
            </li>
          ))}
        </ul>
      ) : null}
      <p className="mt-2 text-text-secondary">
        {hidden && review.hidden_at
          ? `Taken down ${dateTime(review.hidden_at)}. Not on the shop's page and not in its rating.`
          : "Shown on the shop's page."}
      </p>
      {error ? (
        <p role="alert" className="mt-2 text-danger">
          {error}
        </p>
      ) : null}
      <Button variant="secondary" size="sm" className="mt-2" disabled={busy} onClick={() => void change()}>
        {hidden ? "Put this review back" : "Take this review down"}
      </Button>
    </section>
  );
}

export { ReviewModeration };
