"use client";

import * as React from "react";
import type { Schemas } from "@maach/api-client";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";

type AdminDocument = Schemas["AdminDocument"];

const KIND_LABEL: Record<Schemas["DocumentKind"], string> = {
  trade_license: "Trade licence",
  fssai: "FSSAI licence",
  gst: "GST certificate",
  bank_proof: "Bank proof",
  id_proof: "ID proof",
};

const TYPE_LABEL: Record<Schemas["DocumentContentType"], string> = {
  "application/pdf": "PDF",
  "image/jpeg": "JPEG",
  "image/png": "PNG",
};

const DOCUMENT_STATUS: Record<AdminDocument["status"], { label: string; tone: "success" | "warning" | "danger" }> = {
  pending: { label: "To review", tone: "warning" },
  approved: { label: "Accepted", tone: "success" },
  rejected: { label: "Rejected", tone: "danger" },
};

function formatSize(bytes: number): string {
  return bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

type State =
  | { status: "loading" }
  | { status: "error"; message: string }
  | { status: "ready"; documents: AdminDocument[]; expired: boolean };

// A store's KYC documents. The links are signed for five minutes, so they are
// fetched when the panel opens and withdrawn from the page when they lapse.
function VendorDocuments({ vendorId }: { vendorId: string }) {
  const [state, setState] = React.useState<State>({ status: "loading" });
  const [attempt, setAttempt] = React.useState(0);

  React.useEffect(() => {
    let current = true;
    let expiry: number | undefined;
    void (async () => {
      try {
        const { data, error, response } = await api.GET("/v1/admin/vendors/{id}/documents", {
          params: { path: { id: vendorId } },
        });
        if (!current) {
          return;
        }
        if (!data) {
          setState({ status: "error", message: describeError(error, response) });
          return;
        }
        setState({ status: "ready", documents: data.items, expired: false });
        const lifetime = Math.min(...data.items.map((document) => document.url_expires_in));
        if (Number.isFinite(lifetime)) {
          // Stop offering a link a little before it actually stops working.
          expiry = window.setTimeout(
            () => setState((now) => (now.status === "ready" ? { ...now, expired: true } : now)),
            Math.max(0, lifetime - 15) * 1000,
          );
        }
      } catch {
        if (current) {
          setState({ status: "error", message: NETWORK_ERROR });
        }
      }
    })();
    return () => {
      current = false;
      window.clearTimeout(expiry);
    };
  }, [vendorId, attempt]);

  const reload = () => {
    setState({ status: "loading" });
    setAttempt((count) => count + 1);
  };

  return (
    <div>
      <h3 className="text-sm text-text">Documents</h3>
      {state.status === "loading" ? <p className="mt-2 text-sm text-text-secondary">Loading documents…</p> : null}
      {state.status === "error" ? (
        <div className="mt-2">
          <p role="alert" className="text-sm text-danger">
            {state.message}
          </p>
          <Button variant="secondary" size="sm" className="mt-2" onClick={reload}>
            Try again
          </Button>
        </div>
      ) : null}
      {state.status === "ready" && state.documents.length === 0 ? (
        <p className="mt-2 text-sm text-text-secondary">This store has not uploaded any documents.</p>
      ) : null}
      {state.status === "ready" && state.documents.length > 0 ? (
        <>
          <ul className="mt-2 divide-y divide-border rounded-card border border-border bg-surface">
            {state.documents.map((document) => (
              <li key={document.id} className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                <div>
                  <p className="font-heading text-text">{KIND_LABEL[document.kind]}</p>
                  <p className="text-text-secondary">
                    {TYPE_LABEL[document.content_type]}, {formatSize(document.size_bytes)}
                  </p>
                </div>
                <div className="flex items-center gap-3">
                  <Badge tone={DOCUMENT_STATUS[document.status].tone}>{DOCUMENT_STATUS[document.status].label}</Badge>
                  {state.expired ? null : (
                    // noreferrer: the storage service has no business knowing which admin page opened the file.
                    <a
                      href={document.url}
                      target="_blank"
                      rel="noreferrer"
                      className="font-heading text-primary underline-offset-4 hover:underline"
                    >
                      Open
                    </a>
                  )}
                </div>
              </li>
            ))}
          </ul>
          {state.expired ? (
            <div className="mt-2 flex items-center gap-3">
              <p className="text-sm text-text-secondary">The links have expired.</p>
              <Button variant="secondary" size="sm" onClick={reload}>
                Get new links
              </Button>
            </div>
          ) : (
            <p className="mt-2 text-sm text-text-secondary">Links work for 5 minutes.</p>
          )}
        </>
      ) : null}
    </div>
  );
}

export { VendorDocuments };
