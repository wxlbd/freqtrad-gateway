import { render, screen } from "@testing-library/react";
import "@testing-library/jest-dom/vitest";
import { RouterProvider, createMemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it } from "vitest";

import { createAppRoutes } from "./app/router";
import { useAuth } from "./features/auth/authStore";

describe("App", () => {
  beforeEach(() => {
    sessionStorage.clear();
    useAuth.getState().logout();
  });

  it("renders the authenticated Ant Design workbench shell", async () => {
    useAuth.setState({
      accessToken: "a1",
      refreshToken: "r1",
      user: {
        id: "admin",
        username: "admin",
        role: "admin",
      },
    });

    const router = createMemoryRouter(createAppRoutes(() => true), {
      initialEntries: ["/dashboard"],
    });

    render(<RouterProvider router={router} />);

    expect(await screen.findByTestId("app-shell")).toBeInTheDocument();
    expect(screen.getByTestId("main-navigation")).toBeInTheDocument();
    expect(screen.getByText("Freqtrade Hub")).toBeInTheDocument();
  });
});
