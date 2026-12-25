import { expect } from "@playwright/test";
import { API } from "./env";
import { codeFor, forgetCodes } from "./mail";

// Several walkthroughs play one party's part through the API, as the README
// describes: the shop accepting an order while the customer's browser watches,
// or a customer ordering so that the shop's screens have something to show.

// What the API answers is read a field or two at a time, by name, so it is left untyped.
export type Json = any;

const json = { "Content-Type": "application/json" };

/** Signs phone in with a code from the mail catcher and returns an access token. */
export async function tokenFor(phone: string, role: "customer" | "vendor"): Promise<string> {
  await forgetCodes(phone);
  const asked = await fetch(`${API}/v1/auth/otp/request`, { method: "POST", headers: json, body: JSON.stringify({ phone }) });
  expect(asked.status, `otp request for ${phone}: ${await asked.clone().text()}`).toBe(200);
  const { challenge } = (await asked.json()) as { challenge: string };
  const verified = await fetch(`${API}/v1/auth/otp/verify`, {
    method: "POST",
    headers: json,
    body: JSON.stringify({ phone, challenge, code: await codeFor(phone), role }),
  });
  expect(verified.status, `otp verify for ${phone}`).toBe(200);
  return ((await verified.json()) as { access: string }).access;
}

/** A request as token's owner, answered or not. */
export function raw(token: string, method: string, path: string, body?: unknown, headers: Record<string, string> = {}): Promise<Response> {
  return fetch(API + path, {
    method,
    headers: { Authorization: "Bearer " + token, ...json, ...headers },
    body: body === undefined || body === null ? undefined : JSON.stringify(body),
  });
}

/** A request as token's owner that has to succeed; returns what came back. */
export async function call(token: string, method: string, path: string, body?: unknown, headers: Record<string, string> = {}): Promise<Json> {
  const res = await raw(token, method, path, body, headers);
  const text = await res.text();
  expect(res.ok, `${method} ${path}: ${res.status} ${text}`).toBe(true);
  return text ? JSON.parse(text) : null;
}

/** What anyone can read without signing in. */
export async function browse(path: string): Promise<Json> {
  const res = await fetch(API + path);
  expect(res.ok, `GET ${path}: ${res.status}`).toBe(true);
  return res.json();
}

/** The address every test customer lives at: inside Gariahat Fish Centre's delivery circle. */
export const HOME_ADDRESS = { label: "Home", line1: "12 Rashbehari Avenue", city: "Kolkata", pincode: "700029", lat: 22.5177, lng: 88.3653 };

/** Places an order as a customer. Each call is a new order. */
export function placeOrder(customer: string, order: { vendor_id: string; address_id: string; items: unknown[]; customer_note?: string | null }): Promise<Json> {
  return call(customer, "POST", "/v1/orders", { payment_method: "cod", ...order }, { "Idempotency-Key": crypto.randomUUID() });
}

/** The steps a shop takes an order through, in order. */
export const SHOP_STEPS = ["accept", "preparing", "ready", "out-for-delivery", "delivered"] as const;

/** Takes an order from wherever it is through the given steps, as the shop's owner. */
export async function shopTakes(owner: string, orderId: string, steps: readonly string[] = SHOP_STEPS): Promise<void> {
  for (const step of steps) await call(owner, "POST", `/v1/vendor/orders/${orderId}/${step}`);
}
