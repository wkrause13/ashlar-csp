import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Loader2, AlertCircle } from "lucide-react";
import { api } from "@/api/client";
import type { CreateContactRequest } from "@/api/types";

interface Props {
  companyId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
}

export function CreateContactDialog({
  companyId,
  open,
  onOpenChange,
  onSuccess,
}: Props) {
  const queryClient = useQueryClient();
  const [formData, setFormData] = useState<CreateContactRequest>({
    firstName: "",
    lastName: "",
    email: "",
    title: "",
    leadSource: "",
    glooMeshSupportContact: false,
    glooEdgeSupportContact: false,
    fipsSupportContact: false,
    agentgatewaySupportContact: false,
    kagentSupportContact: false,
    agentregistrySupportContact: false,
  });
  const [errors, setErrors] = useState<Record<string, string>>({});

  const { data: leadSourceData } = useQuery({
    queryKey: ["lead-source-options"],
    queryFn: () => api.getLeadSourceOptions(),
    staleTime: Infinity,
  });

  const createMutation = useMutation({
    mutationFn: (data: CreateContactRequest) =>
      api.createContact(companyId, data),
    onSuccess: async () => {
      await queryClient.refetchQueries({
        queryKey: ["company-contacts", companyId],
      });
      onOpenChange(false);
      setFormData({
        firstName: "",
        lastName: "",
        email: "",
        title: "",
        leadSource: "",
        glooMeshSupportContact: false,
        glooEdgeSupportContact: false,
        fipsSupportContact: false,
      });
      setErrors({});
      onSuccess?.();
    },
  });

  const validateForm = (): boolean => {
    const newErrors: Record<string, string> = {};

    if (!formData.lastName?.trim()) {
      newErrors.lastName = "Last name is required";
    }
    if (!formData.email?.trim()) {
      newErrors.email = "Email is required";
    } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(formData.email)) {
      newErrors.email = "Invalid email format";
    }
    if (!formData.leadSource) {
      newErrors.leadSource = "Lead source is required";
    }

    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!validateForm()) return;

    const submitData: CreateContactRequest = {
      firstName: formData.firstName || undefined,
      lastName: formData.lastName,
      email: formData.email,
      title: formData.title || undefined,
      leadSource: formData.leadSource,
      glooMeshSupportContact: formData.glooMeshSupportContact,
      glooEdgeSupportContact: formData.glooEdgeSupportContact,
      fipsSupportContact: formData.fipsSupportContact,
      agentgatewaySupportContact: formData.agentgatewaySupportContact,
      kagentSupportContact: formData.kagentSupportContact,
      agentregistrySupportContact: formData.agentregistrySupportContact,
    };

    createMutation.mutate(submitData);
  };

  const handleChange = (field: keyof CreateContactRequest, value: any) => {
    setFormData((prev) => ({ ...prev, [field]: value }));
    if (errors[field]) {
      setErrors((prev) => {
        const newErrors = { ...prev };
        delete newErrors[field];
        return newErrors;
      });
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Add Contact</DialogTitle>
          <DialogDescription>
            Create a new contact for this account in Salesforce.
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="firstName">First Name (Optional)</Label>
            <Input
              id="firstName"
              placeholder="e.g. John"
              value={formData.firstName || ""}
              onChange={(e) =>
                handleChange("firstName", e.target.value || undefined)
              }
              disabled={createMutation.isPending}
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="lastName">
              Last Name <span className="text-destructive">*</span>
            </Label>
            <Input
              id="lastName"
              placeholder="e.g. Doe"
              value={formData.lastName}
              onChange={(e) => handleChange("lastName", e.target.value)}
              disabled={createMutation.isPending}
            />
            {errors.lastName && (
              <div className="flex items-center gap-2 text-sm text-destructive">
                <AlertCircle className="h-4 w-4" />
                {errors.lastName}
              </div>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="email">
              Email <span className="text-destructive">*</span>
            </Label>
            <Input
              id="email"
              type="email"
              placeholder="e.g. john@example.com"
              value={formData.email}
              onChange={(e) => handleChange("email", e.target.value)}
              disabled={createMutation.isPending}
            />
            {errors.email && (
              <div className="flex items-center gap-2 text-sm text-destructive">
                <AlertCircle className="h-4 w-4" />
                {errors.email}
              </div>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="title">Title (Optional)</Label>
            <Input
              id="title"
              placeholder="e.g. Software Engineer"
              value={formData.title || ""}
              onChange={(e) =>
                handleChange("title", e.target.value || undefined)
              }
              disabled={createMutation.isPending}
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="leadSource">
              Lead Source <span className="text-destructive">*</span>
            </Label>
            <Select
              value={formData.leadSource || ""}
              onValueChange={(value) => handleChange("leadSource", value)}
              disabled={createMutation.isPending}
            >
              <SelectTrigger id="leadSource">
                <SelectValue placeholder="Select a lead source" />
              </SelectTrigger>
              <SelectContent>
                {leadSourceData?.options?.map((option) => (
                  <SelectItem key={option.value} value={option.value}>
                    {option.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {errors.leadSource && (
              <div className="flex items-center gap-2 text-sm text-destructive">
                <AlertCircle className="h-4 w-4" />
                {errors.leadSource}
              </div>
            )}
          </div>

          <div className="space-y-3 pt-4 border-t">
            <Label className="text-sm font-medium">Support Contacts</Label>
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <Checkbox
                  id="glooMesh"
                  checked={formData.glooMeshSupportContact || false}
                  onCheckedChange={(checked) =>
                    handleChange("glooMeshSupportContact", checked)
                  }
                  disabled={createMutation.isPending}
                />
                <Label
                  htmlFor="glooMesh"
                  className="font-normal cursor-pointer"
                >
                  Gloo Mesh Support Contact
                </Label>
              </div>
              <div className="flex items-center gap-2">
                <Checkbox
                  id="glooEdge"
                  checked={formData.glooEdgeSupportContact || false}
                  onCheckedChange={(checked) =>
                    handleChange("glooEdgeSupportContact", checked)
                  }
                  disabled={createMutation.isPending}
                />
                <Label
                  htmlFor="glooEdge"
                  className="font-normal cursor-pointer"
                >
                  Gloo Edge Support Contact
                </Label>
              </div>
              <div className="flex items-center gap-2">
                <Checkbox
                  id="fips"
                  checked={formData.fipsSupportContact || false}
                  onCheckedChange={(checked) =>
                    handleChange("fipsSupportContact", checked)
                  }
                  disabled={createMutation.isPending}
                />
                <Label htmlFor="fips" className="font-normal cursor-pointer">
                  FIPS Support Contact
                </Label>
              </div>
              <div className="flex items-center gap-2">
                <Checkbox
                  id="agentgateway"
                  checked={formData.agentgatewaySupportContact || false}
                  onCheckedChange={(checked) =>
                    handleChange("agentgatewaySupportContact", checked)
                  }
                  disabled={createMutation.isPending}
                />
                <Label
                  htmlFor="agentgateway"
                  className="font-normal cursor-pointer"
                >
                  agentgateway Support Contact
                </Label>
              </div>
              <div className="flex items-center gap-2">
                <Checkbox
                  id="kagent"
                  checked={formData.kagentSupportContact || false}
                  onCheckedChange={(checked) =>
                    handleChange("kagentSupportContact", checked)
                  }
                  disabled={createMutation.isPending}
                />
                <Label
                  htmlFor="kagent"
                  className="font-normal cursor-pointer"
                >
                  kagent Support Contact
                </Label>
              </div>
              <div className="flex items-center gap-2">
                <Checkbox
                  id="agentregistry"
                  checked={formData.agentregistrySupportContact || false}
                  onCheckedChange={(checked) =>
                    handleChange("agentregistrySupportContact", checked)
                  }
                  disabled={createMutation.isPending}
                />
                <Label
                  htmlFor="agentregistry"
                  className="font-normal cursor-pointer"
                >
                  agentregistry Support Contact
                </Label>
              </div>
            </div>
          </div>

          {createMutation.isError && (
            <div className="flex items-start gap-2 p-3 bg-destructive/10 text-destructive rounded-md text-sm">
              <AlertCircle className="h-4 w-4 mt-0.5 flex-shrink-0" />
              <div>
                {createMutation.error instanceof Error
                  ? createMutation.error.message
                  : "Failed to create contact"}
              </div>
            </div>
          )}

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={createMutation.isPending}
            >
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={createMutation.isPending}
            >
              {createMutation.isPending && (
                <Loader2 className="h-4 w-4 animate-spin mr-2" />
              )}
              Create Contact
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
