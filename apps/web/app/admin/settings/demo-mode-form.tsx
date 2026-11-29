"use client";
import { FlaskConicalIcon } from "lucide-react";

import { Panel, PanelCard } from "@/components/panel";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DEMO_EMAIL, DEMO_PASSWORD } from "@/lib/demo/constants";

import { setDemoMode } from "../actions/settings";
import { useAction } from "../components/use-action";

const DISABLED_FEATURES = [
  "Account settings (profile, password, 2FA, passkeys, avatar)",
  "SFTP access and file upload, download and remote URL pulls",
  "Deleting the server, inviting team members and ordering servers",
];

export const DemoModeForm = ({ enabled }: { enabled: boolean }) => {
  const { pending, run } = useAction();

  return (
    <Panel title="Demo mode">
      <PanelCard className="flex flex-col gap-4 p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex max-w-2xl flex-col gap-1">
            <span className="flex items-center gap-2 text-sm font-medium">
              <FlaskConicalIcon className="size-4" />
              Demo account and server
              {enabled ? (
                <Badge variant="outline">on</Badge>
              ) : (
                <Badge variant="secondary">off</Badge>
              )}
            </span>
            <p className="text-muted-foreground text-sm">
              Creates a shared demo account with a simulated server, so people
              can try the panel without a real node. The console, power
              controls, stats, files and backups all work against dummy data
              held in memory. Sign-in details are shown on the sign-in page.
            </p>
          </div>
          {enabled ? (
            <div className="flex gap-2">
              <AlertDialog>
                <AlertDialogTrigger asChild>
                  <Button disabled={pending} variant="outline">
                    Reset demo
                  </Button>
                </AlertDialogTrigger>
                <AlertDialogContent>
                  <AlertDialogHeader>
                    <AlertDialogTitle>Reset the demo?</AlertDialogTitle>
                    <AlertDialogDescription>
                      The demo account and server are recreated from scratch.
                      Anyone signed in to the demo is signed out.
                    </AlertDialogDescription>
                  </AlertDialogHeader>
                  <AlertDialogFooter>
                    <AlertDialogCancel>Cancel</AlertDialogCancel>
                    <AlertDialogAction
                      onClick={() => run(() => setDemoMode(true), "Demo reset")}
                    >
                      Reset
                    </AlertDialogAction>
                  </AlertDialogFooter>
                </AlertDialogContent>
              </AlertDialog>
              <AlertDialog>
                <AlertDialogTrigger asChild>
                  <Button disabled={pending} variant="destructive">
                    Turn off
                  </Button>
                </AlertDialogTrigger>
                <AlertDialogContent>
                  <AlertDialogHeader>
                    <AlertDialogTitle>Turn off demo mode?</AlertDialogTitle>
                    <AlertDialogDescription>
                      This deletes the demo account, its sessions, the demo
                      server and its backups and activity, and the demo node and
                      location.
                    </AlertDialogDescription>
                  </AlertDialogHeader>
                  <AlertDialogFooter>
                    <AlertDialogCancel>Cancel</AlertDialogCancel>
                    <AlertDialogAction
                      onClick={() =>
                        run(() => setDemoMode(false), "Demo mode turned off")
                      }
                    >
                      Turn off
                    </AlertDialogAction>
                  </AlertDialogFooter>
                </AlertDialogContent>
              </AlertDialog>
            </div>
          ) : (
            <Button
              disabled={pending}
              onClick={() =>
                run(() => setDemoMode(true), "Demo mode turned on")
              }
            >
              {pending ? "Setting up…" : "Turn on"}
            </Button>
          )}
        </div>

        <div className="grid gap-3 md:grid-cols-2">
          <div className="border-border/60 flex flex-col gap-1 rounded-xl border p-3 text-sm">
            <span className="font-medium">Demo sign-in</span>
            <span className="text-muted-foreground">
              Email: <code className="text-foreground">{DEMO_EMAIL}</code>
            </span>
            <span className="text-muted-foreground">
              Password: <code className="text-foreground">{DEMO_PASSWORD}</code>
            </span>
          </div>
          <div className="border-border/60 flex flex-col gap-1 rounded-xl border p-3 text-sm">
            <span className="font-medium">Disabled for the demo account</span>
            <ul className="text-muted-foreground list-disc pl-4">
              {DISABLED_FEATURES.map((feature) => (
                <li key={feature}>{feature}</li>
              ))}
            </ul>
          </div>
        </div>
      </PanelCard>
    </Panel>
  );
};
