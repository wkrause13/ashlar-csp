// web/src/components/account/tabs/ArchitectureTab.tsx
import { useState, useEffect } from "react"
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { MarkdownRenderer } from "@/components/ui/markdown-renderer"
import { Loader2, Edit, Eye, Save, X, History } from "lucide-react"
import { Button } from "@/components/ui/button"
import { MarkdownTextarea } from "@/components/ui/markdown-textarea"
import { useAccountContext } from "@/components/account/AccountLayout"
import { VersionHistoryPanel } from "@/components/account/VersionHistoryPanel"
import { api } from "@/api"
import type { ArchitectureDocVersionDetail } from "@/api/types"

export function ArchitectureTab() {
  const { company } = useAccountContext()
  const queryClient = useQueryClient()

  const [isEditing, setIsEditing] = useState(false)
  const [content, setContent] = useState("")
  const [hasUnsavedChanges, setHasUnsavedChanges] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)

  const { data: doc, isLoading } = useQuery({
    queryKey: ["architecture-doc", company.id],
    queryFn: () => api.getArchitectureDoc(company.id),
  })

  const mutation = useMutation({
    mutationFn: (newContent: string) => api.updateArchitectureDoc(company.id, newContent),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["architecture-doc", company.id] })
      setIsEditing(false)
      setHasUnsavedChanges(false)
    },
  })

  // Initialize content when doc loads
  useEffect(() => {
    if (doc) {
      setContent(doc.content)
    }
  }, [doc])

  // Default to edit mode if no doc exists
  useEffect(() => {
    if (!isLoading && !doc) {
      setIsEditing(true)
    }
  }, [isLoading, doc])

  // Warn on navigation with unsaved changes
  useEffect(() => {
    const handleBeforeUnload = (e: BeforeUnloadEvent) => {
      if (hasUnsavedChanges) {
        e.preventDefault()
        e.returnValue = ""
      }
    }
    window.addEventListener("beforeunload", handleBeforeUnload)
    return () => window.removeEventListener("beforeunload", handleBeforeUnload)
  }, [hasUnsavedChanges])

  const handleContentChange = (value: string) => {
    setContent(value)
    setHasUnsavedChanges(value !== (doc?.content ?? ""))
  }

  const handleSave = () => {
    mutation.mutate(content)
  }

  const handleCancel = () => {
    setContent(doc?.content ?? "")
    setIsEditing(false)
    setHasUnsavedChanges(false)
  }

  if (isLoading) {
    return (
      <div className="flex items-center justify-center py-12">
        <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
      </div>
    )
  }

  return (
    <div className="space-y-4">
      {/* Toolbar */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Button
            variant={isEditing ? "default" : "outline"}
            size="sm"
            onClick={() => setIsEditing(true)}
            disabled={isEditing}
          >
            <Edit className="h-4 w-4 mr-1" />
            Edit
          </Button>
          <Button
            variant={!isEditing ? "default" : "outline"}
            size="sm"
            onClick={() => setIsEditing(false)}
            disabled={!isEditing || !doc}
          >
            <Eye className="h-4 w-4 mr-1" />
            Preview
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => setHistoryOpen(true)}
          >
            <History className="h-4 w-4 mr-1" />
            History
          </Button>
        </div>

        {isEditing && (
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={handleCancel}
              disabled={mutation.isPending}
            >
              <X className="h-4 w-4 mr-1" />
              Cancel
            </Button>
            <Button
              size="sm"
              onClick={handleSave}
              disabled={mutation.isPending || !hasUnsavedChanges}
            >
              {mutation.isPending ? (
                <Loader2 className="h-4 w-4 mr-1 animate-spin" />
              ) : (
                <Save className="h-4 w-4 mr-1" />
              )}
              Save
            </Button>
          </div>
        )}
      </div>

      {/* Content Area */}
      <div className="min-h-[400px] border rounded-lg">
        {isEditing ? (
          <MarkdownTextarea
            value={content}
            onChange={handleContentChange}
            className="w-full h-full min-h-[400px] p-4 font-mono text-sm bg-background resize-y rounded-lg focus-visible:ring-0"
            previewClassName="min-h-[180px]"
            editorLabel="Architecture markdown editor"
            placeholder="Enter architecture documentation in Markdown format...

Use --- to separate sections for better search indexing."
          />
        ) : (
          <div className="p-4">
            {content ? (
              <MarkdownRenderer allowHtml className="[&_img]:max-w-full [&_img]:rounded-md [&_img]:my-4">{content}</MarkdownRenderer>
            ) : (
              <p className="text-muted-foreground italic">
                No architecture document yet. Click Edit to create one.
              </p>
            )}
          </div>
        )}
      </div>

      {/* Metadata */}
      {doc?.updatedBy && (
        <p className="text-xs text-muted-foreground">
          Last updated: {new Date(doc.updatedAt).toLocaleDateString()} by {doc.updatedBy.name}
        </p>
      )}

      <VersionHistoryPanel<ArchitectureDocVersionDetail>
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        title="Architecture Doc History"
        listQueryKey={["architecture-doc-versions", company.id]}
        listQueryFn={() => api.listArchitectureDocVersions(company.id)}
        previewQueryKey={(v) => ["architecture-doc-version", company.id, v]}
        previewQueryFn={(v) => api.getArchitectureDocVersion(company.id, v)}
        renderPreview={(detail) => <MarkdownRenderer>{detail.content}</MarkdownRenderer>}
        onRevert={async (v) => {
          await api.revertArchitectureDocVersion(company.id, v)
        }}
        onAfterRevert={() => {
          queryClient.invalidateQueries({ queryKey: ["architecture-doc", company.id] })
        }}
      />
    </div>
  )
}
