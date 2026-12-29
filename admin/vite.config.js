import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
export default defineConfig({ plugins: [react()], base: '/admin/', build: { assetsInlineLimit: 0, modulePreload: { polyfill: false } }, server: { proxy: { '/admin/api': 'http://localhost:3000', '/art': 'http://localhost:3000', '/img': 'http://localhost:3000' } } })
