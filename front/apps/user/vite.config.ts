import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

export default defineConfig({
  plugins: [react(), tailwindcss()],
  publicDir: "../../packages/shared/public",
  build: { license: true },
  server: {
    port: 5173,
    strictPort: true,
    proxy: Object.fromEntries(
      // 订阅地址的第一段可以在系统设置中修改
      ["/api", "/soga/", "^/[\\w-]+/[0-9a-f]{32}"].map((path) => [
        path,
        process.env.GOBOARD_API ?? "http://127.0.0.1:8080",
      ])
    ),
  },
})
