import { createContext, useContext, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@/components/ui/sheet";
import { Button } from "@/components/ui/button";
import { ExternalLink } from "lucide-react";
import { ContactDetail } from "./drawer/ContactDetail";
import { ProductDetail } from "./drawer/ProductDetail";
import { TaskDetail } from "./drawer/TaskDetail";
import { ActivityDetail } from "./drawer/ActivityDetail";
import { TicketDetail } from "./drawer/TicketDetail";
import type { Contact, Product, Task, Activity, Ticket } from "@/api/types";

type DrawerType = "contact" | "product" | "task" | "activity" | "ticket";

interface DrawerState {
  isOpen: boolean;
  type: DrawerType | null;
  data: Contact | Product | Task | Activity | Ticket | null;
}

interface DrawerContextValue {
  openDrawer: (type: DrawerType, data: Contact | Product | Task | Activity | Ticket) => void;
  closeDrawer: () => void;
}

const DrawerContext = createContext<DrawerContextValue | null>(null);

// eslint-disable-next-line react-refresh/only-export-components
export function useAccountDrawer() {
  const context = useContext(DrawerContext);
  if (!context) {
    throw new Error("useAccountDrawer must be used within AccountDrawerProvider");
  }
  return context;
}

interface AccountDrawerProviderProps {
  children: ReactNode;
}

export function AccountDrawerProvider({ children }: AccountDrawerProviderProps) {
  const queryClient = useQueryClient();
  const [state, setState] = useState<DrawerState>({
    isOpen: false,
    type: null,
    data: null,
  });

  const openDrawer = (type: DrawerType, data: Contact | Product | Task | Activity | Ticket) => {
    setState({ isOpen: true, type, data });
  };

  const closeDrawer = () => {
    setState({ isOpen: false, type: null, data: null });
  };

  const handleActivityPinnedChange = () => {
    // Invalidate activities queries to refresh the list with updated pinned state
    queryClient.invalidateQueries({ queryKey: ["activities"] });
  };

  const getTitle = () => {
    switch (state.type) {
      case "contact": {
        const contact = state.data as Contact;
        return `${contact?.firstName || ""} ${contact?.lastName || ""}`.trim() || "Contact";
      }
      case "product":
        return (state.data as Product)?.name || "Product";
      case "task":
        return (state.data as Task)?.title || "Task";
      case "activity":
        return (state.data as Activity)?.title || "Activity";
      case "ticket":
        return (state.data as Ticket)?.subject || "Ticket";
      default:
        return "Details";
    }
  };

  const getDescription = () => {
    switch (state.type) {
      case "contact":
        return (state.data as Contact)?.title || "Contact details";
      case "product":
        return "Product details";
      case "task":
        return "Task details";
      case "activity":
        return "Activity details";
      case "ticket":
        return "Support ticket details";
      default:
        return "";
    }
  };

  const renderContent = () => {
    if (!state.data || !state.type) return null;

    switch (state.type) {
      case "contact":
        return <ContactDetail contact={state.data as Contact} />;
      case "product":
        return <ProductDetail product={state.data as Product} />;
      case "task":
        return <TaskDetail task={state.data as Task} />;
      case "activity":
        return (
          <ActivityDetail 
            activity={state.data as Activity} 
            onPinnedChange={handleActivityPinnedChange}
          />
        );
      case "ticket":
        return <TicketDetail ticket={state.data as Ticket} />;
      default:
        return null;
    }
  };

  return (
    <DrawerContext.Provider value={{ openDrawer, closeDrawer }}>
      {children}
      <Sheet open={state.isOpen} onOpenChange={(open) => !open && closeDrawer()}>
        <SheetContent className="overflow-y-auto">
          <SheetHeader>
            <SheetTitle>{getTitle()}</SheetTitle>
            <SheetDescription>{getDescription()}</SheetDescription>
          </SheetHeader>
          <div className="mt-6">{renderContent()}</div>
          <div className="mt-6 pt-4 border-t">
            <Button variant="outline" className="w-full" size="sm">
              <ExternalLink className="h-4 w-4 mr-2" />
              Open Full Page
            </Button>
          </div>
        </SheetContent>
      </Sheet>
    </DrawerContext.Provider>
  );
}
