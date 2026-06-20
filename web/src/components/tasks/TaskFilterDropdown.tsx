import { useState } from "react";
import { Check, ChevronsUpDown } from "lucide-react";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";

interface TaskFilterDropdownProps<T extends { id: string; name: string }> {
  options: T[];
  value: string | null;
  onValueChange: (value: string | null) => void;
  placeholder: string;
  emptyText: string;
  searchPlaceholder: string;
  className?: string;
  renderOption?: (option: T) => React.ReactNode;
  /** Special options that appear at the top (e.g., "Unassigned", "No Account") */
  specialOptions?: Array<{ id: string; label: string }>;
  /** Value to emit when "All" is selected (default: null). Use "__all__" to distinguish from "no selection" */
  allValue?: string | null;
}

export function TaskFilterDropdown<T extends { id: string; name: string }>({
  options,
  value,
  onValueChange,
  placeholder,
  emptyText,
  searchPlaceholder,
  className,
  renderOption,
  specialOptions = [],
  allValue = null,
}: TaskFilterDropdownProps<T>) {
  const [open, setOpen] = useState(false);

  // Find selected option
  const selectedOption = options.find((opt) => opt.id === value);
  const selectedSpecial = specialOptions.find((opt) => opt.id === value);

  // Get display text
  const displayText = selectedSpecial
    ? selectedSpecial.label
    : selectedOption
      ? renderOption
        ? null // Will use renderOption
        : selectedOption.name
      : placeholder;

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-expanded={open}
          className={cn("justify-between font-normal", className)}
        >
          <span className="truncate">
            {selectedOption && renderOption ? (
              renderOption(selectedOption)
            ) : (
              displayText
            )}
          </span>
          <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[280px] p-0" align="start">
        <Command>
          <CommandInput placeholder={searchPlaceholder} />
          <CommandList>
            <CommandEmpty>{emptyText}</CommandEmpty>
            <CommandGroup>
              {/* "All" option to clear filter */}
              <CommandItem
                value="__all__"
                onSelect={() => {
                  onValueChange(allValue);
                  setOpen(false);
                }}
              >
                <Check
                  className={cn(
                    "mr-2 h-4 w-4",
                    value === null || value === allValue ? "opacity-100" : "opacity-0"
                  )}
                />
                {placeholder}
              </CommandItem>

              {/* Special options (e.g., "Unassigned", "No Account") */}
              {specialOptions.map((special) => (
                <CommandItem
                  key={special.id}
                  value={special.label}
                  onSelect={() => {
                    onValueChange(special.id);
                    setOpen(false);
                  }}
                >
                  <Check
                    className={cn(
                      "mr-2 h-4 w-4",
                      value === special.id ? "opacity-100" : "opacity-0"
                    )}
                  />
                  {special.label}
                </CommandItem>
              ))}

              {/* Regular options */}
              {options.map((option) => (
                <CommandItem
                  key={option.id}
                  value={option.name}
                  onSelect={() => {
                    onValueChange(option.id);
                    setOpen(false);
                  }}
                >
                  <Check
                    className={cn(
                      "mr-2 h-4 w-4",
                      value === option.id ? "opacity-100" : "opacity-0"
                    )}
                  />
                  {renderOption ? renderOption(option) : option.name}
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
