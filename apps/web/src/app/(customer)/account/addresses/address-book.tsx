"use client";

import * as React from "react";
import { usePathname, useRouter } from "next/navigation";
import { MapPin, Plus } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { TopBar } from "@/components/top-bar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { stagger } from "@/lib/motion";
import { choosePlace, getPlace, placeFromAddress } from "@/lib/place";
import { useSession } from "@/lib/use-session";

import { AddressForm } from "./address-form";

type Address = Schemas["Address"];

// The quiet blue actions along the foot of an address card.
const TEXT_BUTTON =
  "rounded-button text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:text-text-muted";

// The API's limit (addresses.MaxPerUser). The screen stops offering "add" at
// the limit; the API is what enforces it.
const MAX_ADDRESSES = 10;

type Book =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; addresses: Address[] };

/** Which dialog is open, if any. */
type Open = { kind: "add" } | { kind: "edit"; address: Address } | { kind: "remove"; address: Address } | null;

/**
 * Keeps the place the storefront is browsed from in step with the address it
 * came from: an edited address moves it, a removed one clears it.
 */
function syncPlace(addressId: string, next: Address | null) {
  const place = getPlace();
  if (place.status === "chosen" && place.place.addressId === addressId) {
    choosePlace(next ? placeFromAddress(next) : null);
  }
}

function AddressBook() {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const [book, setBook] = React.useState<Book>({ status: "loading" });
  const [open, setOpen] = React.useState<Open>(null);
  const [busyId, setBusyId] = React.useState<string | null>(null);
  const [notice, setNotice] = React.useState<string | null>(null);

  // Addresses belong to an account; a visitor is sent to sign in and back.
  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  const load = React.useCallback(async () => {
    try {
      const { data, error, response } = await api.GET("/v1/me/addresses");
      setBook(data ? { status: "ready", addresses: data.items } : { status: "failed", message: describeError(error, response) });
    } catch {
      setBook({ status: "failed", message: NETWORK_ERROR });
    }
  }, []);

  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (signedIn) {
      void load();
    }
  }, [signedIn, load]);

  const saved = (address: Address) => {
    syncPlace(address.id, address);
    setOpen(null);
    setNotice(null);
    // Reload rather than patch the list: saving can change which address is the default.
    void load();
  };

  const makeDefault = async (address: Address) => {
    setBusyId(address.id);
    setNotice(null);
    try {
      const { data, error, response } = await api.PATCH("/v1/me/addresses/{id}", {
        params: { path: { id: address.id } },
        body: { is_default: true },
      });
      if (!data) {
        setNotice(describeError(error, response));
      }
      await load();
    } catch {
      setNotice(NETWORK_ERROR);
    } finally {
      setBusyId(null);
    }
  };

  const remove = async (address: Address) => {
    setBusyId(address.id);
    setNotice(null);
    try {
      const { error, response } = await api.DELETE("/v1/me/addresses/{id}", { params: { path: { id: address.id } } });
      // Already gone (removed in another tab) is the outcome that was asked for.
      if (response.ok || response.status === 404) {
        syncPlace(address.id, null);
      } else {
        setNotice(describeError(error, response));
      }
      setOpen(null);
      await load();
    } catch {
      setNotice(NETWORK_ERROR);
      setOpen(null);
    } finally {
      setBusyId(null);
    }
  };

  const addresses = book.status === "ready" ? book.addresses : [];
  const full = addresses.length >= MAX_ADDRESSES;

  return (
    <main className="pb-10">
      <TopBar title="Your addresses" back={{ href: "/account", label: "Your account" }} />

      <div className="px-gutter pt-5">
        {!signedIn || book.status === "loading" ? <ListSkeleton label="Loading…" rows={2} /> : null}

        {signedIn && book.status === "failed" ? (
          <div>
            <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
              {book.message}
            </p>
            <Button variant="secondary" className="mt-4" onClick={() => void load()}>
              Try again
            </Button>
          </div>
        ) : null}

        {signedIn && book.status === "ready" ? (
          <>
            {notice ? (
              <p role="alert" className="mb-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
                {notice}
              </p>
            ) : null}

            {addresses.length === 0 ? (
              <div className="flex animate-rise flex-col items-center pt-11 text-center">
                <span className="flex size-20 items-center justify-center rounded-chip bg-primary-soft text-primary">
                  <MapPin className="size-9" aria-hidden="true" />
                </span>
                <p className="mt-6 max-w-[30ch] text-sm text-text-secondary">
                  You have not saved an address yet. Add the one you want your fish delivered to.
                </p>
              </div>
            ) : (
              <ul className="grid gap-card-gap">
                {addresses.map((address, index) => (
                  <li key={address.id} className="animate-rise" style={stagger(index)}>
                    <Card elevation="raised">
                      <div className="flex items-start justify-between gap-3">
                        <h2 className="font-heading text-text">{address.label}</h2>
                        {address.is_default ? <Badge tone="success">Default</Badge> : null}
                      </div>
                      <p className="mt-1 text-sm text-text-secondary">
                        {[address.line1, address.line2, address.city, address.pincode].filter(Boolean).join(", ")}
                      </p>
                      {address.landmark ? (
                        <p className="mt-1 text-sm text-text-secondary">Landmark: {address.landmark}</p>
                      ) : null}
                      <div className="mt-4 flex flex-wrap gap-x-5 gap-y-2 border-t border-border pt-3 text-sm font-heading">
                        <button type="button" className={TEXT_BUTTON} onClick={() => setOpen({ kind: "edit", address })}>
                          Edit
                        </button>
                        {address.is_default ? null : (
                          <button
                            type="button"
                            className={TEXT_BUTTON}
                            disabled={busyId !== null}
                            onClick={() => void makeDefault(address)}
                          >
                            Make default
                          </button>
                        )}
                        <button
                          type="button"
                          className="rounded-button text-danger focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-danger"
                          onClick={() => setOpen({ kind: "remove", address })}
                        >
                          Remove
                        </button>
                      </div>
                    </Card>
                  </li>
                ))}
              </ul>
            )}

            <Button className="mt-6" fullWidth disabled={full} onClick={() => setOpen({ kind: "add" })}>
              <Plus aria-hidden="true" />
              Add an address
            </Button>
            {full ? (
              <p className="mt-2 text-sm text-text-secondary">
                An account holds up to {MAX_ADDRESSES} addresses. Remove one to add another.
              </p>
            ) : null}
          </>
        ) : null}
      </div>

      <Dialog open={open !== null} onOpenChange={(next) => (next ? undefined : setOpen(null))}>
        {open?.kind === "add" || open?.kind === "edit" ? (
          <AddressForm
            // A fresh form per address, so one edit never starts from another's fields.
            key={open.kind === "edit" ? open.address.id : "new"}
            address={open.kind === "edit" ? open.address : null}
            onSaved={saved}
            onCancel={() => setOpen(null)}
          />
        ) : null}
        {open?.kind === "remove" ? (
          <DialogContent>
            <DialogTitle>Remove {open.address.label}?</DialogTitle>
            <DialogDescription>
              {open.address.line1}, {open.address.city} {open.address.pincode}. Orders already sent there are not affected.
            </DialogDescription>
            <DialogFooter>
              <Button variant="secondary" onClick={() => setOpen(null)} disabled={busyId !== null}>
                Keep it
              </Button>
              <Button variant="destructive" onClick={() => void remove(open.address)} disabled={busyId !== null}>
                {busyId === open.address.id ? "Removing…" : "Remove"}
              </Button>
            </DialogFooter>
          </DialogContent>
        ) : null}
      </Dialog>
    </main>
  );
}

export { AddressBook };
