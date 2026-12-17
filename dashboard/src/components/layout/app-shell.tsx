"use client";

import CloseIcon from "@mui/icons-material/Close";
import ExpandMoreIcon from "@mui/icons-material/ExpandMore";
import LogoutIcon from "@mui/icons-material/Logout";
import MenuIcon from "@mui/icons-material/Menu";
import AppBar from "@mui/material/AppBar";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Divider from "@mui/material/Divider";
import Drawer from "@mui/material/Drawer";
import IconButton from "@mui/material/IconButton";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemIcon from "@mui/material/ListItemIcon";
import ListItemText from "@mui/material/ListItemText";
import Menu from "@mui/material/Menu";
import MenuItem from "@mui/material/MenuItem";
import Toolbar from "@mui/material/Toolbar";
import Typography from "@mui/material/Typography";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useState, type MouseEvent, type ReactNode } from "react";

import { getBrowserApi } from "@/api/browser";
import type { AuthResponse } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { useSnackbar } from "@/providers/snackbar-provider";
import { fontFamilies, ledgerPalette } from "@/theme/tokens";

import { activeNavItem, visibleNavItems, type NavItem } from "./nav-items";

const sidebarWidth = 236;

const roleLabels: Record<string, string> = {
  analyst: "Analyst",
  supervisor: "Supervisor",
  admin: "Admin",
};

function roleSummary(roles: readonly string[]): string {
  return roles.map((role) => roleLabels[role] ?? role).join(" · ");
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  const first = parts[0]?.[0] ?? "?";
  const last = parts.length > 1 ? (parts[parts.length - 1]?.[0] ?? "") : "";
  return `${first}${last}`.toUpperCase();
}

function BrandMark() {
  return (
    <Box
      aria-hidden="true"
      sx={{
        width: 30,
        height: 30,
        borderRadius: 1,
        border: "1px solid rgba(255, 252, 246, 0.36)",
        display: "grid",
        placeItems: "center",
        flexShrink: 0,
      }}
    >
      <svg width="17" height="17" viewBox="0 0 17 17" fill="none">
        <path
          d="M2.5 4.5h12M2.5 8.5h12M2.5 12.5h8"
          stroke="#FFFCF6"
          strokeWidth="1.6"
          strokeLinecap="round"
        />
      </svg>
    </Box>
  );
}

function SidebarContent({
  session,
  items,
  pathname,
  onNavigate,
}: {
  session: AuthResponse;
  items: NavItem[];
  pathname: string;
  onNavigate?: () => void;
}) {
  return (
    <Box
      sx={{
        height: "100%",
        display: "flex",
        flexDirection: "column",
        backgroundColor: ledgerPalette.greenDark,
        color: ledgerPalette.paperRaised,
      }}
    >
      <Box sx={{ px: 2.5, py: 2.25, display: "flex", alignItems: "center", gap: 1.5 }}>
        <BrandMark />
        <Box>
          <Typography
            sx={{
              fontFamily: fontFamilies.mono,
              fontSize: "0.82rem",
              fontWeight: 600,
              letterSpacing: "0.12em",
              lineHeight: 1.2,
            }}
          >
            FORSETI
          </Typography>
          <Typography sx={{ fontSize: "0.68rem", color: "rgba(255, 252, 246, 0.72)", mt: 0.25 }}>
            Rekonsiliasi keuangan
          </Typography>
        </Box>
      </Box>
      <Divider sx={{ borderColor: "rgba(255, 252, 246, 0.14)" }} />
      <Box component="nav" aria-label="Navigasi utama" sx={{ flex: 1, overflowY: "auto", p: 1.25 }}>
        <List disablePadding>
          {items.map((item) => {
            const Icon = item.icon;
            const isActive = activeNavItem(pathname)?.href === item.href;
            return (
              <ListItem key={item.href} disablePadding sx={{ mb: 0.5 }}>
                <ListItemButton
                  component={Link}
                  href={item.href}
                  selected={isActive}
                  aria-current={isActive ? "page" : undefined}
                  {...(onNavigate ? { onClick: onNavigate } : {})}
                  sx={{
                    borderRadius: 1,
                    minHeight: 38,
                    px: 1.25,
                    color: isActive ? ledgerPalette.paperRaised : "rgba(255, 252, 246, 0.72)",
                    "&.Mui-selected": {
                      backgroundColor: "rgba(255, 252, 246, 0.14)",
                      color: ledgerPalette.paperRaised,
                    },
                    "&.Mui-selected:hover": {
                      backgroundColor: "rgba(255, 252, 246, 0.18)",
                    },
                    "&:hover": {
                      backgroundColor: "rgba(255, 252, 246, 0.08)",
                    },
                    "& .MuiListItemIcon-root": {
                      minWidth: 30,
                      color: "inherit",
                    },
                    "& .MuiListItemText-primary": {
                      fontSize: "0.82rem",
                      fontWeight: isActive ? 600 : 500,
                    },
                  }}
                >
                  <ListItemIcon>
                    <Icon sx={{ fontSize: 19 }} />
                  </ListItemIcon>
                  <ListItemText primary={item.label} />
                </ListItemButton>
              </ListItem>
            );
          })}
        </List>
      </Box>
      <Box
        sx={{
          px: 2.5,
          py: 1.75,
          borderTop: "1px solid rgba(255, 252, 246, 0.14)",
        }}
      >
        <Typography
          sx={{
            fontFamily: fontFamilies.mono,
            fontSize: "0.66rem",
            color: "rgba(255, 252, 246, 0.74)",
          }}
        >
          {session.organization.slug} · GMT+7
        </Typography>
      </Box>
    </Box>
  );
}

