import { SearchX } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { InsightsSuggestions } from './InsightsSuggestions'

interface InsightsEmptyResultProps {
  explanation?: string
  onTryDifferent?: () => void
  onSuggestionSelect?: (query: string) => void
}

export function InsightsEmptyResult({
  explanation,
  onTryDifferent,
  onSuggestionSelect,
}: InsightsEmptyResultProps) {
  return (
    <div
      role="status"
      aria-live="polite"
      className="flex flex-col items-center text-center py-8 px-4"
    >
      {/* Empty state icon */}
      <div
        data-testid="empty-state-icon"
        className="inline-flex items-center justify-center h-14 w-14 rounded-2xl bg-gradient-to-br from-violet-500/20 to-violet-600/10 mb-4"
      >
        <SearchX className="h-7 w-7 text-violet-500" aria-hidden="true" />
      </div>

      {/* Main empty state message */}
      <h4 className="font-display font-semibold text-base mb-2 text-foreground">
        No accounts found matching your criteria
      </h4>

      {/* AI explanation text */}
      {explanation && (
        <p className="text-sm text-muted-foreground max-w-md mb-4 whitespace-pre-wrap">
          {explanation}
        </p>
      )}

      {/* Try different query button - only show when callback provided */}
      {onTryDifferent && (
        <Button
          variant="outline"
          onClick={onTryDifferent}
          className="mb-6"
        >
          Try a different query
        </Button>
      )}

      {/* Suggestion chips - only show when callback provided */}
      {onSuggestionSelect && (
        <div className="w-full max-w-2xl">
          <p className="text-xs text-muted-foreground mb-3">
            Or try one of these suggestions:
          </p>
          <InsightsSuggestions onSelect={onSuggestionSelect} />
        </div>
      )}
    </div>
  )
}
