"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Check, FileText, MapPin } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { api, describeError } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";
import { currentPosition, locatingProblem } from "@/lib/place";
import { RADII_M } from "@/lib/store-settings";
import {
  DOCUMENT_KINDS,
  DOCUMENT_TYPES,
  documentFile,
  emptyRegistration,
  registrationBody,
  registrationOf,
  registrationProblems,
  type DocumentKind,
  type RegistrationDraft,
} from "@/lib/store-registration";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";

type Shop = Schemas["Vendor"];
type FiledDocument = Schemas["Document"];

type Stage =
  | { status: "loading" }
  | { status: "failed"; message: string }
  // No shop yet, or one that was turned down: the form.
  | { status: "details"; again: boolean }
  // A shop that is with MAACH and may still add documents.
  | { status: "documents"; shop: Shop; justSent: boolean };

/**
 * Where a shop registers: its details and where it stands, then its
 * documents. A shop that was turned down comes back here to correct its
 * details and send them again. One that is approved has no business here and
 * is taken to its own screens.
 *
 * It sits outside the gate the shop's other screens are behind, because it is
 * for exactly the people that gate turns away.
 */
function RegisterScreen() {
  const router = useRouter();
  const session = useSession();
  const words = useT();
  const t = words.store.register;
  const errors = words.errors;
  const [stage, setStage] = React.useState<Stage>({ status: "loading" });
  const [draft, setDraft] = React.useState<RegistrationDraft>(() => emptyRegistration(null));

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace("/vendor/login?next=%2Fvendor%2Fregister");
    }
  }, [session.status, router]);

  const signedIn = session.status === "signed-in";
  const phone = signedIn ? session.user.phone : null;
  React.useEffect(() => {
    if (!signedIn) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const { data, error, response } = await api.GET("/v1/vendor/profile");
        if (cancelled) {
          return;
        }
        if (data && (data.status === "approved" || data.status === "suspended")) {
          router.replace("/vendor");
        } else if (data && data.status === "rejected") {
          setDraft(registrationOf(data));
          setStage({ status: "details", again: true });
        } else if (data) {
          setStage({ status: "documents", shop: data, justSent: false });
        } else if (response.status === 404) {
          setDraft(emptyRegistration(phone));
          setStage({ status: "details", again: false });
        } else {
          setStage({ status: "failed", message: describeError(error, response, errors) });
        }
      } catch {
        if (!cancelled) {
          setStage({ status: "failed", message: errors.network });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [signedIn, phone, router, errors]);

  return (
    <main className="pb-10">
      <TopBar title={t.title} back={{ href: "/vendor", label: words.store.brand }} />
      <div className="px-gutter pt-5">
        {stage.status === "loading" ? <ListSkeleton label={words.chrome.loading} /> : null}
        {stage.status === "failed" ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {t.failed} {stage.message}
          </p>
        ) : null}
        {stage.status === "details" ? (
          <Details draft={draft} onChange={setDraft} again={stage.again} onSent={(shop) => setStage({ status: "documents", shop, justSent: true })} />
        ) : null}
        {stage.status === "documents" ? (
          <>
            {stage.justSent ? (
              <p role="status" className="flex items-start gap-3 rounded-card bg-success-soft p-4 text-sm text-text">
                <Check className="mt-0.5 size-5 shrink-0 text-success" aria-hidden="true" />
                {t.sent}
              </p>
            ) : null}
            <Card elevation="raised" className={cn(stage.justSent && "mt-card-gap")}>
              <p className="text-lg font-heading text-text">{stage.shop.name}</p>
              <p className="text-sm text-text-secondary">{[stage.shop.line1, stage.shop.line2, stage.shop.city, stage.shop.pincode].filter(Boolean).join(", ")}</p>
              <p className="tabular text-sm text-text-secondary">{stage.shop.phone}</p>
            </Card>
            <Documents />
            <p className="mt-6 text-sm text-text-secondary">{t.waiting}</p>
            <Button variant="secondary" fullWidth className="mt-4" onClick={() => router.push("/vendor")}>
              {t.done}
            </Button>
          </>
        ) : null}
      </div>
    </main>
  );
}

