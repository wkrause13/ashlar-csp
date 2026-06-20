import { useState, useEffect, useMemo } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { Navigate } from 'react-router-dom'
import { api } from '@/api/client'
import { useAuth } from '@/context/AuthContext'
import type { AdminFieldMapping, SalesforceField, SyncDirection } from '@/api/types'
import { Card, CardContent } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Badge } from '@/components/ui/badge'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Switch } from '@/components/ui/switch'
import { Label } from '@/components/ui/label'
import { DirectionSelect } from '@/components/direction-select'
import { cn } from '@/lib/utils'
import { Search, Plus, Trash2, Edit2, Info, Loader2, AlertCircle, CheckCircle2, Check, ChevronsUpDown } from 'lucide-react'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip'

const SUPPORTED_OBJECTS = ['Account', 'Contact', 'Opportunity', 'Asset', 'OpportunityLineItem']

export function FieldMappingsPage() {
  const { isAdmin, isLoading: authLoading } = useAuth()
  const [selectedObject, setSelectedObject] = useState<string>(SUPPORTED_OBJECTS[0])
  const [search, setSearch] = useState('')
  const [isAddModalOpen, setIsAddModalOpen] = useState(false)
  const queryClient = useQueryClient()

  // Redirect non-admins
  if (!authLoading && !isAdmin) {
    return <Navigate to="/" replace />
  }

  const { data: mappings, isLoading: isLoadingMappings } = useQuery({
    queryKey: ['admin-field-mappings', selectedObject],
    queryFn: () => api.listAdminFieldMappings(selectedObject),
  })

  const { data: sfFields, isLoading: isLoadingSfFields, error: sfFieldsError, refetch: refetchSfFields } = useQuery({
    queryKey: ['sf-available-fields', selectedObject],
    queryFn: () => api.discoverSalesforceFields(selectedObject),
    enabled: isAddModalOpen,
    retry: 3,
    retryDelay: (attempt) => Math.min(1000 * 2 ** attempt, 10000),
  })

  const createMutation = useMutation({
    mutationFn: api.createAdminFieldMapping,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['admin-field-mappings', selectedObject] })
      setIsAddModalOpen(false)
    },
    onError: (error: Error) => {
      alert(`Error creating mapping: ${error.message}`)
    },
  })

  const updateMutation = useMutation({
    mutationFn: ({ id, data }: { id: string; data: any }) => api.updateAdminFieldMapping(id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['admin-field-mappings', selectedObject] })
    },
    onError: (error: Error) => {
      alert(`Error updating mapping: ${error.message}`)
    },
  })

  const deleteMutation = useMutation({
    mutationFn: api.deleteAdminFieldMapping,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['admin-field-mappings', selectedObject] })
    },
    onError: (error: Error) => {
      alert(`Error deleting mapping: ${error.message}`)
    },
  })

  const filteredMappings = mappings?.filter(
    (m) =>
      m.sfFieldName.toLowerCase().includes(search.toLowerCase()) ||
      m.localFieldName.toLowerCase().includes(search.toLowerCase()) ||
      (m.description?.toLowerCase().includes(search.toLowerCase()) ?? false)
  )

  const handleUpdateMapping = (id: string, updates: any) => {
    updateMutation.mutate({ id, data: updates })
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-3xl font-bold tracking-tight">Field Mappings</h2>
          <p className="text-muted-foreground">
            Manage platform and custom field mappings for Salesforce objects
          </p>
        </div>
        <Dialog open={isAddModalOpen} onOpenChange={setIsAddModalOpen}>
          <DialogTrigger asChild>
            <Button className="bg-violet-600 hover:bg-violet-700">
              <Plus className="mr-2 h-4 w-4" />
              Add Custom Mapping
            </Button>
          </DialogTrigger>
          <DialogContent className="sm:max-w-[500px]">
            <AddMappingModal
              objectName={selectedObject}
              sfFields={sfFields || []}
              isLoading={isLoadingSfFields}
              error={sfFieldsError?.message}
              onRetry={() => refetchSfFields()}
              onSubmit={(data) => createMutation.mutate(data)}
              isSubmitting={createMutation.isPending}
            />
          </DialogContent>
        </Dialog>
      </div>

      <Tabs value={selectedObject} onValueChange={setSelectedObject}>
        <TabsList className="bg-card border border-border/50 p-1">
          {SUPPORTED_OBJECTS.map((obj) => (
            <TabsTrigger 
              key={obj} 
              value={obj}
              className="data-[state=active]:bg-violet-500/10 data-[state=active]:text-violet-400"
            >
              {obj}
            </TabsTrigger>
          ))}
        </TabsList>

        <div className="mt-6 space-y-4">
          <div className="flex items-center justify-between gap-4">
            <div className="relative flex-1 max-w-sm">
              <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder="Search mappings..."
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                className="pl-9 bg-card/50 border-border/50"
              />
            </div>
            <div className="flex items-center gap-2 text-xs text-muted-foreground bg-card/50 px-3 py-1.5 rounded-full border border-border/50">
              <Info className="h-3.5 w-3.5 text-blue-400" />
              Max 200 custom fields per object
            </div>
          </div>

          <Card className="glass-card border-border/50">
            <CardContent className="p-0">
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent border-border/50">
                    <TableHead className="w-[200px]">Salesforce Field</TableHead>
                    <TableHead className="w-[200px]">Local Field</TableHead>
                    <TableHead className="w-[150px]">Direction</TableHead>
                    <TableHead>Type</TableHead>
                    <TableHead className="text-center">Searchable</TableHead>
                    <TableHead className="text-right">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {isLoadingMappings ? (
                    <TableRow>
                      <TableCell colSpan={6} className="h-32 text-center">
                        <Loader2 className="h-6 w-6 animate-spin mx-auto text-muted-foreground" />
                      </TableCell>
                    </TableRow>
                  ) : filteredMappings?.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={6} className="h-32 text-center text-muted-foreground">
                        No mappings found.
                      </TableCell>
                    </TableRow>
                  ) : (
                    filteredMappings?.map((mapping) => (
                      <TableRow key={mapping.id} className="group border-border/50">
                        <TableCell>
                          <div className="flex flex-col">
                            <span className="font-mono text-sm font-medium">{mapping.sfFieldName}</span>
                            {!mapping.isCustom && (
                              <span className="text-[10px] uppercase tracking-wider text-violet-400 font-semibold">Platform</span>
                            )}
                            {mapping.isCustom && (
                              <span className="text-[10px] uppercase tracking-wider text-blue-400 font-semibold">Custom</span>
                            )}
                          </div>
                        </TableCell>
                        <TableCell>
                          <span className="font-mono text-sm text-muted-foreground">{mapping.localFieldName}</span>
                        </TableCell>
                        <TableCell>
                          <DirectionSelect
                            value={mapping.direction}
                            onValueChange={(dir) => handleUpdateMapping(mapping.id, { direction: dir })}
                            className="h-8 text-xs w-full"
                          />
                        </TableCell>
                        <TableCell>
                          <Badge variant="outline" className="font-mono text-[10px] uppercase">
                            {mapping.sfFieldType || 'string'}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-center">
                          <div className="flex flex-col items-center gap-1">
                            <Switch 
                              checked={mapping.isSearchable} 
                              onCheckedChange={(checked) => handleUpdateMapping(mapping.id, { isSearchable: checked })}
                              disabled={!mapping.isCustom}
                            />
                            {mapping.isSearchable && (
                              <IndexStatusBadge status={mapping.indexStatus} error={mapping.lastIndexError} />
                            )}
                          </div>
                        </TableCell>
                        <TableCell className="text-right">
                          <div className="flex justify-end gap-1">
                            <Dialog>
                              <DialogTrigger asChild>
                                <Button variant="ghost" size="icon" className="h-8 w-8 text-muted-foreground hover:text-foreground">
                                  <Edit2 className="h-4 w-4" />
                                </Button>
                              </DialogTrigger>
                              <DialogContent>
                                <EditMappingModal 
                                  mapping={mapping} 
                                  onSubmit={(data) => updateMutation.mutate({ id: mapping.id, data })}
                                  isSubmitting={updateMutation.isPending}
                                />
                              </DialogContent>
                            </Dialog>
                            
                            {mapping.isCustom ? (
                              <Button 
                                variant="ghost" 
                                size="icon" 
                                className="h-8 w-8 text-muted-foreground hover:text-red-400"
                                onClick={() => {
                                  if (confirm('Are you sure you want to delete this mapping? Local data for this field will remain but will no longer sync.')) {
                                    deleteMutation.mutate(mapping.id)
                                  }
                                }}
                              >
                                <Trash2 className="h-4 w-4" />
                              </Button>
                            ) : (
                              <div className="w-8" />
                            )}
                          </div>
                        </TableCell>
                      </TableRow>
                    ))
                  )}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </div>
      </Tabs>
    </div>
  )
}

