import { Component, type ReactNode } from "react";
import { AlertCircle, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

interface DocsErrorBoundaryProps {
  children: ReactNode;
  fallback?: ReactNode;
  /** Optional callback when error is caught */
  onError?: (error: Error, errorInfo: React.ErrorInfo) => void;
  className?: string;
}

interface DocsErrorBoundaryState {
  hasError: boolean;
  error?: Error;
}

/**
 * DocsErrorBoundary - Error boundary for documentation AI features
 *
 * This component catches JavaScript errors in its child component tree,
 * logs them, and displays a fallback UI instead of crashing the entire page.
 *
 * Used to isolate AI feature failures (CopilotPanel, DocsSearchBar) from
 * the rest of the documentation interface per Story 5.4 graceful degradation.
 *
 * Usage:
 * ```tsx
 * <DocsErrorBoundary fallback={<NoResultsState variant="error" />}>
 *   <CopilotPanel />
 * </DocsErrorBoundary>
 * ```
 */
export class DocsErrorBoundary extends Component<
  DocsErrorBoundaryProps,
  DocsErrorBoundaryState
> {
  constructor(props: DocsErrorBoundaryProps) {
    super(props);
    this.state = { hasError: false };
  }

  static getDerivedStateFromError(error: Error): DocsErrorBoundaryState {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, errorInfo: React.ErrorInfo) {
    // Log the error for debugging
    console.error("DocsErrorBoundary caught an error:", error, errorInfo);

    // Call optional error callback
    if (this.props.onError) {
      this.props.onError(error, errorInfo);
    }
  }

  handleRetry = () => {
    this.setState({ hasError: false, error: undefined });
  };

  render() {
    if (this.state.hasError) {
      // Use custom fallback if provided
      if (this.props.fallback) {
        return this.props.fallback;
      }

      // Default error UI
      return (
        <div
          className={cn(
            "flex flex-col items-center justify-center py-8 px-4 text-center",
            this.props.className
          )}
          role="alert"
        >
          <div className="h-12 w-12 rounded-full bg-muted flex items-center justify-center mb-4">
            <AlertCircle className="h-6 w-6 text-muted-foreground" />
          </div>
          <p className="text-sm font-medium text-foreground mb-2">
            This feature is temporarily unavailable
          </p>
          <p className="text-xs text-muted-foreground max-w-[200px] mb-4">
            An error occurred, but the rest of the documentation is still accessible.
          </p>
          <Button
            variant="outline"
            size="sm"
            onClick={this.handleRetry}
            className="gap-2"
          >
            <RefreshCw className="h-4 w-4" />
            Try Again
          </Button>
        </div>
      );
    }

    return this.props.children;
  }
}
