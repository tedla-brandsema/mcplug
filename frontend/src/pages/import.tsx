import { useState, type FormEvent } from "react"
import { ArrowUpRight, Search } from "lucide-react"

import { CLISidebar, Loading, Notice, PageHeading, Shell } from "@/components/shell"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { request, useAction, usePage } from "@/lib/api"
import type { CLICandidate, CLIPage, CLIToolItem, ImportPage } from "@/lib/types"

export function CLIImport() {
  const { data, error } = usePage<ImportPage>("/cli-tools/import/")
  const catalog = usePage<CLIPage>("/cli-tools/")
  return data ? <ImportEditor initial={data} tools={catalog.data?.tools ?? []} />
    : <Shell area="cli" sidebar={<CLISidebar tools={[]} importing />}><Loading error={error} /></Shell>
}

function ImportEditor({ initial, tools }: { initial: ImportPage; tools: CLIToolItem[] }) {
  const [view, setView] = useState(initial)
  const [executable, setExecutable] = useState(initial.executable)
  const [cwd, setCwd] = useState(initial.cwd)
  const [scanned, setScanned] = useState(false)
  const action = useAction()
  const commands = view.commands ?? []
  const selected = commands.filter((command) => command.selected)
  const allSelected = commands.length > 0 && selected.length === commands.length
  const toolList = [...tools, ...(view.saved ?? []).filter((name) => !tools.some((tool) => tool.name === name)).map((name) => ({ name, published: false }))]

  function discover(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void action.run("discover", async () => {
      const result = await request<ImportPage>("/cli-tools/import/", new URLSearchParams({ csrf: view.csrf, executable, cwd }))
      setView(result.data)
      setScanned(true)
    })
  }

  function importDrafts(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void action.run("import", async () => {
      const form = new URLSearchParams({ csrf: view.csrf, executable: view.executable, cwd: view.cwd })
      for (const command of selected) {
        form.append("tool", JSON.stringify(command.tool))
        form.set(`name-${command.tool.name}`, command.proposedName)
      }
      const result = await request<ImportPage>("/cli-tools/import/drafts", form)
      setView(result.data)
    })
  }

  function updateCandidate(index: number, changes: Partial<CLICandidate>) {
    setView({ ...view, commands: commands.map((command, i) => i === index ? { ...command, ...changes } : command) })
  }

  return (
    <Shell area="cli" sidebar={<CLISidebar tools={toolList} importing />}>
      <PageHeading title="Import a CLI" description="Discover commands and turn selected results into editable tool drafts." />
      <div className="space-y-4">
        {(action.error || view.error) && <Notice tone="error">{action.error || view.error}</Notice>}
        <Card className="gap-0 py-0">
          <CardHeader className="border-b p-5">
            <CardTitle className="text-base">Executable</CardTitle>
          </CardHeader>
          <CardContent className="p-5">
            <form onSubmit={discover} className="space-y-4">
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor="import-executable">Executable name or path</Label>
                  <Input id="import-executable" value={executable} onChange={(event) => setExecutable(event.target.value)}
                    placeholder="git or /usr/bin/git" required />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="import-cwd">Working directory</Label>
                  <Input id="import-cwd" value={cwd} onChange={(event) => setCwd(event.target.value)} placeholder="/path/to/project" />
                </div>
              </div>
              <p className="text-sm text-muted-foreground">Discovery runs the executable’s help commands locally and checks its man pages.</p>
              <Button type="submit" disabled={!!action.pending}><Search />{action.pending === "discover" ? "Discovering…" : "Discover commands"}</Button>
            </form>
          </CardContent>
        </Card>
        {view.notices?.map((notice, index) => <Notice key={index}>{notice}</Notice>)}
        {view.manual && (
          <details className="rounded-xl border bg-card p-5 shadow-xs">
            <summary className="font-medium">Man page</summary>
            <pre className="code-block mt-3">{view.manual}</pre>
          </details>
        )}
        {!!view.saved?.length && (
          <Card className="gap-3 p-5">
            <CardTitle className="text-base">Imported drafts</CardTitle>
            <ul className="grid gap-2 sm:grid-cols-2">
              {view.saved.map((name) => <li key={name}>
                <Button asChild variant="outline" className="max-w-full justify-start">
                  <a href={`/cli-tools/${encodeURIComponent(name)}`}><span className="truncate">{name}</span><ArrowUpRight /></a>
                </Button>
              </li>)}
            </ul>
          </Card>
        )}
        {scanned && !commands.length && !view.saved?.length && !view.error && <Notice>No commands found.</Notice>}
        {!!commands.length && (
          <form onSubmit={importDrafts} className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4 shadow-xs">
              <div>
                <h2 className="text-sm font-semibold">Discovered commands</h2>
                <p className="mt-1 text-xs text-muted-foreground">{commands.length} {commands.length === 1 ? "command" : "commands"} · {selected.length} selected</p>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button type="button" variant="outline" size="sm" onClick={() => setView({
                  ...view, commands: commands.map((command) => ({ ...command, selected: !allSelected })),
                })}>{allSelected ? "Clear selection" : "Select all"}</Button>
                <Button type="submit" size="sm" disabled={!selected.length || !!action.pending}>
                  {action.pending === "import" ? "Saving…" : "Save selected drafts"}
                </Button>
              </div>
            </div>
            {commands.map((command, index) => (
              <Card key={index} className="gap-3 p-4">
                <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(12rem,0.55fr)] sm:items-start">
                  <div className="flex min-w-0 items-start gap-3">
                    <Checkbox id={`candidate-${index}`} checked={command.selected} className="mt-0.5"
                      onCheckedChange={(checked) => updateCandidate(index, { selected: checked === true })} />
                    <div className="min-w-0">
                      <Label className="block cursor-pointer font-mono text-xs wrap-anywhere" htmlFor={`candidate-${index}`}>{command.label}</Label>
                      {command.tool.description && <p className="mt-1.5 text-xs leading-relaxed text-muted-foreground">{command.tool.description}</p>}
                    </div>
                  </div>
                  <div className="grid gap-2">
                    <Label htmlFor={`candidate-name-${index}`}>Tool name</Label>
                    <Input id={`candidate-name-${index}`} value={command.proposedName} maxLength={64}
                      onChange={(event) => updateCandidate(index, { proposedName: event.target.value })} />
                    {command.exists && <p className="text-xs text-muted-foreground">This name is in use. Enter a new name to import this command.</p>}
                  </div>
                </div>
                {command.notices?.map((notice, index) => <p className="text-xs text-muted-foreground" key={index}>{notice}</p>)}
                {(command.help || !!command.tool.inputs?.length) && (
                  <details className="rounded-lg border bg-muted/35 p-3">
                    <summary className="text-sm font-medium">Help and generated inputs</summary>
                    {!!command.tool.inputs?.length && <dl className="mt-3 space-y-2 text-xs">
                      {command.tool.inputs.map((input) => <div key={input.name}>
                        <dt><code>{input.flag || input.name}</code> · {input.type}{input.optional && " · Optional"}</dt>
                        {input.description && <dd className="text-muted-foreground">{input.description}</dd>}
                      </div>)}
                    </dl>}
                    {command.help && <pre className="code-block mt-3">{command.help}</pre>}
                  </details>
                )}
              </Card>
            ))}
          </form>
        )}
      </div>
    </Shell>
  )
}
