/**
 * AI Chat Service
 * ===============
 *
 * This file provides the chat service that connects to the AI backend.
 * Uses the /api/ai/chat endpoint for RAG-based responses with company context.
 */

import { api } from '@/api/client';
import type { AIChatCompanyContext, InvestigationStatus, InvestigationConclusion, InvestigationLog, SurfaceContext } from '@/api/types';

// ============================================
// TYPES
// ============================================

export interface ChatSource {
  companyId: string;
  companyName: string;
  sourceType: string;
  sourceRecordId: string;
  occurredAt: string;
  title?: string;
  content: string;
}

export interface ChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  timestamp: Date;
  isLoading?: boolean;
  sources?: ChatSource[];
}

export interface ChatContext {
  accountId: string;
  accountName: string;
  currentPage: string; // e.g., 'overview', 'contacts', 'support'
  companyContext?: AIChatCompanyContext;
}

export interface SuggestedPrompt {
  id: string;
  text: string;
  icon?: string;
}

// ============================================
// SSE STREAMING TYPES
// ============================================

// SSE Event types from backend
export interface SSEStatusEvent {
  type: 'status';
  status: 'thinking' | 'calling_tool' | 'tool_complete';
  tool?: string;
  summary?: string;
}

export interface SSEResponseEvent {
  type: 'response';
  content: string;
}

export interface SSESourcesEvent {
  type: 'sources';
  content: string; // JSON-encoded ChatSource[]
}

export interface SSEErrorEvent {
  type: 'error';
  content: string;
}

export interface SSESessionEvent {
  type: 'session';
  context_id: string;
}

export interface CompletedStep {
  step: number;
  command: string;
  status: 'success' | 'error';
}

export interface SSEInvestigationStatusEvent {
  type: 'investigation_status';
  status: InvestigationStatus;
  currentStep?: string;
  elapsedSeconds?: number;
  stepsCompleted?: number;
  totalSteps?: number;
  completedSteps?: CompletedStep[];
}

export interface SSEInvestigationResultEvent {
  type: 'investigation_result';
  conclusion: InvestigationConclusion;
  summary?: string;
  logs?: InvestigationLog[];
  bundleUrl?: string;
  environmentExpiresAt?: string;
}

export type SSEEvent =
  | SSEStatusEvent
  | SSEResponseEvent
  | SSESourcesEvent
  | SSEErrorEvent
  | SSESessionEvent
  | SSEInvestigationStatusEvent
  | SSEInvestigationResultEvent;

export interface StreamCallbacks {
  onStatus?: (status: string, tool?: string, summary?: string) => void;
  onResponse?: (content: string) => void;
  onSources?: (sources: ChatSource[]) => void;
  onError?: (error: string) => void;
  onSession?: (contextId: string) => void;
  onInvestigationStatus?: (event: SSEInvestigationStatusEvent) => void;
  onInvestigationResult?: (event: SSEInvestigationResultEvent) => void;
}

// ============================================
// SUGGESTED PROMPTS
// ============================================

/** Context-aware suggested prompts by page */
const SUGGESTED_PROMPTS: Record<string, SuggestedPrompt[]> = {
  overview: [
    { id: '1', text: 'Summarize this account\'s health', icon: 'heart-pulse' },
    { id: '2', text: 'What are the key risks?', icon: 'alert-triangle' },
    { id: '3', text: 'Draft an executive summary', icon: 'file-text' },
    { id: '4', text: 'Suggest next actions', icon: 'lightbulb' },
  ],
  contacts: [
    { id: '1', text: 'Who are the key stakeholders?', icon: 'users' },
    { id: '2', text: 'Identify champions and detractors', icon: 'user-check' },
    { id: '3', text: 'Map the decision-making process', icon: 'git-branch' },
    { id: '4', text: 'Draft outreach strategy', icon: 'mail' },
  ],
  support: [
    { id: '1', text: 'Summarize open tickets', icon: 'ticket' },
    { id: '2', text: 'Identify recurring issues', icon: 'repeat' },
    { id: '3', text: 'Investigate the most critical open ticket', icon: 'search' },
    { id: '4', text: 'Can any open issues be reproduced?', icon: 'test-tube' },
  ],
  opportunities: [
    { id: '1', text: 'Analyze expansion potential', icon: 'trending-up' },
    { id: '2', text: 'Identify upsell opportunities', icon: 'dollar-sign' },
    { id: '3', text: 'Compare to similar accounts', icon: 'bar-chart' },
    { id: '4', text: 'Draft proposal outline', icon: 'file-plus' },
  ],
  assets: [
    { id: '1', text: 'Review product adoption', icon: 'package' },
    { id: '2', text: 'Identify unused features', icon: 'eye-off' },
    { id: '3', text: 'Suggest training opportunities', icon: 'graduation-cap' },
    { id: '4', text: 'Predict renewal likelihood', icon: 'target' },
  ],
  details: [
    { id: '1', text: 'Audit data completeness', icon: 'clipboard-check' },
    { id: '2', text: 'Suggest fields to update', icon: 'edit' },
    { id: '3', text: 'Compare to best practices', icon: 'award' },
    { id: '4', text: 'Generate account brief', icon: 'file-text' },
  ],
  github_issues: [
    { id: '1', text: 'Prioritize open issues', icon: 'list-ordered' },
    { id: '2', text: 'Identify blockers', icon: 'octagon' },
    { id: '3', text: 'Summarize technical debt', icon: 'code' },
    { id: '4', text: 'Draft status update', icon: 'message-square' },
  ],
};

