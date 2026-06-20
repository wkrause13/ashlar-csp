import { useState } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { FieldMapping, SyncDirection } from '@/api/types'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { DirectionBadge } from '@/components/direction-badge'
import { DirectionSelect } from '@/components/direction-select'
import { ArrowLeft, Search, Save, X } from 'lucide-react'

export function ObjectFieldsPage() {
  const { objectName } = useParams<{ objectName: string }>()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [search, setSearch] = useState('')
  const [editingField, setEditingField] = useState<string | null>(null)
  const [editValues, setEditValues] = useState<{ direction?: SyncDirection; description?: string }>({})

  const { data: fields, isLoading } = useQuery({
    queryKey: ['fields', objectName],
    queryFn: () => api.listFields(objectName!),
    enabled: !!objectName,
  })

  const updateMutation = useMutation({
    mutationFn: ({ fieldName, data }: { fieldName: string; data: { direction?: SyncDirection; description?: string } }) =>
      api.updateField(objectName!, fieldName, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['fields', objectName] })
      queryClient.invalidateQueries({ queryKey: ['objects'] })
      setEditingField(null)
      setEditValues({})
    },
  })

  const filteredFields = fields?.filter(
    (field) =>
      field.sfFieldName.toLowerCase().includes(search.toLowerCase()) ||
      field.localFieldName.toLowerCase().includes(search.toLowerCase()) ||
      (field.description?.toLowerCase().includes(search.toLowerCase()) ?? false)
  )

  const startEditing = (field: FieldMapping) => {
    setEditingField(field.sfFieldName)
    setEditValues({
      direction: field.direction,
      description: field.description ?? '',
    })
  }

  const cancelEditing = () => {
    setEditingField(null)
    setEditValues({})
  }

  const saveEditing = (fieldName: string) => {
    updateMutation.mutate({ fieldName, data: editValues })
  }

  if (isLoading) {
    return <div className="text-muted-foreground">Loading...</div>
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-4">
        <Button variant="ghost" size="icon" onClick={() => navigate('/mappings')}>
          <ArrowLeft className="h-4 w-4" />
        </Button>
        <div>
          <h2 className="text-3xl font-bold tracking-tight">{objectName} Fields</h2>
          <p className="text-muted-foreground">
            Configure sync direction for each field
          </p>
        </div>
      </div>

      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle>Field Mappings</CardTitle>
              <CardDescription>
                {filteredFields?.length ?? 0} of {fields?.length ?? 0} fields
              </CardDescription>
            </div>
            <div className="relative w-72">
              <Search className="absolute left-2 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder="Search fields..."
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                className="pl-8"
              />
            </div>
          </div>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Salesforce Field</TableHead>
                <TableHead>Local Field</TableHead>
                <TableHead>Direction</TableHead>
                <TableHead>Description</TableHead>
                <TableHead className="w-[100px]">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filteredFields?.map((field) => (
                <TableRow key={field.id}>
                  <TableCell className="font-mono text-sm">{field.sfFieldName}</TableCell>
                  <TableCell className="font-mono text-sm">{field.localFieldName}</TableCell>
                  <TableCell>
                    {editingField === field.sfFieldName ? (
                      <DirectionSelect
                        value={editValues.direction ?? field.direction}
                        onValueChange={(value) => setEditValues((prev) => ({ ...prev, direction: value }))}
                      />
                    ) : (
                      <DirectionBadge direction={field.direction} />
                    )}
                  </TableCell>
                  <TableCell>
                    {editingField === field.sfFieldName ? (
                      <Input
                        value={editValues.description ?? ''}
                        onChange={(e) => setEditValues((prev) => ({ ...prev, description: e.target.value }))}
                        placeholder="Add description..."
                        className="max-w-xs"
                      />
                    ) : (
                      <span className="text-muted-foreground text-sm">
                        {field.description || '-'}
                      </span>
                    )}
                  </TableCell>
                  <TableCell>
                    {editingField === field.sfFieldName ? (
                      <div className="flex gap-1">
                        <Button
                          size="icon"
                          variant="ghost"
                          onClick={() => saveEditing(field.sfFieldName)}
                          disabled={updateMutation.isPending}
                        >
                          <Save className="h-4 w-4" />
                        </Button>
                        <Button size="icon" variant="ghost" onClick={cancelEditing}>
                          <X className="h-4 w-4" />
                        </Button>
                      </div>
                    ) : (
                      <Button size="sm" variant="ghost" onClick={() => startEditing(field)}>
                        Edit
                      </Button>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </div>
  )
}
