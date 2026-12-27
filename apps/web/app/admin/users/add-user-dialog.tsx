"use client";

import { UserPlus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { apiFetch } from "@/lib/api-fetch";
import { useBranding } from "@/providers/branding";

export const AddUserDialog = ({ onCreated }: { onCreated: () => void }) => {
  const { bytepayLogin } = useBranding();
  const [open, setOpen] = useState(false);
  const [role, setRole] = useState("user");
  const [pending, setPending] = useState(false);

  const handleOpenChange = (next: boolean) => {
    setOpen(next);
    if (next) {
      setRole("user");
    }
  };

  const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const email = String(form.get("email"));
    setPending(true);
    try {
      const res = await apiFetch("/api/admin/users", {
        body: JSON.stringify({
          email,
          name: String(form.get("name")),
          password: String(form.get("password")),
          role,
        }),
        headers: { "Content-Type": "application/json" },
        method: "POST",
      });
      if (!res.ok) {
        const json = (await res.json().catch(() => ({}))) as {
          error?: string;
        };
        toast.error(json.error ?? "Failed to add the user.");
        return;
      }
      toast.success(`${email} has been added.`);
      setOpen(false);
      onCreated();
    } catch {
      toast.error("Something went wrong");
    } finally {
      setPending(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogTrigger asChild>
        <Button className="shrink-0">
          <UserPlus className="size-4" />
          Add user
        </Button>
      </DialogTrigger>
      <DialogContent>
        <form className="flex flex-col gap-4" onSubmit={handleSubmit}>
          <DialogHeader>
            <DialogTitle>Add a user</DialogTitle>
            <DialogDescription>
              They can sign in straight away with this email and password.
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="new-user-name">Name</Label>
            <Input
              autoComplete="off"
              id="new-user-name"
              maxLength={100}
              name="name"
              required
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="new-user-email">Email</Label>
            <Input
              autoComplete="off"
              id="new-user-email"
              name="email"
              required
              type="email"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="new-user-password">Password</Label>
            <Input
              autoComplete="new-password"
              id="new-user-password"
              maxLength={128}
              minLength={8}
              name="password"
              required
              type="password"
            />
            <p className="text-muted-foreground text-xs">
              At least 8 characters.
            </p>
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="new-user-role">Role</Label>
            <Select onValueChange={setRole} value={role}>
              <SelectTrigger className="w-full" id="new-user-role">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="user">User</SelectItem>
                <SelectItem value="admin">Admin</SelectItem>
              </SelectContent>
            </Select>
            {bytepayLogin && role === "user" && (
              <p className="text-xs text-amber-600 dark:text-amber-400">
                Users sign in through BytePay on this panel, so this password
                won&apos;t work while BytePay is on.
              </p>
            )}
          </div>
          <DialogFooter>
            <Button
              onClick={() => setOpen(false)}
              type="button"
              variant="outline"
            >
              Cancel
            </Button>
            <Button disabled={pending} type="submit">
              {pending ? "Adding…" : "Add user"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
};
