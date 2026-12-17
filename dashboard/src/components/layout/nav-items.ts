import AssessmentOutlinedIcon from "@mui/icons-material/AssessmentOutlined";
import CalendarMonthOutlinedIcon from "@mui/icons-material/CalendarMonthOutlined";
import CloudUploadOutlinedIcon from "@mui/icons-material/CloudUploadOutlined";
import DashboardOutlinedIcon from "@mui/icons-material/DashboardOutlined";
import FactCheckOutlinedIcon from "@mui/icons-material/FactCheckOutlined";
import HistoryOutlinedIcon from "@mui/icons-material/HistoryOutlined";
import PlayCircleOutlineIcon from "@mui/icons-material/PlayCircleOutline";
import RuleOutlinedIcon from "@mui/icons-material/RuleOutlined";
import SettingsOutlinedIcon from "@mui/icons-material/SettingsOutlined";
import type { SvgIconProps } from "@mui/material/SvgIcon";
import type { ComponentType } from "react";

import { can, type Permission } from "@/lib/auth/permissions";

export type NavItem = {
  href: string;
  label: string;
  icon: ComponentType<SvgIconProps>;
  permission: Permission;
  exact?: boolean;
};

export const navItems: NavItem[] = [
  {
    href: "/dashboard",
    label: "Dashboard",
    icon: DashboardOutlinedIcon,
    permission: "financial.read",
    exact: true,
  },
  {
    href: "/exceptions",
    label: "Exceptions",
    icon: RuleOutlinedIcon,
    permission: "financial.read",
  },
  {
    href: "/approvals",
    label: "Approvals",
    icon: FactCheckOutlinedIcon,
    permission: "approval.decide",
  },
  {
    href: "/ingestion",
    label: "Ingestion",
    icon: CloudUploadOutlinedIcon,
    permission: "financial.read",
  },
  {
    href: "/runs",
    label: "Runs",
    icon: PlayCircleOutlineIcon,
    permission: "financial.read",
  },
  {
    href: "/periods",
    label: "Periods",
    icon: CalendarMonthOutlinedIcon,
    permission: "financial.read",
  },
  {
    href: "/reports",
    label: "Reports",
    icon: AssessmentOutlinedIcon,
    permission: "financial.read",
  },
  {
    href: "/audit",
    label: "Audit",
    icon: HistoryOutlinedIcon,
    permission: "audit.read",
  },
  {
    href: "/settings",
    label: "Settings",
    icon: SettingsOutlinedIcon,
    permission: "config.read",
  },
];

export function visibleNavItems(roles: readonly string[]): NavItem[] {
  return navItems.filter((item) => can(roles, item.permission));
}

export function activeNavItem(pathname: string): NavItem | undefined {
  return [...navItems]
    .sort((left, right) => right.href.length - left.href.length)
    .find(
      (item) =>
        pathname === item.href || (!item.exact && pathname.startsWith(`${item.href}/`)),
    );
}
