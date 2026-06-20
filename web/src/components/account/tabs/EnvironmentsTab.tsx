import { useState } from "react"
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { Card, CardContent } from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  Plus,
  Cloud,
  Server,
  Box,
  ChevronDown,
  ChevronRight,
  Trash2,
  Loader2,
  Sparkles,
  Shield,
  X,
  Pencil,
  Check,
  Layers,
  Container,
  ChevronsUpDown,
  AlertTriangle,
  History,
} from "lucide-react"
import { cn } from "@/lib/utils"
import { useAccountContext } from "../AccountLayout"
import { api } from "@/api/client"
import { SuggestionCard } from "../SuggestionCard"
import { VersionHistoryPanel } from "@/components/account/VersionHistoryPanel"
import type {
  AccountEnvironment,
  EnvironmentProduct,
  EnvironmentCluster,
  EnvironmentFeatureUsage,
  EnvironmentSuggestion,
  EnvironmentVersionDetail,
  CreateEnvironmentRequest,
  UpdateEnvironmentRequest,
  CreateClusterRequest,
  CreateProductRequest,
  UpdateProductRequest,
} from "@/api/types"

const CLOUD_PROVIDERS = ["AWS", "Azure", "GCP", "Oracle", "On-Prem"]
const PLATFORMS = ["EKS", "GKE", "AKS", "OpenShift"]
const K8S_VERSION_RE = /^1\.\d{2}$/
const isValidK8sVersion = (v: string) => !v.trim() || K8S_VERSION_RE.test(v.trim())

// ---------------------------------------------------------------------------
// PresetSelect – dropdown with preset options + custom input
// ---------------------------------------------------------------------------

function PresetSelect({
  value,
  onChange,
  options,
  placeholder,
  id,
}: {
  value: string
  onChange: (value: string) => void
  options: string[]
  placeholder: string
  id?: string
}) {
  const [open, setOpen] = useState(false)
  const [custom, setCustom] = useState("")

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          id={id}
          variant="outline"
          role="combobox"
          aria-expanded={open}
          className={cn(
            "w-full justify-between font-normal",
            !value && "text-muted-foreground"
          )}
        >
          {value || placeholder}
          <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[--radix-popover-trigger-width] p-1" align="start">
        {options.map((option) => (
          <button
            key={option}
            className={cn(
              "flex w-full items-center rounded-sm px-2 py-1.5 text-sm hover:bg-accent",
              value === option && "bg-accent"
            )}
            onClick={() => {
              onChange(option)
              setOpen(false)
            }}
          >
            <Check
              className={cn(
                "mr-2 h-4 w-4",
                value === option ? "opacity-100" : "opacity-0"
              )}
            />
            {option}
          </button>
        ))}
        <div className="border-t mt-1 pt-1 px-1 pb-1">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (custom.trim()) {
                onChange(custom.trim())
                setCustom("")
                setOpen(false)
              }
            }}
            className="flex gap-1"
          >
            <Input
              placeholder="Other..."
              value={custom}
              onChange={(e) => setCustom(e.target.value)}
              className="h-8 text-sm"
            />
            <Button
              type="submit"
              size="sm"
              variant="ghost"
              className="h-8 px-2 shrink-0"
              disabled={!custom.trim()}
            >
              <Plus className="h-4 w-4" />
            </Button>
          </form>
        </div>
      </PopoverContent>
    </Popover>
  )
}

// ---------------------------------------------------------------------------
// Summary bar – aggregate stats across all environments
// ---------------------------------------------------------------------------

function EnvironmentSummary({
  environments,
}: {
  environments: AccountEnvironment[]
}) {
  const totalClusters = environments.reduce(
    (sum, e) => sum + e.clusters.length,
    0
  )
  const allClusters = environments.flatMap((e) => e.clusters)
  const totalNodes = allClusters.reduce((sum, c) => sum + (c.nodeCount ?? 0), 0)
  const totalProxies = allClusters.reduce(
    (sum, c) =>
      sum + (c.sidecarCount ?? 0) + (c.gatewayCount ?? 0) + (c.ztunnelCount ?? 0),
    0
  )
  const totalCpuCores = allClusters.reduce((sum, c) => sum + (c.cpuCores ?? 0), 0)
  const totalMemoryGiB = allClusters.reduce((sum, c) => sum + (c.memoryGiB ?? 0), 0)
  const totalPods = allClusters.reduce((sum, c) => sum + (c.podCount ?? 0), 0)
  const clusterNamespaceTotal = allClusters.reduce(
    (sum, c) => sum + (c.namespaceCount ?? 0),
    0
  )
  const anyClusterNamespaces = allClusters.some((c) => c.namespaceCount != null)
  const envNamespaceTotal = environments.reduce(
    (sum, e) => sum + (e.namespaceCount ?? 0),
    0
  )
  const totalNamespaces = anyClusterNamespaces
    ? clusterNamespaceTotal
    : envNamespaceTotal
  const allProducts = environments.flatMap((e) => e.products)
  const uniqueProducts = new Set(allProducts.map((p) => p.productName))
  const prodCount = environments.filter((e) => e.isProduction).length
  const nonProdCount = environments.length - prodCount
  const totalServices = environments.reduce((sum, e) => sum + (e.serviceCount ?? 0), 0)
  const totalWorkspaces = environments.reduce((sum, e) => sum + (e.workspaceCount ?? 0), 0)

  const formatMemory = (gib: number) =>
    gib >= 1024 ? `${(gib / 1024).toFixed(1)} TiB` : `${gib} GiB`

  const clusterDetail = [
    totalNodes > 0 ? `${totalNodes} nodes` : null,
    totalCpuCores > 0 ? `${totalCpuCores} CPU cores` : null,
    totalMemoryGiB > 0 ? formatMemory(totalMemoryGiB) : null,
  ]
    .filter(Boolean)
    .join(" · ")

  const scaleDetail = [
    totalServices > 0 ? `${totalServices.toLocaleString()} services` : null,
    totalPods > 0 ? `${totalPods.toLocaleString()} pods` : null,
    totalNamespaces > 0 ? `${totalNamespaces} namespaces` : null,
    totalWorkspaces > 0 ? `${totalWorkspaces} workspaces` : null,
    totalProxies > 0 ? `${totalProxies} proxies` : null,
  ]
    .filter(Boolean)
    .join(" · ")

  const stats = [
    {
      label: "Environments",
      value: environments.length,
      detail: `${prodCount} prod · ${nonProdCount} non-prod`,
      icon: <Layers className="h-4 w-4" />,
    },
    {
      label: "Clusters",
      value: totalClusters,
      detail: clusterDetail || undefined,
      icon: <Container className="h-4 w-4" />,
    },
    {
      label: "Products",
      value: uniqueProducts.size,
      detail: scaleDetail || `${allProducts.length} total deployments`,
      icon: <Box className="h-4 w-4" />,
    },
  ]

  return (
    <div className="grid grid-cols-3 gap-3">
      {stats.map((s) => (
        <div
          key={s.label}
          className="flex items-center gap-3 rounded-lg border bg-card px-4 py-3"
        >
          <div className="text-muted-foreground">{s.icon}</div>
          <div>
            <div className="flex items-baseline gap-1.5">
              <span className="text-xl font-semibold tabular-nums">
                {s.value}
              </span>
              <span className="text-xs text-muted-foreground">{s.label}</span>
            </div>
            {s.detail && (
              <p className="text-[11px] text-muted-foreground">{s.detail}</p>
            )}
          </div>
        </div>
      ))}
    </div>
  )
}

// ---------------------------------------------------------------------------
// AddClusterForm – inline form for adding a cluster to an environment
// ---------------------------------------------------------------------------

