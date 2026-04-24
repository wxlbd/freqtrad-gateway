import { createBrowserRouter } from "react-router-dom";

import { BotDetailPage } from "../features/bots/BotDetailPage";
import { BotChartsPage } from "../features/bots/BotChartsPage";
import { BotOverviewPage } from "../features/bots/BotOverviewPage";
import { BotTradesPage } from "../features/bots/BotTradesPage";
import { BotsRegistryPage } from "../features/bots/BotsRegistryPage";
import { BacktestsPage } from "../features/backtests/BacktestsPage";
import { BacktestDetailPage } from "../features/backtests/BacktestDetailPage";
import { DeploymentsPage } from "../features/deployments/DeploymentsPage";
import { DeploymentDetailPage } from "../features/deployments/DeploymentDetailPage";
import { DashboardPage } from "../features/dashboard/DashboardPage";
import { DataCenterPage } from "../features/data/DataCenterPage";
import { DataSnapshotDetailPage } from "../features/data/DataSnapshotDetailPage";
import { FreqAIPage } from "../features/freqai/FreqAIPage";
import { LaunchManifestDetailPage } from "../features/data/LaunchManifestDetailPage";
import { LoginPage } from "../features/auth/LoginPage";
import { PairlistDetailPage } from "../features/data/PairlistDetailPage";
import { RuntimeConfigPage } from "../features/runtime-config/RuntimeConfigPage";
import { SettingsPage } from "../features/settings/SettingsPage";
import { useAuth } from "../features/auth/authStore";
import { AppShell } from "./AppShell";

function HomePage() {
  return (
    <div data-testid="protected-outlet">
      <DashboardPage />
    </div>
  );
}

export function ProtectedRoute({
  isAuthenticated,
}: {
  isAuthenticated?: () => boolean;
}) {
  const authenticated = useAuth((state) => Boolean(state.accessToken));

  if (!(isAuthenticated?.() ?? authenticated)) {
    return <LoginPage />;
  }

  return <AppShell />;
}

export function createAppRoutes(isAuthenticated?: () => boolean) {
  return [
    {
      path: "/login",
      element: <LoginPage />,
    },
    {
      path: "/",
      element: <ProtectedRoute isAuthenticated={isAuthenticated} />,
      children: [
        {
          index: true,
          element: <HomePage />,
        },
        {
          path: "dashboard",
          element: <HomePage />,
        },
        {
          path: "bots",
          element: <BotsRegistryPage />,
        },
        {
          path: "bots/:id",
          element: <BotDetailPage />,
          children: [
            {
              index: true,
              element: <BotOverviewPage />,
            },
            {
              path: "overview",
              element: <BotOverviewPage />,
            },
            {
              path: "trades",
              element: <BotTradesPage />,
            },
            {
              path: "charts",
              element: <BotChartsPage />,
            },
            {
              path: "config",
              element: <RuntimeConfigPage />,
            },
            {
              path: "runtime-config",
              element: <RuntimeConfigPage />,
            },
            {
              path: "freqai",
              element: <FreqAIPage />,
            },
          ],
        },
        {
          path: "data",
          element: <DataCenterPage />,
        },
        {
          path: "data/snapshots/:id",
          element: <DataSnapshotDetailPage />,
        },
        {
          path: "data/pairlists/:id",
          element: <PairlistDetailPage />,
        },
        {
          path: "data/launch-manifests/:id",
          element: <LaunchManifestDetailPage />,
        },
        {
          path: "backtests",
          element: <BacktestsPage />,
        },
        {
          path: "backtests/:taskId",
          element: <BacktestDetailPage />,
        },
        {
          path: "deployments",
          element: <DeploymentsPage />,
        },
        {
          path: "deployments/:id",
          element: <DeploymentDetailPage />,
        },
        {
          path: "settings",
          element: <SettingsPage />,
        },
      ],
    },
  ];
}

export function createAppRouter(isAuthenticated?: () => boolean) {
  return createBrowserRouter(createAppRoutes(isAuthenticated));
}

export const appRouter = createAppRouter();
