#!/usr/bin/env python3
"""Failure tests against the load stack (API :8090, maach-load-postgres, maach-load-redis).
Each scenario breaks one thing, asks the API a few questions, and mends it.
Prints one line per observation; nothing here is asserted silently."""
import json, subprocess, sys, time, urllib.request, urllib.error, uuid, statistics

S = sys.argv[1]
API = "http://localhost:8090"
fx = json.load(open(S + "/fixture.json"))

def call(method, path, token=None, body=None, headers=None, timeout=40):
    req = urllib.request.Request(API + path, method=method, data=json.dumps(body).encode() if body is not None else None)
    req.add_header("Content-Type", "application/json"); req.add_header("X-Forwarded-For", "10.77.%d.%d" % (int(time.time()) % 250, uuid.uuid4().int % 250))
    if token: req.add_header("Authorization", "Bearer " + token)
    for k, v in (headers or {}).items(): req.add_header(k, v)
    t = time.time()
    try:
        r = urllib.request.urlopen(req, timeout=timeout); code, raw, hdr = r.status, r.read(), dict(r.headers)
    except urllib.error.HTTPError as e:
        code, raw, hdr = e.code, e.read(), dict(e.headers)
    except Exception as e:
        return 0, round((time.time() - t) * 1000), str(e)[:60], {}
    try: data = json.loads(raw)
    except Exception: data = raw[:80]
    return code, round((time.time() - t) * 1000), data, hdr

_n = [0]
def customer():
    _n[0] += 1
    return fx["customers"][5000 + _n[0]]          # a fresh customer each time: nobody hits their three-order limit
def order(c=None, key=None):
    c = c or customer(); shop = fx["shops"][c["shop"]]; item = shop["items"][1]
    body = {"vendor_id": shop["id"], "address_id": c["address_id"], "payment_method": "cod",
            "items": [{"vendor_item_id": item["id"], "cut_code": "whole", "quantity_grams": 500}]}
    return call("POST", "/v1/orders", c["token"], body, {"Idempotency-Key": key or "fail-" + uuid.uuid4().hex})
def nearby(c=None):
    c = c or customer(); return call("GET", "/v1/vendors?lat=%.5f&lng=%.5f" % (c["lat"], c["lng"]))
def ready(): return call("GET", "/readyz")
def podman(*a): subprocess.run(["podman", *a], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
def show(label, result):
    code, ms, data, hdr = result
    detail = ""
    if isinstance(data, dict):
        detail = data.get("status") or (data.get("error") or {}).get("code") or ("order " + data["number"] if "number" in data else "")
        if "checks" in data: detail += " " + json.dumps(data["checks"])
    elif data: detail = str(data)
    if hdr.get("Retry-After"): detail += " retry-after=" + hdr["Retry-After"]
    print("    %-46s %3d in %5d ms  %s" % (label, code, ms, detail)); sys.stdout.flush()
def many(label, fn, n=30):
    rs = [fn() for _ in range(n)]; ms = sorted(r[1] for r in rs); codes = {}
    for r in rs: codes[r[0]] = codes.get(r[0], 0) + 1
    print("    %-46s %s  ms: med %d p95 %d max %d" % (label + " x%d" % n, codes, ms[len(ms)//2], ms[int(len(ms)*.95)], ms[-1])); sys.stdout.flush()

def warm():
    for _ in range(3): nearby(fx["customers"][0])

print("== baseline"); warm(); show("readyz", ready()); show("nearby", nearby()); show("place order", order())

print("== F1 Redis stopped (connection refused)")
podman("stop", "-t", "1", "maach-load-redis"); time.sleep(1.5)
show("readyz", ready()); show("nearby, first", nearby()); many("nearby", nearby); show("place order, first", order()); many("place order", order, 15)
show("request a sign-in code", call("POST", "/v1/auth/otp/request", body={"phone": "+917999900001"}))
podman("start", "maach-load-redis"); time.sleep(3.5)
show("readyz after restart", ready()); show("place order after restart", order())

print("== F2 Redis frozen (accepts connections, never answers)")
podman("pause", "maach-load-redis"); time.sleep(0.5)
show("nearby, first", nearby()); show("nearby, second", nearby()); show("nearby, third", nearby()); many("nearby", nearby); show("place order", order()); many("place order", order, 15); show("readyz", ready())
podman("unpause", "maach-load-redis"); time.sleep(3.5)
show("readyz after thaw", ready()); many("nearby after thaw", nearby, 10)

print("== F3 Postgres stopped")
warm(); podman("stop", "-t", "2", "maach-load-postgres"); time.sleep(1.5)
show("readyz", ready()); show("nearby, a place already read", nearby(fx["customers"][0])); show("nearby, a place not read before", nearby(fx["customers"][19990]))
show("place order", order()); many("place order", order, 10)
podman("start", "maach-load-postgres")
for i in range(30):
    time.sleep(1)
    if ready()[0] == 200: print("    ready again %d s after Postgres was started, with no restart of the API" % (i + 1)); break
show("place order after recovery", order()); show("nearby after recovery", nearby())

print("== F4 Postgres frozen (never answers)")
warm(); podman("pause", "maach-load-postgres"); time.sleep(0.3)
show("place order", order()); show("orders list", call("GET", "/v1/orders", customer()["token"])); show("readyz", ready()); show("nearby, a place already read", nearby(fx["customers"][0]))
podman("unpause", "maach-load-postgres"); time.sleep(2)
show("readyz after thaw", ready()); show("place order after thaw", order())

print("== F5 one press sent again after the answer was lost")
c = customer(); key = "fail-" + uuid.uuid4().hex
first = order(c, key); again = order(c, key)
show("first", first); show("the same request again", again)
print("    same order both times: %s" % (isinstance(first[2], dict) and isinstance(again[2], dict) and first[2].get("id") == again[2].get("id")))