function AddClusterForm({
  envId,
  onDone,
}: {
  envId: string
  onDone: () => void
}) {
  const queryClient = useQueryClient()
  const { company } = useAccountContext()
  const [name, setName] = useState("")
  const [region, setRegion] = useState("")
  const [k8sVersion, setK8sVersion] = useState("")
  const [nodeCount, setNodeCount] = useState("")
  const [cpuCores, setCpuCores] = useState("")
  const [memoryGiB, setMemoryGiB] = useState("")
  const [podCount, setPodCount] = useState("")
  const [namespaceCount, setNamespaceCount] = useState("")
  const [callVolume, setCallVolume] = useState("")

  const createMutation = useMutation({
    mutationFn: (data: CreateClusterRequest) =>
      api.createCluster(envId, data),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
      onDone()
    },
  })

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!name.trim()) return
    const data: CreateClusterRequest = { name: name.trim() }
    if (region.trim()) data.region = region.trim()
    if (k8sVersion.trim()) data.kubernetesVersion = k8sVersion.trim()
    const parseIntField = (s: string): number | undefined => {
      if (!s.trim()) return undefined
      const n = parseInt(s.trim(), 10)
      return isNaN(n) ? undefined : n
    }
    const nc = parseIntField(nodeCount)
    if (nc !== undefined) data.nodeCount = nc
    const cpu = parseIntField(cpuCores)
    if (cpu !== undefined) data.cpuCores = cpu
    const mem = parseIntField(memoryGiB)
    if (mem !== undefined) data.memoryGiB = mem
    const pods = parseIntField(podCount)
    if (pods !== undefined) data.podCount = pods
    const ns = parseIntField(namespaceCount)
    if (ns !== undefined) data.namespaceCount = ns
    if (callVolume.trim()) data.callVolumeEstimate = callVolume.trim()
    createMutation.mutate(data)
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="mt-2 rounded-md border border-dashed border-muted-foreground/30 p-3 space-y-2"
    >
      <div className="grid grid-cols-2 gap-2">
        <Input
          placeholder="Cluster name *"
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="h-8 text-xs"
          autoFocus
        />
        <Input
          placeholder="Region (e.g. us-east-1)"
          value={region}
          onChange={(e) => setRegion(e.target.value)}
          className="h-8 text-xs"
        />
        <div>
          <Input
            placeholder="K8s version (e.g. 1.28)"
            value={k8sVersion}
            onChange={(e) => setK8sVersion(e.target.value)}
            className={cn("h-8 text-xs", k8sVersion && !isValidK8sVersion(k8sVersion) && "border-destructive")}
          />
          {k8sVersion && !isValidK8sVersion(k8sVersion) && (
            <p className="text-[10px] text-destructive mt-0.5">Format: 1.XX (e.g. 1.28)</p>
          )}
        </div>
        <Input
          placeholder="Node count"
          type="number"
          value={nodeCount}
          onChange={(e) => setNodeCount(e.target.value)}
          className="h-8 text-xs"
        />
        <Input
          placeholder="CPU cores"
          type="number"
          value={cpuCores}
          onChange={(e) => setCpuCores(e.target.value)}
          className="h-8 text-xs"
        />
        <Input
          placeholder="Memory (GiB)"
          type="number"
          value={memoryGiB}
          onChange={(e) => setMemoryGiB(e.target.value)}
          className="h-8 text-xs"
        />
        <Input
          placeholder="Pod count"
          type="number"
          value={podCount}
          onChange={(e) => setPodCount(e.target.value)}
          className="h-8 text-xs"
        />
        <Input
          placeholder="Namespace count"
          type="number"
          value={namespaceCount}
          onChange={(e) => setNamespaceCount(e.target.value)}
          className="h-8 text-xs"
        />
        <Input
          placeholder="Call volume (e.g. ~7-8k RPS)"
          value={callVolume}
          onChange={(e) => setCallVolume(e.target.value)}
          className="h-8 text-xs"
        />
      </div>
      <div className="flex items-center gap-2">
        <Button
          type="submit"
          size="sm"
          className="h-7 text-xs"
          disabled={!name.trim() || !isValidK8sVersion(k8sVersion) || createMutation.isPending}
        >
          {createMutation.isPending ? (
            <Loader2 className="h-3 w-3 mr-1 animate-spin" />
          ) : (
            <Plus className="h-3 w-3 mr-1" />
          )}
          Add Cluster
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-7 text-xs"
          onClick={onDone}
        >
          Cancel
        </Button>
      </div>
    </form>
  )
}

// ---------------------------------------------------------------------------
// AddProductForm – inline form for adding a product to an environment
// ---------------------------------------------------------------------------

function AddProductForm({
  envId,
  onDone,
}: {
  envId: string
  onDone: () => void
}) {
  const queryClient = useQueryClient()
  const { company } = useAccountContext()
  const [productName, setProductName] = useState("")
  const [productVersion, setProductVersion] = useState("")
  const [distribution, setDistribution] = useState("")

  const createMutation = useMutation({
    mutationFn: (data: CreateProductRequest) =>
      api.createProduct(envId, data),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
      onDone()
    },
  })

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!productName.trim()) return
    const data: CreateProductRequest = {
      productName: productName.trim(),
    }
    if (productVersion.trim()) data.productVersion = productVersion.trim()
    if (distribution.trim()) data.distribution = distribution.trim()
    createMutation.mutate(data)
  }

  return (
    <form
      onSubmit={handleSubmit}
      className="mt-2 rounded-md border border-dashed border-muted-foreground/30 p-3 space-y-2"
    >
      <div className="grid grid-cols-3 gap-2">
        <Input
          placeholder="Product name *"
          value={productName}
          onChange={(e) => setProductName(e.target.value)}
          className="h-8 text-xs"
          autoFocus
        />
        <Input
          placeholder="Version (e.g. 2.9.1)"
          value={productVersion}
          onChange={(e) => setProductVersion(e.target.value)}
          className="h-8 text-xs"
        />
        <Input
          placeholder="Distribution (e.g. Solo)"
          value={distribution}
          onChange={(e) => setDistribution(e.target.value)}
          className="h-8 text-xs"
        />
      </div>
      <div className="flex items-center gap-2">
        <Button
          type="submit"
          size="sm"
          className="h-7 text-xs"
          disabled={!productName.trim() || createMutation.isPending}
        >
          {createMutation.isPending ? (
            <Loader2 className="h-3 w-3 mr-1 animate-spin" />
          ) : (
            <Plus className="h-3 w-3 mr-1" />
          )}
          Add Product
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-7 text-xs"
          onClick={onDone}
        >
          Cancel
        </Button>
      </div>
    </form>
  )
}

// ---------------------------------------------------------------------------
// EditEnvironmentDialog – dialog for editing environment properties
// ---------------------------------------------------------------------------

