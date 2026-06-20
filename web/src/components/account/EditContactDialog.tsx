import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Loader2, AlertCircle } from "lucide-react";
import { api } from "@/api/client";
import type {
  ContactWithActivity,
  UpdateContactRequest,
  UpdateSupportContactsRequest,
} from "@/api/types";

type SupportFlagKey =
  | "glooEdgeSupportContact"
  | "glooMeshSupportContact"
  | "fipsSupportContact"
  | "agentgatewaySupportContact"
  | "kagentSupportContact"
  | "agentregistrySupportContact";

const SUPPORT_FLAGS: { key: SupportFlagKey; label: string }[] = [
  { key: "glooMeshSupportContact", label: "Gloo Mesh Support Contact" },
  { key: "glooEdgeSupportContact", label: "Gloo Edge Support Contact" },
  { key: "fipsSupportContact", label: "FIPS Support Contact" },
  { key: "agentgatewaySupportContact", label: "agentgateway Support Contact" },
  { key: "kagentSupportContact", label: "kagent Support Contact" },
  { key: "agentregistrySupportContact", label: "agentregistry Support Contact" },
];

interface Props {
  contact: ContactWithActivity;
  companyId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function EditContactDialog({
  contact,
  companyId,
  open,
  onOpenChange,
}: Props) {
  const queryClient = useQueryClient();
  const initialState = () => ({
    firstName: contact.firstName ?? "",
    lastName: contact.lastName ?? "",
    email: contact.email ?? "",
    title: contact.title ?? "",
    phone: contact.phone ?? "",
    glooMeshSupportContact: contact.glooMeshSupportContact,
    glooEdgeSupportContact: contact.glooEdgeSupportContact,
    fipsSupportContact: contact.fipsSupportContact,
    agentgatewaySupportContact: contact.agentgatewaySupportContact,
    kagentSupportContact: contact.kagentSupportContact,
    agentregistrySupportContact: contact.agentregistrySupportContact,
  });
  const [formData, setFormData] = useState(initialState);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  // Reset form when the dialog opens with a (possibly different) contact
  useEffect(() => {
    if (open) {
      setFormData(initialState());
      setErrors({});
      setSubmitError(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, contact]);

  const validate = (): boolean => {
    const next: Record<string, string> = {};
    if (!formData.lastName.trim()) next.lastName = "Last name is required";
    if (!formData.email.trim()) {
      next.email = "Email is required";
    } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(formData.email)) {
      next.email = "Invalid email format";
    }
    setErrors(next);
    return Object.keys(next).length === 0;
  };

  // Build the partial base-field patch (only fields the user actually changed).
  const buildBasePatch = (): UpdateContactRequest => {
    const patch: UpdateContactRequest = {};
    const orig = {
      firstName: contact.firstName ?? "",
      lastName: contact.lastName ?? "",
      email: contact.email ?? "",
      title: contact.title ?? "",
      phone: contact.phone ?? "",
    };
    if (formData.firstName !== orig.firstName) patch.firstName = formData.firstName;
    if (formData.lastName !== orig.lastName) patch.lastName = formData.lastName;
    if (formData.email !== orig.email) patch.email = formData.email;
    if (formData.title !== orig.title) patch.title = formData.title;
    if (formData.phone !== orig.phone) patch.phone = formData.phone;
    return patch;
  };

  // Build the partial support-contacts patch (only flags the user actually toggled).
  const buildSupportPatch = (): UpdateSupportContactsRequest => {
    const patch: UpdateSupportContactsRequest = {};
    for (const { key } of SUPPORT_FLAGS) {
      if (formData[key] !== contact[key]) {
        patch[key] = formData[key];
      }
    }
    return patch;
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!validate()) return;

    const basePatch = buildBasePatch();
    const supportPatch = buildSupportPatch();
    const baseChanged = Object.keys(basePatch).length > 0;
    const supportChanged = Object.keys(supportPatch).length > 0;

    if (!baseChanged && !supportChanged) {
      onOpenChange(false);
      return;
    }

    setSubmitting(true);
    setSubmitError(null);
    try {
      // Salesforce is the system of record for both. Run base-field write first
      // so a SF rejection there doesn't leave support flags partially applied.
      if (baseChanged) {
        await api.updateContact(contact.id, basePatch);
      }
      if (supportChanged) {
        await api.updateContactSupportContacts(contact.id, supportPatch);
      }
      await queryClient.invalidateQueries({
        queryKey: ["company-contacts", companyId],
      });
      await queryClient.invalidateQueries({ queryKey: ["contact", contact.id] });
      onOpenChange(false);
    } catch (err) {
      setSubmitError(
        err instanceof Error ? err.message : "Failed to update contact"
      );
    } finally {
      setSubmitting(false);
    }
  };

  const handleChange = (
    field: keyof typeof formData,
    value: string | boolean
  ) => {
    setFormData((prev) => ({ ...prev, [field]: value }));
    if (typeof value === "string" && errors[field as string]) {
      setErrors((prev) => {
        const next = { ...prev };
        delete next[field as string];
        return next;
      });
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Edit Contact</DialogTitle>
          <DialogDescription>
            Changes are written to Salesforce and mirrored locally.
          </DialogDescription>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="firstName">First Name</Label>
            <Input
              id="firstName"
              value={formData.firstName}
              onChange={(e) => handleChange("firstName", e.target.value)}
              disabled={submitting}
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="lastName">
              Last Name <span className="text-destructive">*</span>
            </Label>
            <Input
              id="lastName"
              value={formData.lastName}
              onChange={(e) => handleChange("lastName", e.target.value)}
              disabled={submitting}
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
              value={formData.email}
              onChange={(e) => handleChange("email", e.target.value)}
              disabled={submitting}
            />
            {errors.email && (
              <div className="flex items-center gap-2 text-sm text-destructive">
                <AlertCircle className="h-4 w-4" />
                {errors.email}
              </div>
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="title">Title</Label>
            <Input
              id="title"
              value={formData.title}
              onChange={(e) => handleChange("title", e.target.value)}
              disabled={submitting}
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="phone">Phone</Label>
            <Input
              id="phone"
              value={formData.phone}
              onChange={(e) => handleChange("phone", e.target.value)}
              disabled={submitting}
            />
          </div>

          <div className="space-y-3 pt-4 border-t">
            <Label className="text-sm font-medium">Support Contacts</Label>
            <div className="space-y-2">
              {SUPPORT_FLAGS.map((f) => (
                <div key={f.key} className="flex items-center gap-2">
                  <Checkbox
                    id={`edit-${f.key}`}
                    checked={formData[f.key]}
                    onCheckedChange={(checked) =>
                      handleChange(f.key, checked === true)
                    }
                    disabled={submitting}
                  />
                  <Label
                    htmlFor={`edit-${f.key}`}
                    className="font-normal cursor-pointer"
                  >
                    {f.label}
                  </Label>
                </div>
              ))}
            </div>
          </div>

          {submitError && (
            <div className="flex items-start gap-2 p-3 bg-destructive/10 text-destructive rounded-md text-sm">
              <AlertCircle className="h-4 w-4 mt-0.5 flex-shrink-0" />
              <div>{submitError}</div>
            </div>
          )}

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={submitting}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={submitting}>
              {submitting && <Loader2 className="h-4 w-4 animate-spin mr-2" />}
              Save
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
