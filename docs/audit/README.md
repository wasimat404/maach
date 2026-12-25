# Launch audit, 2026-12-25

An audit of the platform against a public launch at 100,000 concurrent
users: what it is, what was tested, what was fixed, and what is not there.

**Start with `LAUNCH_READINESS.md`.** It has the verdict (no-go for a public
launch; a conditional go for a small cash-on-delivery pilot) and sorts every
claim into tested and passed, tested and failed, built but not tested, and
blocked.

| File | What it is |
|---|---|
| `LAUNCH_READINESS.md` | The verdict, the evidence sorted, the conditions, what is needed from the owner |
| `ARCHITECTURE_AUDIT.md` | The system, its five launch blockers, and every finding with its status |
| `PERFORMANCE_REPORT.md` | Every load, soak, spike and failure test: the machine, the numbers, what they do and do not show |
| `DATABASE_AUDIT.md` | Transactions, stock, idempotency, plans at a million orders |
| `SECURITY_AUDIT.md` | Findings, what was checked and found correct, what could not be |
| `TEST_PLAN.md` | What is tested at which layer, the load workloads and their pass marks, the gaps |
| `FEATURE_GAP_ANALYSIS.md` | What a fish-delivery business needs that is not built, ranked |
| `NEXT_IMPLEMENTATION_ROADMAP.md` | What is being built after the audit: each remaining finding with its file, its fix and its test, in order |
| `RELIABILITY_RUNBOOK.md` | What to watch, what the system does by itself, playbooks; and what has yet to be built |
| `evidence/` | The raw output of every run the reports quote, and the scripts for the ones not in `load/` |

The fixes the audit made are pull requests 42 and 43. The choices made in
them are in `docs/DECISIONS.md` under "The launch audit".

## The evidence files

| File | Run |
|---|---|
| `journeys-1000-before.txt`, `journeys-1000-after-cache-fix.txt` | 1,000 sessions before and after the read-path fix |
| `journeys-3000-six-minutes.txt`, `journeys-3000-three-minutes.txt` | The two 3,000-session runs that disagree |
| `soak-45-minutes-1500-sessions.txt`, `soak-45-minutes-samples.txt` | The soak and its five-minute samples |
| `spike-2500-sessions.txt`, `spike-2500-sessions-by-phase.txt` | The spike, whole and by phase |
| `climb-two-processors.txt` | Read capacity of a two-processor API, without and with load shedding |
| `checkout-50-per-second.txt` | Checkout with triple-sent requests |
| `flash-sale-*.txt` | 5,000 buyers for 40 kg: before, and on the final build at three arrival speeds |
| `failure-tests.py`, `failure-tests.txt` | Redis and Postgres stopped and frozen; the script and what it printed |
| `million-orders.sql`, `million-orders-plans.sql`, `million-orders-plans-before.txt` | A million orders and the plans of every order list |
| `million-orders-admin-lists.sql`, `.txt` | The admin's lists before and after migration 26 |
| `profile-home-screen-list-before-sort-fix.txt` | Where the home screen's request spent its time |

k6 prints its thresholds first: a line beginning `✓` passed and one
beginning `✗` did not.
