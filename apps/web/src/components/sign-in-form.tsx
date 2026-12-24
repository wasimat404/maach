"use client";

import * as React from "react";
import { ChevronRight } from "lucide-react";

import { OtpInput } from "@/components/otp-input";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { acceptLogin, api, describeError, type User } from "@/lib/api";
import { useT } from "@/lib/i18n/provider";

const RESEND_AFTER_SECONDS = 30;

interface SignInFormProps {
  /** The role a first-time user is created with. */
  role: "customer" | "vendor";
  onSignedIn: (user: User) => void;
}

// Phone number, then the 6-digit code. Shared by every sign-in screen.
function SignInForm({ role, onSignedIn }: SignInFormProps) {
  const words = useT();
  const t = words.signIn;
  const [step, setStep] = React.useState<"phone" | "code">("phone");
  const [national, setNational] = React.useState("");
  const [code, setCode] = React.useState("");
  // What the API handed back when the code was asked for. A code is only
  // good together with it, so nobody but this browser can use the code up.
  const [challenge, setChallenge] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [resendIn, setResendIn] = React.useState(0);

  const phone = `+91${national}`;
  const phoneValid = /^[6-9][0-9]{9}$/.test(national);

  React.useEffect(() => {
    if (resendIn <= 0) {
      return;
    }
    const timer = window.setTimeout(() => setResendIn((seconds) => seconds - 1), 1000);
    return () => window.clearTimeout(timer);
  }, [resendIn]);

  const requestCode = async () => {
    setBusy(true);
    setError(null);
    try {
      const { data, error: apiError, response } = await api.POST("/v1/auth/otp/request", { body: { phone } });
      if (!data) {
        setError(describeError(apiError, response, words.errors));
        return;
      }
      setChallenge(data.challenge);
      setCode("");
      setStep("code");
      setResendIn(RESEND_AFTER_SECONDS);
    } catch {
      setError(words.errors.network);
    } finally {
      setBusy(false);
    }
  };

  const verifyCode = async (entered: string) => {
    setBusy(true);
    setError(null);
    try {
      const { data, error: apiError, response } = await api.POST("/v1/auth/otp/verify", {
        body: { phone, challenge, code: entered, role },
      });
      if (!data) {
        setCode("");
        setError(describeError(apiError, response, words.errors));
        return;
      }
      acceptLogin(data);
      onSignedIn(data.user);
    } catch {
      setError(words.errors.network);
    } finally {
      setBusy(false);
    }
  };

  if (step === "phone") {
    return (
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          if (phoneValid && !busy) {
            void requestCode();
          }
        }}
      >
        <label htmlFor="phone" className="text-sm font-heading text-text">
          {t.phone.label}
        </label>
        <div className="mt-2 flex gap-2">
          <span className="flex h-12 shrink-0 items-center rounded-button border border-input bg-bg px-4 text-base text-text-secondary">
            +91
          </span>
          <Input
            id="phone"
            name="phone"
            type="tel"
            inputMode="numeric"
            autoComplete="tel-national"
            placeholder="98300 12345"
            maxLength={10}
            value={national}
            onChange={(event) => setNational(event.target.value.replace(/\D/g, "").slice(0, 10))}
            aria-describedby={error ? "sign-in-error" : undefined}
            autoFocus
          />
        </div>
        {error ? (
          <p id="sign-in-error" role="alert" className="mt-3 text-sm text-danger">
            {error}
          </p>
        ) : null}
        <Button type="submit" fullWidth className="mt-card" disabled={!phoneValid || busy}>
          {busy ? t.phone.sending : t.phone.send}
          <ChevronRight aria-hidden="true" />
        </Button>
      </form>
    );
  }

  // The sentence names the number the code went to, and the number stands out
  // in it. Each language puts it somewhere else, so the sentence is cut round it.
  const number = `+91 ${national}`;
  const [before, after] = t.code.sentTo(number).split(number);

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        if (code.length === 6 && !busy) {
          void verifyCode(code);
        }
      }}
    >
      <p className="text-sm text-text-secondary">
        {before}
        <span className="font-heading text-text">{number}</span>
        {after}
      </p>
      <div className="mt-4">
        <OtpInput
          value={code}
          onChange={setCode}
          onComplete={(entered) => void verifyCode(entered)}
          disabled={busy}
          invalid={error !== null}
          aria-describedby={error ? "sign-in-error" : undefined}
        />
      </div>
      {error ? (
        <p id="sign-in-error" role="alert" className="mt-3 text-sm text-danger">
          {error}
        </p>
      ) : null}
      <Button type="submit" fullWidth className="mt-card" disabled={code.length !== 6 || busy}>
        {busy ? t.code.checking : t.code.verify}
        <ChevronRight aria-hidden="true" />
      </Button>
      <div className="mt-4 flex items-center justify-between text-sm">
        <button
          type="button"
          className="font-heading text-primary disabled:text-text-muted"
          disabled={busy}
          onClick={() => {
            setStep("phone");
            setCode("");
            setError(null);
          }}
        >
          {t.code.changeNumber}
        </button>
        <button
          type="button"
          className="font-heading text-primary disabled:text-text-muted"
          disabled={busy || resendIn > 0}
          onClick={() => void requestCode()}
        >
          {resendIn > 0 ? t.code.resendIn(resendIn) : t.code.resend}
        </button>
      </div>
    </form>
  );
}

export { SignInForm };
