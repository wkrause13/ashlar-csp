import { useState, useRef, useEffect, useCallback } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { MarkdownRenderer } from '@/components/ui/markdown-renderer';
import { Button } from '@/components/ui/button';
import {
  Sparkles,
  X,
  ChevronDown,
  ChevronRight,
  Loader2,
  Maximize2,
  Minimize2,
  FileText,
  Phone,
  Mail,
  Calendar,
  Ticket,
  BookmarkPlus,
  Copy,
  Check,
} from 'lucide-react';
import { LogActivityModal } from '@/components/account/LogActivityModal';
import type { Company, InvestigationStatus as InvestigationStatusType, InvestigationConclusion, InvestigationLog, SurfaceContext } from '@/api/types';
import type { InvestigateTicketParams } from '@/components/account/AccountLayout';
import { InvestigationStatusCard } from './InvestigationStatus';
import { InvestigationResults } from './InvestigationResults';
import {
  sendMessageStream,
  getSuggestedPrompts,
  generateMessageId,
  type ChatMessage,
  type ChatContext,
  type SuggestedPrompt,
  type ChatSource,
  type CompletedStep,
} from '@/services/aiChatService';
import { cn } from '@/lib/utils';
import { ChatInput, type ChatInputHandle } from '@/components/chat/ChatInput';

interface AIChatProps {
  company: Company;
  pendingInvestigation?: InvestigateTicketParams | null;
  pendingSurface?: SurfaceContext | null;
  onInvestigationConsumed?: () => void;
  onSurfaceConsumed?: () => void;
}

// Map source types to modal types and icons
const sourceTypeConfig: Record<string, { modalType: string; icon: React.ElementType; label: string }> = {
  gong_call: { modalType: 'call', icon: Phone, label: 'Call' },
  gmail_email: { modalType: 'email', icon: Mail, label: 'Email' },
  calendar_event: { modalType: 'meeting', icon: Calendar, label: 'Meeting' },
  zendesk_comment: { modalType: 'ticket', icon: Ticket, label: 'Ticket' },
  activity_log: { modalType: 'logged', icon: FileText, label: 'Activity' },
};

