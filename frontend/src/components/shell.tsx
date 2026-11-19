import type { ReactNode } from "react"
import { CircleAlert, CircleCheck, Download, Info, Layers3, Plus, Terminal, TerminalSquare } from "lucide-react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Separator } from "@/components/ui/separator"
import { cn } from "@/lib/utils"
import type { CLIToolItem } from "@/lib/types"

export function Shell({ area, sidebar, children }: { area: "groups" | "cli"; sidebar?: ReactNode; children: ReactNode }) {
  return (
    <div className="min-h-screen">
      <header className="border-b bg-white">
        <div className="mx-auto flex min-h-16 max-w-[1440px] flex-wrap items-center gap-x-7 gap-y-2 px-5 py-2 sm:px-8">
          <a href="/" className="flex items-center gap-2.5 text-lg font-semibold tracking-tight">
            <span className="flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
              <TerminalSquare className="size-[18px]" aria-hidden="true" />
            </span>
            MCPlug
          </a>
          <nav aria-label="Main" className="flex items-center gap-1">
            <TopLink href="/" active={area === "groups"} icon={<Layers3 />} label="Tool groups" />
            <TopLink href="/cli-tools/" active={area === "cli"} icon={<Terminal />} label="CLI tools" />
          </nav>
        </div>
      </header>
      <div className="mx-auto grid max-w-[1440px] md:min-h-[calc(100vh-65px)] md:grid-cols-[236px_minmax(0,1fr)]">
        <aside className="border-b bg-white px-4 py-5 md:border-r md:border-b-0 md:px-5 md:py-7">
          {sidebar}
        </aside>
        <main className="min-w-0 px-5 py-7 sm:px-9 md:py-9">
          <div className="mx-auto max-w-5xl">{children}</div>
        </main>
      </div>
    </div>
  )
}

function TopLink({ href, active, icon, label }: { href: string; active: boolean; icon: ReactNode; label: string }) {
  return (
    <a href={href} aria-current={active ? "page" : undefined} className={cn(
      "inline-flex items-center gap-2 rounded-md px-3 py-2 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted [&_svg]:size-4",
      active && "bg-accent text-accent-foreground",
    )}>
      {icon}
      {label}
    </a>
  )
}

export function SidebarLink({ href, current, children, icon }: { href: string; current?: boolean; children: ReactNode; icon?: ReactNode }) {
  return (
    <a href={href} aria-current={current ? "page" : undefined} className={cn(
      "flex min-h-9 min-w-0 items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm font-medium hover:bg-muted [&>svg]:size-4 [&>svg]:shrink-0",
      current && "bg-accent text-accent-foreground",
    )}>
      {icon}
      {children}
    </a>
  )
}

export function CLIToolLinks({ tools, current }: { tools: CLIToolItem[]; current?: string }) {
  return (
    <div className="space-y-1">
      <h2 className="px-2.5 pb-1 text-xs font-medium text-muted-foreground">Saved tools</h2>
      {tools.length === 0 && <p className="px-2.5 text-sm text-muted-foreground">No saved tools</p>}
      {tools.map((tool) => (
        <SidebarLink key={tool.name} href={`/cli-tools/${encodeURIComponent(tool.name)}`} current={current === tool.name}>
          <span className="grid min-w-0 flex-1 gap-0.5">
            <span className="truncate" title={tool.name}>{tool.name}</span>
            <span className="text-xs font-normal text-muted-foreground">{tool.published ? "Published" : "Draft"}</span>
          </span>
        </SidebarLink>
      ))}
    </div>
  )
}

export function CLISidebar({ tools, current, importing = false }: { tools: CLIToolItem[]; current?: string; importing?: boolean }) {
  return (
    <nav aria-label="CLI tools" className="space-y-1">
      <SidebarLink href="/cli-tools/" current={current === "" && !importing} icon={<Plus />}>New CLI tool</SidebarLink>
      <SidebarLink href="/cli-tools/import/" current={importing} icon={<Download />}>Import a CLI</SidebarLink>
      <Separator className="my-4" />
      <CLIToolLinks tools={tools} current={current} />
    </nav>
  )
}

export function PageHeading({ title, description, action }: { title: string; description?: string; action?: ReactNode }) {
  return (
    <div className="mb-7 flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0">
        <h1 className="text-3xl font-semibold wrap-anywhere sm:text-[2.15rem]">{title}</h1>
        {description && <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">{description}</p>}
      </div>
      {action}
    </div>
  )
}

export function Notice({ children, tone = "info" }: { children: ReactNode; tone?: "info" | "error" | "success" }) {
  const Icon = tone === "error" ? CircleAlert : tone === "success" ? CircleCheck : Info
  return (
    <Alert variant={tone === "error" ? "destructive" : "default"} role={tone === "error" ? "alert" : "status"}>
      <Icon aria-hidden="true" />
      <AlertDescription>{children}</AlertDescription>
    </Alert>
  )
}

export function Loading({ error }: { error: string }) {
  return error ? <Notice tone="error">{error}</Notice> : <p role="status" className="text-sm text-muted-foreground">Loading…</p>
}
