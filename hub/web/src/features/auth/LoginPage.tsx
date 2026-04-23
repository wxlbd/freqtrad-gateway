import { FormEvent, useState } from "react";

import { ApiError } from "../../lib/api/client";
import { useAuth } from "./authStore";

function mapErrorCode(code?: string) {
  if (code === "INVALID_CREDENTIALS") {
    return "用户名或密码错误";
  }

  return "登录失败，请稍后重试";
}

export function LoginPage() {
  const login = useAuth((state) => state.login);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string>();

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setLoading(true);
    setError(undefined);

    try {
      await login(username, password);
    } catch (cause) {
      if (cause instanceof ApiError) {
        setError(mapErrorCode(cause.code));
      } else {
        setError(mapErrorCode());
      }
    } finally {
      setLoading(false);
    }
  }

  return (
    <section className="mx-auto max-w-md rounded-2xl border border-zinc-800 bg-zinc-900/70 p-8 shadow-2xl shadow-black/20">
      <h1 className="mb-6 text-2xl font-semibold text-zinc-100" data-testid="login-page">
        登录页
      </h1>
      <form className="space-y-4" onSubmit={handleSubmit}>
        <label className="block text-sm text-zinc-300">
          用户名
          <input
            aria-label="用户名"
            className="mt-1 w-full rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 text-zinc-100 outline-none focus:border-zinc-500"
            value={username}
            onChange={(event) => setUsername(event.target.value)}
          />
        </label>
        <label className="block text-sm text-zinc-300">
          密码
          <input
            aria-label="密码"
            className="mt-1 w-full rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 text-zinc-100 outline-none focus:border-zinc-500"
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </label>
        {error ? (
          <p className="text-sm text-rose-300" data-testid="login-error">
            {error}
          </p>
        ) : null}
        <button
          className="w-full rounded-lg bg-zinc-100 px-4 py-2 text-sm font-medium text-zinc-950 transition hover:bg-zinc-200 disabled:cursor-not-allowed disabled:opacity-60"
          disabled={loading}
          type="submit"
        >
          {loading ? "登录中..." : "登录"}
        </button>
      </form>
    </section>
  );
}
