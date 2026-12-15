"use client"

import { useEffect, useRef } from "react"

export function ProseContent({
  html,
  copyLabel = "Copy",
  copiedLabel = "Copied!",
}: {
  html: string
  copyLabel?: string
  copiedLabel?: string
}) {
  const containerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const container = containerRef.current
    if (!container) return

    const preBlocks = container.querySelectorAll("pre.rex-code")

    preBlocks.forEach((el) => {
      const pre = el as HTMLElement
      if (pre.querySelector(".copy-btn")) return

      const btn = document.createElement("button")
      btn.className = "copy-btn"
      btn.textContent = copyLabel
      Object.assign(btn.style, {
        position: "absolute",
        top: "0.5rem",
        right: "0.5rem",
        padding: "0.25rem 0.5rem",
        fontSize: "0.75rem",
        borderRadius: "0.375rem",
        border: "1px solid var(--color-border, #d1d5db)",
        background: "var(--color-bg, #fff)",
        cursor: "pointer",
        opacity: "0",
        transition: "opacity 0.2s",
      })

      pre.style.position = "relative"

      pre.addEventListener("mouseenter", () => {
        btn.style.opacity = "1"
      })
      pre.addEventListener("mouseleave", () => {
        btn.style.opacity = "0"
      })

      btn.addEventListener("click", () => {
        const code = pre.querySelector("code")
        const text = (code ?? pre).textContent ?? ""
        navigator.clipboard.writeText(text).then(() => {
          btn.textContent = copiedLabel
          setTimeout(() => {
            btn.textContent = copyLabel
          }, 2000)
        })
      })

      pre.appendChild(btn)
    })
  }, [html, copyLabel, copiedLabel])

  return (
    <div
      ref={containerRef}
      className="wild-prose"
      dangerouslySetInnerHTML={{ __html: html }}
    />
  )
}
