"use client";

import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Tab from "@mui/material/Tab";
import Tabs from "@mui/material/Tabs";
import Typography from "@mui/material/Typography";
import Stack from "@mui/material/Stack";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { SettingsAccountsSection } from "./accounts-section";
import { SettingsAPIKeysSection } from "./api-keys-section";
import { SettingsFeeReserveSection } from "./fee-reserve-section";
import { SettingsOrganizationSection } from "./organization-section";
import { SettingsRulesWindowsSection } from "./rules-windows-section";
import { SettingsUsersSection } from "./users-section";

type SettingsTab = "accounts" | "fees" | "rules" | "api-keys" | "organization" | "users";

const tabLabels: { value: SettingsTab; label: string }[] = [
  { value: "accounts", label: "Provider & bank" },
  { value: "fees", label: "Fee & reserve" },
  { value: "rules", label: "Rules & windows" },
  { value: "api-keys", label: "API keys" },
  { value: "organization", label: "Organisasi" },
  { value: "users", label: "Pengguna" },
];

function parseTab(value: string | null, allowed: SettingsTab[]): SettingsTab {
  const tab = tabLabels.find((item) => item.value === value)?.value;
  if (tab && allowed.includes(tab)) {
    return tab;
  }
  return "accounts";
}

export function SettingsView({
  canProviderWrite,
  canBankWrite,
  canRuleWrite,
  canAPIKeyWrite,
  canOrganizationWrite,
  canUserWrite,
  today,
}: {
  canProviderWrite: boolean;
  canBankWrite: boolean;
  canRuleWrite: boolean;
  canAPIKeyWrite: boolean;
  canOrganizationWrite: boolean;
  canUserWrite: boolean;
  today: string;
}) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const allowedTabs: SettingsTab[] = [
    "accounts",
    "fees",
    "rules",
    ...(canAPIKeyWrite ? (["api-keys"] as const) : []),
    ...(canOrganizationWrite ? (["organization"] as const) : []),
    ...(canUserWrite ? (["users"] as const) : []),
  ];
  const currentTab = parseTab(searchParams.get("tab"), allowedTabs);

  const handleTabChange = (next: SettingsTab) => {
    router.replace(next === "accounts" ? pathname : `${pathname}?tab=${next}`, {
      scroll: false,
    });
  };

  return (
    <Stack spacing={2.5}>
      <Box component="header">
        <Typography variant="h2" component="h2">
          Settings
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.75 }}>
          Konfigurasi provider, bank, fee, reserve, rule, expected window, API key, dan
          organisasi. Kontrol perubahan mengikuti role Anda.
        </Typography>
      </Box>

      <Paper sx={{ px: 1.5, pt: 0.5 }}>
        <Tabs
          value={currentTab}
          onChange={(_, value: SettingsTab) => handleTabChange(value)}
          aria-label="Bagian settings"
          variant="scrollable"
          scrollButtons="auto"
        >
          {tabLabels
            .filter((item) => allowedTabs.includes(item.value))
            .map((item) => (
              <Tab key={item.value} label={item.label} value={item.value} />
            ))}
        </Tabs>
      </Paper>

      {currentTab === "accounts" ? (
        <SettingsAccountsSection
          canWriteProvider={canProviderWrite}
          canWriteBank={canBankWrite}
        />
      ) : null}
      {currentTab === "fees" ? (
        <SettingsFeeReserveSection canWrite={canProviderWrite} today={today} />
      ) : null}
      {currentTab === "rules" ? (
        <SettingsRulesWindowsSection canWrite={canRuleWrite} today={today} />
      ) : null}
      {currentTab === "api-keys" && canAPIKeyWrite ? <SettingsAPIKeysSection /> : null}
      {currentTab === "organization" && canOrganizationWrite ? (
        <SettingsOrganizationSection />
      ) : null}
      {currentTab === "users" && canUserWrite ? <SettingsUsersSection /> : null}
    </Stack>
  );
}
