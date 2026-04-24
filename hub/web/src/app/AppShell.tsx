import { QueryClientProvider } from "@tanstack/react-query";
import { type PropsWithChildren, useState } from "react";

import { createQueryClient } from "./query-client";

export function AppShell({ children }: PropsWithChildren) {
  const [queryClient] = useState(() => createQueryClient());

  return (
    <QueryClientProvider client={queryClient}>
      <div className="min-h-screen bg-zinc-950 text-zinc-100">
        <div className="mx-auto flex min-h-screen w-full max-w-6xl flex-col px-6 py-8">
          <header className="mb-8 border-b border-zinc-800 pb-4">
            <p className="text-xs uppercase tracking-[0.3em] text-zinc-500">
              Freqtrade Hub
            </p>
            <nav className="mt-4 flex flex-wrap gap-3 text-sm text-zinc-300">
              <a className="rounded-full border border-zinc-800 px-3 py-1.5 transition hover:border-zinc-600 hover:text-zinc-100" href="/dashboard">
                概览
              </a>
              <a className="rounded-full border border-zinc-800 px-3 py-1.5 transition hover:border-zinc-600 hover:text-zinc-100" href="/bots">
                机器人
              </a>
              <a className="rounded-full border border-zinc-800 px-3 py-1.5 transition hover:border-zinc-600 hover:text-zinc-100" href="/backtests">
                回测
              </a>
              <a className="rounded-full border border-zinc-800 px-3 py-1.5 transition hover:border-zinc-600 hover:text-zinc-100" href="/deployments">
                部署
              </a>
            </nav>
          </header>
          <main className="flex-1">{children}</main>
        </div>
      </div>
    </QueryClientProvider>
  );
}