function IndexStatusBadge({ status, error }: { status: string, error: string | null }) {
  const content = (
    <div className="flex items-center gap-1 mt-1">
      {status === 'creating' && <Loader2 className="h-3 w-3 animate-spin text-blue-400" />}
      {status === 'ready' && <CheckCircle2 className="h-3 w-3 text-green-400" />}
      {status === 'error' && <AlertCircle className="h-3 w-3 text-red-400" />}
      {status === 'dropping' && <Loader2 className="h-3 w-3 animate-spin text-orange-400" />}
      {status === 'pending' && <div className="h-2 w-2 rounded-full bg-gray-400" />}
      <span className="text-[9px] uppercase font-bold tracking-tight opacity-70">{status}</span>
    </div>
  )

  if (status === 'error' && error) {
    return (
      <TooltipProvider>
        <Tooltip>
          <TooltipTrigger>{content}</TooltipTrigger>
          <TooltipContent className="bg-red-950 text-red-200 border-red-900 max-w-xs">
            <p className="text-[10px] font-mono">{error}</p>
          </TooltipContent>
        </Tooltip>
      </TooltipProvider>
    )
  }

  return content
}

interface AddMappingModalProps {
  objectName: string
  sfFields: SalesforceField[]
  isLoading: boolean
  error?: string
  onRetry: () => void
  onSubmit: (data: any) => void
  isSubmitting: boolean
}

