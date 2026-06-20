import { useState, useEffect } from 'react'
import { useTheme } from '@/context/ThemeContext'
import { Sun, Moon, Monitor } from 'lucide-react'
import { cn } from '@/lib/utils'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

interface ThemeToggleProps {
  collapsed?: boolean
}

export function ThemeToggle({ collapsed = false }: ThemeToggleProps) {
  const { theme, resolvedTheme, setTheme } = useTheme()
  const [isAnimating, setIsAnimating] = useState(false)

  const handleThemeChange = (newTheme: 'light' | 'dark' | 'system') => {
    setIsAnimating(true)
    setTheme(newTheme)
  }

  useEffect(() => {
    if (isAnimating) {
      const timer = setTimeout(() => setIsAnimating(false), 500)
      return () => clearTimeout(timer)
    }
  }, [isAnimating])

  const getIcon = () => {
    if (theme === 'system') {
      return <Monitor className={cn('h-4 w-4', isAnimating && 'theme-icon-animate')} />
    }
    if (resolvedTheme === 'dark') {
      return <Moon className={cn('h-4 w-4', isAnimating && 'theme-icon-animate')} />
    }
    return <Sun className={cn('h-4 w-4', isAnimating && 'theme-icon-animate')} />
  }

  const getLabel = () => {
    if (theme === 'system') return 'System'
    if (theme === 'dark') return 'Dark'
    return 'Light'
  }

  if (collapsed) {
    return (
      <DropdownMenu>
        <Tooltip>
          <TooltipTrigger asChild>
            <DropdownMenuTrigger asChild>
              <button
                className={cn(
                  'flex items-center justify-center p-2 rounded-lg w-full transition-all duration-200',
                  'text-muted-foreground hover:bg-secondary hover:text-foreground',
                  'focus:outline-none focus-visible:ring-2 focus-visible:ring-ring'
                )}
              >
                {getIcon()}
              </button>
            </DropdownMenuTrigger>
          </TooltipTrigger>
          <TooltipContent side="right" className="glass-card border-border/50">
            <p>Theme: {getLabel()}</p>
          </TooltipContent>
        </Tooltip>
        <DropdownMenuContent
          side="right"
          align="end"
          sideOffset={8}
          className="glass-card border-border/50 min-w-[140px]"
        >
          <DropdownMenuItem
            onClick={() => handleThemeChange('light')}
            className={cn(
              'cursor-pointer gap-2',
              theme === 'light' && 'bg-secondary'
            )}
          >
            <Sun className="h-4 w-4" />
            <span>Light</span>
          </DropdownMenuItem>
          <DropdownMenuItem
            onClick={() => handleThemeChange('dark')}
            className={cn(
              'cursor-pointer gap-2',
              theme === 'dark' && 'bg-secondary'
            )}
          >
            <Moon className="h-4 w-4" />
            <span>Dark</span>
          </DropdownMenuItem>
          <DropdownMenuItem
            onClick={() => handleThemeChange('system')}
            className={cn(
              'cursor-pointer gap-2',
              theme === 'system' && 'bg-secondary'
            )}
          >
            <Monitor className="h-4 w-4" />
            <span>System</span>
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    )
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          className={cn(
            'w-full flex items-center gap-3 px-3 py-2.5 rounded-lg transition-all duration-200',
            'text-muted-foreground hover:bg-secondary hover:text-foreground',
            'focus:outline-none focus-visible:ring-2 focus-visible:ring-ring'
          )}
        >
          {getIcon()}
          <span className="text-sm font-medium flex-1 text-left">Theme</span>
          <span className="text-xs text-muted-foreground">{getLabel()}</span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        side="right"
        align="end"
        sideOffset={8}
        className="glass-card border-border/50 min-w-[140px]"
      >
        <DropdownMenuItem
          onClick={() => handleThemeChange('light')}
          className={cn(
            'cursor-pointer gap-2',
            theme === 'light' && 'bg-secondary'
          )}
        >
          <Sun className="h-4 w-4" />
          <span>Light</span>
        </DropdownMenuItem>
        <DropdownMenuItem
          onClick={() => handleThemeChange('dark')}
          className={cn(
            'cursor-pointer gap-2',
            theme === 'dark' && 'bg-secondary'
          )}
        >
          <Moon className="h-4 w-4" />
          <span>Dark</span>
        </DropdownMenuItem>
        <DropdownMenuItem
          onClick={() => handleThemeChange('system')}
          className={cn(
            'cursor-pointer gap-2',
            theme === 'system' && 'bg-secondary'
          )}
        >
          <Monitor className="h-4 w-4" />
          <span>System</span>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
