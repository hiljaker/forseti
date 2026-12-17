import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  experimental: {
    optimizePackageImports: ["@mui/material", "@mui/icons-material", "@mui/system"],
  },
};

export default nextConfig;
