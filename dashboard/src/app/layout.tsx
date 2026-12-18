import type { Metadata } from "next";
import { Azeret_Mono, Manrope } from "next/font/google";
import type { ReactNode } from "react";

import { AppProviders } from "@/providers/app-providers";

const manrope = Manrope({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-manrope",
  display: "swap",
});

const azeretMono = Azeret_Mono({
  subsets: ["latin"],
  weight: ["400", "500", "600"],
  variable: "--font-azeret-mono",
  display: "swap",
});

export const metadata: Metadata = {
  title: {
    default: "FORSETI",
    template: "%s — FORSETI",
  },
  description: "Dashboard operasional rekonsiliasi payment, settlement, dan bank.",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="id">
      <body className={`${manrope.variable} ${azeretMono.variable}`}>
        <AppProviders>{children}</AppProviders>
      </body>
    </html>
  );
}
