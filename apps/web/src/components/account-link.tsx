"use client";

import Link from "next/link";

import { signOut } from "@/lib/api";
import { useSession } from "@/lib/use-session";

// "Sign in" for a visitor; who is signed in, and a way out, otherwise.
function AccountLink() {
  const session = useSession();

  if (session.status === "loading") {
    return <span className="h-5" aria-hidden="true" />;
  }
  if (session.status === "signed-out") {
    return (
      <Link href="/login" className="text-sm font-heading text-primary">
        Sign in
      </Link>
    );
  }
  return (
    <span className="flex flex-wrap items-center justify-end gap-x-3 gap-y-1 text-sm">
      <span className="text-text-secondary">{session.user.phone ?? session.user.email}</span>
      <Link href="/orders" className="font-heading text-primary">
        Orders
      </Link>
      <Link href="/account/addresses" className="font-heading text-primary">
        Addresses
      </Link>
      <button type="button" className="font-heading text-primary" onClick={() => void signOut()}>
        Sign out
      </button>
    </span>
  );
}

export { AccountLink };
