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
import { useCallback, useState, type MouseEvent, type ReactNode } from "react";

import { getBrowserApi } from "@/api/browser";
import type { AuthResponse } from "@/api/client";
import { normalizeApiError } from "@/api/http";
import { OnboardingTour } from "@/features/onboarding/onboarding-tour";
import { useSnackbar } from "@/providers/snackbar-provider";
import { fontFamilies, layout, motion, palette } from "@/theme/tokens";

import { BrandLockup } from "./brand-mark";
import { activeNavItem, visibleNavItems, type NavItem } from "./nav-items";

const roleLabels: Record<string, string> = {
  analyst: "Analyst",
  supervisor: "Supervisor",
  admin: "Admin",
};

const darkFocus = {
  outline: `2px solid ${palette.onDark}`,
  outlineOffset: 2,
} as const;

function roleSummary(roles: readonly string[]): string {
  return roles.map((role) => roleLabels[role] ?? role).join(" · ");
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  const first = parts[0]?.[0] ?? "?";
  const last = parts.length > 1 ? (parts[parts.length - 1]?.[0] ?? "") : "";
  return `${first}${last}`.toUpperCase();
}

function DrawerContent({
  session,
  items,
  pathname,
  onNavigate,
  onClose,
}: {
  session: AuthResponse;
  items: NavItem[];
  pathname: string;
  onNavigate: () => void;
  onClose: () => void;
}) {
  return (
    <Box
      className="on-dark"
      sx={{
        height: "100%",
        display: "flex",
        flexDirection: "column",
        backgroundColor: palette.ink,
        color: palette.onDark,
      }}
    >
      <Box
        sx={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          px: 2.5,
          pt: 2.5,
          pb: 2,
        }}
      >
        <BrandLockup size={22} />
        <IconButton
          aria-label="Tutup navigasi"
          onClick={onClose}
          sx={{
            color: palette.onDark,
            "&:hover": { backgroundColor: palette.darkRaised },
            "&.Mui-focusVisible": darkFocus,
          }}
        >
          <CloseIcon fontSize="small" />
        </IconButton>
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
                  onClick={onNavigate}
                  sx={{
                    minHeight: 46,
                    px: 1.5,
                    py: 0.75,
                    borderRadius: 1,
                    color: isActive ? palette.onDark : palette.onDarkMuted,
                    backgroundColor: isActive ? palette.darkRaised : "transparent",
                    "&.Mui-selected": {
                      backgroundColor: palette.darkRaised,
                      color: palette.onDark,
                    },
                    "&.Mui-selected:hover": {
                      backgroundColor: palette.darkRaised,
                    },
                    "&:hover": {
                      backgroundColor: palette.darkRaised,
                      color: palette.onDark,
                    },
                    "&.Mui-focusVisible": darkFocus,
                    "& .MuiListItemIcon-root": {
                      minWidth: 32,
                      color: isActive ? palette.accentOnDark : "inherit",
                    },
                    "& .MuiListItemText-primary": {
                      fontSize: "1rem",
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
          mx: 1.5,
          mb: 2,
          px: 1.5,
          pt: 1.75,
          borderTop: `1px solid ${palette.darkLine}`,
        }}
      >
        <Typography component="p" sx={{ fontSize: "0.875rem", color: palette.onDarkMuted }}>
          Organisasi
        </Typography>
        <Typography sx={{ mt: 0.25, fontSize: "0.9375rem", fontWeight: 600 }}>
          {session.organization.name}
        </Typography>
        <Typography
          sx={{
            mt: 0.25,
            fontFamily: fontFamilies.mono,
            fontSize: "0.875rem",
            color: palette.onDarkMuted,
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
  const [onboardingCompleted, setOnboardingCompleted] = useState(
    session.onboarding.completed,
  );
  const [isTourActive, setIsTourActive] = useState(false);

  const items = visibleNavItems(session.roles);
  const current = activeNavItem(pathname);
  const shouldShowOnboarding = pathname === "/dashboard" && !onboardingCompleted;

  const handleTourRunningChange = useCallback((running: boolean) => {
    setIsTourActive(running);
  }, []);

  const handleOnboardingFinished = useCallback(() => {
    setOnboardingCompleted(true);
    setIsTourActive(false);
    void getBrowserApi()
      .auth.completeOnboarding()
      .catch(() => {
        notify(
          "Status panduan gagal disimpan. Panduan akan muncul lagi saat Anda masuk berikutnya.",
          "warning",
        );
      });
  }, [notify]);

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
    <>
      <Box
        inert={isTourActive || undefined}
        sx={{ display: "flex", flexDirection: "column", minHeight: "100dvh", backgroundColor: "background.default" }}
      >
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
            border: `1px solid ${palette.accent}`,
            borderRadius: 1,
            fontSize: "0.9375rem",
            fontWeight: 600,
            textDecoration: "none",
            "&:focus": { left: 8 },
          }}
        >
          Lewati ke konten utama
        </Box>

        <Drawer
          open={mobileOpen}
          onClose={() => setMobileOpen(false)}
          ModalProps={{ keepMounted: true }}
          sx={{
            display: { xs: "block", lg: "none" },
            "& .MuiDrawer-paper": {
              width: 296,
              border: 0,
              backgroundColor: palette.ink,
            },
          }}
        >
          <DrawerContent
            session={session}
            items={items}
            pathname={pathname}
            onNavigate={() => setMobileOpen(false)}
            onClose={() => setMobileOpen(false)}
          />
        </Drawer>

        <AppBar position="sticky" className="on-dark">
          <Toolbar
            disableGutters
            sx={{
              minHeight: `${layout.topbarHeight}px !important`,
              width: "100%",
              maxWidth: layout.contentMaxWidth,
              mx: "auto",
              px: { xs: 2, sm: 3, lg: 4 },
              gap: { xs: 1.5, lg: 3 },
            }}
          >
            <IconButton
              id="mobile-menu-button"
              aria-label="Buka navigasi"
              onClick={() => setMobileOpen(true)}
              sx={{
                display: { xs: "inline-flex", lg: "none" },
                color: palette.onDark,
                ml: -0.75,
                "&:hover": { backgroundColor: palette.darkRaised },
                "&.Mui-focusVisible": darkFocus,
              }}
            >
              <MenuIcon fontSize="small" />
            </IconButton>

            <Box
              component={Link}
              href="/dashboard"
              aria-label="FORSETTI, ke dashboard"
              sx={{
                display: "inline-flex",
                alignItems: "center",
                color: palette.onDark,
                textDecoration: "none",
                flexShrink: 0,
                borderRadius: 1,
                "&.Mui-focusVisible": darkFocus,
              }}
            >
              <BrandLockup size={22} />
            </Box>

            <Box
              component="nav"
              id="main-nav"
              aria-label="Navigasi utama"
              sx={{
                display: { xs: "none", lg: "flex" },
                alignSelf: "stretch",
                alignItems: "stretch",
                flex: 1,
                minWidth: 0,
                ml: 1,
              }}
            >
              {items.map((item) => {
                const isActive = current?.href === item.href;
                return (
                  <Box
                    key={item.href}
                    component={Link}
                    href={item.href}
                    aria-current={isActive ? "page" : undefined}
                    sx={{
                      display: "inline-flex",
                      alignItems: "center",
                      height: layout.topbarHeight,
                      px: 1.25,
                      color: isActive ? palette.onDark : "rgba(247, 245, 237, 0.7)",
                      fontSize: "0.875rem",
                      fontWeight: isActive ? 600 : 500,
                      textDecoration: "none",
                      whiteSpace: "nowrap",
                      borderBottom: `2px solid ${isActive ? palette.accentOnDark : "transparent"}`,
                      borderTop: "2px solid transparent",
                      transition: `color ${motion.fast}, border-color ${motion.fast}`,
                      "&:hover": { color: palette.onDark },
                    }}
                  >
                    {item.label}
                  </Box>
                );
              })}
            </Box>

            <Box
              sx={{
                ml: "auto",
                display: "flex",
                alignItems: "center",
                gap: { xs: 0.5, sm: 1.5 },
                flexShrink: 0,
              }}
            >
              <Box
                sx={{
                  display: { xs: "none", lg: "flex" },
                  alignItems: "baseline",
                  gap: 0.75,
                  pr: 1.5,
                  borderRight: `1px solid ${palette.darkLine}`,
                }}
              >
                <Typography component="span" sx={{ fontSize: "0.875rem", color: palette.onDarkMuted }}>
                  Organisasi
                </Typography>
                <Typography
                  component="span"
                  sx={{
                    fontFamily: fontFamilies.mono,
                    fontSize: "0.875rem",
                    fontWeight: 500,
                    color: palette.onDark,
                  }}
                >
                  {session.organization.slug}
                </Typography>
                <Typography
                  component="span"
                  sx={{
                    fontFamily: fontFamilies.mono,
                    fontSize: "0.875rem",
                    color: palette.onDarkMuted,
                  }}
                >
                  · GMT+7
                </Typography>
              </Box>

              <Button
                id="user-menu-button"
                aria-label={`Menu pengguna ${session.user.name}`}
                aria-controls={userMenuAnchor ? "user-menu" : undefined}
                aria-haspopup="true"
                aria-expanded={userMenuAnchor ? "true" : undefined}
                onClick={handleOpenUserMenu}
                color="inherit"
                endIcon={
                  <ExpandMoreIcon sx={{ fontSize: 18, color: "rgba(247, 245, 237, 0.6)" }} />
                }
                sx={{
                  minHeight: { xs: 44, sm: 36 },
                  px: { xs: 0.5, sm: 1 },
                  gap: 0.5,
                  fontWeight: 500,
                  color: palette.onDark,
                  "&:hover": { backgroundColor: palette.darkRaised },
                  "&.Mui-focusVisible": darkFocus,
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
                    border: `1px solid ${palette.onDarkMuted}`,
                    fontSize: "0.8125rem",
                    fontWeight: 600,
                    flexShrink: 0,
                  }}
                >
                  {initials(session.user.name)}
                </Box>
                <Box sx={{ textAlign: "left", display: { xs: "none", lg: "block" } }}>
                  <Typography sx={{ fontSize: "0.9375rem", fontWeight: 600, lineHeight: 1.2 }}>
                    {session.user.name}
                  </Typography>
                  <Typography
                    component="span"
                    sx={{ display: "block", fontSize: "0.8125rem", color: palette.onDarkMuted, lineHeight: 1.3 }}
                  >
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
                  <Typography sx={{ fontSize: "0.875rem", fontWeight: 600 }}>
                    {session.user.name}
                  </Typography>
                  <Typography
                    sx={{ mt: 0.25, fontSize: "0.875rem", color: "text.secondary", wordBreak: "break-all" }}
                  >
                    {session.user.email}
                  </Typography>
                  <Typography
                    sx={{
                      mt: 1,
                      fontFamily: fontFamilies.mono,
                      fontSize: "0.8125rem",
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
            px: { xs: 2, sm: 3, lg: 4 },
            py: { xs: 2.5, md: 4 },
            outline: "none",
          }}
        >
          {children}
        </Box>
      </Box>
      <OnboardingTour
        active={shouldShowOnboarding}
        roles={session.roles}
        onRunningChange={handleTourRunningChange}
        onFinished={handleOnboardingFinished}
      />
    </>
  );
}
