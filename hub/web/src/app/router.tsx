import { createBrowserRouter, Outlet } from "react-router-dom";

import { BotDetailPage } from "../features/bots/BotDetailPage";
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
          path: "bots/:id",
          element: <BotDetailPage />,
        },
        {
          path: "bots/:id/runtime-config",
          element: <RuntimeConfigPage />,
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
          path: "bots/:id/freqai",
          element: <FreqAIPage />,
        },
      ],
    },
  ];
}

export function createAppRouter(isAuthenticated?: () => boolean) {
  return createBrowserRouter(createAppRoutes(isAuthenticated));
}

export const appRouter = createAppRouter();