// ============================================
// SERVICE FUNCTIONS
// ============================================

/**
 * Get suggested prompts based on current page context
 */
export function getSuggestedPrompts(currentPage: string): SuggestedPrompt[] {
  return SUGGESTED_PROMPTS[currentPage] || SUGGESTED_PROMPTS.overview;
}

/**
 * Response from the AI chat
 */
export interface ChatResponse {
  message: string;
  sources: ChatSource[];
}

/**
 * Send a message to the AI and get a response
 * Uses the real AI backend with RAG-based context retrieval
 */
export async function sendMessage(
  message: string,
  context: ChatContext,
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  _conversationHistory: ChatMessage[] // Future: could send for multi-turn context
): Promise<ChatResponse> {
  const response = await api.sendAIChatMessage({
    message,
    companyId: context.accountId,
    companyContext: context.companyContext,
  });

  return {
    message: response.message,
    sources: response.sources || [],
  };
}

/**
 * Send a message to the AI with streaming progress updates
 * Uses SSE for real-time status feedback
 */
export async function sendMessageStream(
  message: string,
  context: ChatContext,
  conversationHistory: ChatMessage[],
  callbacks: StreamCallbacks,
  signal?: AbortSignal,
  contextId?: string,
  surfaceContext?: SurfaceContext | null
): Promise<void> {
  // Convert conversation history to the format the backend expects
  // Only include completed messages (not loading ones), exclude the current message
  const history = conversationHistory
    .filter(msg => !msg.isLoading && msg.content)
    .map(msg => ({
      role: msg.role,
      content: msg.content,
    }));

  const response = await fetch('/api/ai/chat/stream', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
    },
    credentials: 'include', // Include cookies for authentication
    body: JSON.stringify({
      message,
      history,
      companyId: context.accountId,
      companyContext: context.companyContext,
      context_id: contextId,
      ...(surfaceContext ? { surfaceContext } : {}),
    }),
    signal, // Pass through for cancellation
  });

  if (!response.ok) {
    const error = await response.text();
    callbacks.onError?.(error || 'Failed to send message');
    return;
  }

  const reader = response.body?.getReader();
  if (!reader) {
    callbacks.onError?.('Streaming not supported');
    return;
  }

  const decoder = new TextDecoder();
  let buffer = '';

  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;

      buffer += decoder.decode(value, { stream: true });

      // Process complete SSE messages
      const lines = buffer.split('\n');
      buffer = lines.pop() || ''; // Keep incomplete line in buffer

      for (const line of lines) {
        if (line.startsWith('data: ')) {
          const jsonStr = line.slice(6);
          if (jsonStr.trim()) {
            try {
              const event = JSON.parse(jsonStr) as SSEEvent;
              handleSSEEvent(event, callbacks);
            } catch (e) {
              console.error('Failed to parse SSE event:', e, jsonStr);
            }
          }
        }
      }
    }
  } finally {
    reader.releaseLock();
  }
}

function handleSSEEvent(event: SSEEvent, callbacks: StreamCallbacks) {
  switch (event.type) {
    case 'status':
      callbacks.onStatus?.(event.status, event.tool, event.summary);
      break;
    case 'response':
      callbacks.onResponse?.(event.content);
      break;
    case 'sources':
      try {
        const sources = JSON.parse(event.content) as ChatSource[];
        callbacks.onSources?.(sources);
      } catch (e) {
        console.error('Failed to parse sources:', e);
      }
      break;
    case 'session':
      callbacks.onSession?.(event.context_id);
      break;
    case 'error':
      callbacks.onError?.(event.content);
      break;
    case 'investigation_status':
      callbacks.onInvestigationStatus?.(event);
      break;
    case 'investigation_result':
      callbacks.onInvestigationResult?.(event);
      break;
  }
}

// Re-export from shared utility for backwards compatibility
export { generateMessageId } from '@/utils/chat';
