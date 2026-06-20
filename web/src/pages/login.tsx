import { useState, useEffect, useRef } from 'react'
import { Navigate, useSearchParams } from 'react-router-dom'
import { useAuth } from '@/context/AuthContext'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Loader2, AlertCircle } from 'lucide-react'

function GoogleLogo({ className }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg">
      <path
        d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z"
        fill="#4285F4"
      />
      <path
        d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z"
        fill="#34A853"
      />
      <path
        d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z"
        fill="#FBBC05"
      />
      <path
        d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z"
        fill="#EA4335"
      />
    </svg>
  )
}

export function LoginPage() {
  const { isAuthenticated, isLoading, isServerDown, login, handleAuthCallback } = useAuth()
  const [searchParams, setSearchParams] = useSearchParams()
  const [error, setError] = useState<string | null>(null)
  const [isLoggingIn, setIsLoggingIn] = useState(false)
  const [isProcessingCallback, setIsProcessingCallback] = useState(false)
  // Use ref to prevent double-submission in React StrictMode
  const isProcessingRef = useRef(false)

  // Handle OAuth callback - must be before any conditional returns
  useEffect(() => {
    const code = searchParams.get('code')
    const errorParam = searchParams.get('error')

    if (errorParam) {
      setError(`Authentication failed: ${errorParam}`)
      setSearchParams({}, { replace: true })
      return
    }

    // Use ref for synchronous check to prevent race condition in StrictMode
    if (code && !isProcessingRef.current) {
      isProcessingRef.current = true
      setIsProcessingCallback(true)
      setSearchParams({}, { replace: true })
      handleAuthCallback(code).catch((err) => {
        setError(err.message || 'Authentication failed')
        setIsProcessingCallback(false)
        isProcessingRef.current = false
      })
    }
  }, [searchParams, setSearchParams, handleAuthCallback])

  // Redirect to server-down page if server is unavailable
  if (isServerDown && !isLoading) {
    // Save the current path so we can return after server is back
    // If we're on login, we want to return to home (which will trigger proper auth flow)
    if (!sessionStorage.getItem("server-down-return-url")) {
      sessionStorage.setItem("server-down-return-url", "/");
    }
    return <Navigate to="/server-down" replace />
  }

  const handleLogin = async () => {
    try {
      setError(null)
      setIsLoggingIn(true)
      await login()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Login failed')
      setIsLoggingIn(false)
    }
  }

  // Redirect if already authenticated (use return URL if we were sent here from a 401 on another page)
  if (isAuthenticated && !isLoading) {
    const returnUrl = sessionStorage.getItem("login-return-url");
    if (returnUrl && returnUrl !== "/" && returnUrl.startsWith("/")) {
      sessionStorage.removeItem("login-return-url");
      return <Navigate to={returnUrl} replace />
    }
    return <Navigate to="/" replace />
  }

  // Show loading while checking auth status
  if (isLoading || isProcessingCallback) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-muted/30">
        <div className="flex flex-col items-center gap-4">
          <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          <p className="text-muted-foreground">
            {isProcessingCallback ? 'Signing you in...' : 'Loading...'}
          </p>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen flex items-center justify-center bg-muted/30 px-4">
      <Card className="w-full max-w-md">
        <CardHeader className="text-center space-y-4">
          <div className="mx-auto w-16 h-16 bg-primary/10 rounded-full flex items-center justify-center">
            <span className="text-3xl font-bold text-primary">C</span>
          </div>
          <div>
            <CardTitle className="text-2xl">Customer360</CardTitle>
            <CardDescription className="mt-2">
              Sign in with your Solo.io account to continue
            </CardDescription>
          </div>
        </CardHeader>
        <CardContent className="space-y-4">
          {error && (
            <div className="flex items-center gap-2 p-3 bg-destructive/10 text-destructive rounded-lg text-sm">
              <AlertCircle className="h-4 w-4 flex-shrink-0" />
              <span>{error}</span>
            </div>
          )}

          <Button
            onClick={handleLogin}
            disabled={isLoggingIn}
            className="w-full h-12 text-base"
            variant="outline"
          >
            {isLoggingIn ? (
              <Loader2 className="h-5 w-5 animate-spin" />
            ) : (
              <>
                <GoogleLogo className="h-5 w-5 mr-3" />
                Sign in with Google
              </>
            )}
          </Button>

          <p className="text-xs text-center text-muted-foreground">
            Access is restricted to Solo.io employees only
          </p>
        </CardContent>
      </Card>
    </div>
  )
}
