import { createContext, useContext, useEffect, useState, useRef, useCallback, type ReactNode } from 'react'

interface User {
  email: string
  name: string
  picture: string
  role: 'admin' | 'user' | 'pending'
}

interface AuthContextType {
  user: User | null
  isAuthenticated: boolean
  isAdmin: boolean
  isPending: boolean
  isLoading: boolean
  isServerDown: boolean
  login: () => Promise<void>
  logout: () => Promise<void>
  handleAuthCallback: (code: string) => Promise<void>
}

const AuthContext = createContext<AuthContextType | undefined>(undefined)

const API_BASE = '/api'

// Server-down detection - require multiple consecutive failures
const SERVER_DOWN_THRESHOLD = 3

// Token refresh configuration
// Access token is 1 hour, so refresh 5 minutes before expiry
const TOKEN_REFRESH_INTERVAL = 55 * 60 * 1000 // 55 minutes in ms

// Helper to check if an error is a network/connection error
function isNetworkError(error: unknown): boolean {
  if (error instanceof TypeError && error.message.includes('fetch')) {
    return true
  }
  if (error instanceof Error && (
    error.message.includes('NetworkError') ||
    error.message.includes('Failed to fetch') ||
    error.message.includes('Network request failed') ||
    error.message.includes('net::ERR_')
  )) {
    return true
  }
  return false
}

// Verify server is actually down by checking health endpoint multiple times
async function verifyServerDown(): Promise<boolean> {
  let failures = 0
  
  for (let i = 0; i < SERVER_DOWN_THRESHOLD; i++) {
    try {
      const response = await fetch(`${API_BASE}/health`, {
        method: 'GET',
        credentials: 'include',
      })
      if (response.ok || response.status < 500) {
        // Server responded successfully
        return false
      }
      failures++
    } catch {
      failures++
    }
    
    // Small delay between retries
    if (i < SERVER_DOWN_THRESHOLD - 1) {
      await new Promise(resolve => setTimeout(resolve, 500))
    }
  }
  
  return failures >= SERVER_DOWN_THRESHOLD
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [isLoading, setIsLoading] = useState(true)
  const [isServerDown, setIsServerDown] = useState(false)
  const refreshTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const refreshPromiseRef = useRef<Promise<boolean> | null>(null)

  // Refresh tokens using the refresh endpoint
  // Uses promise-based locking to handle concurrent refresh attempts
  const refreshTokens = useCallback(async (): Promise<boolean> => {
    // If already refreshing, wait for that promise instead of starting a new one
    if (refreshPromiseRef.current) {
      return refreshPromiseRef.current
    }

    const refreshPromise = (async () => {
      try {
        const response = await fetch(`${API_BASE}/auth/refresh`, {
          method: 'POST',
          credentials: 'include',
        })

        if (response.ok) {
          const userData = await response.json()
          setUser(userData)
          return true
        } else {
          // Refresh failed - user needs to re-login
          console.debug('Token refresh failed, user needs to re-login')
          setUser(null)
          return false
        }
      } catch (error) {
        console.error('Token refresh error:', error)
        return false
      } finally {
        refreshPromiseRef.current = null
      }
    })()

    refreshPromiseRef.current = refreshPromise
    return refreshPromise
  }, [])

  // Schedule the next token refresh
  const scheduleTokenRefresh = useCallback(() => {
    // Clear any existing timer
    if (refreshTimerRef.current) {
      clearTimeout(refreshTimerRef.current)
    }

    // Schedule refresh before token expires
    refreshTimerRef.current = setTimeout(async () => {
      const success = await refreshTokens()
      if (success) {
        // Schedule next refresh
        scheduleTokenRefresh()
      }
    }, TOKEN_REFRESH_INTERVAL)
  }, [refreshTokens])

  // Cleanup timer on unmount
  useEffect(() => {
    return () => {
      if (refreshTimerRef.current) {
        clearTimeout(refreshTimerRef.current)
      }
    }
  }, [])

  // Check auth status on mount
  useEffect(() => {
    checkAuth()
  }, [])

  const checkAuth = async () => {
    try {
      const response = await fetch(`${API_BASE}/auth/me`, {
        credentials: 'include',
      })

      // Check for server error responses (5xx)
      if (response.status >= 500) {
        // Verify server is actually down before setting state
        const isDown = await verifyServerDown()
        if (isDown) {
          setIsServerDown(true)
          setUser(null)
          return
        }
        // Server recovered during verification, retry auth check
        return checkAuth()
      }

      // Server responded with non-5xx - it's up
      setIsServerDown(false)

      if (response.ok) {
        const userData = await response.json()
        setUser(userData)
        // Start the refresh timer when authenticated
        scheduleTokenRefresh()
      } else if (response.status === 401) {
        // Access token expired - try to refresh
        const refreshSuccess = await refreshTokens()
        if (refreshSuccess) {
          // Refresh worked, schedule next refresh
          scheduleTokenRefresh()
        } else {
          setUser(null)
        }
      } else {
        setUser(null)
      }
    } catch (error) {
      // Check if this is a network/connection error (server down)
      if (isNetworkError(error)) {
        // Verify server is actually down before setting state
        const isDown = await verifyServerDown()
        if (isDown) {
          setIsServerDown(true)
        }
      }
      setUser(null)
    } finally {
      setIsLoading(false)
    }
  }

  const login = async () => {
    try {
      const response = await fetch(`${API_BASE}/auth/login`, {
        credentials: 'include',
      })

      if (!response.ok) {
        throw new Error('Failed to get login URL')
      }

      const { auth_url } = await response.json()
      window.location.href = auth_url
    } catch (error) {
      if (isNetworkError(error)) {
        const isDown = await verifyServerDown()
        if (isDown) {
          setIsServerDown(true)
        }
      }
      console.error('Login error:', error)
      throw error
    }
  }

  const handleAuthCallback = async (code: string) => {
    try {
      const response = await fetch(`${API_BASE}/auth/callback`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        credentials: 'include',
        body: JSON.stringify({ code }),
      })

      if (!response.ok) {
        const errorData = await response.json()
        throw new Error(errorData.error || 'Authentication failed')
      }

      const userData = await response.json()
      setUser(userData)
      // Start the refresh timer after successful login
      scheduleTokenRefresh()
    } catch (error) {
      if (isNetworkError(error)) {
        const isDown = await verifyServerDown()
        if (isDown) {
          setIsServerDown(true)
        }
      }
      console.error('Auth callback error:', error)
      throw error
    }
  }

  const logout = async () => {
    // Clear the refresh timer
    if (refreshTimerRef.current) {
      clearTimeout(refreshTimerRef.current)
      refreshTimerRef.current = null
    }

    try {
      await fetch(`${API_BASE}/auth/logout`, {
        method: 'POST',
        credentials: 'include',
      })
    } catch (error) {
      console.error('Logout error:', error)
    } finally {
      setUser(null)
    }
  }

  return (
    <AuthContext.Provider
      value={{
        user,
        isAuthenticated: !!user,
        isAdmin: user?.role === 'admin',
        isPending: user?.role === 'pending',
        isLoading,
        isServerDown,
        login,
        logout,
        handleAuthCallback,
      }}
    >
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const context = useContext(AuthContext)
  if (context === undefined) {
    throw new Error('useAuth must be used within an AuthProvider')
  }
  return context
}