interface DetailsProps {
  draft: RegistrationDraft;
  onChange: (draft: RegistrationDraft) => void;
  /** Whether this is a shop that was turned down, being sent again. */
  again: boolean;
  onSent: (shop: Shop) => void;
}

function Details({ draft, onChange, again, onSent }: DetailsProps) {
  const words = useT();
  const t = words.store.register;
  const id = React.useId();
  const [checked, setChecked] = React.useState(false);
  const [sending, setSending] = React.useState(false);
  const [locating, setLocating] = React.useState(false);
  const [pinError, setPinError] = React.useState<string | null>(null);
  const [error, setError] = React.useState<string | null>(null);
  const problems = registrationProblems(draft);
  const wrong = (field: (typeof problems)[number]) => (checked && problems.includes(field) ? t.problems[field] : null);
  const set = (change: Partial<RegistrationDraft>) => onChange({ ...draft, ...change });

  const locate = async () => {
    setLocating(true);
    setPinError(null);
    try {
      set({ pin: await currentPosition() });
    } catch (reason) {
      setPinError(t.pin.failed[locatingProblem(reason)]);
    } finally {
      setLocating(false);
    }
  };

  const send = async () => {
    setChecked(true);
    if (problems.length > 0) {
      return;
    }
    setSending(true);
    setError(null);
    try {
      const { data, error: failure, response } = await api.POST("/v1/vendor/register", { body: registrationBody(draft) });
      if (data) {
        onSent(data);
      } else {
        setError(describeError(failure, response, words.errors));
      }
    } catch {
      setError(words.errors.network);
    } finally {
      setSending(false);
    }
  };

  const field = (name: "name" | "line1" | "line2" | "city" | "email", label: string, more: React.ComponentProps<typeof Input> = {}, problem: string | null = null) => (
    <div>
      <label htmlFor={`${id}-${name}`} className="text-sm font-heading text-text">
        {label}
      </label>
      <Input
        id={`${id}-${name}`}
        className="mt-2"
        value={draft[name]}
        aria-invalid={problem ? true : undefined}
        aria-describedby={problem ? `${id}-${name}-problem` : undefined}
        onChange={(event) => set({ [name]: event.target.value })}
        {...more}
      />
      {problem ? (
        <p id={`${id}-${name}-problem`} className="mt-1 text-sm text-danger">
          {problem}
        </p>
      ) : null}
    </div>
  );

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        if (!sending && !locating) {
          void send();
        }
      }}
    >
      <p className={cn("text-sm", again ? "rounded-card bg-warning-soft p-4 text-warning" : "text-text-secondary")}>{again ? t.again : t.intro}</p>
      <fieldset disabled={sending} className="mt-5 grid gap-4">
        {field("name", t.fields.name, { maxLength: 80, autoComplete: "organization" }, wrong("name"))}
        <div>
          <label htmlFor={`${id}-description`} className="text-sm font-heading text-text">
            {t.fields.description}
          </label>
          <Textarea id={`${id}-description`} className="mt-2" rows={2} maxLength={500} aria-describedby={`${id}-description-hint`} value={draft.description} onChange={(event) => set({ description: event.target.value })} />
          <p id={`${id}-description-hint`} className="mt-1 text-xs text-text-secondary">
            {t.fields.descriptionHint}
          </p>
        </div>
        <div>
          <label htmlFor={`${id}-phone`} className="text-sm font-heading text-text">
            {t.fields.phone}
          </label>
          <div className="mt-2 flex gap-2">
            <span className="flex h-12 shrink-0 items-center rounded-button border border-input bg-bg px-4 text-base text-text-secondary">+91</span>
            <Input
              id={`${id}-phone`}
              className="tabular"
              type="tel"
              inputMode="numeric"
              autoComplete="tel-national"
              maxLength={10}
              aria-describedby={`${id}-phone-hint`}
              aria-invalid={wrong("phone") ? true : undefined}
              value={draft.phone}
              onChange={(event) => set({ phone: event.target.value.replace(/[^0-9]/g, "") })}
            />
          </div>
          <p id={`${id}-phone-hint`} className={cn("mt-1 text-xs", wrong("phone") ? "text-sm text-danger" : "text-text-secondary")}>
            {wrong("phone") ?? t.fields.phoneHint}
          </p>
        </div>
        {field("email", t.fields.email, { type: "email", inputMode: "email", autoComplete: "email", maxLength: 254 }, wrong("email"))}
        {field("line1", t.fields.line1, { maxLength: 120, autoComplete: "address-line1" }, wrong("line1"))}
        {field("line2", t.fields.line2, { maxLength: 120, autoComplete: "address-line2" })}
        <div className="grid grid-cols-2 gap-3">
          {field("city", t.fields.city, { maxLength: 60, autoComplete: "address-level2" }, wrong("city"))}
          <div>
            <label htmlFor={`${id}-pincode`} className="text-sm font-heading text-text">
              {t.fields.pincode}
            </label>
            <Input
              id={`${id}-pincode`}
              className="tabular mt-2"
              inputMode="numeric"
              autoComplete="postal-code"
              maxLength={6}
              aria-invalid={wrong("pincode") ? true : undefined}
              value={draft.pincode}
              onChange={(event) => set({ pincode: event.target.value.replace(/[^0-9]/g, "") })}
            />
            {wrong("pincode") ? <p className="mt-1 text-sm text-danger">{wrong("pincode")}</p> : null}
          </div>
        </div>

        <Card>
          <p className="flex items-center gap-2 font-heading text-text">
            <MapPin className="size-5 text-primary" aria-hidden="true" />
            {t.pin.heading}
          </p>
          <p className="mt-1 text-sm text-text-secondary" aria-live="polite">
            {draft.pin ? t.pin.set : t.pin.none}
          </p>
          <Button type="button" variant="secondary" size="sm" className="mt-3" disabled={locating} onClick={() => void locate()}>
            {locating ? t.pin.finding : draft.pin ? t.pin.again : t.pin.first}
          </Button>
          {pinError ?? wrong("pin") ? (
            <p role="alert" className="mt-2 text-sm text-danger">
              {pinError ?? wrong("pin")}
            </p>
          ) : null}
        </Card>

        <div>
          <label htmlFor={`${id}-radius`} className="text-sm font-heading text-text">
            {t.radius}
          </label>
          <Select id={`${id}-radius`} className="mt-2" value={draft.radiusM} onChange={(event) => set({ radiusM: Number(event.target.value) })}>
            {[...new Set([...RADII_M, draft.radiusM])].sort((a, b) => a - b).map((metres) => (
              <option key={metres} value={metres}>
                {words.store.account.delivery.km(metres / 1000)}
              </option>
            ))}
          </Select>
        </div>
      </fieldset>

      {error ? (
        <p role="alert" className="mt-5 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}
      <Button type="submit" fullWidth className="mt-6" disabled={sending || locating}>
        {sending ? t.sending : t.send}
      </Button>
    </form>
  );
}

