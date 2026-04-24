import { createBrowserRouter, Outlet } from "react-router-dom";

import { BotDetailPage } from "../features/bots/BotDetailPage";
import { BotChartsPage } from "../features/bots/BotChartsPage";
import { BotOverviewPage } from "../features/bots/BotOverviewPage";
import { BotTradesPage } from "../features/bots/BotTradesPage";
import { BacktestsPage } from "../features/backtests/BacktestsPage";
import { BacktestDetailPage } from "../features/backtests/BacktestDetailPage";
import { DeploymentsPage } from "../features/deployments/DeploymentsPage";
import { DeploymentDetailPage } from "../features/deployments/DeploymentDetailPage";
import { DashboardPage } from "../features/dashboard/DashboardPage";
import { FreqAIPage } from "../features/freqai/FreqAIPage";
import { LoginPage } from "../features/auth/LoginPage";
import { RuntimeConfigPage } from "../features/runtime-config/RuntimeConfigPage";
import { useAuth } from "../features/auth/authStore";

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

  return <Outlet />;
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
          element: <HomePage />,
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
      ],
    },
  ];
}

export function createAppRouter(isAuthenticated?: () => boolean) {
  return createBrowserRouter(createAppRoutes(isAuthenticated));
}

export const appRouter = createAppRouter();
