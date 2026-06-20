import { Navigate } from "react-router-dom";
import { useAuth } from "@/context/AuthContext";
import { ActivityTypesSection } from "@/components/settings/ActivityTypesSection";

export function AdminActivityTypesPage() {
  const { isAdmin, isLoading: authLoading } = useAuth();

  // Redirect non-admins
  if (!authLoading && !isAdmin) {
    return <Navigate to="/" replace />;
  }

  return (
    <div className="space-y-6">
      <ActivityTypesSection />
    </div>
  );
}
