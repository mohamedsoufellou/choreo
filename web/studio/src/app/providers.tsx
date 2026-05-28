import type { ReactNode } from "react";
import { UxNotificationsProvider } from "@/features/ux/UxNotifications";

export function AppProviders({ children }: { children: ReactNode }) {
  return <UxNotificationsProvider>{children}</UxNotificationsProvider>;
}
