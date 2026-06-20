import { useEffect } from 'react'
import { useEditor, EditorContent } from '@tiptap/react'
import StarterKit from '@tiptap/starter-kit'
import Link from '@tiptap/extension-link'
import Placeholder from '@tiptap/extension-placeholder'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  DropdownMenuSeparator,
} from '@/components/ui/dropdown-menu'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  Bold,
  Italic,
  Link as LinkIcon,
  List,
  ListOrdered,
  ChevronDown,
  Sparkles,
  Unlink,
} from 'lucide-react'
import { cn } from '@/lib/utils'

interface MergeField {
  label: string
  value: string
  icon?: React.ComponentType<{ className?: string }>
}

interface TiptapEditorProps {
  content: string
  onChange: (html: string) => void
  placeholder?: string
  mergeFields: MergeField[]
}

export function TiptapEditor({
  content,
  onChange,
  placeholder,
  mergeFields,
}: TiptapEditorProps) {
  const editor = useEditor({
    extensions: [
      StarterKit,
      Link.configure({ openOnClick: false }),
      Placeholder.configure({
        placeholder: placeholder || 'Write your email...',
      }),
    ],
    content,
    onUpdate: ({ editor }) => {
      onChange(editor.getHTML())
    },
    editorProps: {
      attributes: {
        class: 'focus:outline-none',
      },
    },
  })

  useEffect(() => {
    if (editor && content !== editor.getHTML()) {
      editor.commands.setContent(content)
    }
  }, [content, editor])

  if (!editor) return null

  const handleLinkToggle = () => {
    if (editor.isActive('link')) {
      editor.chain().focus().unsetLink().run()
      return
    }

    const url = window.prompt('Enter URL:')
    if (!url) return

    editor.chain().focus().setLink({ href: url }).run()
  }

  const handleInsertMergeField = (value: string) => {
    editor.chain().focus().insertContent(value).run()
  }

  const ToolbarButton = ({
    onClick,
    isActive,
    icon: Icon,
    label,
  }: {
    onClick: () => void
    isActive?: boolean
    icon: React.ComponentType<{ className?: string }>
    label: string
  }) => (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          onClick={onClick}
          className={cn(
            'h-8 w-8 rounded-md flex items-center justify-center transition-all duration-150',
            isActive
              ? 'bg-primary/15 text-primary'
              : 'text-muted-foreground hover:text-foreground hover:bg-accent',
          )}
          aria-label={label}
        >
          <Icon className="h-4 w-4" />
        </button>
      </TooltipTrigger>
      <TooltipContent side="bottom" className="text-xs">
        {label}
      </TooltipContent>
    </Tooltip>
  )

  return (
    <div className="rounded-xl border border-border/50 overflow-hidden bg-background/50 transition-all duration-200 focus-within:border-primary/50 focus-within:ring-1 focus-within:ring-primary/20">
      {/* Toolbar */}
      <div className="flex items-center gap-0.5 px-2 py-1.5 border-b border-border/50 bg-muted/30">
        {/* Text formatting group */}
        <div className="flex items-center gap-0.5 pr-2 mr-2 border-r border-border/50">
          <ToolbarButton
            onClick={() => editor.chain().focus().toggleBold().run()}
            isActive={editor.isActive('bold')}
            icon={Bold}
            label="Bold"
          />
          <ToolbarButton
            onClick={() => editor.chain().focus().toggleItalic().run()}
            isActive={editor.isActive('italic')}
            icon={Italic}
            label="Italic"
          />
        </div>

        {/* Link group */}
        <div className="flex items-center gap-0.5 pr-2 mr-2 border-r border-border/50">
          <ToolbarButton
            onClick={handleLinkToggle}
            isActive={editor.isActive('link')}
            icon={editor.isActive('link') ? Unlink : LinkIcon}
            label={editor.isActive('link') ? 'Remove link' : 'Add link'}
          />
        </div>

        {/* List group */}
        <div className="flex items-center gap-0.5 pr-2 mr-2 border-r border-border/50">
          <ToolbarButton
            onClick={() => editor.chain().focus().toggleBulletList().run()}
            isActive={editor.isActive('bulletList')}
            icon={List}
            label="Bullet list"
          />
          <ToolbarButton
            onClick={() => editor.chain().focus().toggleOrderedList().run()}
            isActive={editor.isActive('orderedList')}
            icon={ListOrdered}
            label="Numbered list"
          />
        </div>

        {/* Merge fields */}
        {mergeFields.length > 0 && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="inline-flex items-center gap-1.5 h-8 px-2.5 rounded-md text-xs font-medium text-muted-foreground hover:text-foreground hover:bg-accent transition-colors"
              >
                <Sparkles className="h-3.5 w-3.5 text-primary" />
                <span className="hidden sm:inline">Merge Field</span>
                <ChevronDown className="h-3 w-3 opacity-50" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-52">
              <div className="px-2 py-1.5 text-xs font-medium text-muted-foreground">
                Insert personalization
              </div>
              <DropdownMenuSeparator />
              {mergeFields.map((field) => (
                <DropdownMenuItem
                  key={field.value}
                  onClick={() => handleInsertMergeField(field.value)}
                  className="gap-2"
                >
                  {field.icon && (
                    <field.icon className="h-3.5 w-3.5 text-muted-foreground" />
                  )}
                  <span className="flex-1">{field.label}</span>
                  <code className="text-[10px] font-mono text-muted-foreground bg-muted px-1.5 py-0.5 rounded">
                    {field.value.replace(/[{}]/g, '')}
                  </code>
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>

      {/* Editor area */}
      <EditorContent
        editor={editor}
        className={cn(
          'prose prose-sm max-w-none',
          // Container styling
          'min-h-[280px]',
          // ProseMirror element styling
          '[&_.ProseMirror]:min-h-[280px] [&_.ProseMirror]:px-4 [&_.ProseMirror]:py-3 [&_.ProseMirror]:outline-none',
          // Placeholder styling
          '[&_.ProseMirror_p.is-editor-empty:first-child::before]:text-muted-foreground/50',
          '[&_.ProseMirror_p.is-editor-empty:first-child::before]:content-[attr(data-placeholder)]',
          '[&_.ProseMirror_p.is-editor-empty:first-child::before]:float-left',
          '[&_.ProseMirror_p.is-editor-empty:first-child::before]:pointer-events-none',
          '[&_.ProseMirror_p.is-editor-empty:first-child::before]:h-0',
          // Link styling
          '[&_.ProseMirror_a]:text-primary [&_.ProseMirror_a]:underline [&_.ProseMirror_a]:underline-offset-2',
          // List styling
          '[&_.ProseMirror_ul]:list-disc [&_.ProseMirror_ul]:pl-6',
          '[&_.ProseMirror_ol]:list-decimal [&_.ProseMirror_ol]:pl-6',
        )}
      />
    </div>
  )
}
