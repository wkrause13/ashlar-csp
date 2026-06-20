import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

type Account360ShellProps = {
  sidebar: ReactNode;
  sidebarClassName?: string;
  children: ReactNode;
};

export function Account360Shell({
  sidebar,
  sidebarClassName,
  children,
}: Account360ShellProps) {
  return (
    <div className="flex h-full min-h-0 flex-1 overflow-hidden">
      <aside
        data-testid="account360-sidebar"
        className={cn(
          "sticky top-0 h-full min-h-0 w-72 shrink-0 border-r border-border/50 bg-card/50 backdrop-blur-sm",
          sidebarClassName
        )}
      >
        {sidebar}
      </aside>
      <main className="flex-1 min-w-0 h-full overflow-y-auto">
        <div className="space-y-6 p-6">{children}</div>
      </main>
    </div>
  );
}
