import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  // 关键配置：设置base路径为相对路径
  base: './',
  build: {
    // 输出到Go项目的static目录
    outDir: '../static',
    emptyOutDir: true,
  }
})