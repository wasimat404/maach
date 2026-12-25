# Deploying MAACH

**Nothing here has been applied.** There is no AWS account yet. The Terraform
is formatted, valid, linted, and planned against a made-up AWS in CI; whether
AWS accepts it, and whether what it builds works, is not known. The table at
the end lists everything that is NOT TESTED. Read it before trusting any
command below.

## What is here

```
terraform/modules/environment        one whole environment
terraform/modules/connection-budget  the database connection arithmetic, with its tests
terraform/envs/dev|staging|production  three roots that call the module with their own sizes
pgbouncer/                           the pooler the test suite runs through (not deployed; see Decisions)
observability/                       alert rules, dashboard, local Prometheus (its own pull request)
```

An environment is, in AWS `ap-south-1`:

- a VPC of its own over two or three zones: public subnets (load balancer,
  NAT), private subnets (tasks), isolated subnets (database, Redis)
- an Application Load Balancer: HTTPS only, `api.<domain>` to the API,
  `app.<domain>` to the web app
- ECS on Fargate: the `api`, `worker` and `web` services, and two task
  definitions run by hand (`migrate`, `db-roles`)
- RDS for PostgreSQL 16, encrypted, with automated backups and
  point-in-time recovery
- ElastiCache for Redis 7, encrypted in transit and at rest, with a token
- two private S3 buckets (shops' documents, customers' photographs) and one
  for the load balancer's logs
- ten secrets in Secrets Manager
- log groups with an end date, a managed Prometheus workspace with the alert
  rules loaded, CloudWatch alarms, and two SNS topics (`pages`, `tickets`)
- optionally AWS WAF (on in production)

Nothing is shared between two environments: not the network, not the
database, not a bucket, a secret, a role or an image repository. Production
is written to live in an AWS account of its own (`assume_role_arn`).

| | dev | staging | production |
|---|---|---|---|
| Zones / NAT gateways | 2 / 1 | 2 / 1 | 3 / 3 |
| API tasks (vCPU, memory) | 1 to 2 (0.5, 1 GiB), Spot | 2 to 4 (1, 2 GiB) | 3 to 12 (2, 4 GiB) |
| Worker tasks | 1 | 1 | 2 |
| Web tasks | 1 to 2 | 2 to 4 | 3 to 6 |
| Database | db.t4g.micro, one zone | db.t4g.medium, Multi-AZ | db.m6g.large, Multi-AZ |
| Backups kept | 1 day | 7 days | 14 days |
| Redis | cache.t4g.micro, 1 node | cache.t4g.small, 2 nodes | cache.m7g.large, 2 nodes |
| WAF | off | off | on |
| Deletion protection | off | off | on |

Dev runs one API task and one web task, not the two that staging and
production start from: it exists to try the deployment, and a second copy of
each would only be paid for.

### The database connection budget

RDS's default `max_connections` is `LEAST(DBInstanceClassMemory/9531392,
5000)`, and `DBInstanceClassMemory` is somewhat less than the class's
nominal memory, so the default is not a number that can be read off a
table. The parameter group therefore sets `max_connections` outright, below
the formula's ceiling for the class, and the budget is checked against that.

| | dev | staging | production |
|---|---|---|---|
| Instance class (memory) | db.t4g.micro (1 GiB) | db.t4g.medium (4 GiB) | db.m6g.large (8 GiB) |
| Formula's ceiling (memory / 9531392) | 112 | 450 | 901 |
| `max_connections` set | 80 | 400 | 800 |
| Kept back (superusers, RDS, a migration, a person) | 10 | 10 | 10 |
| `DB_MAX_CONNS` + `DB_BROWSE_CONNS` per API task | 6 + 3 | 14 + 6 | 14 + 6 |
| `DB_WORKER_CONNS` per worker | 4 | 10 | 10 |
| API tasks at most, doubled during a release | 2, 4 | 4, 8 | 12, 24 |
| Workers, doubled during a release | 1, 2 | 1, 2 | 2, 4 |
| Connections at the peak | 4 x 9 + 2 x 4 = **44** of 70 | 8 x 20 + 2 x 10 = **180** of 390 | 24 x 20 + 4 x 10 = **520** of 790 |

`terraform plan` fails if the peak does not fit, or if one process would
want more than half of what is usable (the API refuses to start like that).
In production that happens at `api_max_count = 19`. The arithmetic is
`modules/connection-budget`; its tests and the test that the plan really
fails run in CI.

## What you need

- Terraform 1.11 or later (CI uses 1.17.3), the AWS CLI v2, `jq`, Docker
- An AWS account, and credentials in it that may create all of the above
- A domain, and an ACM certificate in `ap-south-1` that covers
  `api.<domain>` and `app.<domain>`
- For anyone to sign in: an MSG91 account with a DLT-approved template. Every
  environment runs with `MAACH_ENV=production`, and production mode has no
  other way to deliver a sign-in code.

## Bringing up an environment from nothing

`dev` is used below. For another environment change the directory and the
`dev` in the secret names.

### 1. A bucket for Terraform's state

Once per AWS account. The state holds no secret values (see Decisions), but
it describes everything, so the bucket is private, versioned and encrypted.

```sh
ACCOUNT=$(aws sts get-caller-identity --query Account --output text)
STATE=maach-terraform-state-$ACCOUNT

