# Vendor Figma exports

The 13 vendor screen PNGs from Figma belong in this directory (handoff section 7).
Each vendor screen is built by reproducing its export, so a screen whose PNG is
missing here is not built until the file is added.

Expected screens, mirroring the route table in `docs/HANDOFF.md` section 7:

| Screen | Route |
|---|---|
| Vendor phone OTP, OTP verification | `/vendor/login`, `/vendor/login/verify` |
| Review store registration (step 2 of 2) | `/vendor/register`, `/vendor/register/review` |
| Verification pending | `/vendor/pending` |
| Vendor account | `/vendor/account` |
| Store hours | `/vendor/account/hours` |
| Edit stock & price | `/vendor/items/[id]` |
| Product published | `/vendor/items/[id]/published` |
| Catch Inventory | `/vendor/items` |
| Prepare accepted order | `/vendor/orders/[id]` (accepted / preparing) |
| Decline order | `/vendor/orders/[id]` (bottom sheet) |
| Ready for pickup | `/vendor/orders/[id]` (ready) |
| Vendor notifications | `/vendor/notifications` |
| Order history | `/vendor/orders/history` |
