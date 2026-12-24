// Signing in: the screen, the form on it, and the six boxes the code is typed into.
export const signIn = {
  title: "Sign in",
  intro: "Enter your mobile number and we will text you a 6-digit code.",
  checking: "Checking your session…",
  signedIn: "You are signed in. Taking you back…",
  phone: {
    label: "Mobile number",
    send: "Send code",
    sending: "Sending…",
  },
  code: {
    // The form shows the number in bold, wherever in the sentence it falls.
    sentTo: (number: string) => `Enter the 6-digit code sent to ${number}.`,
    verify: "Verify",
    checking: "Checking…",
    changeNumber: "Change number",
    resend: "Resend code",
    resendIn: (seconds: number) => `Resend code in ${seconds}s`,
    // What a screen reader calls the six boxes together, and each one.
    boxes: "6-digit code",
    digit: (position: number) => `Digit ${position}`,
  },
};