/** What is happening to one kind of document on this screen, beyond what is on file. */
type Sending = { kind: DocumentKind; problem?: string } | null;

/**
 * The five documents a shop can send, each with where it stands. A file goes
 * straight from the phone to the bucket, through an address the API gives for
 * that one file, and is then filed by the API; it never passes through this
 * app's own server.
 */
function Documents() {
  const words = useT();
  const t = words.store.register.documents;
  const errors = words.errors;
  const [filed, setFiled] = React.useState<FiledDocument[] | null>(null);
  const [error, setError] = React.useState<string | null>(null);
  const [sending, setSending] = React.useState<Sending>(null);
  const inputs = React.useRef(new Map<DocumentKind, HTMLInputElement>());

  const load = React.useCallback(async () => {
    try {
      const { data, error: failure, response } = await api.GET("/v1/vendor/documents");
      if (data) {
        setFiled(data.items);
        setError(null);
      } else {
        setError(describeError(failure, response, errors));
      }
    } catch {
      setError(errors.network);
    }
  }, [errors]);
  React.useEffect(() => {
    void load();
  }, [load]);

  const send = async (kind: DocumentKind, file: File) => {
    const checked = documentFile(file);
    if ("problem" in checked) {
      setSending({ kind, problem: t.problems[checked.problem] });
      return;
    }
    setSending({ kind });
    try {
      const slot = await api.POST("/v1/vendor/documents/presign", { body: { kind, content_type: checked.type, size_bytes: file.size } });
      if (!slot.data) {
        setSending({ kind, problem: describeError(slot.error, slot.response, errors) });
        return;
      }
      const put = await fetch(slot.data.upload_url, { method: slot.data.method, headers: slot.data.headers, body: file });
      if (!put.ok) {
        setSending({ kind, problem: t.notSent });
        return;
      }
      const kept = await api.POST("/v1/vendor/documents", { body: { kind, key: slot.data.key } });
      if (!kept.data) {
        setSending({ kind, problem: describeError(kept.error, kept.response, errors) });
        return;
      }
      setSending(null);
      await load();
    } catch {
      setSending({ kind, problem: t.notSent });
    }
  };

  return (
    <section aria-labelledby="documents-heading" className="mt-6">
      <h2 id="documents-heading" className="font-heading text-text">
        {t.heading}
      </h2>
      <p className="mt-1 text-sm text-text-secondary">{t.intro}</p>
      {error ? (
        <p role="alert" className="mt-3 rounded-card bg-danger-soft p-4 text-sm text-danger">
          {error}
        </p>
      ) : null}
      {filed === null && !error ? <ListSkeleton label={words.chrome.loading} /> : null}
      {filed !== null ? (
        <ul className="mt-3 grid gap-2">
          {DOCUMENT_KINDS.map((kind) => {
            const onFile = filed.find((document) => document.kind === kind);
            const busy = sending?.kind === kind && !sending.problem;
            const problem = sending?.kind === kind ? sending.problem : undefined;
            const name = t.kinds[kind];
            return (
              <li key={kind} className="rounded-tile border border-border bg-card p-3">
                <div className="flex items-start gap-3">
                  <FileText className={cn("mt-0.5 size-5 shrink-0", onFile ? "text-primary" : "text-text-muted")} aria-hidden="true" />
                  <div className="min-w-0 flex-1">
                    <p className="font-heading text-text">{name}</p>
                    <p
                      className={cn(
                        "mt-0.5 text-sm",
                        onFile?.status === "approved" ? "text-success" : onFile?.status === "rejected" ? "text-danger" : "text-text-secondary",
                      )}
                    >
                      {busy ? t.sendingFile : onFile ? t[onFile.status] : t.none}
                    </p>
                    {onFile || busy ? null : <p className="mt-0.5 text-xs text-text-muted">{t.hints[kind]}</p>}
                  </div>
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    className="shrink-0"
                    aria-label={t.chooseFor(name)}
                    disabled={sending !== null && !sending.problem}
                    onClick={() => inputs.current.get(kind)?.click()}
                  >
                    {onFile ? t.replace : t.choose}
                  </Button>
                </div>
                {problem ? (
                  <p role="alert" className="mt-2 text-sm text-danger">
                    {problem}
                  </p>
                ) : null}
                <input
                  ref={(element) => {
                    if (element) {
                      inputs.current.set(kind, element);
                    } else {
                      inputs.current.delete(kind);
                    }
                  }}
                  type="file"
                  hidden
                  accept={DOCUMENT_TYPES.join(",")}
                  data-kind={kind}
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    // Cleared so that choosing the same file again is still a change.
                    event.target.value = "";
                    if (file) {
                      void send(kind, file);
                    }
                  }}
                />
              </li>
            );
          })}
        </ul>
      ) : null}
    </section>
  );
}

export { RegisterScreen };
