import { EyeIcon } from "@phosphor-icons/react/dist/csr/Eye";
import { EyeSlashIcon } from "@phosphor-icons/react/dist/csr/EyeSlash";
import { cn } from "cn";
import { useState, type ComponentProps, type MouseEvent } from "react";

import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";

// Every Input prop but the type, which the toggle owns.
type PasswordInputProps = Omit<ComponentProps<typeof Input>, "type">;

// The toggle takes no focus on a click, so the field keeps it, and with it
// the cursor; a keyboard user still reaches it with Tab.
function keepFocusInField(event: MouseEvent) {
  event.preventDefault();
}

// A password field whose value can be shown, so a typo shows without a
// second field to confirm it (ADR 0054): a toggle button inside the
// field's right edge switches it between hidden and shown. The props,
// autocomplete, name, aria-invalid and ref among them, go to the input.
// The value and the cursor stay as they are, since only the input's type
// changes.
export function PasswordInput({ className, ...props }: PasswordInputProps) {
  const [shown, setShown] = useState(false);
  const type = shown ? "text" : "password";
  const Icon = shown ? EyeSlashIcon : EyeIcon;

  return (
    <div className="relative">
      <Input {...props} type={type} className={cn("pr-8", className)} />
      <Button
        type="button"
        variant="ghost"
        size="icon-xs"
        className="absolute top-1/2 right-1 -translate-y-1/2"
        aria-label="Show password"
        aria-pressed={shown}
        onMouseDown={keepFocusInField}
        onClick={() => setShown(!shown)}
      >
        <Icon aria-hidden="true" />
      </Button>
    </div>
  );
}
