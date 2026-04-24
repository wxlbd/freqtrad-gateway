import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";

import { ApiError, apiRequest, configureApiClient } from "../../lib/api/client";
import { configureWSClient } from "../../lib/ws/client";

type UserRole = "admin" | "operator" | "viewer";

type User = {
  id: string;
  username: string;
  role: UserRole;
};

type LoginResponse = {
  access_token: string;
  refresh_token: string;
  user?: User;
  role?: UserRole;
};

type AuthState = {
  accessToken?: string;
  refreshToken?: string;
  user?: User;
  login(username: string, password: string): Promise<void>;
  refreshSession(): Promise<boolean>;
  logout(): void;
};

export const useAuth = create<AuthState>()(
  persist(
    (set, get) => ({
      accessToken: undefined,
      refreshToken: undefined,
      user: undefined,
      login: async (username, password) => {
        const response = await apiRequest<LoginResponse>("/auth/login", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({ username, password }),
        });

        set({
          accessToken: response.access_token,
          refreshToken: response.refresh_token,
          user:
            response.user ??
            (response.role
              ? {
                  id: username,
                  username,
                  role: response.role,
                }
              : undefined),
        });
      },
      refreshSession: async () => {
        const refreshToken = get().refreshToken;

        if (!refreshToken) {
          return false;
        }

        try {
          const response = await apiRequest<{ access_token: string }>(
            "/auth/refresh",
            {
              method: "POST",
              skipAuthRefresh: true,
              headers: {
                "Content-Type": "application/json",
              },
              body: JSON.stringify({ refresh_token: refreshToken }),
            },
          );

          set({ accessToken: response.access_token });
          return true;
        } catch (error) {
          if (error instanceof ApiError) {
            return false;
          }

          throw error;
        }
      },
      logout: () => {
        set({ accessToken: undefined, refreshToken: undefined, user: undefined });
        sessionStorage.removeItem("hub-auth");
      },
    }),
    {
      name: "hub-auth",
      storage: createJSONStorage(() => sessionStorage),
    },
  ),
);

configureApiClient({
  getAccessToken: () => useAuth.getState().accessToken,
  refreshTokens: () => useAuth.getState().refreshSession(),
  onUnauthorized: () => useAuth.getState().logout(),
});

configureWSClient({
  getAccessToken: () => useAuth.getState().accessToken,
});
