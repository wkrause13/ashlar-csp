import { Sparkles } from 'lucide-react'
import type { InsightsSuggestion } from '@/api/types'

interface InsightsSuggestionsProps {
  onSelect: (query: string) => void
}

const defaultSuggestions: InsightsSuggestion[] = [
  { id: 'at-risk', label: 'At-risk accounts', query: 'Show me accounts that are at risk' },
  { id: 'renewing', label: 'Accounts renewing this month', query: 'Which accounts are renewing this month?' },
  { id: 'silent', label: 'Accounts silent 2+ weeks', query: 'Find accounts with no activity in the past 2 weeks' },
  { id: 'high-arr', label: 'High ARR accounts', query: 'Show me high ARR accounts' },
]

export function InsightsSuggestions({ onSelect }: InsightsSuggestionsProps) {
  return (
    <div className="grid gap-2">
      {defaultSuggestions.map((suggestion) => (
        <button
          key={suggestion.id}
          onClick={() => onSelect(suggestion.query)}
          className="ai-suggestion-card group flex items-center gap-3 p-3 rounded-xl text-left transition-all duration-200 bg-muted/50 hover:bg-muted border border-transparent hover:border-violet-500/30"
        >
          <div className="h-8 w-8 rounded-lg bg-violet-500/10 flex items-center justify-center shrink-0 group-hover:bg-violet-500/20 transition-colors">
            <Sparkles className="h-4 w-4 text-violet-500" />
          </div>
          <span className="text-sm">{suggestion.label}</span>
        </button>
      ))}
    </div>
  )
}
