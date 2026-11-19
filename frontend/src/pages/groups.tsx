import { useState, type FormEvent } from "react"
import { Check, ChevronDown, Copy, Layers3, Plus, Search, Trash2 } from "lucide-react"

import { Loading, Notice, PageHeading, Shell, SidebarLink } from "@/components/shell"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Separator } from "@/components/ui/separator"
import { save, useAction, usePage } from "@/lib/api"
import type { GroupPage, ToolChoice } from "@/lib/types"
import { cn } from "@/lib/utils"

export function Groups({ path }: { path: string }) {
  const { data, error } = usePage<GroupPage>((path === "/" ? "/groups" : path) + window.location.search)
  return data ? <GroupEditor page={data} /> : <Shell area="groups"><Loading error={error} /></Shell>
}

function GroupEditor({ page }: { page: GroupPage }) {
  const [name, setName] = useState(page.current.name)
  const [disabled, setDisabled] = useState(page.current.disabled ?? false)
  const [selected, setSelected] = useState(() => new Map(page.tools.filter((tool) => tool.selected).map((tool) => [tool.key, tool.alias])))
  const [query, setQuery] = useState("")
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [copied, setCopied] = useState(false)
  const action = useAction()
  const groupPath = page.create ? "/groups" : `/groups/${encodeURIComponent(page.current.name)}`
  const search = query.trim().toLowerCase()
  const matching = page.tools.filter(({ name, description, upstream }) =>
    `${name} ${upstream} ${description}`.toLowerCase().includes(search))
  const byUpstream = new Map<string, ToolChoice[]>()
  for (const tool of matching) {
    const choices = byUpstream.get(tool.upstream) ?? []
    choices.push(tool)
    byUpstream.set(tool.upstream, choices)
  }

  function updateTool(tool: ToolChoice, enabled: boolean, alias?: string) {
    setSelected((previous) => {
      const next = new Map(previous)
      if (enabled) next.set(tool.key, alias ?? previous.get(tool.key) ?? tool.alias)
      else next.delete(tool.key)
      return next
    })
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new URLSearchParams({ csrf: page.csrf, name, disabled: disabled ? "1" : "0" })
    selected.forEach((alias, key) => {
      form.append("tool", key)
      form.set(`alias-${key}`, alias)
    })
    void action.run("save", () => save(groupPath, form))
  }

  const sidebar = (
    <nav aria-label="Saved groups" className="space-y-1">
      <SidebarLink href="/" current={page.create} icon={<Plus />}>New group</SidebarLink>
      <Separator className="my-4" />
      <h2 className="px-2.5 pb-1 text-xs font-medium text-muted-foreground">Saved groups</h2>
      {page.groups.length === 0 && <p className="px-2.5 text-sm text-muted-foreground">No saved groups</p>}
      {page.groups.map((group) => (
        <SidebarLink key={group.name} href={`/groups/${encodeURIComponent(group.name)}`} current={page.current.name === group.name} icon={<Layers3 />}>
          <span className="min-w-0 flex-1 truncate" title={group.name}>{group.name}</span>
          {group.disabled && <Badge variant="outline">Disabled</Badge>}
        </SidebarLink>
      ))}
    </nav>
  )
  return (
    <Shell area="groups" sidebar={sidebar}>
      <PageHeading
        title={page.create ? "New group" : page.current.name}
        description="Choose which tools an MCP client can access from this endpoint."
        action={!page.create && <Badge variant={disabled ? "outline" : "secondary"}>{disabled ? "Disabled" : "Enabled"}</Badge>}
      />
      <form onSubmit={submit} className="space-y-4">
        {action.error && <Notice tone="error">{action.error}</Notice>}
        {page.changed && !action.error && <Notice tone="success">{page.create ? "Group deleted." : "Group saved."}</Notice>}
        <Card className="gap-0 py-0">
          <CardContent className="grid gap-4 p-5 sm:grid-cols-[1fr_auto] sm:items-center">
            {page.create ? (
              <div className="grid max-w-sm gap-2">
                <Label htmlFor="group-name">Group name</Label>
                <Input id="group-name" value={name} onChange={(event) => setName(event.target.value)}
                  placeholder="research" required maxLength={48} pattern="[a-z][a-z0-9\-]{0,47}" />
              </div>
            ) : (
              <>
                <div className="grid min-w-0 gap-2">
                  <Label>MCP endpoint path</Label>
                  <div className="flex min-w-0 flex-wrap items-center gap-2">
                    <code className="w-fit max-w-full rounded-md bg-muted px-2.5 py-1.5 text-xs wrap-anywhere">{page.path}</code>
                    {navigator.clipboard && <Button type="button" variant="ghost" size="sm" disabled={!!action.pending}
                      onClick={() => void action.run("copy", async () => {
                        await navigator.clipboard.writeText(page.path)
                        setCopied(true)
                      })}>
                      {copied ? <Check /> : <Copy />}{copied ? "Copied" : "Copy path"}
                    </Button>}
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <Checkbox id="disable-group" checked={disabled} onCheckedChange={(checked) => setDisabled(checked === true)} />
                  <Label htmlFor="disable-group">Disable group</Label>
                </div>
              </>
            )}
          </CardContent>
        </Card>

        <Card className="gap-0 py-0">
          <CardHeader className="flex flex-wrap items-center justify-between gap-3 border-b p-5">
            <div className="space-y-1">
              <CardTitle className="text-base">Available tools</CardTitle>
              <p className="text-xs text-muted-foreground">{page.tools.length} {page.tools.length === 1 ? "tool" : "tools"} · {selected.size} selected</p>
            </div>
            <div className="relative min-w-44 flex-1 sm:max-w-64">
              <Search className="pointer-events-none absolute top-2.5 left-3 size-4 text-muted-foreground" aria-hidden="true" />
              <Input className="pl-9" type="search" aria-label="Search tools" placeholder="Search tools…" value={query}
                onChange={(event) => setQuery(event.target.value)} />
            </div>
          </CardHeader>
          <CardContent className="catalog-scroll max-h-[470px] overflow-auto p-0">
            {matching.length === 0 && <p className="px-5 py-7 text-center text-sm text-muted-foreground">
              {search ? "No tools match your search." : "No tools are available from the configured upstreams."}
            </p>}
            {[...byUpstream].map(([upstream, tools]) => (
              <details key={upstream} className="group border-b last:border-b-0" open>
                <summary className="flex list-none items-center gap-2 bg-muted/45 px-5 py-2 text-xs font-medium text-muted-foreground [&::-webkit-details-marker]:hidden">
                  <ChevronDown className="size-3.5 transition-transform group-not-open:-rotate-90" aria-hidden="true" />
                  <span className="wrap-anywhere">{upstream}</span>
                  <span className="ml-auto">{tools.length}</span>
                </summary>
                <ul className="divide-y">
                  {tools.map((tool) => {
                    const checked = selected.has(tool.key)
                    const id = `tool-${tool.key}`
                    return (
                      <li key={tool.key} className={cn("flex flex-wrap items-start gap-3 px-5 py-3", checked && "bg-accent/35")}>
                        <Checkbox id={id} className="mt-0.5" checked={checked}
                          disabled={!tool.available && !checked}
                          onCheckedChange={(value) => updateTool(tool, value === true)} />
                        <div className="min-w-32 flex-1">
                          <Label htmlFor={id} className="block cursor-pointer font-mono text-xs wrap-anywhere">{tool.name}</Label>
                          {tool.description && <p className="mt-1 line-clamp-2 text-xs leading-relaxed text-muted-foreground" title={tool.description}>{tool.description}</p>}
                          {!tool.available && <p className="mt-1 text-xs text-muted-foreground">Unavailable in this run</p>}
                        </div>
                        {checked && <Input className="h-8 w-36 text-xs" aria-label={`Alias for ${tool.name}`} placeholder="Optional alias"
                          value={selected.get(tool.key) ?? ""} onChange={(event) => updateTool(tool, true, event.target.value)} />}
                      </li>
                    )
                  })}
                </ul>
              </details>
            ))}
          </CardContent>
        </Card>

        <div className="flex flex-wrap items-center gap-3 pt-1">
          <Button type="submit" disabled={!!action.pending}>
            {page.create && <Plus aria-hidden="true" />}
            {action.pending === "save" ? "Saving…" : page.create ? "Create group" : "Save changes"}
          </Button>
          {!page.create && !confirmDelete && <Button type="button" variant="ghost" className="ml-auto text-destructive" disabled={!!action.pending}
            onClick={() => setConfirmDelete(true)}><Trash2 aria-hidden="true" />Delete group</Button>}
        </div>
        {confirmDelete && <Notice tone="error">
          <div className="space-y-3">
            <p>Delete this group and its MCP endpoint?</p>
            <div className="flex gap-2">
              <Button type="button" size="sm" variant="destructive" disabled={!!action.pending}
                onClick={() => void action.run("delete", () => save(groupPath + "/delete", new URLSearchParams({ csrf: page.csrf })))}>
                {action.pending === "delete" ? "Deleting…" : "Delete group"}
              </Button>
              <Button type="button" size="sm" variant="outline" disabled={!!action.pending} onClick={() => setConfirmDelete(false)}>Cancel</Button>
            </div>
          </div>
        </Notice>}
      </form>
    </Shell>
  )
}
