import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  // The API client ships as TypeScript source inside the workspace.
  transpilePackages: ["@maach/api-client"],
};

export default nextConfig;
