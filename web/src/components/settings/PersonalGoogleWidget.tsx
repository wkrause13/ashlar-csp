import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import { api } from '@/api/client'
import { useAuth } from '@/context/AuthContext'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Mail, Calendar, Loader2, Check, X, ExternalLink } from 'lucide-react'

// Google logo SVG component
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

export function PersonalGoogleWidget() {
  const { user } = useAuth()
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const [connectError, setConnectError] = useState<string | null>(null)
  const [connectSuccess, setConnectSuccess] = useState<string | null>(null)

  // Fetch existing integrations
  const { data: allIntegrations, isLoading } = useQuery({
    queryKey: ['googleIntegrations'],
    queryFn: api.listGoogleIntegrations,
  })

  // Filter to only show current user's integration(s)
  const myIntegration = allIntegrations?.find(
    (integration) => integration.connectedEmail === user?.email
  )

  // Mutation to connect Google account
  const connectMutation = useMutation({
    mutationFn: (code: string) => api.connectGoogle(code),
    onSuccess: (data) => {
      setConnectSuccess(`Connected ${data.connected_email}`)
      setConnectError(null)
      queryClient.invalidateQueries({ queryKey: ['googleIntegrations'] })
      // Clear the URL params
      setSearchParams({})
    },
    onError: (error: Error) => {
      setConnectError(error.message)
      setConnectSuccess(null)
      // Clear the URL params
      setSearchParams({})
    },
  })

  // Mutation to disconnect
  const disconnectMutation = useMutation({
    mutationFn: (id: string) => api.disconnectGoogle(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['googleIntegrations'] })
    },
  })

  // Handle OAuth callback - check for code in URL params
  useEffect(() => {
    const code = searchParams.get('code')
    const error = searchParams.get('error')
    const state = searchParams.get('state')

    // Ignore service account OAuth callbacks - those are handled by the Email admin page
    if (state === 'customer360-service-account') {
      return
    }

    if (error) {
      setConnectError(`Google authorization failed: ${error}`)
      setSearchParams({}, { replace: true })
      return
    }

    if (code) {
      // Clear params immediately to prevent double-firing
      setSearchParams({}, { replace: true })
      // Exchange the code for tokens
      connectMutation.mutate(code)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []) // Only run once on mount

  // Handle connect button click
  const handleConnect = async () => {
    try {
      setConnectError(null)
      setConnectSuccess(null)
      const { auth_url } = await api.getGoogleAuthUrl()
      // Redirect to Google OAuth
      window.location.href = auth_url
    } catch (error) {
      setConnectError(error instanceof Error ? error.message : 'Failed to get authorization URL')
    }
  }

  // Handle disconnect
  const handleDisconnect = () => {
    if (myIntegration && window.confirm('Are you sure you want to disconnect your Google account?')) {
      disconnectMutation.mutate(myIntegration.id)
    }
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-3">
          <GoogleLogo className="h-6 w-6" />
          <div>
            <CardTitle>Google Account</CardTitle>
            <CardDescription>
              Connect your Google account to sync your emails and calendar events
            </CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-4">
        {/* Status messages */}
        {connectError && (
          <div className="flex items-center gap-2 p-3 bg-destructive/10 text-destructive rounded-lg text-sm">
            <X className="h-4 w-4" />
            {connectError}
          </div>
        )}
        {connectSuccess && (
          <div className="flex items-center gap-2 p-3 bg-green-500/10 text-green-700 dark:text-green-400 rounded-lg text-sm">
            <Check className="h-4 w-4" />
            {connectSuccess}
          </div>
        )}

        {/* Loading state */}
        {isLoading && (
          <div className="flex items-center justify-center py-4">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        )}

        {/* Processing OAuth callback */}
        {connectMutation.isPending && (
          <div className="flex items-center gap-2 py-4 text-muted-foreground">
            <Loader2 className="h-4 w-4 animate-spin" />
            Connecting your Google account...
          </div>
        )}

        {/* Connected account */}
        {myIntegration && (
          <div className="flex items-center justify-between border rounded-lg p-4">
            <div className="flex items-center gap-3">
              <div className="flex items-center justify-center w-10 h-10 bg-muted rounded-full">
                <Mail className="h-5 w-5 text-muted-foreground" />
              </div>
              <div>
                <p className="font-medium">{myIntegration.connectedEmail}</p>
                <div className="flex items-center gap-3 text-xs text-muted-foreground mt-1">
                  <span className="flex items-center gap-1">
                    <Mail className="h-3 w-3" />
                    {myIntegration.lastGmailSyncAt
                      ? `Synced ${new Date(myIntegration.lastGmailSyncAt).toLocaleDateString()}`
                      : 'Never synced'}
                  </span>
                  <span className="flex items-center gap-1">
                    <Calendar className="h-3 w-3" />
                    {myIntegration.lastCalendarSyncAt
                      ? `Synced ${new Date(myIntegration.lastCalendarSyncAt).toLocaleDateString()}`
                      : 'Never synced'}
                  </span>
                </div>
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Badge variant={myIntegration.isActive ? 'default' : 'secondary'}>
                {myIntegration.isActive ? 'Active' : 'Inactive'}
              </Badge>
              <Button
                variant="ghost"
                size="sm"
                onClick={handleDisconnect}
                disabled={disconnectMutation.isPending}
              >
                Disconnect
              </Button>
            </div>
          </div>
        )}

        {/* Connect button - only show if not connected */}
        {!myIntegration && !isLoading && (
          <div>
            <Button
              onClick={handleConnect}
              disabled={connectMutation.isPending}
              className="w-full sm:w-auto"
            >
              <GoogleLogo className="h-4 w-4 mr-2" />
              Connect Google Account
            </Button>
          </div>
        )}

        {/* Permissions info */}
        <div className="pt-4 border-t">
          <p className="text-xs text-muted-foreground">
            This will grant Customer360 access to:
          </p>
          <ul className="mt-2 text-xs text-muted-foreground space-y-1">
            <li className="flex items-center gap-2">
              <Mail className="h-3 w-3" />
              Read your Gmail messages (read-only)
            </li>
            <li className="flex items-center gap-2">
              <Calendar className="h-3 w-3" />
              Read your Google Calendar events (read-only)
            </li>
          </ul>
          <a
            href="https://myaccount.google.com/permissions"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 mt-3 text-xs text-primary hover:underline"
          >
            Manage Google permissions
            <ExternalLink className="h-3 w-3" />
          </a>
        </div>
      </CardContent>
    </Card>
  )
}
