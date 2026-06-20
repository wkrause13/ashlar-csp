import { Badge } from '@/components/ui/badge'
import { ArrowRight, ArrowLeft, ArrowLeftRight, XCircle } from 'lucide-react'
import type { SyncDirection } from '@/api/types'

interface DirectionBadgeProps {
  direction: SyncDirection
}

export function DirectionBadge({ direction }: DirectionBadgeProps) {
  switch (direction) {
    case 'receive':
      return (
        <Badge variant="success" className="gap-1">
          <ArrowRight className="h-3 w-3" />
          SF → Local
        </Badge>
      )
    case 'send':
      return (
        <Badge variant="warning" className="gap-1">
          <ArrowLeft className="h-3 w-3" />
          Local → SF
        </Badge>
      )
    case 'bidirectional':
      return (
        <Badge variant="default" className="gap-1">
          <ArrowLeftRight className="h-3 w-3" />
          Both
        </Badge>
      )
    case 'none':
      return (
        <Badge variant="secondary" className="gap-1">
          <XCircle className="h-3 w-3" />
          Not Syncing
        </Badge>
      )
    default:
      return <Badge variant="outline">{direction}</Badge>
  }
}
