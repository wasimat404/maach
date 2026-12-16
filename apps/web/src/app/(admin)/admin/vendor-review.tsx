"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { cn } from "@/lib/utils";

import { VendorDocuments } from "./vendor-documents";

type Vendor = Schemas["Vendor"];
type Status = Schemas["VendorStatus"];
type Filter = Status | "all";

const FILTERS: { value: Filter; label: string }[] = [
  { value: "pending_review", label: "Pending review" },
  { value: "approved", label: "Approved" },
  { value: "rejected", label: "Rejected" },
  { value: "suspended", label: "Suspended" },
  { value: "all", label: "All" },
];

const STATUS: Record<Status, { label: string; tone: "success" | "warning" | "danger" | "neutral" }> = {
  draft: { label: "Draft", tone: "neutral" },
  pending_review: { label: "Pending review", tone: "warning" },
  approved: { label: "Approved", tone: "success" },
  rejected: { label: "Rejected", tone: "danger" },
  suspended: { label: "Suspended", tone: "danger" },
};

const dateTime = new Intl.DateTimeFormat("en-IN", {
  dateStyle: "medium",
  timeStyle: "short",
  timeZone: "Asia/Kolkata",
});

const MIN_REASON_LENGTH = 5;

function VendorReview() {
  const [filter, setFilter] = React.useState<Filter>("pending_review");
  const [vendors, setVendors] = React.useState<Vendor[]>([]);
  const [nextCursor, setNextCursor] = React.useState<string | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [expandedId, setExpandedId] = React.useState<string | null>(null);
  const [busyId, setBusyId] = React.useState<string | null>(null);
  const [confirming, setConfirming] = React.useState<{ action: "reject" | "suspend"; vendor: Vendor } | null>(null);
  const [reason, setReason] = React.useState("");
  // Only the latest list request may write to state; a slow earlier one is dropped.
  const latestRequest = React.useRef(0);

  const load = React.useCallback(async (status: Filter, cursor: string | null) => {
    const request = ++latestRequest.current;
    setLoading(true);
    setError(null);
    try {
      const {
        data,
        error: apiError,
        response,
      } = await api.GET("/v1/admin/vendors", {
        params: { query: { status: status === "all" ? undefined : status, cursor: cursor ?? undefined } },
      });
      if (request !== latestRequest.current) {
        return;
      }
      if (!data) {
        setError(describeError(apiError, response));
        return;
      }
      setVendors((current) => (cursor ? [...current, ...data.items] : data.items));
      setNextCursor(data.next_cursor);
    } catch {
      if (request === latestRequest.current) {
        setError(NETWORK_ERROR);
      }
    } finally {
      if (request === latestRequest.current) {
        setLoading(false);
      }
    }
  }, []);

  React.useEffect(() => {
    void load(filter, null);
  }, [filter, load]);

  const changeFilter = (next: Filter) => {
    if (next === filter) {
      return;
    }
    setVendors([]);
    setNextCursor(null);
    setExpandedId(null);
    setFilter(next);
  };

  // After a decision the store either still belongs in this list or leaves it.
  const applyDecision = (updated: Vendor) => {
    setVendors((current) =>
      filter === "all" || updated.status === filter
        ? current.map((vendor) => (vendor.id === updated.id ? updated : vendor))
        : current.filter((vendor) => vendor.id !== updated.id),
    );
  };

  const decide = async (vendor: Vendor, action: "approve" | "reject" | "suspend", rejectReason?: string) => {
    setBusyId(vendor.id);
    setError(null);
    try {
      const path = { id: vendor.id };
      const result =
        action === "approve"
          ? await api.POST("/v1/admin/vendors/{id}/approve", { params: { path } })
          : action === "suspend"
            ? await api.POST("/v1/admin/vendors/{id}/suspend", { params: { path } })
            : await api.POST("/v1/admin/vendors/{id}/reject", {
                params: { path },
                body: { reason: rejectReason ?? "" },
              });
      if (!result.data) {
        setError(`${vendor.name}: ${describeError(result.error, result.response)}`);
        return;
      }
      applyDecision(result.data);
      setConfirming(null);
      setReason("");
    } catch {
      setError(NETWORK_ERROR);
    } finally {
      setBusyId(null);
    }
  };

  const trimmedReason = reason.trim();

  return (
    <section className="mt-6" aria-label="Stores">
      <div role="group" aria-label="Filter by status" className="flex flex-wrap gap-2">
        {FILTERS.map((option) => (
          <button
            key={option.value}
            type="button"
            aria-pressed={filter === option.value}
            onClick={() => changeFilter(option.value)}
            className={cn(
              "h-10 rounded-chip border px-4 text-sm font-heading transition-colors",
              filter === option.value
                ? "border-primary bg-primary text-primary-foreground"
                : "border-border bg-surface text-text-secondary hover:bg-primary-soft",
            )}
          >
            {option.label}
          </button>
        ))}
      </div>

      {error ? (
        <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}

      <Card className="mt-4 p-0">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Store</TableHead>
              <TableHead>Contact</TableHead>
              <TableHead>Area</TableHead>
              <TableHead>Submitted</TableHead>
              <TableHead>Status</TableHead>
              <TableHead className="text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {vendors.map((vendor) => {
              const expanded = expandedId === vendor.id;
              const busy = busyId === vendor.id;
              return (
                <React.Fragment key={vendor.id}>
                  <TableRow className={expanded ? "border-0" : undefined}>
                    <TableCell>
                      {/* A table cell ignores min-width, so the floor that keeps a
                          store's name on one line sits on a block inside it. */}
                      <div className="min-w-48">
                        <p className="font-heading">{vendor.name}</p>
                        <p className="text-text-secondary">{vendor.slug}</p>
                      </div>
                    </TableCell>
                    <TableCell>
                      <p>{vendor.phone}</p>
                      {vendor.email ? <p className="text-text-secondary">{vendor.email}</p> : null}
                    </TableCell>
                    <TableCell>
                      {vendor.city} {vendor.pincode}
                    </TableCell>
                    <TableCell className="whitespace-nowrap">{dateTime.format(new Date(vendor.created_at))}</TableCell>
                    <TableCell>
                      <Badge tone={STATUS[vendor.status].tone}>{STATUS[vendor.status].label}</Badge>
                    </TableCell>
                    <TableCell>
                      <div className="flex justify-end gap-2">
                        <Button
                          variant="ghost"
                          size="sm"
                          aria-expanded={expanded}
                          onClick={() => setExpandedId(expanded ? null : vendor.id)}
                        >
                          {expanded ? "Hide details" : "Details"}
                        </Button>
                        {vendor.status === "pending_review" || vendor.status === "suspended" ? (
                          <Button size="sm" disabled={busy} onClick={() => void decide(vendor, "approve")}>
                            {vendor.status === "suspended" ? "Reinstate" : "Approve"}
                          </Button>
                        ) : null}
                        {vendor.status === "pending_review" ? (
                          <Button
                            variant="secondary"
                            size="sm"
                            disabled={busy}
                            onClick={() => setConfirming({ action: "reject", vendor })}
                          >
                            Reject
                          </Button>
                        ) : null}
                        {vendor.status === "approved" ? (
                          <Button
                            variant="destructive"
                            size="sm"
                            disabled={busy}
                            onClick={() => setConfirming({ action: "suspend", vendor })}
                          >
                            Suspend
                          </Button>
                        ) : null}
                      </div>
                    </TableCell>
                  </TableRow>
                  {expanded ? (
                    <TableRow>
                      <TableCell colSpan={6} className="bg-bg">
                        <VendorDetails vendor={vendor} />
                      </TableCell>
                    </TableRow>
                  ) : null}
                </React.Fragment>
              );
            })}
            {vendors.length === 0 ? (
              <TableRow>
                <TableCell colSpan={6} className="py-10 text-center text-text-secondary">
                  {loading ? "Loading stores…" : error ? "The list could not be loaded." : "No stores with this status."}
                </TableCell>
              </TableRow>
            ) : null}
          </TableBody>
        </Table>
      </Card>

      {error && vendors.length === 0 && !loading ? (
        <Button variant="secondary" className="mt-4" onClick={() => void load(filter, null)}>
          Try again
        </Button>
      ) : null}
      {nextCursor ? (
        <Button variant="secondary" className="mt-4" disabled={loading} onClick={() => void load(filter, nextCursor)}>
          {loading ? "Loading…" : "Load more"}
        </Button>
      ) : null}

      <Dialog
        open={confirming !== null}
        onOpenChange={(open) => {
          if (!open && busyId === null) {
            setConfirming(null);
            setReason("");
          }
        }}
      >
        {confirming ? (
          <DialogContent>
            {confirming.action === "reject" ? (
              <>
                <DialogTitle>Reject {confirming.vendor.name}?</DialogTitle>
                <DialogDescription>
                  The vendor sees this reason and can correct their details and submit again.
                </DialogDescription>
                <label htmlFor="reject-reason" className="mt-4 block text-sm font-heading text-text">
                  Reason
                </label>
                <Textarea
                  id="reject-reason"
                  className="mt-2"
                  maxLength={500}
                  value={reason}
                  onChange={(event) => setReason(event.target.value)}
                  placeholder="For example: the trade licence photo is not readable"
                />
              </>
            ) : (
              <>
                <DialogTitle>Suspend {confirming.vendor.name}?</DialogTitle>
                <DialogDescription>
                  The store stops taking orders straight away. You can reinstate it later.
                </DialogDescription>
              </>
            )}
            <DialogFooter>
              <Button
                variant="secondary"
                size="sm"
                disabled={busyId !== null}
                onClick={() => {
                  setConfirming(null);
                  setReason("");
                }}
              >
                Cancel
              </Button>
              <Button
                variant="destructive"
                size="sm"
                disabled={
                  busyId !== null || (confirming.action === "reject" && trimmedReason.length < MIN_REASON_LENGTH)
                }
                onClick={() => void decide(confirming.vendor, confirming.action, trimmedReason)}
              >
                {confirming.action === "reject" ? "Reject store" : "Suspend store"}
              </Button>
            </DialogFooter>
          </DialogContent>
        ) : null}
      </Dialog>
    </section>
  );
}

