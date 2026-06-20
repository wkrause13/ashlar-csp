import { useEffect } from 'react'
import { useSearchParams, useNavigate } from 'react-router-dom'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { LogOut } from 'lucide-react'
import { PersonalGoogleWidget } from '@/components/settings/PersonalGoogleWidget'
import { APIKeysWidget } from '@/components/settings/APIKeysWidget'
import { useAuth } from '@/context/AuthContext'
import { useQueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'

export function SettingsPage() {
  const { user, isAdmin, logout } = useAuth()
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const navigate = useNavigate()

  // Handle service account OAuth callback
  useEffect(() => {
    const code = searchParams.get('code')
    const state = searchParams.get('state')

    if (code && state === 'customer360-service-account') {
      // Clear params immediately
      setSearchParams({}, { replace: true })
      // Connect the service account and redirect to admin email page
      api.connectServiceAccount(code)
        .then(() => {
          queryClient.invalidateQueries({ queryKey: ['service-accounts'] })
          navigate('/admin/email')
        })
        .catch((err) => {
          console.error('Failed to connect service account:', err)
          navigate('/admin/email')
        })
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-3xl font-bold tracking-tight">Settings</h2>
        <p className="text-muted-foreground">
          Manage your account and integrations
        </p>
      </div>

      {/* Account */}
      <Card>
        <CardHeader>
          <CardTitle>Account</CardTitle>
          <CardDescription>Your account information</CardDescription>
        </CardHeader>
        <CardContent>
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-4">
              {user?.picture && (
                <img
                  src={user.picture}
                  alt={user.name}
                  className="h-12 w-12 rounded-full"
                  referrerPolicy="no-referrer"
                />
              )}
              <div>
                <p className="font-medium">{user?.name}</p>
                <p className="text-sm text-muted-foreground">{user?.email}</p>
                {isAdmin && (
                  <Badge variant="default" className="mt-1">Admin</Badge>
                )}
              </div>
            </div>
            <Button variant="outline" onClick={logout}>
              <LogOut className="h-4 w-4 mr-2" />
              Sign Out
            </Button>
          </div>
        </CardContent>
      </Card>

      {/* Personal Google Account Connection */}
      <PersonalGoogleWidget />

      {/* API Keys */}
      <APIKeysWidget />
    </div>
  )
}
