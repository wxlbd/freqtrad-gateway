import { render, screen } from "@testing-library/react";
import "@testing-library/jest-dom/vitest";
import { describe, expect, it } from "vitest";

import App from "./App";

describe("App", () => {
  it("renders the login page shell", async () => {
    render(<App />);

    expect(await screen.findByTestId("login-page")).toHaveTextContent("登录页");
  });
});
