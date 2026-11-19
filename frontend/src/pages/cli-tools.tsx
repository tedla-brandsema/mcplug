import { useState, type FormEvent } from "react"
import { Save } from "lucide-react"

import { CLISidebar, Loading, Notice, PageHeading, Shell } from "@/components/shell"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import { save, useAction, usePage } from "@/lib/api"
import type { CLIDraft, CLIPage } from "@/lib/types"
import { ArgumentEditor } from "@/pages/arguments"

export function CLITools({ path }: { path: string }) {
  const { data, error } = usePage<CLIPage>((path === "/cli-tools" ? "/cli-tools/" : path) + window.location.search)
  return data ? <CLIEditor page={data} /> : <Shell area="cli" sidebar={<CLISidebar tools={[]} />}><Loading error={error} /></Shell>
}

function CLIEditor({ page }: { page: CLIPage }) {
  const [draft, setDraft] = useState<CLIDraft>({
    name: page.fields.tool.name, command: page.fields.tool.command, description: page.fields.tool.description ?? "",
    cwd: page.fields.tool.cwd ?? "", args: page.fields.args, inputs: page.fields.inputs,
    timeout: page.fields.timeout, limit: page.fields.limit,
  })
  const action = useAction()
  const toolPath = page.name ? `/cli-tools/${encodeURIComponent(page.name)}` : "/cli-tools/"
  const update = (key: keyof CLIDraft, value: string) => setDraft((previous) => ({ ...previous, [key]: value }))
  const status = page.isPublished ? (page.changed ? "Unpublished changes" : "Published") : page.hasDraft ? "Draft" : ""
  const saved = {
    draft: "Draft saved.",
    published: page.setupPath ? "Published to the definitions file." : "Published. MCPlug refreshes the tool catalog automatically.",
    unpublished: "Tool unpublished.",
  }[page.saved]

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void action.run("draft", () => save(page.name ? toolPath + "/draft" : toolPath, new URLSearchParams({ csrf: page.csrf, ...draft })))
  }

  function publish(kind: "publish" | "unpublish") {
    void action.run(kind, () => save(`${toolPath}/${kind}`, new URLSearchParams({ csrf: page.csrf })))
  }

  return (
    <Shell area="cli" sidebar={<CLISidebar tools={page.tools ?? []} current={page.name} />}>
      <PageHeading title={page.name || "New CLI tool"} description="Define a command and expose it as an MCP tool."
        action={status && <Badge variant={page.isPublished && !page.changed ? "secondary" : "outline"}>{status}</Badge>} />
      <form onSubmit={submit} className="space-y-4">
        {action.error && <Notice tone="error">{action.error}</Notice>}
        {saved && !action.error && <Notice tone="success">{saved}</Notice>}
        {page.setupPath && <Notice>
          Definitions are saved in <code className="wrap-anywhere">{page.setupPath}</code>. To serve published tools, use this path in a
          <code> cli_tools </code> entry under <code>mcpServers</code>.
        </Notice>}
        {!!page.groups?.length && <Notice>
          Groups using this tool{page.groups.map((group) => (
            <a key={group} className="ml-2 font-medium underline" href={`/groups/${encodeURIComponent(group)}`}>{group}</a>
          ))}
        </Notice>}
        <Card className="gap-0 py-0">
          <CardHeader className="border-b p-5">
            <CardTitle className="text-base">Command</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-4 p-5 sm:grid-cols-2">
            {!page.name && <div className="grid gap-2">
              <Label htmlFor="cli-name">Tool name</Label>
              <Input id="cli-name" value={draft.name} onChange={(event) => update("name", event.target.value)}
                required placeholder="git_status" maxLength={64} />
            </div>}
            <div className="grid gap-2">
              <Label htmlFor="cli-executable">Executable</Label>
              <Input id="cli-executable" value={draft.command} onChange={(event) => update("command", event.target.value)} placeholder="git" />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="cli-cwd">Working directory</Label>
              <Input id="cli-cwd" value={draft.cwd} onChange={(event) => update("cwd", event.target.value)} placeholder="/path/to/project" />
            </div>
            <div className="grid gap-2 sm:col-span-2">
              <Label htmlFor="cli-description">Description</Label>
              <Textarea id="cli-description" rows={2} value={draft.description}
                onChange={(event) => update("description", event.target.value)} placeholder="Describe what the command does" />
            </div>
            <details className="rounded-lg border bg-muted/30 p-3 sm:col-span-2" open={draft.timeout !== "" || draft.limit !== ""}>
              <summary className="text-sm font-medium">Execution limits</summary>
              <div className="mt-3 grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor="cli-timeout">Timeout in seconds</Label>
                  <Input id="cli-timeout" type="number" min={0} max={300} placeholder="30" value={draft.timeout}
                    onChange={(event) => update("timeout", event.target.value)} />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="cli-limit">Output limit in bytes</Label>
                  <Input id="cli-limit" type="number" min={0} max={1048576} placeholder="65536" value={draft.limit}
                    onChange={(event) => update("limit", event.target.value)} />
                </div>
              </div>
            </details>
          </CardContent>
        </Card>

        <ArgumentEditor draft={draft} setDraft={setDraft} csrf={page.csrf} types={page.inputTypes} />

        <div className="flex flex-wrap items-center gap-2.5 pt-1">
          <Button type="submit" disabled={!!action.pending}><Save />{action.pending === "draft" ? "Saving…" : "Save draft"}</Button>
          {page.hasDraft && (
            <Button type="button" variant="outline" disabled={!!action.pending} onClick={() => publish("publish")}>
              {action.pending === "publish" ? "Publishing…" : "Publish saved draft"}
            </Button>
          )}
          {page.isPublished && (
            <Button type="button" variant="ghost" className="text-destructive" disabled={!!action.pending} onClick={() => publish("unpublish")}>
              {action.pending === "unpublish" ? "Unpublishing…" : "Unpublish"}
            </Button>
          )}
        </div>
      </form>
    </Shell>
  )
}
