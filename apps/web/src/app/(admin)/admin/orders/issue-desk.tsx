"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { dateTime } from "@/lib/format";

type Order = Schemas["Order"];
type Issue = Schemas["Issue"];

/** What each kind of problem is called on the admin's screens. */
const KINDS: Record<Issue["kind"], string> = {
  short_weight: "Short weight",
  not_fresh: "Not fresh",
  wrong_item: "Wrong fish",
  wrong_cut: "Wrong cut",
  missing_item: "Missing item",
  damaged: "Arrived damaged",
  other: "Something else",
};

/** The longest answer the API takes: a notification's body, where the customer reads it. */
const MAX_RESOLUTION_LENGTH = 400;

/**
 * A problem a customer reported, as an admin sees it on its order: what they
 * said and photographed, and the one thing an admin does with it, which is to
 * answer. The answer is sent to the customer word for word and cannot be
 * changed afterwards, so the form says so.
 */
function IssueDesk({ order, onChanged }: { order: Order; onChanged: (order: Order) => void }) {
  const [resolution, setResolution] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const issue = order.issue;
  if (!issue) {
    return null;
  }

  const answer = async () => {
    setBusy(true);
    setError(null);
    try {
      const { data, error: failure, response } = await api.POST("/v1/admin/orders/{id}/issue/resolve", {
        params: { path: { id: order.id } },
        body: { resolution: resolution.trim() },
      });
      if (data) {
        setResolution("");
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
    <section className="rounded-card border border-warning/40 bg-warning-soft/40 p-3">
      <h3 className="font-heading text-text">Problem reported: {KINDS[issue.kind]}</h3>
      <p className="mt-1 text-text-secondary">{dateTime(issue.created_at)}</p>
      {issue.note ? <p className="mt-2">{issue.note}</p> : <p className="mt-2 text-text-secondary">The customer added no words.</p>}
      {issue.photos.length > 0 ? (
        <ul className="mt-2 flex flex-wrap gap-2">
          {issue.photos.map((photo, index) => (
            <li key={photo.url}>
              <a href={photo.url} target="_blank" rel="noreferrer">
                {/* Served from the media bucket through a short-lived link; nothing for next/image to cache. */}
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={photo.url}
                  alt={`Photograph ${index + 1} of the problem`}
                  width={photo.width}
                  height={photo.height}
                  className="size-24 rounded-card object-cover"
                />
              </a>
            </li>
          ))}
        </ul>
      ) : null}

      {issue.resolution ? (
        <p className="mt-3">
          <span className="font-heading">Answered{issue.resolved_at ? ` ${dateTime(issue.resolved_at)}` : ""}:</span>{" "}
          {issue.resolution}
        </p>
      ) : (
        <form
          className="mt-3"
          onSubmit={(event) => {
            event.preventDefault();
            if (resolution.trim() && !busy) {
              void answer();
            }
          }}
        >
          <label htmlFor="issue-resolution" className="font-heading text-text">
            Answer the customer
          </label>
          <p className="mt-1 text-text-secondary">
            Say what was decided and what happens next. It is sent to the customer as you write it, and cannot be changed
            afterwards. Nothing is refunded from here: do that first, then say so.
          </p>
          <Textarea
            id="issue-resolution"
            className="mt-2"
            rows={3}
            maxLength={MAX_RESOLUTION_LENGTH}
            value={resolution}
            onChange={(event) => setResolution(event.target.value)}
          />
          <Button type="submit" size="sm" className="mt-2" disabled={!resolution.trim() || busy}>
            {busy ? "Sending…" : "Send answer"}
          </Button>
        </form>
      )}
      {error ? (
        <p role="alert" className="mt-2 text-danger">
          {error}
        </p>
      ) : null}
    </section>
  );
}

export { IssueDesk };
