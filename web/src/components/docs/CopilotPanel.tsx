import { useState, useEffect, useCallback, useSyncExternalStore, useRef } from "react";
import { AlertCircle, Bot, ChevronRight, RefreshCw, Send, Sparkles, User, Trash2 } from "lucide-react";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Textarea } from "@/components/ui/textarea";
import { ScrollArea } from "@/components/ui/scroll-area";
import type { DocCitation } from "@/api/types";
import { sendDocsMessageStream } from "@/services/docsChatService";
import { AnswerCard } from "./AnswerCard";
import { CitationList } from "./CitationList";

/**
 * Error state for AI assistant unavailability.
 * Used when the AI chat service returns AI_UNAVAILABLE error code.
 */
interface AIErrorState {
  isError: boolean;
  message: string;
  code?: string;
}

/**
 * Chat message in the conversation
 */
interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  content: string;
  timestamp: Date;
  isLoading?: boolean;
  citations?: DocCitation[];
}

/**
 * History message format for API
 */
interface HistoryMessage {
  role: "user" | "assistant";
  content: string;
}

/**
 * Generate a unique message ID
 */
function generateMessageId(): string {
  return `msg-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
}

const COLLAPSE_STORAGE_KEY = "copilot-panel-collapsed";

// Storage subscription for useSyncExternalStore
function subscribeToStorage(callback: () => void) {
  window.addEventListener("storage", callback);
  // Custom event for same-window updates
  window.addEventListener("copilot-collapse-change", callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener("copilot-collapse-change", callback);
  };
}

function getStoredCollapseState() {
  if (typeof window === "undefined") return false;
  return localStorage.getItem(COLLAPSE_STORAGE_KEY) === "true";
}

function setStoredCollapseState(collapsed: boolean) {
  localStorage.setItem(COLLAPSE_STORAGE_KEY, String(collapsed));
  // Dispatch custom event for same-window sync
  window.dispatchEvent(new CustomEvent("copilot-collapse-change"));
}

interface CopilotPanelProps {
  className?: string;
}

/**
 * CopilotPanel - AI Assistant panel for documentation questions
 *
 * Features:
 * - Collapsible panel with localStorage persistence
 * - Chat messages with AnswerCard rendering
 * - Citations with CitationList navigation
 * - Input area for questions
 * - Welcome message when empty
 * - Keyboard accessible (Escape to collapse, Enter to send)
 */
export function CopilotPanel({ className }: CopilotPanelProps) {
  const isCollapsed = useSyncExternalStore(
    subscribeToStorage,
    getStoredCollapseState,
    () => false // Server snapshot
  );
  const [inputValue, setInputValue] = useState("");
  const [errorState, setErrorState] = useState<AIErrorState>({
    isError: false,
    message: "",
  });
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [hoveredCitation, setHoveredCitation] = useState<{
    messageId: string;
    index: number;
  } | null>(null);
  const messagesEndRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const abortControllerRef = useRef<AbortController | null>(null);

  const handleToggle = useCallback(() => {
    setStoredCollapseState(!getStoredCollapseState());
  }, []);

  // Scroll to bottom when messages change
  useEffect(() => {
    if (messagesEndRef.current) {
      messagesEndRef.current.scrollIntoView({ behavior: "smooth" });
    }
  }, [messages]);

  // Focus input when panel expands
  useEffect(() => {
    if (!isCollapsed && inputRef.current) {
      setTimeout(() => inputRef.current?.focus(), 100);
    }
  }, [isCollapsed]);

  // Handle sending a message
  const handleSend = useCallback(async () => {
    const text = inputValue.trim();
    if (!text || isLoading) return;

    abortControllerRef.current?.abort();
    abortControllerRef.current = new AbortController();

    // Clear error state
    setErrorState({ isError: false, message: "" });

    // Add user message
    const userMessage: ChatMessage = {
      id: generateMessageId(),
      role: "user",
      content: text,
      timestamp: new Date(),
    };

    setMessages((prev) => [...prev, userMessage]);
    setInputValue("");
    setIsLoading(true);

    // Add placeholder for assistant response
    const assistantId = generateMessageId();
    setMessages((prev) => [
      ...prev,
      {
        id: assistantId,
        role: "assistant",
        content: "",
        timestamp: new Date(),
        isLoading: true,
      },
    ]);

    let responseBuffer = "";
    try {
      // Build history from previous messages (exclude the loading placeholder)
      const history: HistoryMessage[] = messages
        .filter((msg) => !msg.isLoading && msg.content)
        .map((msg) => ({
          role: msg.role,
          content: msg.content,
        }));

      // Stream the docs chat response
      await sendDocsMessageStream(
        text,
        history,
        {
          onResponse: (chunk) => {
            responseBuffer += chunk;
            setMessages((prev) =>
              prev.map((msg) =>
                msg.id === assistantId
                  ? {
                      ...msg,
                      content: responseBuffer,
                      isLoading: true,
                    }
                  : msg
              )
            );
          },
          onCitations: (citations) => {
            setMessages((prev) =>
              prev.map((msg) =>
                msg.id === assistantId
                  ? {
                      ...msg,
                      citations,
                    }
                  : msg
              )
            );
          },
          onError: (error) => {
            if (error.code === "AI_UNAVAILABLE") {
              setErrorState({
                isError: true,
                message: error.message || "AI assistant is temporarily unavailable",
                code: error.code,
              });
            }

            setMessages((prev) =>
              prev.map((msg) =>
                msg.id === assistantId
                  ? {
                      ...msg,
                      content:
                        "Sorry, I encountered an error. Please try again or rephrase your question.",
                      isLoading: false,
                    }
                  : msg
              )
            );
          },
        },
        abortControllerRef.current.signal
      );
    } catch (error) {
      if (error instanceof DOMException && error.name === "AbortError") {
        return;
      }

      console.error("Docs chat error:", error);

      // Update the assistant message with error
      setMessages((prev) =>
        prev.map((msg) =>
          msg.id === assistantId
            ? {
                ...msg,
                content:
                  "Sorry, I encountered an error. Please try again or rephrase your question.",
                isLoading: false,
              }
            : msg
        )
      );
    } finally {
      setIsLoading(false);
      setMessages((prev) =>
        prev.map((msg) =>
          msg.id === assistantId
            ? {
                ...msg,
                isLoading: false,
              }
            : msg
        )
      );
    }
  }, [inputValue, isLoading, messages]);

  // Handle form submission
  const handleSubmit = useCallback(
    (e: React.FormEvent) => {
      e.preventDefault();
      handleSend();
    },
    [handleSend]
  );

  // Handle keyboard input in textarea
  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent) => {
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        handleSend();
      }
    },
    [handleSend]
  );

  // Handle clearing the conversation
  const handleClear = useCallback(() => {
    setMessages([]);
    setHoveredCitation(null);
    setErrorState({ isError: false, message: "" });
  }, []);

  // Handle retry when AI is unavailable
  const handleRetry = useCallback(() => {
    setErrorState({ isError: false, message: "" });
  }, []);

  // Handle citation hover
  const handleCitationHover = useCallback((messageId: string, index: number | null) => {
    if (index === null) {
      setHoveredCitation(null);
      return;
    }
    setHoveredCitation({ messageId, index });
  }, []);

  // Escape key handler to collapse panel
  useEffect(() => {
    if (isCollapsed) return;

    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        handleToggle();
      }
    };

    document.addEventListener("keydown", handleEscape);
    return () => document.removeEventListener("keydown", handleEscape);
  }, [isCollapsed, handleToggle]);

  // Collapsed state - show floating button
  if (isCollapsed) {
    return (
      <Button
        variant="default"
        size="sm"
        onClick={handleToggle}
        className={cn(
          "fixed bottom-6 right-6 z-50 gap-2 shadow-lg",
          "bg-violet-500 hover:bg-violet-600 text-white",
          "hidden lg:flex",
          className
        )}
        aria-label="Open AI Assistant"
      >
        <Sparkles className="h-4 w-4" />
        Ask AI
      </Button>
    );
  }

  // Expanded panel
  return (
    <aside className={cn("hidden lg:block", className)}>
      <div className="sticky top-6">
        <Card className="border-border/50 bg-gradient-to-br from-violet-500/5 to-violet-600/5 flex flex-col h-[calc(100vh-10rem)]">
          {/* Header */}
          <CardHeader className="pb-3 flex-shrink-0 flex flex-row items-center justify-between space-y-0">
            <CardTitle className="text-sm font-display font-semibold flex items-center gap-2">
              <Bot className="h-4 w-4 text-violet-500" />
              AI Assistant
            </CardTitle>
            <div className="flex items-center gap-1">
              {messages.length > 0 && (
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-7 w-7 text-muted-foreground hover:text-foreground"
                  onClick={handleClear}
                  aria-label="Clear conversation"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </Button>
              )}
              <Button
                variant="ghost"
                size="icon"
                className="h-7 w-7 text-muted-foreground hover:text-foreground"
                onClick={handleToggle}
                aria-label="Collapse AI Assistant (Escape)"
                aria-expanded={!isCollapsed}
              >
                <ChevronRight className="h-4 w-4" />
              </Button>
            </div>
          </CardHeader>

          {/* Messages Area - Using ScrollArea for consistent cross-browser behavior */}
          <CardContent className="flex-1 min-h-0 overflow-hidden p-0">
            <ScrollArea className="h-full">
              <div className="px-4 pb-4">
                {/* Error state when AI is unavailable */}
                {errorState.isError ? (
                  <div className="text-center py-8" role="alert">
                    <div className="h-12 w-12 mx-auto rounded-full bg-amber-500/10 flex items-center justify-center mb-3">
                      <AlertCircle className="h-6 w-6 text-amber-500" />
                    </div>
                    <p className="text-sm font-display font-semibold text-foreground mb-2">
                      AI assistant is temporarily unavailable
                    </p>
                    <p className="text-xs text-muted-foreground max-w-[200px] mx-auto mb-4">
                      The AI service is currently unavailable. The rest of the
                      documentation interface continues to work normally.
                    </p>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={handleRetry}
                      className="gap-2"
                    >
                      <RefreshCw className="h-4 w-4" />
                      Try Again
                    </Button>
                  </div>
                ) : messages.length === 0 ? (
                  /* Welcome message */
                  <div className="text-center py-8">
                    <div className="h-12 w-12 mx-auto rounded-full bg-violet-500/10 flex items-center justify-center mb-3">
                      <Sparkles className="h-6 w-6 text-violet-500" />
                    </div>
                    <p className="text-sm font-display font-semibold text-foreground mb-2">
                      How can I help?
                    </p>
                    <p className="text-xs text-muted-foreground max-w-[200px] mx-auto">
                      Ask me anything about the Customer360 documentation.
                    </p>
                  </div>
                ) : (
                  /* Message history */
                  <div className="space-y-4 pt-2">
                    {messages.map((message) => (
                      <div key={message.id}>
                        {message.role === "user" ? (
                          /* User message */
                          <div className="flex items-start gap-2">
                            <div className="h-7 w-7 rounded-full bg-muted/70 flex items-center justify-center shrink-0 mt-0.5">
                              <User className="h-3.5 w-3.5 text-muted-foreground" />
                            </div>
                            <div className="flex-1 min-w-0">
                              <p className="text-sm text-foreground leading-relaxed">
                                {message.content}
                              </p>
                            </div>
                          </div>
                        ) : (
                          /* Assistant message */
                          <div className="flex items-start gap-2">
                            <div className="h-7 w-7 rounded-full bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center shrink-0 mt-0.5">
                              <Sparkles className="h-3.5 w-3.5 text-white" />
                            </div>
                            <div className="flex-1 min-w-0">
                              <AnswerCard
                                content={message.content}
                                isLoading={message.isLoading}
                                citations={message.citations}
                                highlightedCitationIndex={
                                  hoveredCitation?.messageId === message.id
                                    ? hoveredCitation.index
                                    : undefined
                                }
                                onCitationHover={(index) =>
                                  handleCitationHover(message.id, index)
                                }
                              />
                              {/* Citations for this message */}
                              {message.citations && message.citations.length > 0 && (
                                <CitationList
                                  citations={message.citations}
                                  highlightedIndex={
                                    hoveredCitation?.messageId === message.id
                                      ? hoveredCitation.index
                                      : undefined
                                  }
                                  onCitationHover={(index) =>
                                    handleCitationHover(message.id, index)
                                  }
                                />
                              )}
                            </div>
                          </div>
                        )}
                      </div>
                    ))}
                    <div ref={messagesEndRef} />
                  </div>
                )}
              </div>
            </ScrollArea>
          </CardContent>

          {/* Input Area */}
          <div className="flex-shrink-0 p-4 border-t border-border/50">
            <form onSubmit={handleSubmit} className="flex gap-2">
              <Textarea
                ref={inputRef}
                placeholder="Ask a question..."
                value={inputValue}
                onChange={(e) => setInputValue(e.target.value)}
                onKeyDown={handleKeyDown}
                className="min-h-[40px] max-h-[120px] resize-none text-sm"
                rows={1}
                disabled={isLoading}
              />
              <Button
                type="submit"
                size="icon"
                className="flex-shrink-0 bg-violet-500 hover:bg-violet-600 text-white h-10 w-10"
                disabled={!inputValue.trim() || isLoading}
                aria-label="Send message"
              >
                <Send className="h-4 w-4" />
              </Button>
            </form>
            <p className="text-[10px] text-muted-foreground mt-2 text-center">
              AI responses are generated and may contain errors.
            </p>
          </div>
        </Card>
      </div>
    </aside>
  );
}

/**
 * Hook to read copilot panel collapse state
 * Uses useSyncExternalStore for efficient localStorage synchronization
 * without polling - listens to storage events and custom events
 */
export function useCopilotCollapsed() {
  return useSyncExternalStore(
    subscribeToStorage,
    getStoredCollapseState,
    () => false // Server snapshot
  );
}
