"use client";

import Box from "@mui/material/Box";
import Stack from "@mui/material/Stack";
import Tab from "@mui/material/Tab";
import Tabs from "@mui/material/Tabs";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { useState } from "react";

import { JoinRequestForm } from "./join-request-form";
import { WorkspaceCreateForm } from "./workspace-create-form";

type RegisterMode = "create" | "join";

export function RegisterForm() {
  const [mode, setMode] = useState<RegisterMode>("create");

  return (
    <Stack spacing={2.5}>
      <Box>
        <Tabs
          value={mode}
          onChange={(_, value: RegisterMode) => setMode(value)}
          aria-label="Pilih cara mendaftar"
          variant="fullWidth"
        >
          <Tab label="Buat workspace" value="create" />
          <Tab label="Gabung organisasi" value="join" />
        </Tabs>
      </Box>

      {mode === "create" ? <WorkspaceCreateForm /> : <JoinRequestForm />}

      <Typography variant="body2" color="text.secondary">
        Sudah punya akun?{" "}
        <NextLink href="/login" className="link-accent">
          Masuk
        </NextLink>
      </Typography>
    </Stack>
  );
}
