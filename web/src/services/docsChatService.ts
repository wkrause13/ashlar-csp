import type { DocCitation } from "@/api/types";

export interface DocsChatHistoryMessage {
  role: "user" | "assistant";
  content: string;
}

export interface DocsChatStreamError {
  message: string;
  code?: string;
}

export interface DocsChatStreamCallbacks {
  onStatus?: (status: string) => void;
  onResponse?: (content: string) => void;
  onCitations?: (citations: DocCitation[]) => void;
  onError?: (error: DocsChatStreamError) => void;
}

interface SSEStatusEvent {
  type: "status";
  status: string;
}

interface SSEResponseEvent {
  type: "response";
  content: string;
}

interface SSECitationsEvent {
  type: "doc_citations";
  content: string;
}

interface SSEErrorEvent {
  type: "error";
  content: string;
}

type SSEEvent =
  | SSEStatusEvent
  | SSEResponseEvent
  | SSECitationsEvent
  | SSEErrorEvent;

interface ApiErrorPayload {
  error?: string;
  message?: string;
  code?: string;
}

async function parseStreamError(response: Response): Promise<DocsChatStreamError> {
  try {
    const data = (await response.clone().json()) as ApiErrorPayload;
    const message =
      typeof data.error === "string"
        ? data.error
        : typeof data.message === "string"
          ? data.message
          : "Failed to send message";
    const code = typeof data.code === "string" ? data.code : undefined;
    return { message, code };
  } catch {
    return { message: "Failed to send message" };
  }
}

function parseStreamErrorContent(content: string): DocsChatStreamError {
  try {
    const data = JSON.parse(content) as DocsChatStreamError;
    if (typeof data?.message === "string") {
      return { message: data.message, code: data.code };
    }
  } catch {
    // Fall through to default.
  }
  return { message: content };
}

function handleDocsSSEEvent(event: SSEEvent, callbacks: DocsChatStreamCallbacks) {
  switch (event.type) {
    case "status":
      callbacks.onStatus?.(event.status);
      break;
    case "response":
      callbacks.onResponse?.(event.content);
      break;
    case "doc_citations":
      try {
        const citations = JSON.parse(event.content) as DocCitation[];
        callbacks.onCitations?.(citations);
      } catch {
        callbacks.onError?.({
          message: "Failed to parse citations",
        });
      }
      break;
    case "error":
      callbacks.onError?.(parseStreamErrorContent(event.content));
      break;
  }
}

export async function sendDocsMessageStream(
  message: string,
  history: DocsChatHistoryMessage[],
  callbacks: DocsChatStreamCallbacks,
  signal?: AbortSignal
): Promise<void> {
  const response = await fetch("/api/ai/chat/stream", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
    },
    credentials: "include",
    body: JSON.stringify({
      message,
      history,
      scope: "docs" as const,
    }),
    signal,
  });

  if (!response.ok) {
    callbacks.onError?.(await parseStreamError(response));
    return;
  }

  const reader = response.body?.getReader();
  if (!reader) {
    callbacks.onError?.({ message: "Streaming not supported" });
    return;
  }

  const decoder = new TextDecoder();
  let buffer = "";

  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;

      buffer += decoder.decode(value, { stream: true });

      const lines = buffer.split("\n");
      buffer = lines.pop() || "";

      for (const line of lines) {
        if (line.startsWith("data: ")) {
          const jsonStr = line.slice(6);
          if (jsonStr.trim()) {
            try {
              const event = JSON.parse(jsonStr) as SSEEvent;
              handleDocsSSEEvent(event, callbacks);
            } catch {
              callbacks.onError?.({ message: "Failed to parse stream event" });
            }
          }
        }
      }
    }
  } finally {
    reader.releaseLock();
  }
}