function AddMappingModal({ objectName, sfFields, isLoading, error, onRetry, onSubmit, isSubmitting }: AddMappingModalProps) {
  const [formData, setFormData] = useState({
    objectName: objectName,
    sfFieldName: '',
    localFieldName: '',
    direction: 'receive' as SyncDirection,
    isSearchable: false,
    isCustom: false,
    description: ''
  })

  // Auto-generate local field name from SF name and detect custom fields
  useEffect(() => {
    if (formData.sfFieldName) {
      const isCustom = formData.sfFieldName.endsWith('__c')
      
      const updates: any = { isCustom }
      
      if (!formData.localFieldName) {
        const local = formData.sfFieldName
          .replace(/__c$/, '')
          .replace(/([A-Z])/g, '_$1')
          .toLowerCase()
          .replace(/^_/, '')
        updates.localFieldName = local
      }
      
      setFormData(prev => ({ ...prev, ...updates }))
    }
  }, [formData.sfFieldName])

  const [sfFieldOpen, setSfFieldOpen] = useState(false)
  const selectedSfField = sfFields.find(f => f.name === formData.sfFieldName)

  const sortedSfFields = useMemo(
    () => [...sfFields].sort((a, b) => a.label.localeCompare(b.label)),
    [sfFields]
  )

  return (
    <>
      <DialogHeader>
        <DialogTitle>Add Custom Mapping</DialogTitle>
        <DialogDescription>
          Map an additional Salesforce field to the {objectName} object.
        </DialogDescription>
      </DialogHeader>

      <div className="grid gap-4 py-4">
        <div className="grid gap-2">
          <Label htmlFor="sf_field">Salesforce Field</Label>
          <Popover open={sfFieldOpen} onOpenChange={setSfFieldOpen}>
            <PopoverTrigger asChild>
              <Button
                variant="outline"
                role="combobox"
                aria-expanded={sfFieldOpen}
                className="w-full justify-between bg-card/50 font-normal"
              >
                {isLoading
                  ? "Loading fields..."
                  : selectedSfField
                    ? `${selectedSfField.label} (${selectedSfField.name})`
                    : "Select a field"}
                <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
              </Button>
            </PopoverTrigger>
            <PopoverContent className="w-[--radix-popover-trigger-width] p-0" align="start">
              <Command>
                <CommandInput placeholder="Search fields..." />
                <CommandList onWheel={(e) => e.stopPropagation()}>
                  <CommandEmpty>No field found.</CommandEmpty>
                  <CommandGroup>
                    {sortedSfFields.map(field => (
                      <CommandItem
                        key={field.name}
                        value={`${field.label} (${field.name})`}
                        onSelect={() => {
                          setFormData(prev => ({ ...prev, sfFieldName: field.name }))
                          setSfFieldOpen(false)
                        }}
                      >
                        <Check
                          className={cn(
                            "mr-2 h-4 w-4",
                            formData.sfFieldName === field.name ? "opacity-100" : "opacity-0"
                          )}
                        />
                        {field.label} ({field.name})
                      </CommandItem>
                    ))}
                  </CommandGroup>
                </CommandList>
              </Command>
            </PopoverContent>
          </Popover>
          {selectedSfField && (
            <p className="text-[10px] text-muted-foreground flex items-center gap-1 mt-1">
              <Info className="h-3 w-3" />
              Type: {selectedSfField.type} | Updateable: {selectedSfField.isUpdateable ? 'Yes' : 'No'}
            </p>
          )}
          {error && !isLoading && (
            <div className="flex items-center gap-2 mt-1 text-xs text-red-400">
              <AlertCircle className="h-3.5 w-3.5 shrink-0" />
              <span className="flex-1">Failed to load fields: {error}</span>
              <Button variant="ghost" size="sm" className="h-6 px-2 text-xs text-red-400 hover:text-red-300" onClick={onRetry}>
                Retry
              </Button>
            </div>
          )}
        </div>

        <div className="grid gap-2">
          <Label htmlFor="local_field">Local Field Name</Label>
          <Input 
            id="local_field" 
            value={formData.localFieldName}
            onChange={(e) => setFormData(prev => ({ ...prev, localFieldName: e.target.value }))}
            placeholder="e.g. support_tier"
            className="bg-card/50"
          />
          <p className="text-[10px] text-muted-foreground">
            This will be the key in the <code className="bg-muted px-1 rounded text-[9px]">custom_fields</code> JSON block.
          </p>
        </div>

        <div className="grid gap-2">
          <Label>Sync Direction</Label>
          <DirectionSelect 
            value={formData.direction} 
            onValueChange={(val) => setFormData(prev => ({ ...prev, direction: val }))}
            className="w-full"
          />
        </div>

        <div className="flex items-center justify-between rounded-lg border border-border/50 p-3 bg-card/30">
          <div className="space-y-0.5">
            <Label>Searchable</Label>
            <p className="text-[10px] text-muted-foreground">
              Create a database index for this field (Phase 7)
            </p>
          </div>
          <Switch 
            checked={formData.isSearchable}
            onCheckedChange={(val) => setFormData(prev => ({ ...prev, isSearchable: val }))}
          />
        </div>

        <div className="grid gap-2">
          <Label htmlFor="description">Description</Label>
          <Input 
            id="description" 
            value={formData.description}
            onChange={(e) => setFormData(prev => ({ ...prev, description: e.target.value }))}
            placeholder="What is this field used for?"
            className="bg-card/50"
          />
        </div>
      </div>

      <DialogFooter>
        <Button 
          onClick={() => onSubmit(formData)} 
          className="bg-violet-600 hover:bg-violet-700"
          disabled={!formData.sfFieldName || !formData.localFieldName || isSubmitting}
        >
          {isSubmitting && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          Create Mapping
        </Button>
      </DialogFooter>
    </>
  )
}

interface EditMappingModalProps {
  mapping: AdminFieldMapping
  onSubmit: (data: any) => void
  isSubmitting: boolean
}

function EditMappingModal({ mapping, onSubmit, isSubmitting }: EditMappingModalProps) {
  const [formData, setFormData] = useState({
    direction: mapping.direction,
    description: mapping.description || '',
    isSearchable: mapping.isSearchable
  })

  return (
    <>
      <DialogHeader>
        <DialogTitle>Edit Mapping</DialogTitle>
        <DialogDescription>
          Updating mapping for <code className="bg-muted px-1 rounded text-[11px]">{mapping.sfFieldName}</code>
        </DialogDescription>
      </DialogHeader>
      
      <div className="grid gap-4 py-4">
        <div className="grid gap-2">
          <Label>Sync Direction</Label>
          <DirectionSelect 
            value={formData.direction} 
            onValueChange={(val) => setFormData(prev => ({ ...prev, direction: val }))}
            className="w-full"
          />
        </div>

        <div className="flex items-center justify-between rounded-lg border border-border/50 p-3 bg-card/30">
          <div className="space-y-0.5">
            <Label>Searchable</Label>
            <p className="text-[10px] text-muted-foreground">
              Update database index for this field
            </p>
          </div>
          <Switch 
            checked={formData.isSearchable}
            onCheckedChange={(val) => setFormData(prev => ({ ...prev, isSearchable: val }))}
            disabled={!mapping.isCustom}
          />
        </div>

        <div className="grid gap-2">
          <Label htmlFor="edit_description">Description</Label>
          <Input 
            id="edit_description" 
            value={formData.description}
            onChange={(e) => setFormData(prev => ({ ...prev, description: e.target.value }))}
            className="bg-card/50"
          />
        </div>
      </div>

      <DialogFooter>
        <Button 
          onClick={() => onSubmit(formData)} 
          className="bg-violet-600 hover:bg-violet-700"
          disabled={isSubmitting}
        >
          {isSubmitting && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          Save Changes
        </Button>
      </DialogFooter>
    </>
  )
}