export function AppShell({ session, children }: { session: AuthResponse; children: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { notify } = useSnackbar();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [userMenuAnchor, setUserMenuAnchor] = useState<HTMLElement | null>(null);
  const [isLoggingOut, setIsLoggingOut] = useState(false);

  const items = visibleNavItems(session.roles);
  const current = activeNavItem(pathname);
  const pageTitle = current?.label ?? "FORSETI";

  const handleOpenUserMenu = (event: MouseEvent<HTMLElement>) => {
    setUserMenuAnchor(event.currentTarget);
  };

  const handleCloseUserMenu = () => {
    setUserMenuAnchor(null);
  };

  const handleLogout = async () => {
    setUserMenuAnchor(null);
    setIsLoggingOut(true);
    try {
      await getBrowserApi().auth.logout();
      router.replace("/login");
      router.refresh();
    } catch (error) {
      const apiError = normalizeApiError(error);
      notify(apiError.message, "error");
    } finally {
      setIsLoggingOut(false);
    }
  };

  return (
    <Box sx={{ display: "flex", minHeight: "100dvh", backgroundColor: "background.default" }}>
      <Box
        component="a"
        href="#main-content"
        sx={{
          position: "absolute",
          left: -9999,
          top: 8,
          zIndex: 2000,
          px: 2,
          py: 1,
          backgroundColor: "background.paper",
          border: "1px solid",
          borderColor: "primary.main",
          borderRadius: 1,
          fontSize: "0.8rem",
          textDecoration: "none",
          "&:focus": { left: 8 },
        }}
      >
        Lewati ke konten utama
      </Box>

      <Box
        component="aside"
        sx={{
          display: { xs: "none", lg: "block" },
          width: sidebarWidth,
          flexShrink: 0,
          position: "sticky",
          top: 0,
          height: "100dvh",
        }}
      >
        <SidebarContent session={session} items={items} pathname={pathname} />
      </Box>

      <Drawer
        open={mobileOpen}
        onClose={() => setMobileOpen(false)}
        ModalProps={{ keepMounted: true }}
        sx={{
          display: { xs: "block", lg: "none" },
          "& .MuiDrawer-paper": {
            width: 250,
            border: 0,
            backgroundColor: ledgerPalette.greenDark,
          },
        }}
      >
        <Box sx={{ position: "relative", height: "100%" }}>
          <IconButton
            aria-label="Tutup navigasi"
            onClick={() => setMobileOpen(false)}
            sx={{
              position: "absolute",
              top: 12,
              right: 10,
              zIndex: 1,
              color: ledgerPalette.paperRaised,
            }}
          >
            <CloseIcon fontSize="small" />
          </IconButton>
          <SidebarContent
            session={session}
            items={items}
            pathname={pathname}
            onNavigate={() => setMobileOpen(false)}
          />
        </Box>
      </Drawer>

      <Box sx={{ flex: 1, minWidth: 0, display: "flex", flexDirection: "column" }}>
        <AppBar
          position="sticky"
          sx={{
            zIndex: (theme) => theme.zIndex.drawer + 1,
          }}
        >
          <Toolbar
            sx={{
              minHeight: 58,
              justifyContent: "space-between",
              gap: 2,
              px: { xs: 2, md: 3 },
            }}
          >
            <Box sx={{ display: "flex", alignItems: "center", gap: 1, minWidth: 0 }}>
              <IconButton
                aria-label="Buka navigasi"
                onClick={() => setMobileOpen(true)}
                sx={{
                  display: { xs: "inline-flex", lg: "none" },
                  color: "text.primary",
                }}
              >
                <MenuIcon fontSize="small" />
              </IconButton>
              <Typography
                component="h1"
                sx={{ fontSize: "1rem", fontWeight: 600, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}
              >
                {pageTitle}
              </Typography>
            </Box>

            <Box sx={{ display: "flex", alignItems: "center", gap: { xs: 0.5, sm: 1.5 } }}>
              <Box
                sx={{
                  display: { xs: "none", sm: "flex" },
                  alignItems: "center",
                  gap: 1,
                  px: 1.25,
                  py: 0.5,
                  border: "1px solid",
                  borderColor: "divider",
                  borderRadius: 1,
                  backgroundColor: "background.default",
                }}
              >
                <Typography sx={{ fontSize: "0.68rem", color: "text.secondary" }}>
                  Organisasi
                </Typography>
                <Typography
                  sx={{
                    fontFamily: fontFamilies.mono,
                    fontSize: "0.72rem",
                    fontWeight: 600,
                  }}
                >
                  {session.organization.slug}
                </Typography>
              </Box>

              <Button
                id="user-menu-button"
                aria-controls={userMenuAnchor ? "user-menu" : undefined}
                aria-haspopup="true"
                aria-expanded={userMenuAnchor ? "true" : undefined}
                onClick={handleOpenUserMenu}
                color="inherit"
                endIcon={<ExpandMoreIcon sx={{ fontSize: 18 }} />}
                sx={{
                  minHeight: 36,
                  px: 1,
                  fontWeight: 500,
                  "&:hover": { backgroundColor: "background.default" },
                }}
              >
                <Box sx={{ textAlign: "left", display: { xs: "none", sm: "block" } }}>
                  <Typography sx={{ fontSize: "0.78rem", fontWeight: 600, lineHeight: 1.2 }}>
                    {session.user.name}
                  </Typography>
                  <Typography sx={{ fontSize: "0.66rem", color: "text.secondary", lineHeight: 1.3 }}>
                    {roleSummary(session.roles)}
                  </Typography>
                </Box>
                <Box
                  component="span"
                  sx={{
                    display: { xs: "inline-flex", sm: "none" },
                    alignItems: "center",
                    justifyContent: "center",
                    width: 28,
                    height: 28,
                    borderRadius: 1,
                    border: "1px solid",
                    borderColor: "divider",
                    fontSize: "0.7rem",
                    fontWeight: 600,
                  }}
                >
                  {initials(session.user.name)}
                </Box>
              </Button>
              <Menu
                id="user-menu"
                anchorEl={userMenuAnchor}
                open={Boolean(userMenuAnchor)}
                onClose={handleCloseUserMenu}
                anchorOrigin={{ vertical: "bottom", horizontal: "right" }}
                transformOrigin={{ vertical: "top", horizontal: "right" }}
                slotProps={{ list: { "aria-labelledby": "user-menu-button" } }}
              >
                <Box sx={{ px: 2, py: 1.25, maxWidth: 280 }}>
                  <Typography sx={{ fontSize: "0.8rem", fontWeight: 600 }}>
                    {session.user.name}
                  </Typography>
                  <Typography
                    sx={{ fontSize: "0.72rem", color: "text.secondary", wordBreak: "break-all" }}
                  >
                    {session.user.email}
                  </Typography>
                  <Typography
                    sx={{
                      mt: 0.75,
                      fontFamily: fontFamilies.mono,
                      fontSize: "0.66rem",
                      color: "text.secondary",
                    }}
                  >
                    {session.organization.name} · {roleSummary(session.roles)}
                  </Typography>
                </Box>
                <Divider />
                <MenuItem onClick={handleLogout} disabled={isLoggingOut}>
                  <ListItemIcon>
                    <LogoutIcon fontSize="small" />
                  </ListItemIcon>
                  {isLoggingOut ? "Mengakhiri sesi..." : "Keluar"}
                </MenuItem>
              </Menu>
            </Box>
          </Toolbar>
        </AppBar>

        <Box
          component="main"
          id="main-content"
          tabIndex={-1}
          sx={{
            flex: 1,
            width: "100%",
            maxWidth: 1520,
            mx: "auto",
            px: { xs: 2, sm: 3, lg: 4 },
            py: { xs: 2.5, md: 3.5 },
            outline: "none",
          }}
        >
          {children}
        </Box>
      </Box>
    </Box>
  );
}
