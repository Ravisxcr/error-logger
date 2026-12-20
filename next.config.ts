import type { NextConfig } from "next";
import { PHASE_DEVELOPMENT_SERVER } from "next/constants";

const shared: NextConfig = {
  // DSNs often use 127.0.0.1; let the dashboard hydrate there in `next dev` too.
  allowedDevOrigins: ["127.0.0.1"],
  devIndicators: { position: "bottom-right" },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default function nextConfig(phase: string): NextConfig {
  // Production is a static export that the Go server embeds and serves.
  if (phase !== PHASE_DEVELOPMENT_SERVER) return { ...shared, output: "export" };

  // In development `next dev` serves the UI and forwards /api to the Go server.
  const api = process.env.API_URL ?? "http://127.0.0.1:9001";
  return {
    ...shared,
    // Sentry SDKs won't follow a redirect for a POST to `/api/<id>/envelope/`.
    skipTrailingSlashRedirect: true,
    // Compression would buffer the Server-Sent Events stream.
    compress: false,
    rewrites: async () => [{ source: "/api/:path*", destination: `${api}/api/:path*` }],
  };
}
