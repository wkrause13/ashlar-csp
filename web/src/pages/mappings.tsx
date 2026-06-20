import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import { api } from '@/api/client'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ChevronRight } from 'lucide-react'

export function MappingsPage() {
  const navigate = useNavigate()
  const [selectedObject, setSelectedObject] = useState<string | null>(null)

  const { data: objects, isLoading } = useQuery({
    queryKey: ['objects'],
    queryFn: api.listObjects,
  })

  if (isLoading) {
    return <div className="text-muted-foreground">Loading...</div>
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-3xl font-bold tracking-tight">Field Mappings</h2>
        <p className="text-muted-foreground">
          Configure sync direction for each field in your Salesforce objects
        </p>
      </div>

      {objects && objects.length > 0 ? (
        <Tabs value={selectedObject || objects[0]?.name} onValueChange={setSelectedObject}>
          <TabsList className="mb-4">
            {objects.map((obj) => (
              <TabsTrigger key={obj.name} value={obj.name}>
                {obj.name}
                <Badge variant="secondary" className="ml-2">
                  {obj.fieldCount}
                </Badge>
              </TabsTrigger>
            ))}
          </TabsList>

          {objects.map((obj) => (
            <TabsContent key={obj.name} value={obj.name}>
              <Card>
                <CardHeader>
                  <div className="flex items-center justify-between">
                    <div>
                      <CardTitle>{obj.name}</CardTitle>
                      <CardDescription>
                        {obj.fieldCount} fields configured
                      </CardDescription>
                    </div>
                    <Button onClick={() => navigate(`/mappings/${obj.name}`)}>
                      Edit Fields
                      <ChevronRight className="ml-2 h-4 w-4" />
                    </Button>
                  </div>
                </CardHeader>
                <CardContent>
                  <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
                    {Object.entries(obj.directionCounts).map(([direction, count]) => (
                      <Card key={direction}>
                        <CardContent className="pt-6">
                          <div className="text-2xl font-bold">{count}</div>
                          <p className="text-xs text-muted-foreground">
                            {formatDirection(direction)}
                          </p>
                        </CardContent>
                      </Card>
                    ))}
                  </div>
                </CardContent>
              </Card>
            </TabsContent>
          ))}
        </Tabs>
      ) : (
        <Card>
          <CardContent className="pt-6">
            <p className="text-muted-foreground">No objects configured.</p>
          </CardContent>
        </Card>
      )}
    </div>
  )
}

function formatDirection(dir: string): string {
  switch (dir) {
    case 'receive':
      return 'SF → Local'
    case 'send':
      return 'Local → SF'
    case 'bidirectional':
      return 'Both Directions'
    case 'none':
      return 'Not Syncing'
    default:
      return dir
  }
}
