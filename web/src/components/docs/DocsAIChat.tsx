import { useState, useRef, useEffect, useCallback } from "react";
import { useNavigate } from "react-router-dom";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { Button } from "@/components/ui/button";
import {
  Sparkles,
  X,
  Send,
  ChevronDown,
  ChevronRight,
  Loader2,
  CornerDownLeft,
  Maximize2,
  Minimize2,
  FileText,
  Trash2,
  ExternalLink,
  Copy,
  Check,
} from "lucide-react";
import type { DocCitation } from "@/api/types";
import {
  sendDocsMessageStream,
  type DocsChatHistoryMessage,
} from "@/services/docsChatService";
import { cn } from "@/lib/utils";

interface ChatMessage {
  id: string;
  role: "user" | "assistant";
  content: string;
  timestamp: Date;
  isLoading?: boolean;
  citations?: DocCitation[];
}

function generateMessageId(): string {
  return `msg-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
}

const SUGGESTED_PROMPTS = [
  { id: "1", text: "How do I get started with Customer360?" },
  { id: "2", text: "What is sentiment analysis and how does it work?" },
  { id: "3", text: "How do I create and use saved views?" },
  { id: "4", text: "Explain risk scoring and customer health" },
];

/**
 * DocsAIChat - Floating AI assistant for documentation
 *
 * Features:
 * - Floating toggle button with glow effect
 * - Expandable chat panel with full-screen mode
 * - Streaming responses with markdown rendering
 * - Citation display with navigation to docs
 * - Suggested prompts for discovery
 */
export function DocsAIChat() {
  const navigate = useNavigate();
  const [isOpen, setIsOpen] = useState(false);
  const [isExpanded, setIsExpanded] = useState(false);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [inputValue, setInputValue] = useState("");
  const [isLoading, setIsLoading] = useState(false);
  const [showSuggestions, setShowSuggestions] = useState(true);
  const [expandedCitations, setExpandedCitations] = useState<Set<string>>(
    new Set()
  );
  const [hoveredCitation, setHoveredCitation] = useState<{
    messageId: string;
    index: number;
  } | null>(null);
  const [copiedMessageId, setCopiedMessageId] = useState<string | null>(null);
  const messagesEndRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const abortControllerRef = useRef<AbortController | null>(null);

  // Handle citation click - navigate to doc and scroll to anchor
  const handleCitationClick = useCallback(
    (citation: DocCitation) => {
      const path = `/docs/${citation.doc_slug}`;
      navigate(path);

      // Scroll to anchor after navigation completes
      if (citation.heading_anchor) {
        setTimeout(() => {
          const element = document.getElementById(citation.heading_anchor);
          if (element) {
            element.scrollIntoView({ behavior: "smooth", block: "start" });
          }
        }, 100);
      }
    },
    [navigate]
  );

  // Scroll to bottom when messages change
  useEffect(() => {
    if (messagesEndRef.current) {
      messagesEndRef.current.scrollIntoView({ behavior: "smooth" });
    }
  }, [messages]);

  // Focus input when chat opens
  useEffect(() => {
    if (isOpen && inputRef.current) {
      setTimeout(() => inputRef.current?.focus(), 100);
    }
  }, [isOpen]);

  // Cleanup on unmount
  useEffect(() => {
    return () => {
      abortControllerRef.current?.abort();
    };
  }, []);

  // Build history for API
  const buildHistory = useCallback((): DocsChatHistoryMessage[] => {
    return messages
      .filter((msg) => !msg.isLoading && msg.content)
      .map((msg) => ({
        role: msg.role,
        content: msg.content,
      }));
  }, [messages]);

  // Handle sending a message
  const handleSend = async (messageText?: string) => {
    const text = messageText || inputValue.trim();
    if (!text || isLoading) return;

    // Cancel any existing request
    abortControllerRef.current?.abort();
    abortControllerRef.current = new AbortController();

    // Add user message
    const userMessage: ChatMessage = {
      id: generateMessageId(),
      role: "user",
      content: text,
      timestamp: new Date(),
    };

    setMessages((prev) => [...prev, userMessage]);
    setInputValue("");
    setShowSuggestions(false);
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
      await sendDocsMessageStream(
        text,
        buildHistory(),
        {
          onResponse: (content) => {
            responseBuffer = content;
            setMessages((prev) =>
              prev.map((msg) =>
                msg.id === assistantId
                  ? { ...msg, content: responseBuffer, isLoading: true }
                  : msg
              )
            );
          },
          onCitations: (citations) => {
            setMessages((prev) =>
              prev.map((msg) =>
                msg.id === assistantId ? { ...msg, citations } : msg
              )
            );
          },
          onError: (error) => {
            console.error("Docs chat error:", error);
            setMessages((prev) =>
              prev.map((msg) =>
                msg.id === assistantId
                  ? {
                      ...msg,
                      content:
                        "Sorry, I encountered an error. Please try again.",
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
      setMessages((prev) =>
        prev.map((msg) =>
          msg.id === assistantId
            ? {
                ...msg,
                content: "Sorry, I encountered an error. Please try again.",
                isLoading: false,
              }
            : msg
        )
      );
    } finally {
      setIsLoading(false);
      setMessages((prev) =>
        prev.map((msg) =>
          msg.id === assistantId ? { ...msg, isLoading: false } : msg
        )
      );
    }
  };

  // Handle keyboard shortcuts
  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      handleSend();
    }
  };

  // Handle suggestion click
  const handleSuggestionClick = (text: string) => {
    handleSend(text);
  };

  // Clear chat
  const handleClear = () => {
    setMessages([]);
    setShowSuggestions(true);
    setExpandedCitations(new Set());
  };

  // Toggle citations visibility for a message
  const toggleCitations = (messageId: string) => {
    setExpandedCitations((prev) => {
      const next = new Set(prev);
      if (next.has(messageId)) {
        next.delete(messageId);
      } else {
        next.add(messageId);
      }
      return next;
    });
  };

  // Handle citation hover
  const handleCitationHover = (messageId: string, index: number | null) => {
    if (index === null) {
      setHoveredCitation(null);
    } else {
      setHoveredCitation({ messageId, index });
    }
  };

  // Handle copying response as markdown
  const handleCopyMarkdown = useCallback((messageId: string, content: string) => {
    navigator.clipboard.writeText(content);
    setCopiedMessageId(messageId);
    setTimeout(() => setCopiedMessageId(null), 2000);
  }, []);

  // Process content to highlight citation references
  const processContent = (
    content: string,
    messageId: string,
    citations?: DocCitation[]
  ) => {
    if (!citations || citations.length === 0) {
      return <ReactMarkdown remarkPlugins={[remarkGfm]}>{content}</ReactMarkdown>;
    }

    return (
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          p: ({ children, ...props }) => {
            const processChildren = (child: React.ReactNode): React.ReactNode => {
              if (typeof child === "string") {
                const parts = child.split(/(\[\d+\])/g);
                return parts.map((part, index) => {
                  const match = part.match(/\[(\d+)\]/);
                  if (match) {
                    const citationNum = parseInt(match[1], 10);
                    const isHighlighted =
                      hoveredCitation?.messageId === messageId &&
                      hoveredCitation.index === citationNum - 1;
                    return (
                      <span
                        key={index}
                        className={cn(
                          "inline-flex items-center justify-center",
                          "px-1.5 py-0.5 mx-0.5 rounded text-xs font-medium",
                          "bg-violet-500/10 text-violet-600 dark:text-violet-400",
                          "cursor-pointer transition-all",
                          isHighlighted &&
                            "bg-violet-500/20 ring-1 ring-violet-500/50"
                        )}
                        onMouseEnter={() =>
                          handleCitationHover(messageId, citationNum - 1)
                        }
                        onMouseLeave={() => handleCitationHover(messageId, null)}
                      >
                        {part}
                      </span>
                    );
                  }
                  return part;
                });
              }
              return child;
            };

            return (
              <p {...props}>
                {Array.isArray(children)
                  ? children.map((child, i) => (
                      <span key={i}>{processChildren(child)}</span>
                    ))
                  : processChildren(children)}
              </p>
            );
          },
        }}
      >
        {content}
      </ReactMarkdown>
    );
  };

  return (
    <>
      {/* Floating Toggle Button */}
      <button
        onClick={() => setIsOpen(!isOpen)}
        className={cn(
          "ai-chat-toggle fixed z-50 flex items-center justify-center rounded-full transition-all duration-300",
          "shadow-lg hover:shadow-xl",
          isOpen
            ? "bg-muted text-muted-foreground h-10 w-10 bottom-6 right-6"
            : "ai-chat-glow bg-gradient-to-br from-violet-500 to-violet-600 text-white h-14 w-14 bottom-6 right-6"
        )}
        aria-label={isOpen ? "Close AI Assistant" : "Open AI Assistant"}
      >
        {isOpen ? (
          <X className="h-5 w-5" />
        ) : (
          <Sparkles className="h-6 w-6" />
        )}
      </button>

      {/* Chat Panel */}
      <div
        className={cn(
          "ai-chat-panel fixed z-40 flex flex-col bg-card border border-border/60 shadow-2xl transition-all duration-300 ease-out",
          "backdrop-blur-xl",
          isExpanded
            ? "inset-4 rounded-2xl"
            : "bottom-24 right-6 w-[420px] max-w-[calc(100vw-3rem)] h-[600px] max-h-[calc(100vh-8rem)] rounded-2xl",
          isOpen
            ? "opacity-100 translate-y-0 pointer-events-auto"
            : "opacity-0 translate-y-4 pointer-events-none"
        )}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-5 py-4 border-b border-border/50 shrink-0">
          <div className="flex items-center gap-3">
            <div className="ai-assistant-icon h-9 w-9 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center">
              <Sparkles className="h-4.5 w-4.5 text-white" />
            </div>
            <div>
              <h3 className="font-display font-semibold text-sm">
                Docs Assistant
              </h3>
              <p className="text-xs text-muted-foreground flex items-center gap-1.5">
                <span className="ai-context-dot h-1.5 w-1.5 rounded-full bg-emerald-500" />
                Customer360 Documentation
              </p>
            </div>
          </div>
          <div className="flex items-center gap-1">
            {messages.length > 0 && (
              <Button
                variant="ghost"
                size="icon"
                className="h-8 w-8 text-muted-foreground hover:text-foreground"
                onClick={handleClear}
                aria-label="Clear conversation"
              >
                <Trash2 className="h-4 w-4" />
              </Button>
            )}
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
                  How can I help?
                </h4>
                <p className="text-sm text-muted-foreground max-w-xs mx-auto">
                  Ask me anything about the Customer360 documentation.
                </p>
              </div>

              {/* Suggested Prompts */}
              <div className="mt-auto">
                <p className="text-xs font-medium text-muted-foreground mb-3 uppercase tracking-wider">
                  Suggested
                </p>
                <div className="grid gap-2">
                  {SUGGESTED_PROMPTS.map((prompt) => (
                    <button
                      key={prompt.id}
                      onClick={() => handleSuggestionClick(prompt.text)}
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
                    "ai-message flex gap-3",
                    message.role === "user" ? "justify-end" : "justify-start"
                  )}
                >
                  {message.role === "assistant" && (
                    <div className="h-7 w-7 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center shrink-0 mt-0.5">
                      <Sparkles className="h-3.5 w-3.5 text-white" />
                    </div>
                  )}
                  <div
                    className={cn(
                      "rounded-xl px-4 py-3 max-w-[85%] overflow-hidden",
                      message.role === "user"
                        ? "bg-violet-500 text-white"
                        : "bg-muted/70"
                    )}
                  >
                    {message.isLoading && !message.content ? (
                      <div className="flex items-center gap-2 py-1 text-sm text-muted-foreground">
                        <Loader2 className="h-4 w-4 animate-spin" />
                        <span>Thinking...</span>
                      </div>
                    ) : message.role === "assistant" ? (
                      <>
                        {/* Show loading indicator above content if still streaming */}
                        {message.isLoading && message.content && (
                          <div className="flex items-center gap-2 pb-2 mb-2 border-b border-border/30 text-xs text-muted-foreground">
                            <Loader2 className="h-3 w-3 animate-spin" />
                            <span>Generating...</span>
                          </div>
                        )}
                        <div className="prose prose-sm max-w-none dark:prose-invert break-words overflow-hidden prose-headings:font-display prose-headings:font-semibold prose-headings:text-sm prose-headings:mt-3 prose-headings:mb-2 prose-p:my-2 prose-ul:my-2 prose-li:my-0.5 prose-strong:text-foreground">
                          {processContent(
                            message.content,
                            message.id,
                            message.citations
                          )}
                        </div>

                        {/* Copy markdown button */}
                        <button
                          onClick={() => handleCopyMarkdown(message.id, message.content)}
                          className="mt-2 flex items-center gap-1.5 text-xs text-muted-foreground hover:text-violet-500 transition-colors"
                        >
                          {copiedMessageId === message.id ? (
                            <Check className="h-3.5 w-3.5" />
                          ) : (
                            <Copy className="h-3.5 w-3.5" />
                          )}
                          <span>{copiedMessageId === message.id ? "Copied!" : "Copy markdown"}</span>
                        </button>

                        {/* Collapsible Citations Section */}
                        {message.citations && message.citations.length > 0 && (
                          <div className="mt-3 pt-3 border-t border-border/30">
                            <button
                              onClick={() => toggleCitations(message.id)}
                              className="flex items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground transition-colors"
                            >
                              {expandedCitations.has(message.id) ? (
                                <ChevronDown className="h-3 w-3" />
                              ) : (
                                <ChevronRight className="h-3 w-3" />
                              )}
                              <FileText className="h-3 w-3" />
                              <span>
                                {message.citations.length} source
                                {message.citations.length !== 1 ? "s" : ""}
                              </span>
                            </button>
                            {expandedCitations.has(message.id) && (
                              <div className="mt-2 space-y-2">
                                {message.citations.map((citation, idx) => {
                                  const isHighlighted =
                                    hoveredCitation?.messageId === message.id &&
                                    hoveredCitation.index === idx;
                                  return (
                                    <button
                                      key={idx}
                                      onClick={() => handleCitationClick(citation)}
                                      className={cn(
                                        "block w-full text-left p-2 rounded-lg bg-background/50 hover:bg-background border border-border/30 hover:border-violet-500/30 transition-all group",
                                        isHighlighted &&
                                          "border-violet-500/50 bg-violet-500/5"
                                      )}
                                      onMouseEnter={() =>
                                        handleCitationHover(message.id, idx)
                                      }
                                      onMouseLeave={() =>
                                        handleCitationHover(message.id, null)
                                      }
                                    >
                                      <div className="flex items-start gap-2">
                                        <FileText className="h-3.5 w-3.5 mt-0.5 text-muted-foreground group-hover:text-violet-500 transition-colors shrink-0" />
                                        <div className="min-w-0 flex-1">
                                          <div className="flex items-center gap-2 text-xs">
                                            <span
                                              className={cn(
                                                "inline-flex items-center justify-center px-1.5 py-0.5 rounded text-xs font-medium bg-violet-500/10 text-violet-600 dark:text-violet-400",
                                                isHighlighted &&
                                                  "bg-violet-500/20"
                                              )}
                                            >
                                              [{idx + 1}]
                                            </span>
                                            <span className="font-medium text-foreground group-hover:text-violet-600 transition-colors truncate">
                                              {citation.doc_title}
                                            </span>
                                            <ExternalLink className="h-3 w-3 text-muted-foreground/50 shrink-0" />
                                          </div>
                                          <p className="text-xs text-muted-foreground/70 mt-1 line-clamp-2">
                                            {citation.section_path} &rarr; {citation.heading}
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
                      </>
                    ) : (
                      <p className="text-sm">{message.content}</p>
                    )}
                  </div>
                </div>
              ))}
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
                    "h-3 w-3 transition-transform",
                    showSuggestions && "rotate-180"
                  )}
                />
              </button>
            </div>
          )}

          {/* Quick Suggestions (when collapsed) */}
          {messages.length > 0 && showSuggestions && (
            <div className="flex gap-2 mb-3 overflow-x-auto pb-2 scrollbar-hide">
              {SUGGESTED_PROMPTS.slice(0, 3).map((prompt) => (
                <button
                  key={prompt.id}
                  onClick={() => handleSuggestionClick(prompt.text)}
                  className="shrink-0 text-xs px-3 py-1.5 rounded-full bg-muted/50 hover:bg-muted border border-border/50 hover:border-violet-500/30 transition-all"
                >
                  {prompt.text}
                </button>
              ))}
            </div>
          )}

          {/* Input Field */}
          <div className="relative">
            <textarea
              ref={inputRef}
              value={inputValue}
              onChange={(e) => setInputValue(e.target.value)}
              onKeyDown={handleKeyDown}
              placeholder="Ask about the documentation..."
              rows={1}
              className="w-full resize-none rounded-xl border border-border/50 bg-muted/30 px-4 py-3 pr-12 text-sm placeholder:text-muted-foreground focus:outline-none focus:ring-2 focus:ring-violet-500/30 focus:border-violet-500/50 transition-all"
              style={{ minHeight: "48px", maxHeight: "120px" }}
            />
            <div className="absolute right-2 bottom-2 flex items-center gap-1">
              {inputValue.trim() ? (
                <Button
                  size="icon"
                  className="h-8 w-8 rounded-lg bg-violet-500 hover:bg-violet-600 text-white"
                  onClick={() => handleSend()}
                  disabled={isLoading}
                >
                  {isLoading ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Send className="h-4 w-4" />
                  )}
                </Button>
              ) : (
                <div className="flex items-center gap-1 text-xs text-muted-foreground pr-1">
                  <CornerDownLeft className="h-3 w-3" />
                  <span>Enter</span>
                </div>
              )}
            </div>
          </div>

          <p className="text-[10px] text-muted-foreground mt-2 text-center">
            AI responses are generated and may contain errors.
          </p>
        </div>
      </div>
    </>
  );
}
