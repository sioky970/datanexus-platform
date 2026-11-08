import * as React from "react"
import { Toaster as Sonner, type ToasterProps } from "sonner"

// 本应用固定深色模式（main.tsx 强制添加 dark class），因此 Toaster 直接使用 dark 主题。
const Toaster = ({ ...props }: ToasterProps) => {
  return (
    <Sonner
      theme="dark"
      className="toaster group"
      richColors
      style={
        {
          "--normal-bg": "var(--popover)",
          "--normal-text": "var(--popover-foreground)",
          "--normal-border": "var(--border)",
        } as React.CSSProperties
      }
      {...props}
    />
  )
}

export { Toaster }