aws s3api create-bucket --bucket "$STATE" --region ap-south-1 \
  --create-bucket-configuration LocationConstraint=ap-south-1
aws s3api put-public-access-block --bucket "$STATE" --public-access-block-configuration \
  BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
aws s3api put-bucket-versioning --bucket "$STATE" --versioning-configuration Status=Enabled
aws s3api put-bucket-encryption --bucket "$STATE" --server-side-encryption-configuration \
  '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"}}]}'
```

There is no lock table. The state is locked by a lock file beside it in the
bucket (`use_lockfile`); Terraform's documentation marks DynamoDB locking as
deprecated.

### 2. Initialise

```sh
cd deploy/terraform/envs/dev
cp backend.hcl.example backend.hcl            # name the bucket from step 1
cp terraform.tfvars.example terraform.tfvars  # account id, domain, certificate
terraform init -backend-config=backend.hcl

# The images this environment will run are named by the commit they were built from.
export TF_VAR_api_image_tag=$(git rev-parse --short=12 HEAD)
export TF_VAR_web_image_tag=$TF_VAR_api_image_tag
```

### 3. Create the secrets, empty

```sh
terraform apply -target=module.maach.aws_secretsmanager_secret.operator
```

### 4. Fill them

Seven secrets are filled by a person. Terraform never sees four of them and
never stores any of them. Generate what can be generated; type what cannot
without it reaching the shell's history.

```sh
put() { aws secretsmanager put-secret-value --secret-id "maach/dev/$1" --secret-string "$2" --query Name --output text; }

put auth-secret        "$(openssl rand -base64 48)"
put redis-auth-token   "$(openssl rand -hex 32)"     # letters and digits only: it goes into a URL
put db-app-password    "$(openssl rand -hex 24)"
put db-browse-password "$(openssl rand -hex 24)"

# This installation's Web Push key. Make it once and never again: replacing
# it ends every customer's push subscription.
put vapid-private-key  "$(cd ../../../../services/api && go run ./cmd/api vapid-keys | cut -d= -f2-)"

read -rs MSG91_AUTH_KEY && put msg91-auth-key "$MSG91_AUTH_KEY"; unset MSG91_AUTH_KEY
put msg91-otp-template-id "<the DLT template id>"
```

Without push, set `web_push_enabled = false` in the root's `module "maach"`
block and leave `vapid-private-key` empty.

### 5. Create everything, with no tasks running

```sh
terraform apply -var services_running=false
```

Terraform reads `redis-auth-token`, `db-app-password` and
`db-browse-password` here, gives Redis its token, and writes the three
connection strings (`database-url`, `database-read-url`, `redis-url`) as
secrets of their own. If one of the three is still empty the plan fails and
names it. The database takes the longest to appear.

If `route53_zone_id` was not given, point `api.<domain>` and `app.<domain>`
at `terraform output -json maach | jq -r .load_balancer_dns_name` now.

### 6. Build and push the images

The Dockerfiles are `services/api/Dockerfile` and `apps/web/Dockerfile`. The
web image is built for this environment: the three addresses are compiled
into it.

```sh
out() { terraform output -json maach | jq -r "$1"; }
API_REPO=$(out .ecr_repository_urls.api)
WEB_REPO=$(out .ecr_repository_urls.web)
API_URL=$(out .api_url)
MEDIA_ORIGIN=$(out .media_origin)
DOCUMENTS_ORIGIN=$(out .documents_origin)

