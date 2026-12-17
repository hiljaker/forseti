"use client";

import Button from "@mui/material/Button";
import type { ButtonProps } from "@mui/material/Button";
import Link from "next/link";

export type LinkButtonProps = Omit<ButtonProps<typeof Link>, "href"> & {
  href: string;
};

export function LinkButton({ href, ...props }: LinkButtonProps) {
  return <Button component={Link} href={href} {...props} />;
}
