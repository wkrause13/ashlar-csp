import { useEffect, useState, useCallback } from "react";
import { ServerCrash, RefreshCw, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";

const RETRY_INTERVAL = 3000; // 3 seconds between retries
const HEALTH_ENDPOINT = "/api/health";

export function ServerDownPage() {
  const [isChecking, setIsChecking] = useState(false);
  const [retryCount, setRetryCount] = useState(0);

  // Get the URL to return to after server is back
  const getReturnUrl = useCallback(() => {
    const savedUrl = sessionStorage.getItem("server-down-return-url");
    // Default to home if no saved URL or if it's the server-down page itself
    if (!savedUrl || savedUrl.startsWith("/server-down")) {
      return "/";
    }
    return savedUrl;
  }, []);

  // Check if the server is available
  const checkServer = useCallback(async () => {
    setIsChecking(true);
    try {
      const response = await fetch(HEALTH_ENDPOINT, {
        method: "GET",
        credentials: "include",
      });
      
      if (response.ok) {
        // Server is back! Clear the saved URL and redirect
        const returnUrl = getReturnUrl();
        sessionStorage.removeItem("server-down-return-url");
        window.location.href = returnUrl;
        return true;
      }
    } catch {
      // Server still down
    }
    setIsChecking(false);
    setRetryCount((prev) => prev + 1);
    return false;
  }, [getReturnUrl]);

  // Auto-retry on mount and periodically
  useEffect(() => {
    // Check immediately on mount
    checkServer();

    // Set up periodic retry
    const intervalId = setInterval(() => {
      checkServer();
    }, RETRY_INTERVAL);

    return () => clearInterval(intervalId);
  }, [checkServer]);

  const handleManualRetry = () => {
    checkServer();
  };

  const returnUrl = getReturnUrl();

  return (
    <div className="min-h-screen flex items-center justify-center bg-background">
      <div className="text-center max-w-md px-6">
        <div className="mb-6 flex justify-center">
          <div className="rounded-full bg-orange-100 dark:bg-orange-900/30 p-4">
            {isChecking ? (
              <Loader2 className="h-12 w-12 text-orange-600 dark:text-orange-400 animate-spin" />
            ) : (
              <ServerCrash className="h-12 w-12 text-orange-600 dark:text-orange-400" />
            )}
          </div>
        </div>
        <h1 className="text-2xl font-semibold mb-2">Server Unavailable</h1>
        <p className="text-muted-foreground mb-4">
          We're having trouble connecting to the server. This could be due to
          maintenance or a temporary outage.
        </p>
        <p className="text-sm text-muted-foreground mb-6">
          {isChecking ? (
            "Checking connection..."
          ) : (
            <>Automatically retrying... (attempt {retryCount})</>
          )}
        </p>
        <Button onClick={handleManualRetry} disabled={isChecking} className="gap-2">
          {isChecking ? (
            <Loader2 className="h-4 w-4 animate-spin" />
          ) : (
            <RefreshCw className="h-4 w-4" />
          )}
          Try Again
        </Button>
        {returnUrl !== "/" && (
          <p className="text-xs text-muted-foreground mt-4">
            You'll be returned to: <span className="font-mono">{returnUrl}</span>
          </p>
        )}
      </div>
    </div>
  );
}