aws ecr get-login-password --region ap-south-1 |
  docker login --username AWS --password-stdin "${API_REPO%%/*}"

(
  cd ../../../..   # the repository's root: both builds need all of it
  docker build -f services/api/Dockerfile -t "$API_REPO:$TF_VAR_api_image_tag" .
  docker build -f apps/web/Dockerfile \
    --build-arg NEXT_PUBLIC_API_URL="$API_URL" \
    --build-arg NEXT_PUBLIC_MEDIA_ORIGIN="$MEDIA_ORIGIN" \
    --build-arg NEXT_PUBLIC_DOCUMENTS_ORIGIN="$DOCUMENTS_ORIGIN" \
    -t "$WEB_REPO:$TF_VAR_web_image_tag" .
)

docker push "$API_REPO:$TF_VAR_api_image_tag"
docker push "$WEB_REPO:$TF_VAR_web_image_tag"
```

Tags cannot be pushed twice with different contents. The images must be
built for the architecture the tasks run on (`cpu_architecture`, x86-64
unless changed).

### 7. Migrate, then create the database roles

Both are one-off tasks. Each must exit 0; its log is in `/maach/dev/ops`.

```sh
run_once() {
  local task
  task=$(aws ecs run-task --cluster "$(out .cluster_name)" --task-definition "$1" \
    --launch-type FARGATE --network-configuration "$(out .one_off_task_network)" \
    --query 'tasks[0].taskArn' --output text) || return 1
  aws ecs wait tasks-stopped --cluster "$(out .cluster_name)" --tasks "$task"
  aws logs tail /maach/dev/ops --since 15m
  test "$(aws ecs describe-tasks --cluster "$(out .cluster_name)" --tasks "$task" \
    --query 'tasks[0].containers[0].exitCode' --output text)" = 0
}

run_once "$(out .one_off_task_definitions.migrate)"  && echo migrated
run_once "$(out .one_off_task_definitions.db_roles)" && echo roles created
```

`migrate` runs `api migrate up` as the owner of the schema. `db-roles` runs
`api db-roles apply`, which creates `maach_app` and `maach_browse`, gives
them the two passwords from step 4 and grants them their privileges. The API
signs in as those two and can change no table's shape. The roles are created
after the first migration because the grants need the tables to exist.

### 8. Start the services

```sh
terraform apply
aws ecs wait services-stable --cluster "$(out .cluster_name)" --services api worker web
curl -fsS "$(out .api_url)/readyz"
```

Setting the autoscaling range from 0 to its real minimum is what starts the
API and web tasks. If a service stays at no tasks, start it by hand; from
then on autoscaling owns the count:

```sh
aws ecs update-service --cluster "$(out .cluster_name)" --service api --desired-count 1
```

### 9. The first admin, and who is told

```sh
aws ecs run-task --cluster "$(out .cluster_name)" --task-definition "$(out .one_off_task_definitions.migrate)" \
  --launch-type FARGATE --network-configuration "$(out .one_off_task_network)" \
  --overrides '{"containerOverrides":[{"name":"api","command":["grant-admin","+91XXXXXXXXXX"]}]}'
```

Each address in `page_emails` and `ticket_emails` gets a mail from SNS and
has to confirm it. Until someone has, alerts go nowhere.

## Releasing

Migrations run before the new code starts. Every migration so far is
additive, so the code that is running keeps working against the new schema
while the release rolls.

```sh
cd deploy/terraform/envs/dev
export TF_VAR_api_image_tag=<new tag> TF_VAR_web_image_tag=<new tag>

# 1. Build and push both images under the new tag (step 6 above).

# 2. Register the migration task with the new image, and nothing else.
terraform apply -target=module.maach.aws_ecs_task_definition.migrate

# 3. Migrate. Stop here if it does not exit 0.
run_once "$(out .one_off_task_definitions.migrate)"

# 4. Roll the three services.
terraform apply
aws ecs wait services-stable --cluster "$(out .cluster_name)" --services api worker web
aws ecs describe-services --cluster "$(out .cluster_name)" --services api worker web \
  --query 'services[].[serviceName,deployments[0].rolloutState,deployments[0].taskDefinition]' --output table
