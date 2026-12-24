"use client";

import * as React from "react";
import { LocateFixed } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { Button } from "@/components/ui/button";
import { DialogContent, DialogDescription, DialogFooter, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { api, describeError } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";
import { currentPosition } from "@/lib/place";

type Address = Schemas["Address"];

// The API's own limits (services/api/internal/addresses), repeated here so the
// form can say what is wrong before a round trip.
const MAX_LABEL_LENGTH = 30;
const MAX_LINE_LENGTH = 120;
const MAX_CITY_LENGTH = 60;

interface TextFieldProps extends React.ComponentProps<typeof Input> {
  id: string;
  label: string;
  error?: string;
}

/** A labelled input with its error message underneath. */
function TextField({ id, label, error, ...props }: TextFieldProps) {
  return (
    <div>
      <label htmlFor={id} className="text-sm font-heading text-text">
        {label}
      </label>
      <Input
        id={id}
        className="mt-2"
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : undefined}
        {...props}
      />
      {error ? (
        <p id={`${id}-error`} role="alert" className="mt-2 text-sm text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}

interface AddressFormProps {
  /** The address being edited, or null to add a new one. */
  address: Address | null;
  onSaved: (address: Address) => void;
  onCancel: () => void;
}

/** The body of the add/edit dialog. Rendered inside a <Dialog>. */
function AddressForm({ address, onSaved, onCancel }: AddressFormProps) {
  const words = useT();
  const t = words.addresses.form;
  const [label, setLabel] = React.useState(address?.label ?? t.defaultName);
  const [line1, setLine1] = React.useState(address?.line1 ?? "");
  const [line2, setLine2] = React.useState(address?.line2 ?? "");
  const [landmark, setLandmark] = React.useState(address?.landmark ?? "");
  // The city is part of what the shop and the rider read, on screens that are
  // in English, so it starts out spelled their way in every language.
  const [city, setCity] = React.useState(address?.city ?? "Kolkata");
  const [pincode, setPincode] = React.useState(address?.pincode ?? "");
  // The pin is where the rider goes. An address being edited keeps its pin
  // unless the customer drops a new one.
  const [pin, setPin] = React.useState<{ lat: number; lng: number } | null>(address?.location ?? null);
  const [repinned, setRepinned] = React.useState(false);
  const [locating, setLocating] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = React.useState<Record<string, string>>({});

  // Editing a field clears the messages about the previous attempt; they no
  // longer describe what is on screen.
  const editing = (set: (value: string) => void) => (event: React.ChangeEvent<HTMLInputElement>) => {
    set(event.target.value);
    setError(null);
    setFieldErrors({});
  };

  const dropPin = async () => {
    setLocating(true);
    setError(null);
    setFieldErrors({});
    try {
      setPin(await currentPosition());
      setRepinned(true);
    } catch (reason) {
      // The call rejects with why it failed, as a code; anything else is taken
      // for the position simply not coming.
      const code = reason instanceof Error ? reason.message : "";
      setFieldErrors({ location: t.pin.failed[code === "unsupported" || code === "denied" ? code : "unavailable"] });
    } finally {
      setLocating(false);
    }
  };

  const validate = (): Record<string, string> => {
    const problems: Record<string, string> = {};
    if (!label.trim()) {
      problems.label = t.problems.nameMissing;
    } else if ([...label.trim()].length > MAX_LABEL_LENGTH) {
      problems.label = t.problems.tooLong(MAX_LABEL_LENGTH);
    }
    if (!line1.trim()) {
      problems.line1 = t.problems.line1Missing;
    } else if ([...line1.trim()].length > MAX_LINE_LENGTH) {
      problems.line1 = t.problems.tooLong(MAX_LINE_LENGTH);
    }
    if ([...line2.trim()].length > MAX_LINE_LENGTH) {
      problems.line2 = t.problems.tooLong(MAX_LINE_LENGTH);
    }
    if ([...landmark.trim()].length > MAX_LINE_LENGTH) {
      problems.landmark = t.problems.tooLong(MAX_LINE_LENGTH);
    }
    if (!city.trim()) {
      problems.city = t.problems.cityMissing;
    } else if ([...city.trim()].length > MAX_CITY_LENGTH) {
      problems.city = t.problems.tooLong(MAX_CITY_LENGTH);
    }
    if (!/^[1-9][0-9]{5}$/.test(pincode)) {
      problems.pincode = t.problems.pincode;
    }
    if (!pin) {
      problems.location = t.problems.pinMissing;
    }
    return problems;
  };

  const submit = async () => {
    const problems = validate();
    setFieldErrors(problems);
    setError(null);
    if (Object.keys(problems).length > 0 || !pin) {
      return;
    }

    const details = {
      label: label.trim(),
      line1: line1.trim(),
      line2: line2.trim() || null,
      landmark: landmark.trim() || null,
      city: city.trim(),
      pincode,
    };
    setBusy(true);
    try {
      const result = address
        ? await api.PATCH("/v1/me/addresses/{id}", {
            params: { path: { id: address.id } },
            body: repinned ? { ...details, ...pin } : details,
          })
        : await api.POST("/v1/me/addresses", { body: { ...details, ...pin, is_default: false } });
      if (!result.data) {
        const fields = result.error?.error.fields;
        if (result.error?.error.code === "outside_service_area") {
          setFieldErrors({ location: describeError(result.error, result.response, words.errors) });
        } else if (fields && Object.keys(fields).length > 0) {
          // The API phrases these as "<field> <problem>"; show the problem by the field.
          setFieldErrors(Object.fromEntries(Object.entries(fields).map(([field, problem]) => [field, t.problems.fromApi(problem)])));
        } else {
          setError(describeError(result.error, result.response, words.errors));
        }
        return;
      }
      onSaved(result.data);
    } catch {
      setError(words.errors.network);
    } finally {
      setBusy(false);
    }
  };

  const errorFor = (name: string) => fieldErrors[name];

  return (
    <DialogContent className="max-h-[90dvh] overflow-y-auto">
      <DialogTitle>{address ? t.editTitle(address.label) : t.addTitle}</DialogTitle>
      <DialogDescription>{t.serviceArea}</DialogDescription>

      <form
        noValidate
        className="mt-4 grid gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy && !locating) {
            void submit();
          }
        }}
      >
        <TextField
          id="address-label"
          label={t.fields.label}
          value={label}
          onChange={editing(setLabel)}
          error={errorFor("label")}
          placeholder={t.defaultName}
          maxLength={MAX_LABEL_LENGTH}
        />
        <TextField
          id="address-line1"
          label={t.fields.line1}
          value={line1}
          onChange={editing(setLine1)}
          error={errorFor("line1")}
          autoComplete="address-line1"
        />
        <TextField
          id="address-line2"
          label={t.fields.line2}
          value={line2}
          onChange={editing(setLine2)}
          error={errorFor("line2")}
          autoComplete="address-line2"
        />
        <TextField
          id="address-landmark"
          label={t.fields.landmark}
          value={landmark}
          onChange={editing(setLandmark)}
          error={errorFor("landmark")}
          placeholder={t.fields.landmarkExample}
        />
        <div className="grid grid-cols-2 gap-4">
          <TextField
            id="address-city"
            label={t.fields.city}
            value={city}
            onChange={editing(setCity)}
            error={errorFor("city")}
            autoComplete="address-level2"
          />
          <TextField
            id="address-pincode"
            label={t.fields.pincode}
            value={pincode}
            onChange={editing(setPincode)}
            error={errorFor("pincode")}
            inputMode="numeric"
            maxLength={6}
            autoComplete="postal-code"
          />
        </div>

        <div>
          <p className="text-sm font-heading text-text">{t.pin.heading}</p>
          <p className="mt-1 text-sm text-text-secondary">
            {pin
              ? repinned || !address
                ? t.pin.fresh
                : t.pin.kept
              : t.pin.none}
          </p>
          <Button type="button" variant="secondary" className="mt-3" disabled={locating} onClick={() => void dropPin()}>
            <LocateFixed aria-hidden="true" />
            {locating ? t.pin.finding : pin ? t.pin.again : t.pin.first}
          </Button>
          {fieldErrors.location ? (
            <p role="alert" className="mt-2 text-sm text-danger">
              {fieldErrors.location}
            </p>
          ) : null}
        </div>

        {error ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {error}
          </p>
        ) : null}

        <DialogFooter>
          <Button type="button" variant="secondary" onClick={onCancel} disabled={busy}>
            {t.cancel}
          </Button>
          {/* Saving while the pin is still being found would send the old one. */}
          <Button type="submit" disabled={busy || locating}>
            {busy ? t.saving : address ? t.saveChanges : t.saveAddress}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  );
}

export { AddressForm };
