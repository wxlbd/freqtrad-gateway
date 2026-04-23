import { QueryClientProvider } from "@tanstack/react-query";
import type { PropsWithChildren } from "react";

import { createQueryClient } from "./query-client";

const queryClient = createQueryClient();

export function AppShell({ children }: PropsWithChildren) {
  return (
    <QueryClientProvider client={queryClient}>
      <div className="min-h-screen bg-zinc-950 text-zinc-100">
        <div className="mx-auto flex min-h-screen w-full max-w-6xl flex-col px-6 py-8">
          <header className="mb-8 border-b border-zinc-800 pb-4">
            <p className="text-xs uppercase tracking-[0.3em] text-zinc-500">
              Freqtrade Hub
            </p>
          </header>
          <main className="flex-1">{children}</main>
        </div>
      </div>
    </QueryClientProvider>
  );
}
