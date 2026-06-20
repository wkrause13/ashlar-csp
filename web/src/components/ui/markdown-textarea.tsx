import { useRef, useState } from "react"
import {
  Bold,
  Code,
  Eye,
  EyeOff,
  Heading2,
  ImagePlus,
  Italic,
  Link2,
  List,
  ListOrdered,
  Quote,
} from "lucide-react"

import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { MarkdownRenderer } from "@/components/ui/markdown-renderer"
import { cn } from "@/lib/utils"

const MAX_IMAGE_DIMENSION = 1600
const MAX_ENCODED_BYTES = 5 * 1024 * 1024
const JPEG_QUALITY = 0.85

function readFileAsDataUrl(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(reader.result as string)
    reader.onerror = () => reject(reader.error ?? new Error("read failed"))
    reader.readAsDataURL(file)
  })
}

async function fileToOptimizedDataUri(file: File): Promise<string> {
  // Preserve animation/vector formats untouched.
  if (file.type === "image/gif" || file.type === "image/svg+xml") {
    return readFileAsDataUrl(file)
  }

  const bitmap = await createImageBitmap(file)
  try {
    const longest = Math.max(bitmap.width, bitmap.height)
    const scale = longest > MAX_IMAGE_DIMENSION ? MAX_IMAGE_DIMENSION / longest : 1

    if (scale === 1) {
      return readFileAsDataUrl(file)
    }

    const canvas = document.createElement("canvas")
    canvas.width = Math.round(bitmap.width * scale)
    canvas.height = Math.round(bitmap.height * scale)
    const ctx = canvas.getContext("2d")
    if (!ctx) {
      return readFileAsDataUrl(file)
    }
    ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height)

    const outType = file.type === "image/png" ? "image/png" : "image/jpeg"
    return canvas.toDataURL(outType, outType === "image/jpeg" ? JPEG_QUALITY : undefined)
  } finally {
    bitmap.close?.()
  }
}

function dataUriByteLength(dataUri: string): number {
  const commaIdx = dataUri.indexOf(",")
  if (commaIdx === -1) return dataUri.length
  const b64 = dataUri.slice(commaIdx + 1)
  const padding = b64.endsWith("==") ? 2 : b64.endsWith("=") ? 1 : 0
  return Math.floor((b64.length * 3) / 4) - padding
}

function altTextFor(file: File): string {
  const stem = file.name.replace(/\.[^.]+$/, "").trim()
  return stem || "image"
}

interface MarkdownTextareaProps {
  value: string
  onChange: (value: string) => void
  placeholder?: string
  className?: string
  previewClassName?: string
  showPreview?: boolean
  autoFocus?: boolean
  editorLabel?: string
  onBlur?: React.TextareaHTMLAttributes<HTMLTextAreaElement>["onBlur"]
  onKeyDown?: React.TextareaHTMLAttributes<HTMLTextAreaElement>["onKeyDown"]
}

type InsertionMode = "wrap" | "line-prefix"

interface MarkdownAction {
  key: string
  label: string
  shortcut?: string
  prefix: string
  suffix?: string
  mode: InsertionMode
  icon: React.ComponentType<{ className?: string }>
  group: "block" | "inline" | "list"
}

const markdownActions: MarkdownAction[] = [
  { key: "h2", label: "Heading", prefix: "## ", mode: "line-prefix", icon: Heading2, group: "block" },
  { key: "quote", label: "Quote", prefix: "> ", mode: "line-prefix", icon: Quote, group: "block" },
  { key: "bold", label: "Bold", shortcut: "⌘B", prefix: "**", suffix: "**", mode: "wrap", icon: Bold, group: "inline" },
  { key: "italic", label: "Italic", shortcut: "⌘I", prefix: "*", suffix: "*", mode: "wrap", icon: Italic, group: "inline" },
  { key: "code", label: "Code", prefix: "`", suffix: "`", mode: "wrap", icon: Code, group: "inline" },
  { key: "link", label: "Link", shortcut: "⌘K", prefix: "[", suffix: "](url)", mode: "wrap", icon: Link2, group: "inline" },
  { key: "bullet", label: "Bullet list", prefix: "- ", mode: "line-prefix", icon: List, group: "list" },
  { key: "ordered", label: "Numbered list", prefix: "1. ", mode: "line-prefix", icon: ListOrdered, group: "list" },
]

const groups = ["block", "inline", "list"] as const

