import type { ConfigProviderProps, ThemeConfig } from "antd";
import zhCN from "antd/locale/zh_CN";

const systemFont =
  "-apple-system, BlinkMacSystemFont, \"Segoe UI\", Roboto, \"Helvetica Neue\", Arial, \"Noto Sans\", sans-serif";

export const antdLocale = zhCN;

export const workbenchTheme = ({
  cssVar: true,
  token: {
    colorPrimary: "#1677ff",
    colorSuccess: "#1f9d55",
    colorWarning: "#d97706",
    colorError: "#dc2626",
    borderRadius: 6,
    fontFamily: systemFont,
  },
  components: {
    Layout: {
      bodyBg: "#f4f6f8",
      headerBg: "#ffffff",
      headerColor: "#172033",
      headerHeight: 64,
      headerPadding: "0 24px",
      siderBg: "#0f172a",
      triggerBg: "#111827",
      triggerColor: "#e5e7eb",
    },
    Menu: {
      itemBg: "#0f172a",
      itemColor: "#cbd5e1",
      itemHoverBg: "#1e293b",
      itemHoverColor: "#ffffff",
      itemSelectedBg: "#1d4ed8",
      itemSelectedColor: "#ffffff",
      itemBorderRadius: 6,
    },
  },
} as unknown) as ThemeConfig;

export const overlayConfig: Pick<ConfigProviderProps, "modal" | "drawer"> = {
  modal: {
    mask: { blur: false },
  },
  drawer: {
    mask: { blur: false },
  },
};
