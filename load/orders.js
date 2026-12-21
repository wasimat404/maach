// k6 load test for ordering: many customers buying the same fish at once.
//
// The gate is not a latency number. It is that fish which is not there is
// never sold: when the test ends, what the store's stock fell by is exactly
// what the orders that were accepted add up to, and the stock is not negative.
// Latency and error thresholds are there to show the API stays healthy while
// it holds that line.
//
// It needs a local stack whose sign-in codes go to the mail catcher
// (SMS_PROVIDER=smtp, as `make dev` sets), the demo seed, and an API started
// with TRUSTED_PROXY_HOPS=1 so that each simulated customer has their own
// address for the sign-in rate limit:
//
//   make seed && TRUSTED_PROXY_HOPS=1 make dev
//   make load-orders
//
// It signs in CUSTOMERS new customers, gives each an address in Gariahat, and
// has them order rohu from the demo store at RATE orders a second until the
// stock runs out and beyond. Run it against a scratch database: it leaves
// orders behind.
//
// One account may have only so many orders under way and may place only so
// many in ten minutes, and this test sends far more than that from each. So
// it holds a second line as well: when it ends, no customer has more
// unfinished orders than one person is allowed, however many they sent at
// once.
import http from "k6/http";
import { check, fail, sleep } from "k6";
import { Counter } from "k6/metrics";

const API = __ENV.API_URL || "http://localhost:8080";
const MAIL = __ENV.MAIL_URL || "http://localhost:8025";
const STORE_SLUG = __ENV.STORE_SLUG || "gariahat-fish-centre";
const VENDOR_PHONE = __ENV.VENDOR_PHONE || "+919000000002";
const CUSTOMERS = Number(__ENV.CUSTOMERS || 40);
const GRAMS = 1000;
// orders.MaxOpenOrders in the API.
const MAX_OPEN_ORDERS = 3;

const placed = new Counter("orders_placed");
const soldOut = new Counter("orders_refused_sold_out");
const overLimit = new Counter("orders_refused_account_limit");

export const options = {
  scenarios: {
    rush: {
      executor: "constant-arrival-rate",
      rate: Number(__ENV.RATE || 50),
      timeUnit: "1s",
      duration: __ENV.DURATION || "30s",
      preAllocatedVUs: 100,
      maxVUs: 400,
    },
  },
  thresholds: {
    // "Sold out" and "you have enough orders already" are correct answers,
    // not failures; see expectedStatuses below.
    http_req_failed: ["rate==0"],
    "http_req_duration{name:POST /v1/orders}": ["p(95)<500"],
    checks: ["rate==1"],
    dropped_iterations: ["count==0"],
  },
  setupTimeout: "3m",
};

const json = { "Content-Type": "application/json" };

// Signs a phone in through the real OTP flow, reading the code from the mail
// catcher. One sign-in at a time, so the newest message is always ours.
function signIn(phone, role, ip) {
  http.del(`${MAIL}/api/v1/messages`);
  const headers = Object.assign({ "X-Forwarded-For": ip }, json);
  const asked = http.post(`${API}/v1/auth/otp/request`, JSON.stringify({ phone }), { headers });
  if (asked.status !== 200) {
    fail(`otp request for ${phone}: ${asked.status} ${asked.body}`);
  }
  for (let i = 0; i < 40; i++) {
    const list = http.get(`${MAIL}/api/v1/messages`).json("messages");
    if (list && list.length > 0) {
      const text = http.get(`${MAIL}/api/v1/message/${list[0].ID}`).json("Text");
      const code = /\b(\d{6})\b/.exec(text)[1];
      const challenge = asked.json("challenge");
      const res = http.post(`${API}/v1/auth/otp/verify`, JSON.stringify({ phone, challenge, code, role }), { headers });
      if (res.status !== 200) {
        fail(`otp verify for ${phone}: ${res.status} ${res.body}`);
      }
      return res.json("access");
    }
    sleep(0.1);
  }
  fail(`no sign-in code arrived for ${phone}`);
}

function rohuAt(store) {
  const item = store.items.find((i) => i.fish.slug === "rohu");
  if (!item) {
    fail("the store does not list rohu");
  }
  return item;
}

function storeStock(vendor) {
  const res = http.get(`${API}/v1/vendor/items?limit=100`, { headers: { Authorization: `Bearer ${vendor}` } });
  return res.json("items").find((i) => i.fish.slug === "rohu").stock_grams;
}