function EditEnvironmentDialog({
  env,
  open,
  onOpenChange,
}: {
  env: AccountEnvironment
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const { company } = useAccountContext()
  const [name, setName] = useState(env.name)
  const [isProduction, setIsProduction] = useState(env.isProduction)
  const [cloudProvider, setCloudProvider] = useState(env.cloudProvider ?? "")
  const [platform, setPlatform] = useState(env.platform ?? "")
  const [k8sVersion, setK8sVersion] = useState(env.kubernetesVersion ?? "")
  const [nodeCount, setNodeCount] = useState(
    env.nodeCount != null ? String(env.nodeCount) : ""
  )
  const [meshSize, setMeshSize] = useState(
    env.meshSize != null ? String(env.meshSize) : ""
  )
  const [callVolume, setCallVolume] = useState(env.callVolumeEstimate ?? "")
  const [openshiftVersion, setOpenshiftVersion] = useState(env.openshiftVersion ?? "")
  const [notes, setNotes] = useState(env.notes ?? "")

  const updateMutation = useMutation({
    mutationFn: (data: UpdateEnvironmentRequest) =>
      api.updateEnvironment(env.id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
      onOpenChange(false)
    },
  })

  function handleSave() {
    const data: UpdateEnvironmentRequest = {}
    if (name.trim() !== env.name) data.name = name.trim()
    if (isProduction !== env.isProduction) data.isProduction = isProduction
    if (cloudProvider.trim() !== (env.cloudProvider ?? ""))
      data.cloudProvider = cloudProvider.trim()
    if (platform.trim() !== (env.platform ?? ""))
      data.platform = platform.trim()
    if (k8sVersion.trim() !== (env.kubernetesVersion ?? ""))
      data.kubernetesVersion = k8sVersion.trim()
    const nc = nodeCount.trim() ? parseInt(nodeCount.trim(), 10) : undefined
    if (nc !== (env.nodeCount ?? undefined)) data.nodeCount = nc
    const ms = meshSize.trim() ? parseInt(meshSize.trim(), 10) : undefined
    if (ms !== (env.meshSize ?? undefined)) data.meshSize = ms
    if (callVolume.trim() !== (env.callVolumeEstimate ?? ""))
      data.callVolumeEstimate = callVolume.trim()
    if (openshiftVersion.trim() !== (env.openshiftVersion ?? ""))
      data.openshiftVersion = openshiftVersion.trim() || undefined
    if (notes.trim() !== (env.notes ?? "")) data.notes = notes.trim()

    if (Object.keys(data).length === 0) {
      onOpenChange(false)
      return
    }
    updateMutation.mutate(data)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>Edit Environment</DialogTitle>
        </DialogHeader>
        <div className="space-y-4 pt-2 max-h-[70vh] overflow-y-auto">
          <div className="space-y-2">
            <Label htmlFor="edit-name">Name *</Label>
            <Input
              id="edit-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </div>
          <div className="flex items-center justify-between rounded-md border px-3 py-2">
            <div className="space-y-0.5">
              <Label htmlFor="edit-prod" className="text-sm font-medium">
                Production Environment
              </Label>
              <p className="text-xs text-muted-foreground">
                Production environments are shown first
              </p>
            </div>
            <Switch
              id="edit-prod"
              checked={isProduction}
              onCheckedChange={setIsProduction}
            />
          </div>
          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-2">
              <Label htmlFor="edit-cloud">Cloud Provider</Label>
              <PresetSelect
                id="edit-cloud"
                value={cloudProvider}
                onChange={setCloudProvider}
                options={CLOUD_PROVIDERS}
                placeholder="Select provider..."
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-platform">Platform</Label>
              <PresetSelect
                id="edit-platform"
                value={platform}
                onChange={setPlatform}
                options={PLATFORMS}
                placeholder="Select platform..."
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-k8s">Kubernetes Version</Label>
              <Input
                id="edit-k8s"
                value={k8sVersion}
                onChange={(e) => setK8sVersion(e.target.value)}
                placeholder="e.g. 1.28"
                className={cn(k8sVersion && !isValidK8sVersion(k8sVersion) && "border-destructive")}
              />
              {k8sVersion && !isValidK8sVersion(k8sVersion) && (
                <p className="text-[10px] text-destructive">Format: 1.XX (e.g. 1.28)</p>
              )}
            </div>
            {platform === "OpenShift" && (
              <div className="space-y-2">
                <Label htmlFor="edit-ocp">OpenShift Version</Label>
                <Input
                  id="edit-ocp"
                  value={openshiftVersion}
                  onChange={(e) => setOpenshiftVersion(e.target.value)}
                  placeholder="e.g. 4.14"
                />
              </div>
            )}
            <div className="space-y-2">
              <Label htmlFor="edit-nodes">Node Count</Label>
              <Input
                id="edit-nodes"
                type="number"
                value={nodeCount}
                onChange={(e) => setNodeCount(e.target.value)}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-mesh">Mesh Size (services)</Label>
              <Input
                id="edit-mesh"
                type="number"
                value={meshSize}
                onChange={(e) => setMeshSize(e.target.value)}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-volume">Call Volume</Label>
              <Input
                id="edit-volume"
                value={callVolume}
                onChange={(e) => setCallVolume(e.target.value)}
                placeholder="e.g. ~7-8k RPS peak"
              />
            </div>
          </div>
          <div className="space-y-2">
            <Label htmlFor="edit-notes">Notes</Label>
            <Textarea
              id="edit-notes"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              placeholder="Additional context about this environment..."
              className="min-h-[100px] text-sm"
            />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button
              onClick={handleSave}
              disabled={!name.trim() || !isValidK8sVersion(k8sVersion) || updateMutation.isPending}
            >
              {updateMutation.isPending ? (
                <Loader2 className="h-4 w-4 mr-1 animate-spin" />
              ) : (
                <Check className="h-4 w-4 mr-1" />
              )}
              Save
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}

// ---------------------------------------------------------------------------
// EditProductInline – inline editing for a product row
// ---------------------------------------------------------------------------

function EditProductInline({
  product,
  onDone,
}: {
  product: EnvironmentProduct
  onDone: () => void
}) {
  const queryClient = useQueryClient()
  const { company } = useAccountContext()
  const [productName, setProductName] = useState(product.productName)
  const [productVersion, setProductVersion] = useState(
    product.productVersion ?? ""
  )
  const [distribution, setDistribution] = useState(product.distribution ?? "")

  const updateMutation = useMutation({
    mutationFn: (data: UpdateProductRequest) =>
      api.updateProduct(product.id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
      onDone()
    },
  })

  function handleSave() {
    const data: UpdateProductRequest = {}
    if (productName.trim() !== product.productName)
      data.productName = productName.trim()
    if (productVersion.trim() !== (product.productVersion ?? ""))
      data.productVersion = productVersion.trim()
    if (distribution.trim() !== (product.distribution ?? ""))
      data.distribution = distribution.trim()

    if (Object.keys(data).length === 0) {
      onDone()
      return
    }
    updateMutation.mutate(data)
  }

  return (
    <div className="rounded-md border border-dashed border-muted-foreground/30 p-2 space-y-2">
      <div className="grid grid-cols-3 gap-2">
        <Input
          placeholder="Product name *"
          value={productName}
          onChange={(e) => setProductName(e.target.value)}
          className="h-7 text-xs"
          autoFocus
        />
        <Input
          placeholder="Version"
          value={productVersion}
          onChange={(e) => setProductVersion(e.target.value)}
          className="h-7 text-xs"
        />
        <Input
          placeholder="Distribution"
          value={distribution}
          onChange={(e) => setDistribution(e.target.value)}
          className="h-7 text-xs"
        />
      </div>
      <div className="flex items-center gap-2">
        <Button
          size="sm"
          className="h-6 text-xs px-2"
          onClick={handleSave}
          disabled={!productName.trim() || updateMutation.isPending}
        >
          {updateMutation.isPending ? (
            <Loader2 className="h-3 w-3 mr-1 animate-spin" />
          ) : (
            <Check className="h-3 w-3 mr-1" />
          )}
          Save
        </Button>
        <Button
          variant="ghost"
          size="sm"
          className="h-6 text-xs px-2"
          onClick={onDone}
        >
          Cancel
        </Button>
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// EditClusterInline – inline editing for a cluster row
// ---------------------------------------------------------------------------

function EditClusterInline({
  cluster,
  onDone,
}: {
  cluster: EnvironmentCluster
  onDone: () => void
}) {
  const queryClient = useQueryClient()
  const { company } = useAccountContext()
  const [name, setName] = useState(cluster.name)
  const [region, setRegion] = useState(cluster.region ?? "")
  const [k8sVersion, setK8sVersion] = useState(
    cluster.kubernetesVersion ?? ""
  )
  const [nodeCount, setNodeCount] = useState(
    cluster.nodeCount != null ? String(cluster.nodeCount) : ""
  )
  const [cpuCores, setCpuCores] = useState(
    cluster.cpuCores != null ? String(cluster.cpuCores) : ""
  )
  const [memoryGiB, setMemoryGiB] = useState(
    cluster.memoryGiB != null ? String(cluster.memoryGiB) : ""
  )
  const [podCount, setPodCount] = useState(
    cluster.podCount != null ? String(cluster.podCount) : ""
  )
  const [namespaceCount, setNamespaceCount] = useState(
    cluster.namespaceCount != null ? String(cluster.namespaceCount) : ""
  )
  const [callVolume, setCallVolume] = useState(
    cluster.callVolumeEstimate ?? ""
  )

  const updateMutation = useMutation({
    mutationFn: (data: Record<string, unknown>) =>
      api.updateCluster(cluster.id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
      onDone()
    },
  })

  function handleSave() {
    const data: Record<string, unknown> = {}
    if (name.trim() !== cluster.name) data.name = name.trim()
    if (region.trim() !== (cluster.region ?? ""))
      data.region = region.trim()
    if (k8sVersion.trim() !== (cluster.kubernetesVersion ?? ""))
      data.kubernetesVersion = k8sVersion.trim()
    const parseIntField = (s: string): number | undefined => {
      if (!s.trim()) return undefined
      const n = parseInt(s.trim(), 10)
      return isNaN(n) ? undefined : n
    }
    const nc = parseIntField(nodeCount)
    if (nc !== (cluster.nodeCount ?? undefined)) data.nodeCount = nc
    const cpu = parseIntField(cpuCores)
    if (cpu !== (cluster.cpuCores ?? undefined)) data.cpuCores = cpu
    const mem = parseIntField(memoryGiB)
    if (mem !== (cluster.memoryGiB ?? undefined)) data.memoryGiB = mem
    const pods = parseIntField(podCount)
    if (pods !== (cluster.podCount ?? undefined)) data.podCount = pods
    const ns = parseIntField(namespaceCount)
    if (ns !== (cluster.namespaceCount ?? undefined)) data.namespaceCount = ns
    const cv = callVolume.trim()
    if (cv !== (cluster.callVolumeEstimate ?? "")) data.callVolumeEstimate = cv

    if (Object.keys(data).length === 0) {
      onDone()
      return
    }
    updateMutation.mutate(data)
  }

  return (
    <div className="rounded-md border border-dashed border-muted-foreground/30 p-2 space-y-2">
      <div className="grid grid-cols-2 gap-2">
        <Input
          placeholder="Cluster name *"
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="h-7 text-xs"
          autoFocus
        />
        <Input
          placeholder="Region"
          value={region}
          onChange={(e) => setRegion(e.target.value)}
          className="h-7 text-xs"
        />
        <div>
          <Input
            placeholder="K8s version"
            value={k8sVersion}
            onChange={(e) => setK8sVersion(e.target.value)}
            className={cn("h-7 text-xs", k8sVersion && !isValidK8sVersion(k8sVersion) && "border-destructive")}
          />
          {k8sVersion && !isValidK8sVersion(k8sVersion) && (
            <p className="text-[10px] text-destructive mt-0.5">Format: 1.XX (e.g. 1.28)</p>
          )}
        </div>
        <Input
          placeholder="Node count"
          type="number"
          value={nodeCount}
          onChange={(e) => setNodeCount(e.target.value)}
          className="h-7 text-xs"
        />
        <Input
          placeholder="CPU cores"
          type="number"
          value={cpuCores}
          onChange={(e) => setCpuCores(e.target.value)}
          className="h-7 text-xs"
        />
        <Input
          placeholder="Memory (GiB)"
          type="number"
          value={memoryGiB}
          onChange={(e) => setMemoryGiB(e.target.value)}
          className="h-7 text-xs"
        />
        <Input
          placeholder="Pod count"
          type="number"
          value={podCount}
          onChange={(e) => setPodCount(e.target.value)}
          className="h-7 text-xs"
        />
        <Input
          placeholder="Namespace count"
          type="number"
          value={namespaceCount}
          onChange={(e) => setNamespaceCount(e.target.value)}
          className="h-7 text-xs"
        />
        <Input
          placeholder="Call volume (e.g. ~7-8k RPS)"
          value={callVolume}
          onChange={(e) => setCallVolume(e.target.value)}
          className="h-7 text-xs"
        />
      </div>
      <div className="flex items-center gap-2">
        <Button
          size="sm"
          className="h-6 text-xs px-2"
          onClick={handleSave}
          disabled={!name.trim() || !isValidK8sVersion(k8sVersion) || updateMutation.isPending}
        >
          {updateMutation.isPending ? (
            <Loader2 className="h-3 w-3 mr-1 animate-spin" />
          ) : (
            <Check className="h-3 w-3 mr-1" />
          )}
          Save
        </Button>
        <Button
          variant="ghost"
          size="sm"
          className="h-6 text-xs px-2"
          onClick={onDone}
        >
          Cancel
        </Button>
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// FeatureUsageSection – feature usage grouped by category
// ---------------------------------------------------------------------------

function FeatureUsageSection({
  features,
}: {
  features: EnvironmentFeatureUsage[]
}) {
  const byCategory = features.reduce(
    (acc, f) => {
      if (!acc[f.category]) acc[f.category] = []
      acc[f.category].push(f)
      return acc
    },
    {} as Record<string, EnvironmentFeatureUsage[]>
  )

  const categoryOrder = [
    "traffic_management",
    "traffic",
    "security",
    "gateway",
    "resilience",
    "observability",
    "admin",
    "api_management",
    "advanced",
    "dataplane",
    "policy",
    "other",
  ]
  const sortedCategories = Object.keys(byCategory).sort(
    (a, b) =>
      (categoryOrder.indexOf(a) === -1 ? 99 : categoryOrder.indexOf(a)) -
      (categoryOrder.indexOf(b) === -1 ? 99 : categoryOrder.indexOf(b))
  )

  return (
    <div className="pt-1">
      <h4 className="text-xs font-medium text-muted-foreground mb-2">
        Feature Usage ({features.length})
      </h4>
      <div className="space-y-2">
        {sortedCategories.map((category) => (
          <div key={category}>
            <span className="text-[10px] font-medium uppercase tracking-wider text-muted-foreground">
              {category}
            </span>
            <div className="flex flex-wrap gap-1 mt-0.5">
              {byCategory[category]
                .sort((a, b) => b.resourceCount - a.resourceCount)
                .map((f) => (
                  <Badge
                    key={f.featureName}
                    variant="secondary"
                    className="text-[10px] px-1.5 py-0"
                  >
                    {f.featureName}
                    {f.resourceCount > 1 && (
                      <span className="ml-1 text-muted-foreground">
                        x{f.resourceCount}
                      </span>
                    )}
                  </Badge>
                ))}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// EnvironmentCard – compact by default, expandable for details
// ---------------------------------------------------------------------------

function EnvironmentCard({
  env,
  suggestions,
  onApprove,
  onDismiss,
  onDelete,
  isDeleting,
}: {
  env: AccountEnvironment
  suggestions: EnvironmentSuggestion[]
  onApprove: (id: string) => void
  onDismiss: (id: string) => void
  onDelete: (id: string) => void
  isDeleting: boolean
}) {
  const [expanded, setExpanded] = useState(false)
  const [showAddCluster, setShowAddCluster] = useState(false)
  const [showAddProduct, setShowAddProduct] = useState(false)
  const [editingProductId, setEditingProductId] = useState<string | null>(null)
  const [editingClusterId, setEditingClusterId] = useState<string | null>(null)
  const [showEditDialog, setShowEditDialog] = useState(false)
  const [notesExpanded, setNotesExpanded] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const queryClient = useQueryClient()
  const { company } = useAccountContext()

  const deleteClusterMutation = useMutation({
    mutationFn: (clusterId: string) => api.deleteCluster(clusterId),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
    },
  })

  const deleteProductMutation = useMutation({
    mutationFn: (productId: string) => api.deleteProduct(productId),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
    },
  })

  const envSuggestions = suggestions.filter(
    (s) => s.targetId === env.id && s.status === "pending"
  )

  // Build compact product summary text
  const productSummary = env.products
    .map((p) => {
      let text = p.productName
      if (p.productVersion) text += ` ${p.productVersion}`
      return text
    })
    .join(", ")

  // Aggregate cluster stats
  const totalNodes = env.clusters.reduce((sum, c) => sum + (c.nodeCount ?? 0), 0)
  const totalSidecars = env.clusters.reduce((sum, c) => sum + (c.sidecarCount ?? 0), 0)
  const totalGateways = env.clusters.reduce((sum, c) => sum + (c.gatewayCount ?? 0), 0)
  const totalZtunnels = env.clusters.reduce((sum, c) => sum + (c.ztunnelCount ?? 0), 0)
  const totalProxies = totalSidecars + totalGateways + totalZtunnels
  const totalCpuCores = env.clusters.reduce((sum, c) => sum + (c.cpuCores ?? 0), 0)
  const totalMemoryGiB = env.clusters.reduce((sum, c) => sum + (c.memoryGiB ?? 0), 0)
  const totalPods = env.clusters.reduce((sum, c) => sum + (c.podCount ?? 0), 0)
  const clusterNamespaceTotal = env.clusters.reduce(
    (sum, c) => sum + (c.namespaceCount ?? 0),
    0
  )
  const anyClusterNamespaces = env.clusters.some((c) => c.namespaceCount != null)
  const namespaceDisplay = anyClusterNamespaces
    ? clusterNamespaceTotal
    : env.namespaceCount ?? null
  const formatMemory = (gib: number) =>
    gib >= 1024 ? `${(gib / 1024).toFixed(1)} TiB` : `${gib} GiB`

  // Stale data indicator (>90 days since most recent cluster snapshot)
  const snapshotDates = env.clusters
    .map((c) => c.snapshotDate)
    .filter((d): d is string => d != null)
  const mostRecentSnapshot =
    snapshotDates.length > 0
      ? new Date(Math.max(...snapshotDates.map((d) => new Date(d).getTime())))
      : null
  const daysSinceSnapshot = mostRecentSnapshot
    ? Math.floor(
        (Date.now() - mostRecentSnapshot.getTime()) / (1000 * 60 * 60 * 24)
      )
    : null
  const isStale = daysSinceSnapshot != null && daysSinceSnapshot > 90

  // Compact metrics
  const metrics: string[] = []
  if (env.clusters.length > 0)
    metrics.push(
      `${env.clusters.length} cluster${env.clusters.length !== 1 ? "s" : ""}`
    )
  const nodeDisplay = totalNodes > 0 ? totalNodes : env.nodeCount
  if (nodeDisplay != null && nodeDisplay > 0)
    metrics.push(`${nodeDisplay} nodes`)
  if (totalCpuCores > 0) metrics.push(`${totalCpuCores} CPU cores`)
  if (totalMemoryGiB > 0) metrics.push(formatMemory(totalMemoryGiB))
  if (totalPods > 0) metrics.push(`${totalPods.toLocaleString()} pods`)
  if (namespaceDisplay != null && namespaceDisplay > 0)
    metrics.push(`${namespaceDisplay} namespaces`)
  if (totalProxies > 0) metrics.push(`${totalProxies} proxies`)
  if (env.serviceCount != null) metrics.push(`${env.serviceCount} services`)
  else if (env.meshSize != null) metrics.push(`${env.meshSize} services`)
  if (env.workspaceCount != null) metrics.push(`${env.workspaceCount} workspaces`)
  if (env.callVolumeEstimate) metrics.push(env.callVolumeEstimate)

  const notesLong = (env.notes?.length ?? 0) > 150
  const truncatedNotes =
    notesLong && !notesExpanded
      ? env.notes!.slice(0, 150) + "..."
      : env.notes

  return (
    <>
      <Card
        className={
          expanded
            ? ""
            : "cursor-pointer transition-colors hover:border-foreground/20"
        }
      >
        {/* Compact header – always visible */}
        <div
          className="flex items-start gap-3 px-4 py-3"
          onClick={() => !expanded && setExpanded(true)}
        >
          <button
            onClick={(e) => {
              e.stopPropagation()
              setExpanded(!expanded)
            }}
            className="mt-0.5 text-muted-foreground hover:text-foreground shrink-0"
          >
            {expanded ? (
              <ChevronDown className="h-4 w-4" />
            ) : (
              <ChevronRight className="h-4 w-4" />
            )}
          </button>

          <div className="flex-1 min-w-0">
            {/* Row 1: name + badges */}
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-semibold text-sm">{env.name}</span>
              {env.isProduction && (
                <Badge className="bg-red-100 text-red-800 dark:bg-red-950/30 dark:text-red-400 border-transparent text-[10px] px-1.5 py-0">
                  PROD
                </Badge>
              )}
              {env.cloudProvider && (
                <Badge variant="outline" className="text-[10px] px-1.5 py-0">
                  <Cloud className="h-3 w-3 mr-0.5" />
                  {env.cloudProvider}
                </Badge>
              )}
              {env.platform && (
                <Badge variant="outline" className="text-[10px] px-1.5 py-0">
                  {env.platform}
                </Badge>
              )}
              {env.openshiftVersion && (
                <Badge variant="secondary" className="text-[10px] px-1.5 py-0">
                  v{env.openshiftVersion}
                </Badge>
              )}
              {env.kubernetesVersion && (
                <Badge
                  variant="secondary"
                  className="text-[10px] px-1.5 py-0"
                >
                  K8s {env.kubernetesVersion}
                </Badge>
              )}
              {/* Team tags inline */}
              {env.teams.map((t) => (
                <Badge
                  key={t.id}
                  variant="outline"
                  className="text-[10px] px-1.5 py-0 border-dashed"
                >
                  {t.name}
                </Badge>
              ))}
              {isStale && (
                <Badge
                  variant="outline"
                  className="text-[10px] px-1.5 py-0 border-amber-400 text-amber-600 dark:text-amber-400"
                >
                  <AlertTriangle className="h-3 w-3 mr-0.5" />
                  {daysSinceSnapshot}d old
                </Badge>
              )}
            </div>

            {/* Row 2: products + metrics summary */}
            <div className="flex items-center gap-1 mt-1 text-xs text-muted-foreground">
              {productSummary && (
                <>
                  <span className="truncate max-w-[300px]">
                    {productSummary}
                  </span>
                  {metrics.length > 0 && (
                    <span className="mx-1 text-muted-foreground/40">·</span>
                  )}
                </>
              )}
              <span>{metrics.join(" · ")}</span>
            </div>
          </div>

          {/* Action buttons */}
          <div className="flex items-center gap-0.5 shrink-0">
            {envSuggestions.length > 0 && (
              <Badge
                variant="secondary"
                className="text-[10px] px-1.5 py-0 mr-1"
              >
                <Sparkles className="h-3 w-3 mr-0.5" />
                {envSuggestions.length}
              </Badge>
            )}
            <Button
              variant="ghost"
              size="icon"
              className="h-7 w-7"
              onClick={(e) => {
                e.stopPropagation()
                setShowEditDialog(true)
              }}
            >
              <Pencil className="h-3.5 w-3.5" />
            </Button>
            <Button
              variant="outline"
              size="sm"
              className="h-7"
              onClick={(e) => {
                e.stopPropagation()
                setHistoryOpen(true)
              }}
            >
              <History className="h-3.5 w-3.5 mr-1" />
              History
            </Button>
            <Button
              variant="ghost"
              size="icon"
              className="h-7 w-7 text-destructive"
              onClick={(e) => {
                e.stopPropagation()
                onDelete(env.id)
              }}
              disabled={isDeleting}
            >
              {isDeleting ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <Trash2 className="h-3.5 w-3.5" />
              )}
            </Button>
          </div>
        </div>

        {/* Expanded detail section */}
        {expanded && (
          <CardContent className="pt-0 pb-4 px-4 ml-7 space-y-4 border-t">
            {/* Notes */}
            {env.notes && (
              <div className="pt-3">
                <p className="text-xs text-muted-foreground leading-relaxed">
                  {truncatedNotes}
                  {notesLong && (
                    <button
                      onClick={() => setNotesExpanded(!notesExpanded)}
                      className="ml-1 text-xs text-primary hover:underline"
                    >
                      {notesExpanded ? "show less" : "show more"}
                    </button>
                  )}
                </p>
              </div>
            )}

            {/* Products */}
            <div className="pt-1">
              <div className="flex items-center justify-between mb-2">
                <h4 className="text-xs font-medium text-muted-foreground">
                  Products ({env.products.length})
                </h4>
                {!showAddProduct && (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-6 px-2 text-[10px] text-muted-foreground"
                    onClick={() => setShowAddProduct(true)}
                  >
                    <Plus className="h-3 w-3 mr-0.5" />
                    Add
                  </Button>
                )}
              </div>
              {env.products.length > 0 && (
                <div className="space-y-1">
                  {env.products.map((p) =>
                    editingProductId === p.id ? (
                      <EditProductInline
                        key={p.id}
                        product={p}
                        onDone={() => setEditingProductId(null)}
                      />
                    ) : (
                      <div
                        key={p.id}
                        className="flex items-center justify-between text-sm group py-0.5"
                      >
                        <div className="flex items-center gap-2 flex-wrap">
                          <Box className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                          <span className="font-medium text-xs">
                            {p.productName}
                          </span>
                          {p.productVersion && (
                            <span className="text-xs text-muted-foreground">
                              v{p.productVersion}
                            </span>
                          )}
                          {p.distribution && (
                            <Badge
                              variant="outline"
                              className="text-[10px] px-1.5 py-0"
                            >
                              {p.distribution}
                            </Badge>
                          )}
                          {p.dataplaneMode && (
                            <Badge
                              variant="secondary"
                              className="text-[10px] px-1.5 py-0"
                            >
                              {p.dataplaneMode}
                            </Badge>
                          )}
                          {p.mtlsMode && (
                            <Badge
                              variant="secondary"
                              className={cn(
                                "text-[10px] px-1.5 py-0",
                                p.mtlsMode === "STRICT"
                                  ? "bg-green-100 text-green-800 dark:bg-green-950/30 dark:text-green-400"
                                  : "bg-amber-100 text-amber-800 dark:bg-amber-950/30 dark:text-amber-400"
                              )}
                            >
                              mTLS {p.mtlsMode.toLowerCase()}
                            </Badge>
                          )}
                        </div>
                        <div className="flex items-center gap-1 opacity-0 group-hover:opacity-100">
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-5 w-5"
                            onClick={() => setEditingProductId(p.id)}
                          >
                            <Pencil className="h-3 w-3" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-5 w-5 text-destructive"
                            onClick={() =>
                              deleteProductMutation.mutate(p.id)
                            }
                            disabled={deleteProductMutation.isPending}
                          >
                            <X className="h-3 w-3" />
                          </Button>
                        </div>
                      </div>
                    )
                  )}
                </div>
              )}
              {showAddProduct && (
                <AddProductForm
                  envId={env.id}
                  onDone={() => setShowAddProduct(false)}
                />
              )}
            </div>

            {/* Mesh Configuration – aggregate from products */}
            {env.products.some(
              (p) =>
                p.outboundPolicy ||
                p.dnsCapture != null ||
                p.tracingProvider ||
                p.ambientEnabled
            ) && (
              <div className="pt-1">
                <h4 className="text-xs font-medium text-muted-foreground mb-2">
                  Mesh Configuration
                </h4>
                <div className="grid grid-cols-2 gap-x-6 gap-y-1 text-xs">
                  {env.products.map((p) => p.outboundPolicy).filter(Boolean)[0] && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Outbound Policy</span>
                      <span className="font-medium">
                        {env.products.map((p) => p.outboundPolicy).filter(Boolean)[0]}
                      </span>
                    </div>
                  )}
                  {env.products.some((p) => p.dnsCapture != null) && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">DNS Capture</span>
                      <span className="font-medium">
                        {env.products.find((p) => p.dnsCapture != null)?.dnsCapture
                          ? "Enabled"
                          : "Disabled"}
                      </span>
                    </div>
                  )}
                  {env.products.some((p) => p.ambientEnabled) && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Ambient Mesh</span>
                      <span className="font-medium text-green-600 dark:text-green-400">
                        Enabled
                      </span>
                    </div>
                  )}
                  {env.products.map((p) => p.tracingProvider).filter(Boolean)[0] && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Tracing</span>
                      <span className="font-medium">
                        {env.products.map((p) => p.tracingProvider).filter(Boolean)[0]}
                      </span>
                    </div>
                  )}
                </div>
              </div>
            )}

            {/* Scale Metrics */}
            {(env.serviceCount != null ||
              env.deploymentCount != null ||
              namespaceDisplay != null ||
              env.workspaceCount != null ||
              totalCpuCores > 0 ||
              totalMemoryGiB > 0 ||
              totalPods > 0) && (
              <div className="pt-1">
                <h4 className="text-xs font-medium text-muted-foreground mb-2">
                  Scale Metrics
                </h4>
                <div className="grid grid-cols-2 gap-x-6 gap-y-1 text-xs">
                  {totalCpuCores > 0 && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">CPU cores</span>
                      <span className="font-medium tabular-nums">{totalCpuCores.toLocaleString()}</span>
                    </div>
                  )}
                  {totalMemoryGiB > 0 && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Memory</span>
                      <span className="font-medium tabular-nums">{formatMemory(totalMemoryGiB)}</span>
                    </div>
                  )}
                  {totalPods > 0 && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Pods</span>
                      <span className="font-medium tabular-nums">{totalPods.toLocaleString()}</span>
                    </div>
                  )}
                  {namespaceDisplay != null && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Namespaces</span>
                      <span className="font-medium tabular-nums">{namespaceDisplay.toLocaleString()}</span>
                    </div>
                  )}
                  {env.serviceCount != null && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Services</span>
                      <span className="font-medium tabular-nums">{env.serviceCount.toLocaleString()}</span>
                    </div>
                  )}
                  {env.deploymentCount != null && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Deployments</span>
                      <span className="font-medium tabular-nums">{env.deploymentCount.toLocaleString()}</span>
                    </div>
                  )}
                  {env.workspaceCount != null && (
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Workspaces</span>
                      <span className="font-medium tabular-nums">{env.workspaceCount.toLocaleString()}</span>
                    </div>
                  )}
                </div>
              </div>
            )}

            {/* Clusters */}
            <div>
              <div className="flex items-center justify-between mb-2">
                <h4 className="text-xs font-medium text-muted-foreground">
                  Clusters ({env.clusters.length})
                </h4>
                {!showAddCluster && (
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-6 px-2 text-[10px] text-muted-foreground"
                    onClick={() => setShowAddCluster(true)}
                  >
                    <Plus className="h-3 w-3 mr-0.5" />
                    Add
                  </Button>
                )}
              </div>
              {env.clusters.length > 0 && (
                <div className="space-y-1">
                  {env.clusters.map((c) =>
                    editingClusterId === c.id ? (
                      <EditClusterInline
                        key={c.id}
                        cluster={c}
                        onDone={() => setEditingClusterId(null)}
                      />
                    ) : (
                      <div
                        key={c.id}
                        className="text-xs flex items-center gap-2 group py-0.5 flex-wrap"
                      >
                        <Container className="h-3 w-3 text-muted-foreground shrink-0" />
                        <span className="font-medium">{c.name}</span>
                        {c.region && (
                          <span className="text-muted-foreground">
                            {c.region}
                          </span>
                        )}
                        {c.kubernetesVersion && (
                          <Badge
                            variant="secondary"
                            className="text-[10px] px-1.5 py-0"
                          >
                            K8s {c.kubernetesVersion}
                          </Badge>
                        )}
                        {c.nodeCount != null && (
                          <span className="text-muted-foreground">
                            {c.nodeCount} nodes
                          </span>
                        )}
                        {c.cni && (
                          <Badge
                            variant="outline"
                            className="text-[10px] px-1.5 py-0"
                          >
                            {c.cni}
                          </Badge>
                        )}
                        {c.architecture && (
                          <span className="text-muted-foreground">
                            {c.architecture}
                          </span>
                        )}
                        {(c.sidecarCount ?? 0) +
                          (c.gatewayCount ?? 0) +
                          (c.ztunnelCount ?? 0) >
                          0 && (
                          <span className="text-muted-foreground">
                            {[
                              c.sidecarCount ? `${c.sidecarCount}s` : null,
                              c.gatewayCount ? `${c.gatewayCount}gw` : null,
                              c.ztunnelCount ? `${c.ztunnelCount}zt` : null,
                            ]
                              .filter(Boolean)
                              .join("/")}{" "}
                            proxies
                          </span>
                        )}
                        {c.cpuCores != null && (
                          <span className="text-muted-foreground">
                            {c.cpuCores} CPU cores
                          </span>
                        )}
                        {c.memoryGiB != null && (
                          <span className="text-muted-foreground">
                            {c.memoryGiB >= 1024
                              ? `${(c.memoryGiB / 1024).toFixed(1)} TiB`
                              : `${c.memoryGiB} GiB`}
                          </span>
                        )}
                        {c.podCount != null && (
                          <span className="text-muted-foreground">
                            {c.podCount.toLocaleString()} pods
                          </span>
                        )}
                        {c.namespaceCount != null && (
                          <span className="text-muted-foreground">
                            {c.namespaceCount} ns
                          </span>
                        )}
                        {c.callVolumeEstimate && (
                          <Badge
                            variant="outline"
                            className="text-[10px] px-1.5 py-0"
                          >
                            {c.callVolumeEstimate}
                          </Badge>
                        )}
                        <div className="flex items-center gap-1 opacity-0 group-hover:opacity-100 ml-auto">
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-5 w-5"
                            onClick={() => setEditingClusterId(c.id)}
                          >
                            <Pencil className="h-3 w-3" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-5 w-5 text-destructive"
                            onClick={() =>
                              deleteClusterMutation.mutate(c.id)
                            }
                            disabled={deleteClusterMutation.isPending}
                          >
                            <X className="h-3 w-3" />
                          </Button>
                        </div>
                      </div>
                    )
                  )}
                </div>
              )}
              {showAddCluster && (
                <AddClusterForm
                  envId={env.id}
                  onDone={() => setShowAddCluster(false)}
                />
              )}
            </div>

            {/* Feature Usage */}
            {env.featureUsage.length > 0 && (
              <FeatureUsageSection features={env.featureUsage} />
            )}

            {/* Inline suggestions */}
            {envSuggestions.length > 0 && (
              <div className="space-y-2 pt-2 border-t">
                {envSuggestions.map((s) => (
                  <SuggestionCard
                    key={s.id}
                    suggestion={s}
                    onApprove={onApprove}
                    onDismiss={onDismiss}
                  />
                ))}
              </div>
            )}
          </CardContent>
        )}
      </Card>

      {showEditDialog && (
        <EditEnvironmentDialog
          env={env}
          open={showEditDialog}
          onOpenChange={setShowEditDialog}
        />
      )}

      <VersionHistoryPanel<EnvironmentVersionDetail>
        open={historyOpen}
        onOpenChange={setHistoryOpen}
        title="Environment History"
        listQueryKey={["environment-versions", env.id]}
        listQueryFn={() => api.listEnvironmentVersions(env.id)}
        previewQueryKey={(v) => ["environment-version", env.id, v]}
        previewQueryFn={(v) => api.getEnvironmentVersion(env.id, v)}
        renderPreview={(detail) => (
          <div className="space-y-3 text-sm">
            <div>
              <h3 className="font-semibold">{detail.environment.name}</h3>
              <div className="text-muted-foreground text-xs space-y-1 mt-1">
                {detail.environment.isProduction && <p>Production</p>}
                {detail.environment.cloudProvider && (
                  <p>Cloud: {detail.environment.cloudProvider}</p>
                )}
                {detail.environment.platform && (
                  <p>Platform: {detail.environment.platform}</p>
                )}
                {detail.environment.kubernetesVersion && (
                  <p>K8s: {detail.environment.kubernetesVersion}</p>
                )}
                {detail.environment.notes && (
                  <p className="whitespace-pre-wrap">
                    Notes: {detail.environment.notes}
                  </p>
                )}
              </div>
            </div>
            <div>
              <p className="font-medium">Products ({detail.products.length})</p>
              <ul className="text-muted-foreground text-xs list-disc pl-5">
                {detail.products.map((p) => (
                  <li key={p.id}>
                    {p.productName}
                    {p.productVersion ? ` ${p.productVersion}` : ""}
                    {p.distribution ? ` (${p.distribution})` : ""}
                  </li>
                ))}
                {detail.products.length === 0 && (
                  <li className="list-none italic">No products</li>
                )}
              </ul>
            </div>
            <div>
              <p className="font-medium">Clusters ({detail.clusters.length})</p>
              <ul className="text-muted-foreground text-xs list-disc pl-5">
                {detail.clusters.map((c) => (
                  <li key={c.id}>
                    {c.name}
                    {c.region ? ` — ${c.region}` : ""}
                    {c.kubernetesVersion ? ` (k8s ${c.kubernetesVersion})` : ""}
                  </li>
                ))}
                {detail.clusters.length === 0 && (
                  <li className="list-none italic">No clusters</li>
                )}
              </ul>
            </div>
          </div>
        )}
        onRevert={async (v) => {
          await api.revertEnvironmentVersion(env.id, v)
        }}
        onAfterRevert={() => {
          queryClient.invalidateQueries({
            queryKey: ["company-environments", company.id],
          })
        }}
      />
    </>
  )
}

