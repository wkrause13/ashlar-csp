import { Sparkles } from 'lucide-react'
import { InsightsSuggestions } from './InsightsSuggestions'

interface InsightsWelcomeProps {
  portfolioCount: number
  onSuggestionSelect: (query: string) => void
}

export function InsightsWelcome({
  portfolioCount,
  onSuggestionSelect,
}: InsightsWelcomeProps) {
  return (
    <div className="h-full flex flex-col">
      {/* Welcome State - styled to match account AI Chat */}
      <div className="text-center py-6">
        <div className="inline-flex items-center justify-center h-16 w-16 rounded-2xl bg-gradient-to-br from-violet-500/20 to-violet-600/10 mb-4">
          <Sparkles className="h-8 w-8 text-violet-500" aria-hidden="true" />
        </div>
        <h4 className="font-display font-semibold text-lg mb-2">
          How can I help with your portfolio?
        </h4>
        <p className="text-sm text-muted-foreground max-w-xs mx-auto">
          I can analyze your {portfolioCount.toLocaleString()} accounts, surface insights, and help you take action.
        </p>
      </div>

      {/* Suggested Prompts */}
      <div className="mt-auto">
        <p className="text-xs font-medium text-muted-foreground mb-3 uppercase tracking-wider">
          Suggested
        </p>
        <InsightsSuggestions onSelect={onSuggestionSelect} />
      </div>
    </div>
  )
}
