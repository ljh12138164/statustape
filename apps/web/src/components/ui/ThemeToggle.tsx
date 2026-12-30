import { useEffect, useState } from "react";
import { Monitor, Moon, Sun } from "lucide-react";

type ThemeMode = "light" | "system" | "dark";

interface Props {
  ariaLabel: string;
  labels: { light: string; system: string; dark: string };
}

function applyTheme(mode: ThemeMode) {
  const dark =
    mode === "dark" ||
    (mode === "system" && window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.setAttribute("data-theme", dark ? "dark" : "light");
  document.documentElement.setAttribute("data-theme-mode", mode);
}

export function ThemeToggle({ ariaLabel, labels }: Props) {
  const [mode, setMode] = useState<ThemeMode>("light");

  useEffect(() => {
    try {
      const saved = (localStorage.getItem("statustape-theme") as ThemeMode | null) || "light";
      setMode(saved);
      applyTheme(saved);
    } catch {
      // ignore storage errors
    }
  }, []);

  const cycle = () => {
    const next: ThemeMode = mode === "light" ? "system" : mode === "system" ? "dark" : "light";
    setMode(next);
    try {
      localStorage.setItem("statustape-theme", next);
    } catch {
      // ignore
    }
    applyTheme(next);
  };

  return (
    <button
      type="button"
      className="st-btn"
      onClick={cycle}
      aria-label={`${ariaLabel}: ${labels[mode]}`}
      title={`${ariaLabel}: ${labels[mode]}`}
    >
      {mode === "light" ? <Sun size={14} /> : mode === "dark" ? <Moon size={14} /> : <Monitor size={14} />}
    </button>
  );
}
