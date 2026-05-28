/** @type {import('tailwindcss').Config} */
export default {
  content: ["./index.html", "./src/**/*.{js,ts,jsx,tsx}"],
  theme: {
    extend: {
      colors: {
        surface: {
          DEFAULT: "#1e1e1e",
          raised: "#252526",
          hover: "#2a2d2e",
          border: "#3c3c3c",
          "border-strong": "#454545",
        },
        accent: {
          DEFAULT: "#007acc",
          hover: "#3794ff",
          muted: "rgba(0, 122, 204, 0.18)",
        },
        ink: {
          DEFAULT: "#cccccc",
          secondary: "#969696",
          muted: "#858585",
          faint: "#5a5a5a",
        },
        success: {
          DEFAULT: "#4ec9b0",
          muted: "rgba(78, 201, 176, 0.12)",
          text: "#89d185",
        },
        danger: {
          DEFAULT: "#f48771",
          muted: "rgba(244, 135, 113, 0.12)",
          text: "#f48771",
        },
        warning: {
          DEFAULT: "#dcdcaa",
          muted: "rgba(220, 220, 170, 0.12)",
          text: "#dcdcaa",
        },
      },
      fontFamily: {
        sans: [
          "-apple-system",
          "BlinkMacSystemFont",
          '"Segoe UI"',
          "Roboto",
          "Helvetica",
          "Arial",
          "sans-serif",
        ],
        mono: ['"JetBrains Mono"', "Consolas", "Menlo", "monospace"],
      },
      fontSize: {
        "2xs": ["0.625rem", { lineHeight: "0.875rem" }],
      },
      boxShadow: {
        panel: "0 1px 0 rgba(255, 255, 255, 0.04), 0 8px 24px rgba(0, 0, 0, 0.35)",
      },
    },
  },
  plugins: [],
};