export function setup() {
  const page = http.get(`${API}/v1/vendors/${STORE_SLUG}`);
  if (page.status !== 200) {
    fail(`store page: ${page.status}. Is the demo seed loaded?`);
  }
  const store = page.json();
  const rohu = rohuAt(store);
  const vendor = signIn(VENDOR_PHONE, "vendor", "10.250.0.1");

  // A run of numbers nobody else uses, different on every run.
  const base = 7000000000 + (Date.now() % 900000) * 1000;
  const customers = [];
  for (let i = 0; i < CUSTOMERS; i++) {
    const token = signIn(`+91${base + i}`, "customer", `10.251.${Math.floor(i / 250)}.${(i % 250) + 1}`);
    const address = http.post(
      `${API}/v1/me/addresses`,
      JSON.stringify({ label: "Home", line1: "12 Hindustan Park", city: "Kolkata", pincode: "700029", lat: 22.5177, lng: 88.3653 }),
      { headers: Object.assign({ Authorization: `Bearer ${token}` }, json) },
    );
    if (address.status !== 201) {
      fail(`address: ${address.status} ${address.body}`);
    }
    customers.push({ token, addressId: address.json("id") });
  }
  return { vendor, customers, storeId: store.shop.id, itemId: rohu.id, stockBefore: storeStock(vendor) };
}

export default function (data) {
  const who = data.customers[Math.floor(Math.random() * data.customers.length)];
  const body = JSON.stringify({
    vendor_id: data.storeId,
    address_id: who.addressId,
    payment_method: "cod",
    items: [{ vendor_item_id: data.itemId, cut_code: "whole", quantity_grams: GRAMS }],
  });
  const res = http.post(`${API}/v1/orders`, body, {
    headers: Object.assign({ Authorization: `Bearer ${who.token}`, "Idempotency-Key": `${__VU}-${__ITER}-${Date.now()}` }, json),
    tags: { name: "POST /v1/orders" },
    // 422 cart_invalid is the store saying "none left". 409 and 429 are the
    // account's own limits, which is what most of this test's requests hear.
    responseCallback: http.expectedStatuses(201, 409, 422, 429),
  });
  const code = res.status === 201 ? "" : res.json("error.code");
  if (res.status === 201) {
    placed.add(1);
  } else if (code === "cart_invalid") {
    soldOut.add(1);
  } else {
    overLimit.add(1);
  }
  check(res, {
    "created, or refused for stock or for the account's limit": (r) =>
      r.status === 201 || ["cart_invalid", "too_many_open_orders", "rate_limited"].includes(code),
  });
}

export function teardown(data) {
  const auth = { headers: { Authorization: `Bearer ${data.vendor}` } };
  const stockAfter = storeStock(data.vendor);

  // Add up what the store's waiting orders hold. This counts every such
  // order, not only this run's, which is why the test wants a scratch
  // database that starts with none.
  let grams = 0;
  let orders = 0;
  const perCustomer = {};
  let cursor = "";
  do {
    const res = http.get(`${API}/v1/vendor/orders?status=placed&limit=100${cursor ? `&cursor=${cursor}` : ""}`, auth);
    for (const order of res.json("items")) {
      orders++;
      perCustomer[order.customer_phone] = (perCustomer[order.customer_phone] || 0) + 1;
      for (const item of order.items) {
        if (item.vendor_item_id === data.itemId) {
          grams += item.quantity_grams;
        }
      }
    }
    cursor = res.json("next_cursor") || "";
  } while (cursor);

  const fell = data.stockBefore - stockAfter;
  console.log(`stock: ${data.stockBefore} g before, ${stockAfter} g after, fell by ${fell} g`);
  console.log(`orders placed: ${orders}, holding ${grams} g`);
  if (stockAfter < 0 || fell !== grams) {
    fail(`OVERSOLD OR LOST STOCK: stock fell by ${fell} g but orders hold ${grams} g`);
  }
  console.log("no oversell: the stock fell by exactly what was ordered");

  const most = Math.max(0, ...Object.values(perCustomer));
  console.log(`most orders one customer has under way: ${most}`);
  if (most > MAX_OPEN_ORDERS) {
    fail(`A CUSTOMER HOLDS ${most} ORDERS: the limit of ${MAX_OPEN_ORDERS} was raced past`);
  }
}
