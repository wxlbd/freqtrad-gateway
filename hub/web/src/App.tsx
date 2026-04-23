import { RouterProvider } from "react-router-dom";

import { AppShell } from "./app/AppShell";
import { appRouter } from "./app/router";

export default function App() {
  return (
    <AppShell>
      <RouterProvider router={appRouter} />
    </AppShell>
  );
}
