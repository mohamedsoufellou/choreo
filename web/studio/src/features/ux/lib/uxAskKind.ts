import type { UxPendingAsk } from "@/shared/types";

const VALID = new Set(["manual_action", "confirm", "choice", "freeform"]);

/** Maps messy LLM output to a banner kind Studio knows how to render. */
export function normalizeUxAskKind(raw: unknown): UxPendingAsk["kind"] {
  const k = typeof raw === "string" ? raw.trim().toLowerCase().replace(/\s+/g, "_").replace(/-/g, "_") : "";

  switch (k) {
    case "manual":
    case "manual_action":
    case "manualaction":
      return "manual_action";
    case "confirm":
    case "confirmation":
      return "confirm";
    case "choice":
    case "choices":
      return "choice";
    case "freeform":
    case "free_form":
      return "freeform";
    default:
      break;
  }
  if (VALID.has(k)) {
    return k as UxPendingAsk["kind"];
  }
  return "manual_action";
}
