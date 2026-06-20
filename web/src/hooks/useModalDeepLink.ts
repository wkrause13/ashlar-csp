import { useCallback, useMemo } from "react";
import { useSearchParams } from "react-router-dom";

export type ModalType = "email" | "meeting" | "ticket" | "call" | "task" | "create-task" | "github-issue" | "logged" | null;

interface OpenModalOptions {
  id?: string;
  commentId?: string;
  highlightText?: string;
  highlightTimeMs?: number;
}

interface UseModalDeepLinkResult {
  modalType: ModalType;
  itemId: string | null;
  commentId: string | null;
  highlightText: string | null;
  highlightTimeMs: number | null;
  openModal: (type: Exclude<ModalType, null>, options?: OpenModalOptions | string) => void;
  closeModal: () => void;
  isOpen: (type: Exclude<ModalType, null>) => boolean;
}

export function useModalDeepLink(): UseModalDeepLinkResult {
  const [searchParams, setSearchParams] = useSearchParams();

  const modalType = useMemo(() => {
    const modal = searchParams.get("modal");
    if (modal && ["email", "meeting", "ticket", "call", "task", "create-task", "github-issue", "logged"].includes(modal)) {
      return modal as ModalType;
    }
    return null;
  }, [searchParams]);

  const itemId = useMemo(() => {
    return searchParams.get("itemId");
  }, [searchParams]);

  const commentId = useMemo(() => {
    return searchParams.get("commentId");
  }, [searchParams]);

  const highlightText = useMemo(() => {
    return searchParams.get("highlightText");
  }, [searchParams]);

  const highlightTimeMs = useMemo(() => {
    const value = searchParams.get("highlightTimeMs");
    return value ? parseInt(value, 10) : null;
  }, [searchParams]);

  const openModal = useCallback(
    (type: Exclude<ModalType, null>, options?: OpenModalOptions | string) => {
      const newParams = new URLSearchParams(searchParams);
      newParams.set("modal", type);

      // Handle both old signature (string id) and new signature (options object)
      const opts: OpenModalOptions = typeof options === "string" ? { id: options } : options || {};

      if (opts.id) {
        newParams.set("itemId", opts.id);
      } else {
        newParams.delete("itemId");
      }

      if (opts.commentId) {
        newParams.set("commentId", opts.commentId);
      } else {
        newParams.delete("commentId");
      }

      if (opts.highlightText) {
        newParams.set("highlightText", opts.highlightText);
      } else {
        newParams.delete("highlightText");
      }

      if (opts.highlightTimeMs != null) {
        newParams.set("highlightTimeMs", opts.highlightTimeMs.toString());
      } else {
        newParams.delete("highlightTimeMs");
      }

      setSearchParams(newParams, { replace: true });
    },
    [searchParams, setSearchParams]
  );

  const closeModal = useCallback(() => {
    const newParams = new URLSearchParams(searchParams);
    newParams.delete("modal");
    newParams.delete("itemId");
    newParams.delete("commentId");
    newParams.delete("highlightText");
    newParams.delete("highlightTimeMs");
    setSearchParams(newParams, { replace: true });
  }, [searchParams, setSearchParams]);

  const isOpen = useCallback(
    (type: Exclude<ModalType, null>) => {
      return modalType === type;
    },
    [modalType]
  );

  return {
    modalType,
    itemId,
    commentId,
    highlightText,
    highlightTimeMs,
    openModal,
    closeModal,
    isOpen,
  };
}
