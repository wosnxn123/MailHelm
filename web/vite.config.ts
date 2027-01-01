import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
const target = process.env.MAILHELM_PROXY || 'http://127.0.0.1:8080'
export default defineConfig({
  plugins: [react()],
  server: { host: '127.0.0.1', proxy: { '/api': { target }, '/healthz': { target } } },
  build: {
    outDir: 'static/dist',
    target: 'es2022',
    sourcemap: false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: 'react',
              test: /[\\/]node_modules[\\/](react|react-dom|scheduler)[\\/]/,
              priority: 20,
            },
            {
              name: 'components',
              test: /[\\/]node_modules[\\/](@radix-ui|@floating-ui|react-remove-scroll|sonner)[\\/]/,
              priority: 10,
            },
          ],
        },
      },
    },
  },
})
