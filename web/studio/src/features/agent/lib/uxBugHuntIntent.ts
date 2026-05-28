const BUG_HUNT_RE =
  /\b(check|test|find|scan|audit|review|look for|hunt for|explore for)\b[\s\S]{0,40}\b(bug|bugs|issue|issues|problem|problems|broken|ux|quality|qa)\b/i;

const BUG_HUNT_ALT = /\b(bug hunt|qa review|ux audit|quality check|check my app|test my app for)\b/i;

export function detectBugHuntIntent(message: string): boolean {
  const text = message.trim();
  if (!text) return false;
  return BUG_HUNT_RE.test(text) || BUG_HUNT_ALT.test(text);
}

export function bugHuntMission(message: string): string {
  const text = message.trim();
  if (!text) return "Check my app for bugs, broken navigation, and UX issues";
  if (text.length > 240) return text.slice(0, 240) + "…";
  return text;
}
