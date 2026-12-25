// 管理端所在的路径，首尾都带 /。后台路径可以随时修改，构建时不确定，
// 所以由脚本自身的地址得出：开发时在 src 目录，构建后在 assets 目录
export const basePath = new URL(/* @vite-ignore */ "..", import.meta.url)
  .pathname