// ---------------------------------------------------------------------------
// EnvironmentGroup – renders a section of environments with a header
// ---------------------------------------------------------------------------

function EnvironmentGroup({
  title,
  icon,
  environments,
  suggestions,
  onApprove,
  onDismiss,
  onDelete,
  deletingEnvId,
}: {
  title: string
  icon: React.ReactNode
  environments: AccountEnvironment[]
  suggestions: EnvironmentSuggestion[]
  onApprove: (id: string) => void
  onDismiss: (id: string) => void
  onDelete: (id: string) => void
  deletingEnvId: string | null
}) {
  if (environments.length === 0) return null

  return (
    <div className="space-y-2">
      <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground uppercase tracking-wider">
        {icon}
        {title}
        <span className="text-[10px] font-normal normal-case">
          ({environments.length})
        </span>
      </div>
      <div className="space-y-2">
        {environments.map((env) => (
          <EnvironmentCard
            key={env.id}
            env={env}
            suggestions={suggestions}
            onApprove={onApprove}
            onDismiss={onDismiss}
            onDelete={onDelete}
            isDeleting={deletingEnvId === env.id}
          />
        ))}
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// EnvironmentsTab main component
// ---------------------------------------------------------------------------

export function EnvironmentsTab() {
  const { company } = useAccountContext()
  const queryClient = useQueryClient()
  const [showCreateDialog, setShowCreateDialog] = useState(false)
  const [newEnvName, setNewEnvName] = useState("")
  const [newEnvCloud, setNewEnvCloud] = useState("")
  const [newEnvPlatform, setNewEnvPlatform] = useState("")
  const [newEnvK8sVersion, setNewEnvK8sVersion] = useState("")
  const [newEnvOpenshiftVersion, setNewEnvOpenshiftVersion] = useState("")
  const [newEnvIsProduction, setNewEnvIsProduction] = useState(false)
  const [deletingEnvId, setDeletingEnvId] = useState<string | null>(null)

  // Data fetching
  const { data: environments = [], isLoading } = useQuery({
    queryKey: ["company-environments", company.id],
    queryFn: () => api.getCompanyEnvironments(company.id),
    enabled: !!company.id,
  })

  const { data: suggestions = [] } = useQuery({
    queryKey: ["company-suggestions", company.id, "environment"],
    queryFn: () => api.getCompanySuggestions(company.id),
    enabled: !!company.id,
  })

  const { data: suggestionCount } = useQuery({
    queryKey: ["company-suggestion-count", company.id],
    queryFn: () => api.getCompanySuggestionCount(company.id),
    enabled: !!company.id,
  })

  // Mutations
  const createEnvMutation = useMutation({
    mutationFn: (data: CreateEnvironmentRequest) =>
      api.createEnvironment(company.id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
      setShowCreateDialog(false)
      resetCreateForm()
    },
  })

  const deleteEnvMutation = useMutation({
    mutationFn: (envId: string) => api.deleteEnvironment(envId),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
      setDeletingEnvId(null)
    },
    onError: () => {
      setDeletingEnvId(null)
    },
  })

  const approveSuggestionMutation = useMutation({
    mutationFn: (id: string) => api.approveSuggestion(id),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-environments", company.id],
      })
      queryClient.invalidateQueries({
        queryKey: ["company-suggestions", company.id],
      })
      queryClient.invalidateQueries({
        queryKey: ["company-suggestion-count", company.id],
      })
    },
  })

  const dismissSuggestionMutation = useMutation({
    mutationFn: (id: string) => api.dismissSuggestion(id),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-suggestions", company.id],
      })
      queryClient.invalidateQueries({
        queryKey: ["company-suggestion-count", company.id],
      })
    },
  })

  function resetCreateForm() {
    setNewEnvName("")
    setNewEnvCloud("")
    setNewEnvPlatform("")
    setNewEnvK8sVersion("")
    setNewEnvOpenshiftVersion("")
    setNewEnvIsProduction(false)
  }

  function handleCreate() {
    if (!newEnvName.trim()) return
    const data: CreateEnvironmentRequest = {
      name: newEnvName.trim(),
      isProduction: newEnvIsProduction,
    }
    if (newEnvCloud.trim()) data.cloudProvider = newEnvCloud.trim()
    if (newEnvPlatform.trim()) data.platform = newEnvPlatform.trim()
    if (newEnvK8sVersion.trim())
      data.kubernetesVersion = newEnvK8sVersion.trim()
    if (newEnvOpenshiftVersion.trim())
      data.openshiftVersion = newEnvOpenshiftVersion.trim()
    createEnvMutation.mutate(data)
  }

  function handleDelete(envId: string) {
    setDeletingEnvId(envId)
    deleteEnvMutation.mutate(envId)
  }

  // Split environments into prod and non-prod groups
  const prodEnvs = environments.filter((e) => e.isProduction)
  const nonProdEnvs = environments.filter((e) => !e.isProduction)

  // Pending suggestions that target the whole account (create_environment type)
  const topLevelSuggestions = suggestions.filter(
    (s) =>
      s.status === "pending" &&
      s.suggestionType === "create_environment"
  )

  const pendingCount = suggestionCount?.count ?? 0

  if (isLoading) {
    return (
      <div className="flex items-center justify-center py-12">
        <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
      </div>
    )
  }

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <h2 className="text-lg font-semibold">Environments</h2>
          {pendingCount > 0 && (
            <Badge variant="secondary" className="text-xs">
              <Sparkles className="h-3 w-3 mr-1" />
              {pendingCount} pending
            </Badge>
          )}
        </div>
        <Dialog open={showCreateDialog} onOpenChange={setShowCreateDialog}>
          <DialogTrigger asChild>
            <Button size="sm">
              <Plus className="h-4 w-4 mr-1" />
              Add Environment
            </Button>
          </DialogTrigger>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Add Environment</DialogTitle>
            </DialogHeader>
            <div className="space-y-4 pt-2">
              <div className="space-y-2">
                <Label htmlFor="env-name">Name *</Label>
                <Input
                  id="env-name"
                  value={newEnvName}
                  onChange={(e) => setNewEnvName(e.target.value)}
                  placeholder="e.g. Production, Staging"
                />
              </div>
              <div className="flex items-center justify-between rounded-md border px-3 py-2">
                <div className="space-y-0.5">
                  <Label htmlFor="env-prod" className="text-sm font-medium">
                    Production Environment
                  </Label>
                  <p className="text-xs text-muted-foreground">
                    Production environments are shown first
                  </p>
                </div>
                <Switch
                  id="env-prod"
                  checked={newEnvIsProduction}
                  onCheckedChange={setNewEnvIsProduction}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="env-cloud">Cloud Provider</Label>
                <PresetSelect
                  id="env-cloud"
                  value={newEnvCloud}
                  onChange={setNewEnvCloud}
                  options={CLOUD_PROVIDERS}
                  placeholder="Select provider..."
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="env-platform">Platform</Label>
                <PresetSelect
                  id="env-platform"
                  value={newEnvPlatform}
                  onChange={setNewEnvPlatform}
                  options={PLATFORMS}
                  placeholder="Select platform..."
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="env-k8s">Kubernetes Version</Label>
                <Input
                  id="env-k8s"
                  value={newEnvK8sVersion}
                  onChange={(e) => setNewEnvK8sVersion(e.target.value)}
                  placeholder="e.g. 1.28"
                  className={cn(newEnvK8sVersion && !isValidK8sVersion(newEnvK8sVersion) && "border-destructive")}
                />
                {newEnvK8sVersion && !isValidK8sVersion(newEnvK8sVersion) && (
                  <p className="text-[10px] text-destructive">Format: 1.XX (e.g. 1.28)</p>
                )}
              </div>
              {newEnvPlatform === "OpenShift" && (
                <div className="space-y-2">
                  <Label htmlFor="env-ocp">OpenShift Version</Label>
                  <Input
                    id="env-ocp"
                    value={newEnvOpenshiftVersion}
                    onChange={(e) => setNewEnvOpenshiftVersion(e.target.value)}
                    placeholder="e.g. 4.14"
                  />
                </div>
              )}
              <div className="flex justify-end gap-2 pt-2">
                <Button
                  variant="outline"
                  onClick={() => {
                    setShowCreateDialog(false)
                    resetCreateForm()
                  }}
                >
                  Cancel
                </Button>
                <Button
                  onClick={handleCreate}
                  disabled={
                    !newEnvName.trim() || !isValidK8sVersion(newEnvK8sVersion) || createEnvMutation.isPending
                  }
                >
                  {createEnvMutation.isPending ? (
                    <Loader2 className="h-4 w-4 mr-1 animate-spin" />
                  ) : (
                    <Plus className="h-4 w-4 mr-1" />
                  )}
                  Create
                </Button>
              </div>
            </div>
          </DialogContent>
        </Dialog>
      </div>

      {/* Summary stats */}
      {environments.length > 0 && (
        <EnvironmentSummary environments={environments} />
      )}

      {/* Top-level suggestions (create_environment) */}
      {topLevelSuggestions.length > 0 && (
        <div className="space-y-2">
          {topLevelSuggestions.map((s) => (
            <SuggestionCard
              key={s.id}
              suggestion={s}
              onApprove={(id) => approveSuggestionMutation.mutate(id)}
              onDismiss={(id) => dismissSuggestionMutation.mutate(id)}
            />
          ))}
        </div>
      )}

      {/* Environment cards grouped by prod / non-prod */}
      {environments.length === 0 ? (
        <Card>
          <CardContent className="flex flex-col items-center justify-center py-12 text-center">
            <Server className="h-10 w-10 text-muted-foreground mb-3" />
            <p className="text-sm text-muted-foreground mb-4">
              No environments yet. Add one to track your customer's
              infrastructure.
            </p>
            <Button
              size="sm"
              variant="outline"
              onClick={() => setShowCreateDialog(true)}
            >
              <Plus className="h-4 w-4 mr-1" />
              Add Environment
            </Button>
          </CardContent>
        </Card>
      ) : (
        <div className="space-y-5">
          <EnvironmentGroup
            title="Production"
            icon={<Shield className="h-3.5 w-3.5 text-red-500" />}
            environments={prodEnvs}
            suggestions={suggestions}
            onApprove={(id) => approveSuggestionMutation.mutate(id)}
            onDismiss={(id) => dismissSuggestionMutation.mutate(id)}
            onDelete={handleDelete}
            deletingEnvId={deletingEnvId}
          />
          <EnvironmentGroup
            title="Non-Production"
            icon={<Server className="h-3.5 w-3.5" />}
            environments={nonProdEnvs}
            suggestions={suggestions}
            onApprove={(id) => approveSuggestionMutation.mutate(id)}
            onDismiss={(id) => dismissSuggestionMutation.mutate(id)}
            onDelete={handleDelete}
            deletingEnvId={deletingEnvId}
          />
        </div>
      )}
    </div>
  )
}
