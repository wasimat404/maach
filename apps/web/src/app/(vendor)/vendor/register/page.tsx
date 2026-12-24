import type { Metadata } from "next";

import { requestMessages } from "@/lib/i18n/server";

import { RegisterScreen } from "./register-screen";

export async function generateMetadata(): Promise<Metadata> {
  return { title: (await requestMessages()).store.register.title };
}

export default function RegisterPage() {
  return <RegisterScreen />;
}
