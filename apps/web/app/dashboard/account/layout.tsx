import { FlaskConicalIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Panel, PanelCard } from "@/components/panel";
import { DEMO_DISABLED_MESSAGE } from "@/lib/demo/constants";
import { isDemoUser } from "@/lib/demo/guard";
import { isStaff, requireUser } from "@/lib/session";
import { customersUseBytepay, getPanelSettings } from "@/lib/settings";

import { PageBody, PageHeader } from "../components/page-header";
import { AccountTabs } from "./components/account-tabs";

const AccountLayout = async ({ children }: { children: ReactNode }) => {
  const user = await requireUser();
  if (isDemoUser(user)) {
    return (
      <>
        <PageHeader title="Account" />
        <PageBody>
          <Panel title="Demo account">
            <PanelCard className="flex items-start gap-3 p-4">
              <FlaskConicalIcon className="text-muted-foreground mt-0.5 size-4 shrink-0" />
              <p className="text-muted-foreground text-sm">
                {DEMO_DISABLED_MESSAGE} The demo account is shared, so its
                profile, password and security settings can&apos;t be changed.
              </p>
            </PanelCard>
          </Panel>
        </PageBody>
      </>
    );
  }
  const { billingProvider } = await getPanelSettings();
  return (
    <>
      <PageHeader flush title="Account">
        <AccountTabs
          showSecurity={!customersUseBytepay(billingProvider) || isStaff(user)}
        />
      </PageHeader>
      {children}
    </>
  );
};

export default AccountLayout;
