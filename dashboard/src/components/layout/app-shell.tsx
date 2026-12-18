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
import { fontFamilies, layout, palette, radii } from "@/theme/tokens";

import { activeNavItem, visibleNavItems, type NavItem } from "./nav-items";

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
        backgroundColor: palette.surface0,
        color: palette.ink,
      }}
    >
      <Box sx={{ px: 2.5, pt: 2.5, pb: 2 }}>
        <Typography
          component="span"
          sx={{
            display: "block",
            fontSize: "1.0625rem",
            fontWeight: 700,
            letterSpacing: "-0.03em",
            lineHeight: 1.15,
          }}
        >
          FORSETI
        </Typography>
        <Typography
          component="span"
          sx={{ display: "block", mt: 0.25, fontSize: "0.6875rem", color: palette.inkMuted }}
        >
          Rekonsiliasi keuangan
        </Typography>
      </Box>

      <Box component="nav" aria-label="Navigasi utama" sx={{ flex: 1, overflowY: "auto", px: 1.5 }}>
        <List disablePadding sx={{ display: "grid", gap: 0.5 }}>
          {items.map((item) => {
            const Icon = item.icon;
            const isActive = activeNavItem(pathname)?.href === item.href;
            return (
              <ListItem key={item.href} disablePadding>
                <ListItemButton
                  component={Link}
                  href={item.href}
                  selected={isActive}
                  aria-current={isActive ? "page" : undefined}
                  {...(onNavigate ? { onClick: onNavigate } : {})}
                  sx={{
                    minHeight: { xs: 44, lg: 40 },
                    px: 1.5,
                    py: 0.75,
                    color: isActive ? palette.surface0 : palette.inkMuted,
                    backgroundColor: isActive ? palette.ink : "transparent",
                    "&.Mui-selected": {
                      backgroundColor: palette.ink,
                      color: palette.surface0,
                    },
                    "&.Mui-selected:hover": {
                      backgroundColor: palette.inkSoft,
                    },
                    "&:hover": {
                      backgroundColor: isActive ? palette.inkSoft : palette.surface2,
                      color: isActive ? palette.surface0 : palette.ink,
                    },
                    "& .MuiListItemIcon-root": {
                      minWidth: 30,
                      color: "inherit",
                    },
                    "& .MuiListItemText-primary": {
                      fontSize: "0.8125rem",
                      fontWeight: isActive ? 600 : 500,
                    },
                  }}
                >
                  <ListItemIcon>
                    <Icon sx={{ fontSize: 18 }} />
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
          m: 1.5,
          p: 1.5,
          borderRadius: `${radii.panel}px`,
          border: "1px solid",
          borderColor: "divider",
          backgroundColor: palette.surface1,
        }}
      >
        <Typography
          sx={{
            fontSize: "0.625rem",
            fontWeight: 600,
            letterSpacing: "0.06em",
            textTransform: "uppercase",
            color: palette.inkMuted,
          }}
        >
          Organisasi
        </Typography>
        <Typography sx={{ mt: 0.5, fontSize: "0.78rem", fontWeight: 600 }}>
          {session.organization.name}
        </Typography>
        <Typography
          sx={{
            mt: 0.25,
            fontFamily: fontFamilies.mono,
            fontSize: "0.68rem",
            color: palette.inkMuted,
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
          backgroundColor: palette.surface1,
          border: "1px solid",
          borderColor: palette.ink,
          borderRadius: 1,
          fontSize: "0.8rem",
          fontWeight: 600,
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
          width: layout.railWidth,
          flexShrink: 0,
          position: "sticky",
          top: 0,
          height: "100dvh",
          borderRight: "1px solid",
          borderColor: "divider",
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
            width: 280,
            border: 0,
            backgroundColor: palette.surface0,
          },
        }}
      >
        <Box sx={{ position: "relative", height: "100%" }}>
          <IconButton
            aria-label="Tutup navigasi"
            onClick={() => setMobileOpen(false)}
            sx={{
              position: "absolute",
              top: 10,
              right: 10,
              zIndex: 1,
              color: palette.ink,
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
        <AppBar position="sticky">
          <Toolbar
            sx={{
              minHeight: `${layout.topbarHeight}px !important`,
              justifyContent: "space-between",
              gap: 2,
              px: { xs: 2, sm: 3.5, xl: 4 },
            }}
          >
            <Box sx={{ display: "flex", alignItems: "center", gap: 1, minWidth: 0 }}>
              <IconButton
                aria-label="Buka navigasi"
                onClick={() => setMobileOpen(true)}
                sx={{
                  display: { xs: "inline-flex", lg: "none" },
                  color: palette.ink,
                  ml: -0.75,
                }}
              >
                <MenuIcon fontSize="small" />
              </IconButton>
              <Typography
                component="h1"
                sx={{
                  fontSize: "0.8125rem",
                  fontWeight: 600,
                  letterSpacing: 0,
                  color: palette.inkMuted,
                  whiteSpace: "nowrap",
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                }}
              >
                {pageTitle}
              </Typography>
            </Box>

            <Box sx={{ display: "flex", alignItems: "center", gap: { xs: 1, sm: 2 } }}>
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
                  backgroundColor: palette.surface1,
                }}
              >
                <Typography sx={{ fontSize: "0.6875rem", color: palette.inkMuted }}>
                  Organisasi
                </Typography>
                <Typography
                  sx={{
                    fontFamily: fontFamilies.mono,
                    fontSize: "0.7rem",
                    fontWeight: 600,
                  }}
                >
                  {session.organization.slug}
                </Typography>
              </Box>

              <Typography
                sx={{
                  display: { xs: "none", md: "block" },
                  fontFamily: fontFamilies.mono,
                  fontSize: "0.6875rem",
                  color: palette.inkMuted,
                }}
              >
                GMT+7
              </Typography>

              <Button
                id="user-menu-button"
                aria-controls={userMenuAnchor ? "user-menu" : undefined}
                aria-haspopup="true"
                aria-expanded={userMenuAnchor ? "true" : undefined}
                onClick={handleOpenUserMenu}
                color="inherit"
                endIcon={<ExpandMoreIcon sx={{ fontSize: 17, color: palette.inkMuted }} />}
                sx={{
                  minHeight: { xs: 44, sm: 36 },
                  px: 0.75,
                  gap: 0.5,
                  fontWeight: 500,
                  "&:hover": { backgroundColor: palette.surface2 },
                }}
              >
                <Box
                  component="span"
                  aria-hidden="true"
                  sx={{
                    display: "inline-flex",
                    alignItems: "center",
                    justifyContent: "center",
                    width: 30,
                    height: 30,
                    borderRadius: "50%",
                    backgroundColor: palette.surface1,
                    border: "1px solid",
                    borderColor: palette.lineStrong,
                    fontSize: "0.6875rem",
                    fontWeight: 600,
                    flexShrink: 0,
                  }}
                >
                  {initials(session.user.name)}
                </Box>
                <Box sx={{ textAlign: "left", display: { xs: "none", sm: "block" } }}>
                  <Typography sx={{ fontSize: "0.78rem", fontWeight: 600, lineHeight: 1.2 }}>
                    {session.user.name}
                  </Typography>
                  <Typography sx={{ fontSize: "0.66rem", color: "text.secondary", lineHeight: 1.3 }}>
                    {roleSummary(session.roles)}
                  </Typography>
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
                <Box sx={{ px: 2, py: 1.5, maxWidth: 280 }}>
                  <Typography sx={{ fontSize: "0.8125rem", fontWeight: 600 }}>
                    {session.user.name}
                  </Typography>
                  <Typography
                    sx={{ mt: 0.25, fontSize: "0.75rem", color: "text.secondary", wordBreak: "break-all" }}
                  >
                    {session.user.email}
                  </Typography>
                  <Typography
                    sx={{
                      mt: 1,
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
            maxWidth: layout.contentMaxWidth,
            mx: "auto",
            px: { xs: 2, sm: 3.5, xl: 4 },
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