export function MarkdownTextarea({
  value,
  onChange,
  placeholder,
  className,
  previewClassName,
  showPreview = true,
  autoFocus,
  editorLabel = "Markdown editor",
  onBlur,
  onKeyDown,
}: MarkdownTextareaProps) {
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const dragDepthRef = useRef(0)
  const [isPreviewVisible, setIsPreviewVisible] = useState(false)
  const [isDraggingFile, setIsDraggingFile] = useState(false)
  const [imageError, setImageError] = useState<string | null>(null)

  const replaceSelection = (text: string, selectionStart?: number, selectionEnd?: number) => {
    const textarea = textareaRef.current
    if (!textarea) return

    const start = selectionStart ?? textarea.selectionStart
    const end = selectionEnd ?? textarea.selectionEnd
    const newValue = `${value.slice(0, start)}${text}${value.slice(end)}`
    onChange(newValue)

    requestAnimationFrame(() => {
      if (!textareaRef.current) return
      const cursorPosition = start + text.length
      textareaRef.current.focus()
      textareaRef.current.selectionStart = cursorPosition
      textareaRef.current.selectionEnd = cursorPosition
    })
  }

  const insertMarkdown = (action: MarkdownAction) => {
    const textarea = textareaRef.current
    if (!textarea) return

    const start = textarea.selectionStart
    const end = textarea.selectionEnd
    const selectedText = value.slice(start, end)

    let insertedText = ""
    if (action.mode === "wrap") {
      const content = selectedText || "text"
      insertedText = `${action.prefix}${content}${action.suffix ?? ""}`
    } else {
      const lineSelection = selectedText || "item"
      insertedText = lineSelection
        .split("\n")
        .map((line) => `${action.prefix}${line}`)
        .join("\n")
    }

    replaceSelection(insertedText, start, end)
  }

  const insertImageFile = async (file: File) => {
    setImageError(null)
    try {
      const dataUri = await fileToOptimizedDataUri(file)
      if (dataUriByteLength(dataUri) > MAX_ENCODED_BYTES) {
        setImageError(
          "Image is too large to embed inline (over 5 MB after resize). Try a smaller image.",
        )
        return
      }

      const textarea = textareaRef.current
      const start = textarea?.selectionStart ?? value.length
      const end = textarea?.selectionEnd ?? value.length
      const needsLeadingNewline = start > 0 && value[start - 1] !== "\n"
      const needsTrailingNewline = end < value.length && value[end] !== "\n"
      const md = `${needsLeadingNewline ? "\n" : ""}![${altTextFor(file)}](${dataUri})${needsTrailingNewline ? "\n" : ""}`

      replaceSelection(md, start, end)
    } catch (err) {
      const message = err instanceof Error ? err.message : "Failed to insert image"
      setImageError(message)
    }
  }

  const insertImageFiles = async (files: File[]) => {
    for (const file of files) {
      await insertImageFile(file)
    }
  }

  const handlePaste: React.ClipboardEventHandler<HTMLTextAreaElement> = (event) => {
    const items = event.clipboardData?.items
    if (!items) return

    const images: File[] = []
    for (const item of items) {
      if (item.kind === "file" && item.type.startsWith("image/")) {
        const file = item.getAsFile()
        if (file) images.push(file)
      }
    }

    if (images.length === 0) return

    event.preventDefault()
    void insertImageFiles(images)
  }

  const dragHasFiles = (event: React.DragEvent) =>
    Array.from(event.dataTransfer?.types ?? []).includes("Files")

  const handleDragEnter: React.DragEventHandler<HTMLDivElement> = (event) => {
    if (!dragHasFiles(event)) return
    event.preventDefault()
    dragDepthRef.current += 1
    setIsDraggingFile(true)
  }

  const handleDragOver: React.DragEventHandler<HTMLDivElement> = (event) => {
    if (!dragHasFiles(event)) return
    event.preventDefault()
    event.dataTransfer.dropEffect = "copy"
  }

  const handleDragLeave: React.DragEventHandler<HTMLDivElement> = () => {
    dragDepthRef.current = Math.max(0, dragDepthRef.current - 1)
    if (dragDepthRef.current === 0) setIsDraggingFile(false)
  }

  const handleDrop: React.DragEventHandler<HTMLDivElement> = (event) => {
    dragDepthRef.current = 0
    setIsDraggingFile(false)
    if (!dragHasFiles(event)) return
    event.preventDefault()

    const images = Array.from(event.dataTransfer.files).filter((f) =>
      f.type.startsWith("image/"),
    )
    if (images.length === 0) return
    void insertImageFiles(images)
  }

  const openFilePicker = () => {
    fileInputRef.current?.click()
  }

  const handleFilePicked: React.ChangeEventHandler<HTMLInputElement> = (event) => {
    const files = event.target.files
    if (!files || files.length === 0) return
    const images = Array.from(files).filter((f) => f.type.startsWith("image/"))
    void insertImageFiles(images)
    // Reset so picking the same file again still fires onChange.
    event.target.value = ""
  }

  return (
    <div
      className="relative space-y-0"
      onDragEnter={handleDragEnter}
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
    >
      {/* Toolbar — grouped actions with visual separators */}
      <div className="flex flex-wrap items-center gap-0.5 rounded-t-md border border-b-0 border-input bg-muted/40 px-1.5 py-1">
        <TooltipProvider delayDuration={400}>
          {groups.map((group, groupIndex) => {
            const actions = markdownActions.filter((a) => a.group === group)
            return (
              <div key={group} className="flex items-center">
                {groupIndex > 0 && (
                  <div className="mx-1 h-4 w-px bg-border/60" aria-hidden />
                )}
                {actions.map((action) => {
                  const Icon = action.icon
                  return (
                    <Tooltip key={action.key}>
                      <TooltipTrigger asChild>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          className="h-7 w-7 p-0"
                          onMouseDown={(event) => event.preventDefault()}
                          onClick={() => insertMarkdown(action)}
                          aria-label={action.label}
                        >
                          <Icon className="h-3.5 w-3.5" />
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent side="top" className="text-xs">
                        <span>{action.label}</span>
                        {action.shortcut && (
                          <kbd className="ml-1.5 rounded bg-muted px-1 py-0.5 font-mono text-[10px] text-muted-foreground">
                            {action.shortcut}
                          </kbd>
                        )}
                      </TooltipContent>
                    </Tooltip>
                  )
                })}
              </div>
            )
          })}
          <div className="mx-1 h-4 w-px bg-border/60" aria-hidden />
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 w-7 p-0"
                onMouseDown={(event) => event.preventDefault()}
                onClick={openFilePicker}
                aria-label="Insert image"
              >
                <ImagePlus className="h-3.5 w-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="top" className="text-xs">
              <span>Insert image</span>
              <span className="ml-1.5 text-muted-foreground">— or paste / drop</span>
            </TooltipContent>
          </Tooltip>
        </TooltipProvider>

        {showPreview && (
          <>
            <div className="flex-1" />
            <Button
              type="button"
              variant={isPreviewVisible ? "secondary" : "ghost"}
              size="sm"
              className="h-7 gap-1.5 px-2 text-xs"
              onMouseDown={(event) => event.preventDefault()}
              onClick={() => setIsPreviewVisible((previous) => !previous)}
            >
              {isPreviewVisible ? (
                <EyeOff className="h-3.5 w-3.5" />
              ) : (
                <Eye className="h-3.5 w-3.5" />
              )}
              Preview
            </Button>
          </>
        )}
      </div>

      {/* Textarea — flush with toolbar (shared border) */}
      <Textarea
        ref={textareaRef}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        className={cn(
          "rounded-t-none border-t-0 focus-visible:ring-offset-0",
          !isPreviewVisible && "rounded-b-md",
          isPreviewVisible && "rounded-b-none border-b-0",
          className,
        )}
        aria-label={editorLabel}
        autoFocus={autoFocus}
        onBlur={onBlur}
        onKeyDown={onKeyDown}
        onPaste={handlePaste}
      />

      <input
        ref={fileInputRef}
        type="file"
        accept="image/*"
        multiple
        className="sr-only"
        onChange={handleFilePicked}
      />

      {isDraggingFile && (
        <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center rounded-md border-2 border-dashed border-primary/60 bg-primary/5 text-sm font-medium text-primary">
          Drop image to insert
        </div>
      )}

      {/* Preview — flush beneath textarea */}
      {showPreview && isPreviewVisible && (
        <div
          className={cn(
            "rounded-b-md border border-t-0 border-input bg-background p-3",
            previewClassName,
          )}
        >
          {value.trim() ? (
            <MarkdownRenderer variant="compact">{value}</MarkdownRenderer>
          ) : (
            <p className="text-sm text-muted-foreground italic">
              Nothing to preview yet.
            </p>
          )}
        </div>
      )}

      {imageError && (
        <p className="mt-1 text-xs text-red-600" role="alert">
          {imageError}
        </p>
      )}
    </div>
  )
}