```

`terraform apply` returns when ECS has accepted the new task definitions,
not when the release is finished; the last two commands are how to know.
Each service starts new tasks beside the old ones, waits for them to be
healthy, then stops the old ones. An old API task is taken out of the load
balancer, drains for 15 seconds, is told to stop, and serves what it still
has.

A release that needs new database privileges runs `db-roles` again after
`migrate`; it is safe to run at any time.

## Rolling back

**Roll back the code, not the schema.**

- **By itself.** If the new tasks do not become healthy, ECS stops the
  release and returns the service to the task definition it had
  (`rolloutState` `FAILED`). Terraform's state still names the new image, so
  the next `terraform apply` would release it again: set the tags back first.
- **By hand.** Set both tags to the previous release and apply. The last 50
  images are kept.

  ```sh
  export TF_VAR_api_image_tag=<previous tag> TF_VAR_web_image_tag=<previous tag>
  terraform apply
  aws ecs wait services-stable --cluster "$(out .cluster_name)" --services api worker web
  ```

Do not run `api migrate down` in production to undo a release: it deletes
what the migration added. If a migration itself is wrong, write the next
migration.

## Changing a secret

Tasks read their secrets when they start. After `put-secret-value`:

- `auth-secret`, `msg91-*`, `vapid-private-key`: start new tasks with
  `aws ecs update-service --cluster ... --service api --force-new-deployment`
  (and `worker` for the push key). A new `auth-secret` signs everybody out.
- `db-app-password`, `db-browse-password`: run the `db-roles` task (it sets
  the new passwords on the roles), then `terraform apply -var
  secrets_version=<one more>` (it writes the connection strings again), then
  force a new deployment of `api` and `worker`. Keep the new
  `secrets_version` in `terraform.tfvars`. Between the role task and the new
  tasks, a running task keeps the connections it has and is refused any new
  one, so do it at a quiet hour and do the three steps together.
- `redis-auth-token`: `terraform apply -var secrets_version=<one more>`, then
  force a new deployment of `api` and `worker`. Redis is told to accept the
  new token beside the old one (`ROTATE`), so running tasks are not cut off.

The database's master password is made, kept and rotated by RDS. Only the
one-off tasks use it, and they read it afresh each time they start.

## Tearing down dev

Dev is built to be deleted: no deletion protection, no final snapshot,
buckets and image repositories emptied by the destroy, secrets deleted at
once.

```sh
cd deploy/terraform/envs/dev
terraform destroy
```

This deletes the database and its backups, both buckets and everything in
them. The state bucket from step 1 is left. Staging and production refuse:
their database, and in production the load balancer, have to have deletion
protection switched off first, and their buckets must be emptied by hand.

To stop paying for dev's tasks without deleting anything:
`terraform apply -var services_running=false`. The database, Redis, the NAT
gateway and the load balancer are still billed.

## Decisions

- **ECS on Fargate, not Kubernetes** (roadmap Q1). The measured capacity is
  about 1,900 browsing requests a second for one 2-vCPU API process; the
  stated target is about ten such processes. Fargate runs ten processes
  without a cluster to operate.
- **No connection pooler** (Q2). The budget above leaves a third of
  production's connections spare at twelve API tasks. PgBouncer in
  transaction mode is supported by the API and tested in CI
  (`deploy/pgbouncer`); adding it here is a service in front of the database
  and `DATABASE_POOLING=transaction`, when the budget says so.
- **Every environment runs `MAACH_ENV=production`.** Development mode drops
  things an internet-facing deployment needs (Secure cookies, TLS to the
  database, refusing the repository's signing secret). The cost is that dev
  needs real SMS credentials.
- **Secret values never pass through a variable or the state.** Terraform
  creates empty secrets; a person fills them; ECS hands them to the task by
  ARN. Three connection strings need both a password and an address only
  Terraform knows, so Terraform reads the passwords with an *ephemeral*
  resource and writes the strings with a *write-only* argument, neither of
  which is saved in a plan or the state. That is why Terraform 1.11 is the
  minimum.
- **Migrations sign in with the password RDS manages**, through `PGUSER` and
  `PGPASSWORD` taken from RDS's own secret, with an address that carries no
  credentials. A connection string with that password in it would stop
  working at the first rotation. That the API's `migrate` and `db-roles`
  accept credentials this way was checked against a local Postgres with
  password authentication.
- **`sslmode=require`, not `verify-full`.** The connection to Postgres is
  encrypted; the server's certificate is not checked, because the API image
  does not carry the RDS certificate bundle. The database is reachable only
  from the tasks' security groups inside the VPC.
- **The load balancer's health check is patient with `/readyz`.** ECS
  replaces a task the load balancer calls unhealthy. With Postgres away
  every task fails `/readyz` together, and replacing them would throw away
  the copies of shops that are keeping browsing alive, for new tasks that
  cannot start without a database either. A task is called unhealthy after
  200 seconds of failing, which is meant to outlast a Multi-AZ failover. A
  hung process is caught sooner by the container's own check of `/healthz`.
- **A target drains for 15 seconds**: the longest a request may take (10)
  plus `SHUTDOWN_DELAY` (5). The default of 300 would slow every release and
  keep nothing alive: the server ends order streams itself when it stops.
- **`TRUSTED_PROXY_HOPS=1`**: the load balancer is the one proxy in front of
  the API and appends the client's address to `X-Forwarded-For`. A CDN in
  front of it would make that 2.
- **Three zones in production.** With two, losing a zone loses half the
  tasks; with three, a third. The price is one more NAT gateway.
- **The collector is a sidecar.** Each API and worker task carries an AWS
  Distro for OpenTelemetry collector that scrapes its neighbour on loopback
  and writes to the managed Prometheus workspace. Port 9100, which also
  serves the Go profiler, is therefore opened to nothing. The collector is
  not essential: if it dies the task keeps serving and ECS restarts the
  collector.
- **Alert rules live in one file** (`deploy/observability/prometheus/rules.yml`),
  tested in CI and loaded into the workspace by Terraform. CloudWatch alarms
  cover only what the application cannot see about itself.
- **WAF's rate limit is above the API's own**, so an honest client that goes
  too fast meets the API's 429 with `Retry-After`, which the app understands,
  and not WAF's 403.
- **The API's role in S3**: `GetObject`, `PutObject`, `DeleteObject` on the
  two buckets, which is what `internal/platform/storage` calls, and
  `ListBucket`, which is what makes S3 say "no such key" for a missing object
  and not "access denied". The worker is given nothing in S3: none of its
  duties calls it.
- **Redis is one instance with `noeviction`.** Sign-in codes, rate limits
  and the push queue live beside the cache. Splitting cache from state is
  still open (audit finding A24).
- **Image repositories are per environment.** The web image is per
  environment anyway. To run the API image that staging tested, copy it to
  production's repository; its digest does not change.

Not included: customer-managed KMS keys (AWS's own keys encrypt everything),
VPC interface endpoints (tasks reach AWS's APIs through NAT; S3 has a gateway
endpoint), VPC flow logs, a CDN, a budget alarm on the account, cross-region
copies of backups, and a pipeline that runs any of the commands above.

## Cost

No figure is given here because none could be checked: it has to be worked
out with the AWS Pricing Calculator for `ap-south-1` before anything is
applied. What is billed, per environment:

| Billed | dev | staging | production |
|---|---|---|---|
| NAT gateways (hourly, and per GB through them) | 1 | 1 | 3 |
| Elastic IPs | 1 | 1 | 3 |
| Application Load Balancer (hourly, and per capacity unit) | 1 | 1 | 1 |
| Fargate tasks, at rest: API | 1 x 0.5 vCPU / 1 GiB (Spot) | 2 x 1 / 2 | 3 x 2 / 4 |
| Fargate tasks: worker | 1 x 0.25 / 0.5 | 1 x 0.25 / 0.5 | 2 x 0.5 / 1 |
| Fargate tasks: web | 1 x 0.5 / 1 | 2 x 0.5 / 1 | 3 x 1 / 2 |
| RDS instance | db.t4g.micro | db.t4g.medium Multi-AZ | db.m6g.large Multi-AZ |
| RDS storage (gp3) and backups | 20 GiB | 20 GiB | 100 GiB |
| ElastiCache nodes | 1 cache.t4g.micro | 2 cache.t4g.small | 2 cache.m7g.large |
| Secrets Manager secrets | 10 + RDS's | 10 + RDS's | 10 + RDS's |
| S3 (three buckets), ECR (two repositories) | by use | by use | by use |
| CloudWatch: logs ingested and kept, 14 to 21 alarms, Container Insights, Enhanced Monitoring (not dev) | by use | by use | by use |
| Managed Prometheus: samples ingested, stored and queried; rule evaluation | by use | by use | by use |
| SNS, Route 53 records, data transfer out | by use | by use | by use |
| AWS WAF: web ACL, two rules, per request | none | none | 1 |

Autoscaling adds API and web tasks up to the maxima in the first table.
Outside AWS: SMS, capped by `OTP_MAX_SENDS_PER_MINUTE` at 18,000 texts an
hour by default.

## NOT TESTED

What was checked, all without an AWS account: `terraform fmt`, `terraform
validate` for the three roots, `tflint` with the AWS rules, the connection
budget's arithmetic, a plan and a mock apply of the module in each
environment's shape with the task definitions read back
(`modules/environment/tests`), the collector's configuration run in the
collector's own image on a laptop (read-only root, no capabilities; it
scraped a local API and wrote to a local Prometheus, where each series
carried the task ARN it was given as `instance`), and `api migrate up` and
`api db-roles apply` taking their credentials from `PGUSER` and
`PGPASSWORD`.

| Not tested | Why it matters | How to test it |
|---|---|---|
| `terraform plan` and `apply` against AWS, for any environment | A mock provider accepts values AWS refuses: names, quotas, combinations of settings, IAM policies | Apply dev |
| Every command in this file | Written from the tools' documentation, never run | Follow the file on dev and correct it |
| The two-step start: `-target` for the secrets, then the rest | The ephemeral read of a secret and the write-only token are new Terraform features; their behaviour on a first apply and on `destroy` is assumed | Steps 3 to 5 on dev |
| That raising the autoscaling minimum from 0 starts tasks | Taken from the Application Auto Scaling API reference | Step 8 |
| The images on Fargate: non-root, read-only root, no capabilities, `/api probe` as the health check | The task definitions assume the image contract | Step 8; a task that fails its health check says so in the service's events |
| The web task's cache volume being writable by uid 65532 | ECS creates a task volume owned by root unless the image creates the directory with another owner before declaring it a `VOLUME`. If it is not writable, resized pictures are not cached | Look for write errors in `/maach/<env>/web`; load a page with pictures twice |
| The web container's health check (`node -e fetch(...)`) | If it is wrong ECS restarts the web tasks in a loop | Step 8 |
| The collector on Fargate: task-metadata detection, the task ARN as `instance`, SigV4 remote write | Locally the ARN was supplied by hand and the write went to a local Prometheus without signing | Query the workspace for `up` after step 8 |
| The alert rules and alert manager definition being accepted by the managed workspace | It runs its own version of both | Step 5 fails if not |
| An alert reaching a person through SNS | | Stop the worker service; the stale-worker alert should arrive |
| The CloudWatch alarms: metric names, dimensions, thresholds | Written from documentation | Force each: stop a task, fill a disk in staging |
| Rolling release, automatic rollback, draining | The timings are reasoned, not observed | Release a build that fails `/readyz` to staging |
| What happens to the API's tasks during a database failover | The health-check patience (200 s) is a guess at how long a failover takes | `aws rds reboot-db-instance --force-failover` in staging while browsing |
| Redis failover; Redis at full memory with `noeviction` | | Test failover in staging; fill a staging Redis |
| RDS point-in-time recovery | See the runbook, Backup and restore | Restore staging to a new instance and run `load/integrity.sql` |
| `max_connections` as set being accepted for each instance class | Too high for the class's memory and RDS marks the instance `incompatible-parameters` | Step 5; `show max_connections` |
| Performance Insights and Enhanced Monitoring on the chosen classes | | Step 5 |
| S3: the CORS rules with a real browser upload, the lifecycle rules, the API's permissions (including "no such key" for a missing object) | | Register a shop and attach a document; post a review with a photograph |
| WAF's common rule set against the app's real requests | It may block something legitimate | Run it in staging with `waf_common_rules_count_only = true` and read what it counted |
| Autoscaling targets (CPU 60%, 36,000 requests a minute per task) | Derived from a measurement on a test machine, reads only | Load test staging |
| How many processors Go sees on a Fargate task, and so where the API starts turning requests away (64 per processor) | | Read `go_sched_gomaxprocs_threads` from the workspace |
| Production in a separate account through `assume_role_arn` | | Plan production with a role |
| Cost | | AWS Pricing Calculator, before applying |