export function AIChat({ company, pendingInvestigation, pendingSurface, onInvestigationConsumed, onSurfaceConsumed }: AIChatProps) {
  const location = useLocation();
  const navigate = useNavigate();
  const [isOpen, setIsOpen] = useState(false);
  const [isExpanded, setIsExpanded] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [inputValue, setInputValue] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  // Status queue system: queue incoming statuses and display each for minimum time
  const [statusQueue, setStatusQueue] = useState<Array<{
    status: string;
    tool?: string;
    summary?: string;
  }>>([]);
  const [displayedStatus, setDisplayedStatus] = useState<{
    status: string;
    tool?: string;
    summary?: string;
  } | null>(null);
  const statusTimeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const isProcessingQueueRef = useRef(false);
  const [chatContextId, setChatContextId] = useState<string | undefined>(undefined);
  const [showSuggestions, setShowSuggestions] = useState(true);
  const [expandedSources, setExpandedSources] = useState<Set<string>>(new Set());
  const [activityModalOpen, setActivityModalOpen] = useState(false);
  const [activityContent, setActivityContent] = useState('');
  const [copiedMessageId, setCopiedMessageId] = useState<string | null>(null);
  const [activeSurface, setActiveSurface] = useState<SurfaceContext | null>(null);
  const [activeInvestigation, setActiveInvestigation] = useState<{
    status: InvestigationStatusType;
    currentStep?: string;
    elapsedSeconds?: number;
    stepsCompleted?: number;
    totalSteps?: number;
    completedSteps?: CompletedStep[];
  } | null>(null);
  const [investigationResult, setInvestigationResult] = useState<{
    conclusion: InvestigationConclusion;
    summary: string;
    resolution?: string;
    logs: InvestigationLog[];
    bundleUrl?: string;
    environmentExpiresAt?: string;
  } | null>(null);
  const messagesEndRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<ChatInputHandle>(null);
  const abortControllerRef = useRef<AbortController | null>(null);

  // Determine current page from URL
  const getCurrentPage = useCallback((): string => {
    const pathParts = location.pathname.split('/');
    const lastPart = pathParts[pathParts.length - 1];
    // Map URL segments to page names
    const pageMap: Record<string, string> = {
      overview: 'overview',
      contacts: 'contacts',
      assets: 'assets',
      support: 'support',
      opportunities: 'opportunities',
      github_issues: 'github_issues',
      details: 'details',
    };
    return pageMap[lastPart] || 'overview';
  }, [location.pathname]);

  const currentPage = getCurrentPage();
  const suggestedPrompts = getSuggestedPrompts(currentPage);

  // Build chat context with full company data
  const getChatContext = useCallback((): ChatContext => {
    return {
      accountId: company.id,
      accountName: company.name || 'Unknown Account',
      currentPage,
      companyContext: {
        id: company.id,
        name: company.name,
        closedWonArr: company.closedWonArr,
        productionStatus: company.productionStatus,
        lifecyclePhase: company.lifecyclePhase,
        csmOwner: company.csmOwner,
        ownerName: company.ownerName,
        ownerEmail: company.ownerEmail,
        cseOwner: company.cseOwner,
        csaOwner: company.csaOwner,
        region: company.region,
        territoryRegion: company.territoryRegion,
        productsInProduction: company.productsInProduction,
        featuresUtilized: company.featuresUtilized,
        cloudProviders: company.cloudProviders,
        businessUseCases: company.businessUseCases,
        syncCadence: company.syncCadence,
        csTop30: company.csTop30,
        accountRating: company.accountRating,
        icpFireLabel: company.icpFireLabel,
        propensityType: company.propensityType,
        churn: company.churn,
      },
    };
  }, [company, currentPage]);

  // Scroll to bottom when messages change
  useEffect(() => {
    if (messagesEndRef.current) {
      messagesEndRef.current.scrollIntoView({ behavior: 'smooth' });
    }
  }, [messages]);

  // Focus input when chat opens
  useEffect(() => {
    if (isOpen && inputRef.current) {
      setTimeout(() => inputRef.current?.focus(), 100);
    }
  }, [isOpen]);

  // Cleanup: cancel any in-flight requests on unmount
  useEffect(() => {
    return () => {
      abortControllerRef.current?.abort();
      if (statusTimeoutRef.current) {
        clearTimeout(statusTimeoutRef.current);
      }
    };
  }, []);

  // Process status queue with minimum 1-second display time per status
  useEffect(() => {
    // If already processing or queue is empty, nothing to do
    if (isProcessingQueueRef.current || statusQueue.length === 0) {
      return;
    }

    // Start processing the next status in queue
    isProcessingQueueRef.current = true;
    const nextStatus = statusQueue[0];
    setDisplayedStatus(nextStatus);

    // After 1 second, remove this status and allow next one to process
    // Don't use cleanup here - we want the timeout to complete even if queue changes
    // Cleanup is handled on unmount (separate effect) or explicit reset (handleSend)
    statusTimeoutRef.current = setTimeout(() => {
      statusTimeoutRef.current = null;
      setStatusQueue((prev) => prev.slice(1));
      isProcessingQueueRef.current = false;
    }, 1000);
  }, [statusQueue]);

  // Clear displayed status when queue is empty and not loading
  useEffect(() => {
    if (statusQueue.length === 0 && !isProcessingQueueRef.current && !isLoading) {
      setDisplayedStatus(null);
    }
  }, [statusQueue, isLoading]);

  // Handle investigation trigger from SupportTab
  useEffect(() => {
    if (!pendingInvestigation) return;

    // Build investigation prompt from ticket metadata
    const parts = [`Investigate this issue: ${pendingInvestigation.subject}`];
    if (pendingInvestigation.description) {
      parts.push(`\nDetails: ${pendingInvestigation.description}`);
    }
    if (pendingInvestigation.product) {
      parts.push(`Product: ${pendingInvestigation.product}`);
    }

    const prompt = parts.join('\n');

    // Open chat and send the investigation prompt
    setIsOpen(true);
    // Use setTimeout to ensure the chat is open before sending
    setTimeout(() => {
      handleSend(prompt);
    }, 150);

    onInvestigationConsumed?.();
  }, [pendingInvestigation]); // eslint-disable-line react-hooks/exhaustive-deps


  // Handle surface context trigger from account modals (Ask AI button)
  useEffect(() => {
    if (!pendingSurface) return;

    setActiveSurface(pendingSurface);
    setIsOpen(true);
    setTimeout(() => inputRef.current?.focus(), 150);

    onSurfaceConsumed?.();
  }, [pendingSurface]); // eslint-disable-line react-hooks/exhaustive-deps

  // Handle sending a message
  const handleSend = async (messageText?: string) => {
    const text = messageText || inputValue.trim();
    if (!text || isLoading) return;

    // Capture and clear active surface before sending
    const surfaceForRequest = activeSurface;
    setActiveSurface(null);

    // Cancel any existing request and create a new abort controller
    abortControllerRef.current?.abort();
    abortControllerRef.current = new AbortController();

    // Add user message
    const userMessage: ChatMessage = {
      id: generateMessageId(),
      role: 'user',
      content: text,
      timestamp: new Date(),
    };

    setMessages((prev) => [...prev, userMessage]);
    setInputValue('');
    setShowSuggestions(false);
    setIsLoading(true);
    // Clear status queue for new message
    setStatusQueue([]);
    setDisplayedStatus(null);
    isProcessingQueueRef.current = false;
    if (statusTimeoutRef.current) {
      clearTimeout(statusTimeoutRef.current);
      statusTimeoutRef.current = null;
    }

    // Add placeholder for assistant response
    const assistantId = generateMessageId();
    setMessages((prev) => [
      ...prev,
      {
        id: assistantId,
        role: 'assistant',
        content: '',
        timestamp: new Date(),
        isLoading: true,
      },
    ]);

    try {
      await sendMessageStream(text, getChatContext(), messages, {
        onStatus: (status, tool, summary) => {
          // Queue status updates instead of setting directly
          setStatusQueue((prev) => [...prev, { status, tool, summary }]);
        },
        onResponse: (content) => {
          // Response comes through immediately - don't clear status, let queue finish
          setMessages((prev) =>
            prev.map((msg) =>
              msg.id === assistantId
                ? { ...msg, content, isLoading: false }
                : msg
            )
          );
        },
        onSources: (sources) => {
          setMessages((prev) =>
            prev.map((msg) =>
              msg.id === assistantId
                ? { ...msg, sources }
                : msg
            )
          );
        },
        onSession: (newContextId) => {
          setChatContextId(newContextId);
        },
        onError: (error) => {
          console.error('AI Chat error:', error);
          setMessages((prev) =>
            prev.map((msg) =>
              msg.id === assistantId
                ? {
                    ...msg,
                    content: 'Sorry, I encountered an error. Please try again.',
                    isLoading: false,
                  }
                : msg
            )
          );
          // Clear queue on error
          setStatusQueue([]);
        },
        onInvestigationStatus: (event) => {
          setActiveInvestigation({
            status: event.status,
            currentStep: event.currentStep,
            elapsedSeconds: event.elapsedSeconds,
            stepsCompleted: event.stepsCompleted,
            totalSteps: event.totalSteps,
            completedSteps: event.completedSteps,
          });
        },
        onInvestigationResult: (event) => {
          setActiveInvestigation(null);
          setInvestigationResult({
            conclusion: event.conclusion,
            summary: event.summary || '',
            logs: event.logs || [],
            bundleUrl: event.bundleUrl,
            environmentExpiresAt: event.environmentExpiresAt,
          });
        },
      }, abortControllerRef.current.signal, chatContextId, surfaceForRequest);
    } catch (error) {
      console.error('AI Chat error:', error);
      setMessages((prev) =>
        prev.map((msg) =>
          msg.id === assistantId
            ? {
                ...msg,
                content: 'Sorry, I encountered an error. Please try again.',
                isLoading: false,
              }
            : msg
        )
      );
      // Clear queue on error
      setStatusQueue([]);
    } finally {
      setIsLoading(false);
    }
  };

  // Handle suggestion click
  const handleSuggestionClick = (prompt: SuggestedPrompt) => {
    handleSend(prompt.text);
  };

  // Clear chat
  const handleClear = () => {
    setMessages([]);
    setShowSuggestions(true);
    setExpandedSources(new Set());
    setActiveInvestigation(null);
    setInvestigationResult(null);
    setActiveSurface(null);
  };

  // Toggle sources visibility for a message
  const toggleSources = (messageId: string) => {
    setExpandedSources((prev) => {
      const next = new Set(prev);
      if (next.has(messageId)) {
        next.delete(messageId);
      } else {
        next.add(messageId);
      }
      return next;
    });
  };

  // Handle source click - navigate to overview with modal deep link
  const handleSourceClick = (source: ChatSource) => {
    const config = sourceTypeConfig[source.sourceType];
    if (!config) {
      console.warn('Unknown source type:', source.sourceType);
      return;
    }

    // Close the chat panel
    setIsOpen(false);

    // Build the URL with modal params
    const basePath = `/accounts/${source.companyId}/overview`;
    const params = new URLSearchParams();
    params.set('modal', config.modalType);
    params.set('itemId', source.sourceRecordId);

    // Navigate to the overview tab with modal params
    navigate(`${basePath}?${params.toString()}`);
  };

  // Get icon for source type
  const getSourceIcon = (sourceType: string) => {
    const config = sourceTypeConfig[sourceType];
    return config?.icon || FileText;
  };

  // Page label for context indicator
  const pageLabels: Record<string, string> = {
    overview: 'Overview',
    contacts: 'Contacts',
    assets: 'Assets',
    support: 'Support',
    opportunities: 'Opportunities',
    github_issues: 'GitHub Issues',
    details: 'Details',
  };

  // Handle saving AI response as activity
  const handleSaveAsActivity = (content: string) => {
    setActivityContent(content);
    setActivityModalOpen(true);
  };

  // Handle copying response as markdown
  const handleCopyMarkdown = useCallback((messageId: string, content: string) => {
    navigator.clipboard.writeText(content);
    setCopiedMessageId(messageId);
    setTimeout(() => setCopiedMessageId(null), 2000);
  }, []);

  // Format status for display
  const formatStatus = (status: { status: string; tool?: string; summary?: string }) => {
    const toolLabels: Record<string, string> = {
      get_account_info: 'account information',
      get_recent_activity: 'recent activity',
      search_interactions: 'interactions',
      get_conversation_details: 'conversation details',
      get_contacts: 'contacts',
      get_open_issues: 'open issues',
      get_tasks: 'tasks',
      list_account_goals: 'account goals',
      create_account_goal: 'account goal',
      attribute_goal_activity: 'goal attributions',
      get_opportunities: 'opportunities',
      get_sentiment_trends: 'sentiment trends',
    };

    switch (status.status) {
      case 'thinking':
        return 'Thinking...';
      case 'calling_tool':
        if (status.tool === 'create_account_goal') {
          return 'Creating account goal...';
        }
        if (status.tool === 'attribute_goal_activity') {
          return 'Attributing activity to goals...';
        }
        return `Fetching ${toolLabels[status.tool || ''] || status.tool}...`;
      case 'tool_complete':
        return status.summary || 'Done';
      default:
        return 'Processing...';
    }
  };

  return (
    <>
      {/* Floating Toggle Button */}
      <button
        onClick={() => setIsOpen(!isOpen)}
        className={cn(
          'ai-chat-toggle fixed z-50 flex items-center justify-center rounded-full transition-all duration-300',
          'shadow-lg hover:shadow-xl',
          isOpen
            ? 'bg-muted text-muted-foreground h-10 w-10 bottom-6 right-6'
            : 'ai-chat-glow bg-gradient-to-br from-violet-500 to-violet-600 text-white h-14 w-14 bottom-6 right-6'
        )}
        aria-label={isOpen ? 'Close AI Assistant' : 'Open AI Assistant'}
      >
        {isOpen ? (
          <X className="h-5 w-5" />
        ) : (
          <Sparkles className="h-6 w-6" />
        )}
      </button>

      {/* Backdrop overlay when expanded */}
      {isExpanded && isOpen && (
        <div
          className="fixed inset-0 z-30 bg-background/80 backdrop-blur-sm"
          onClick={() => setIsExpanded(false)}
        />
      )}

      {/* Chat Panel */}
      <div
        className={cn(
          'ai-chat-panel fixed z-40 flex flex-col bg-card border border-border/60 shadow-2xl',
          'transition-[opacity,transform] duration-300 ease-out',
          isExpanded
            ? 'inset-4 rounded-2xl'
            : 'bottom-24 right-6 w-[420px] max-w-[calc(100vw-3rem)] h-[600px] max-h-[calc(100vh-8rem)] rounded-2xl',
          isOpen
            ? 'opacity-100 translate-y-0 pointer-events-auto'
            : 'opacity-0 translate-y-4 pointer-events-none'
        )}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-5 py-4 border-b border-border/50 shrink-0">
          <div className="flex items-center gap-3">
            <div className="ai-assistant-icon h-9 w-9 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center">
              <Sparkles className="h-4.5 w-4.5 text-white" />
            </div>
            <div>
              <h3 className="font-display font-semibold text-sm">AI Assistant</h3>
              <p className="text-xs text-muted-foreground flex items-center gap-1.5">
                <span className="ai-context-dot h-1.5 w-1.5 rounded-full bg-emerald-500" />
                Viewing {pageLabels[currentPage] || 'Overview'}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-1">
            <Button
              variant="ghost"
              size="icon"
              className="h-8 w-8 text-muted-foreground hover:text-foreground"
              onClick={() => setIsExpanded(!isExpanded)}
            >
              {isExpanded ? (
                <Minimize2 className="h-4 w-4" />
              ) : (
                <Maximize2 className="h-4 w-4" />
              )}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              className="h-8 w-8 text-muted-foreground hover:text-foreground"
              onClick={() => setIsOpen(false)}
            >
              <X className="h-4 w-4" />
            </Button>
          </div>
        </div>

        {/* Context Bar */}
        <div className="px-5 py-3 bg-muted/30 border-b border-border/30 shrink-0">
          <div className="flex items-center gap-2 text-xs">
            <span className="text-muted-foreground">Account:</span>
            <span className="font-medium text-foreground truncate">
              {company.name || 'Unknown'}
            </span>
            {company.closedWonArr && (
              <>
                <span className="text-muted-foreground/50">|</span>
                <span className="text-muted-foreground">
                  ${(company.closedWonArr / 1000).toFixed(0)}K ARR
                </span>
              </>
            )}
          </div>
        </div>

        {/* Messages Area */}
        <div className="flex-1 overflow-y-auto px-5 py-4 space-y-4 min-h-0">
          {messages.length === 0 && showSuggestions ? (
            <div className="h-full flex flex-col">
              {/* Welcome State */}
              <div className="text-center py-6">
                <div className="inline-flex items-center justify-center h-16 w-16 rounded-2xl bg-gradient-to-br from-violet-500/20 to-violet-600/10 mb-4">
                  <Sparkles className="h-8 w-8 text-violet-500" />
                </div>
                <h4 className="font-display font-semibold text-lg mb-2">
                  How can I help with {company.name}?
                </h4>
                <p className="text-sm text-muted-foreground max-w-xs mx-auto">
                  I'm aware of the {pageLabels[currentPage]?.toLowerCase() || 'current'} context and can help you analyze, summarize, or take action.
                </p>
              </div>

              {/* Suggested Prompts */}
              <div className="mt-auto">
                <p className="text-xs font-medium text-muted-foreground mb-3 uppercase tracking-wider">
                  Suggested
                </p>
                <div className="grid gap-2">
                  {suggestedPrompts.map((prompt) => (
                    <button
                      key={prompt.id}
                      onClick={() => handleSuggestionClick(prompt)}
                      className="ai-suggestion-card group flex items-center gap-3 p-3 rounded-xl text-left transition-all duration-200 bg-muted/50 hover:bg-muted border border-transparent hover:border-violet-500/30"
                    >
                      <div className="h-8 w-8 rounded-lg bg-violet-500/10 flex items-center justify-center shrink-0 group-hover:bg-violet-500/20 transition-colors">
                        <Sparkles className="h-4 w-4 text-violet-500" />
                      </div>
                      <span className="text-sm">{prompt.text}</span>
                    </button>
                  ))}
                </div>
              </div>
            </div>
          ) : (
            <>
              {/* Message List */}
              {messages.map((message) => (
                  <div
                    key={message.id}
                    className={cn(
                      'ai-message flex gap-3',
                      message.role === 'user' ? 'justify-end' : 'justify-start'
                    )}
                  >
                    {message.role === 'assistant' && (
                      <div className="h-7 w-7 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center shrink-0 mt-0.5">
                        <Sparkles className="h-3.5 w-3.5 text-white" />
                      </div>
                    )}
                    <div
                      className={cn(
                        'rounded-xl px-4 py-3 max-w-[85%]',
                        message.role === 'user'
                          ? 'bg-violet-500 text-white'
                          : 'bg-muted/70'
                      )}
                    >
                      {message.isLoading && !message.content ? (
                        <div className="flex items-center gap-2 py-1 text-sm text-muted-foreground">
                          <Loader2 className="h-4 w-4 animate-spin" />
                          <span>{displayedStatus ? formatStatus(displayedStatus) : 'Thinking...'}</span>
                        </div>
                      ) : message.role === 'assistant' ? (
                        <>
                          {/* Show status indicator above content if queue still processing */}
                          {message.isLoading && displayedStatus && (
                            <div className="flex items-center gap-2 pb-2 mb-2 border-b border-border/30 text-xs text-muted-foreground">
                              <Loader2 className="h-3 w-3 animate-spin" />
                              <span>{formatStatus(displayedStatus)}</span>
                            </div>
                          )}
                          <MarkdownRenderer variant="chat">{message.content}</MarkdownRenderer>
                          {/* Collapsible Sources Section */}
                          {message.sources && message.sources.length > 0 && (
                            <div className="mt-3 pt-3 border-t border-border/30">
                              <button
                                onClick={() => toggleSources(message.id)}
                                className="flex items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground transition-colors"
                              >
                                {expandedSources.has(message.id) ? (
                                  <ChevronDown className="h-3 w-3" />
                                ) : (
                                  <ChevronRight className="h-3 w-3" />
                                )}
                                <FileText className="h-3 w-3" />
                                <span>{message.sources.length} source{message.sources.length !== 1 ? 's' : ''}</span>
                              </button>
                              {expandedSources.has(message.id) && (
                                <div className="mt-2 space-y-2">
                                  {message.sources.map((source, idx) => {
                                    const SourceTypeIcon = getSourceIcon(source.sourceType);
                                    const config = sourceTypeConfig[source.sourceType];
                                    return (
                                      <button
                                        key={idx}
                                        onClick={(e) => {
                                          e.stopPropagation();
                                          handleSourceClick(source);
                                        }}
                                        className="block w-full text-left p-2 rounded-lg bg-background/50 hover:bg-background border border-border/30 hover:border-violet-500/30 transition-all group"
                                      >
                                        <div className="flex items-start gap-2">
                                          <SourceTypeIcon className="h-3.5 w-3.5 mt-0.5 text-muted-foreground group-hover:text-violet-500 transition-colors shrink-0" />
                                          <div className="min-w-0 flex-1">
                                            <div className="flex items-center gap-2 text-xs">
                                              <span className="font-medium text-foreground group-hover:text-violet-600 transition-colors truncate">
                                                {source.title || config?.label || source.sourceType.replace('_', ' ')}
                                              </span>
                                              <span className="text-muted-foreground/60">•</span>
                                              <span className="text-muted-foreground capitalize shrink-0">
                                                {config?.label || source.sourceType.replace('_', ' ')}
                                              </span>
                                            </div>
                                            <p className="text-xs text-muted-foreground/70 mt-1 line-clamp-2">
                                              {source.content}
                                            </p>
                                          </div>
                                        </div>
                                      </button>
                                    );
                                  })}
                                </div>
                              )}
                            </div>
                          )}
                          {/* Save as Activity and Copy Buttons */}
                          <div className="mt-3 pt-2 border-t border-border/30 flex items-center gap-3">
                            <button
                              onClick={() => handleCopyMarkdown(message.id, message.content)}
                              className="flex items-center gap-1.5 text-xs text-muted-foreground hover:text-violet-500 transition-colors"
                            >
                              {copiedMessageId === message.id ? (
                                <Check className="h-3.5 w-3.5" />
                              ) : (
                                <Copy className="h-3.5 w-3.5" />
                              )}
                              <span>{copiedMessageId === message.id ? 'Copied!' : 'Copy markdown'}</span>
                            </button>
                            <button
                              onClick={() => handleSaveAsActivity(message.content)}
                              className="flex items-center gap-1.5 text-xs text-muted-foreground hover:text-violet-500 transition-colors"
                            >
                              <BookmarkPlus className="h-3.5 w-3.5" />
                              <span>Save as Activity</span>
                            </button>
                          </div>
                        </>
                      ) : (
                        <p className="text-sm">{message.content}</p>
                      )}
                    </div>
                  </div>
              ))}
              {activeInvestigation && (
                <InvestigationStatusCard
                  status={activeInvestigation.status}
                  currentStep={activeInvestigation.currentStep}
                  elapsedSeconds={activeInvestigation.elapsedSeconds}
                  stepsCompleted={activeInvestigation.stepsCompleted}
                  totalSteps={activeInvestigation.totalSteps}
                  completedSteps={activeInvestigation.completedSteps}
                />
              )}
              {investigationResult && (
                <InvestigationResults
                  conclusion={investigationResult.conclusion}
                  summary={investigationResult.summary}
                  resolution={investigationResult.resolution}
                  logs={investigationResult.logs}
                  bundleUrl={investigationResult.bundleUrl}
                  environmentExpiresAt={investigationResult.environmentExpiresAt}
                />
              )}
              <div ref={messagesEndRef} />
            </>
          )}
        </div>

        {/* Input Area */}
        <div className="px-5 py-4 border-t border-border/50 shrink-0">
          {messages.length > 0 && (
            <div className="flex items-center justify-between mb-3">
              <button
                onClick={handleClear}
                className="text-xs text-muted-foreground hover:text-foreground transition-colors"
              >
                Clear conversation
              </button>
              <button
                onClick={() => setShowSuggestions(!showSuggestions)}
                className="text-xs text-muted-foreground hover:text-foreground transition-colors flex items-center gap-1"
              >
                Suggestions
                <ChevronDown
                  className={cn(
                    'h-3 w-3 transition-transform',
                    showSuggestions && 'rotate-180'
                  )}
                />
              </button>
            </div>
          )}

          {/* Quick Suggestions (when collapsed) */}
          {messages.length > 0 && showSuggestions && (
            <div className="flex gap-2 mb-3 overflow-x-auto pb-2 scrollbar-hide">
              {suggestedPrompts.slice(0, 3).map((prompt) => (
                <button
                  key={prompt.id}
                  onClick={() => handleSuggestionClick(prompt)}
                  className="shrink-0 text-xs px-3 py-1.5 rounded-full bg-muted/50 hover:bg-muted border border-border/50 hover:border-violet-500/30 transition-all"
                >
                  {prompt.text}
                </button>
              ))}
            </div>
          )}

          {/* Surface Context Badge */}
          {activeSurface && (
            <div className="flex items-center gap-2 mb-2 px-3 py-2 rounded-lg bg-violet-500/10 border border-violet-500/20 text-xs">
              <Sparkles className="h-3 w-3 text-violet-500 shrink-0" />
              <span className="text-muted-foreground">Asking about:</span>
              <span className="font-medium text-foreground truncate">{activeSurface.title}</span>
              <button
                onClick={() => setActiveSurface(null)}
                className="ml-auto shrink-0 text-muted-foreground hover:text-foreground transition-colors"
                aria-label="Dismiss context"
              >
                <X className="h-3 w-3" />
              </button>
            </div>
          )}

          {/* Input Field */}
          <ChatInput
            ref={inputRef}
            value={inputValue}
            onChange={setInputValue}
            onSubmit={() => handleSend()}
            isLoading={isLoading}
            placeholder={activeSurface ? `Ask about ${activeSurface.title}...` : "Ask about this account..."}
          />
        </div>
      </div>

      {/* Activity Log Modal */}
      <LogActivityModal
        companyId={company.id}
        open={activityModalOpen}
        onOpenChange={setActivityModalOpen}
        initialSubject={`AI Assistant Summary - ${new Date().toLocaleDateString()}`}
        initialContent={activityContent}
      />
    </>
  );
}
