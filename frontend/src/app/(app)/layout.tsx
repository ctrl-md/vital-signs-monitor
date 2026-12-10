import type { ReactNode } from "react";

import { AlertBanner } from "@/components/alert-banner";
import { AppHeader } from "@/components/app-header";
import { AuthGate } from "@/components/auth-gate";
import { LiveProvider } from "@/components/live-provider";

// Everything inside the (app) folder needs a login.
// LiveProvider keeps one live connection and one ward picture for all these pages.
export default function AppLayout({ children }: { children: ReactNode }) {
  return (
    <AuthGate>
      <LiveProvider>
        <AppHeader />
        <AlertBanner />
        <main className="mx-auto w-full max-w-6xl px-4 py-8">{children}</main>
      </LiveProvider>
    </AuthGate>
  );
}