function VendorDetails({ vendor }: { vendor: Vendor }) {
  const address = [vendor.line1, vendor.line2, vendor.city, vendor.pincode].filter(Boolean).join(", ");
  return (
    <div className="grid gap-6 py-2 md:grid-cols-2">
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
        <dt className="text-text-secondary">Address</dt>
        <dd>{address}</dd>
        <dt className="text-text-secondary">Location</dt>
        <dd>
          {vendor.location.lat.toFixed(5)}, {vendor.location.lng.toFixed(5)}
        </dd>
        <dt className="text-text-secondary">Delivery radius</dt>
        <dd>{(vendor.delivery_radius_m / 1000).toFixed(1)} km</dd>
        {vendor.description ? (
          <>
            <dt className="text-text-secondary">About</dt>
            <dd>{vendor.description}</dd>
          </>
        ) : null}
        {vendor.approved_at ? (
          <>
            <dt className="text-text-secondary">Approved</dt>
            <dd>{dateTime.format(new Date(vendor.approved_at))}</dd>
          </>
        ) : null}
        {vendor.rejected_reason ? (
          <>
            <dt className="text-text-secondary">Rejection reason</dt>
            <dd>{vendor.rejected_reason}</dd>
          </>
        ) : null}
      </dl>
      <VendorDocuments vendorId={vendor.id} />
    </div>
  );
}

export { VendorReview };
