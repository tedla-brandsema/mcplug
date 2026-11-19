import { useState } from "react"
import { ArrowDown, ArrowUp, Braces, ListOrdered, Play, Plus, Trash2 } from "lucide-react"

import { Notice } from "@/components/shell"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"
import { request, useAction } from "@/lib/api"
import type { CLIDraft, InputKind, ToolInput } from "@/lib/types"

const reference = (name: string) => "${" + name + "}"
const referenceName = (value: string) => value.startsWith("${") && value.endsWith("}") ? value.slice(2, -1) : null

type Definition = { args: string[]; inputs: ToolInput[] }

function parseDefinition(draft: CLIDraft, types: InputKind[]): Definition | null {
  try {
    const args: unknown = JSON.parse(draft.args || "[]")
    const inputs: unknown = JSON.parse(draft.inputs || "[]")
    if (!Array.isArray(args) || !args.every((part) => typeof part === "string") ||
        !Array.isArray(inputs) || !inputs.every((input) => input && typeof input === "object" &&
          typeof input.name === "string" && types.includes(input.type) &&
          (input.description === undefined || typeof input.description === "string") &&
          (input.flag === undefined || typeof input.flag === "string") &&
          (input.optional === undefined || typeof input.optional === "boolean") &&
          (input.flagStyle === undefined || ["", "equals", "switch"].includes(input.flagStyle)))) return null
    return { args, inputs }
  } catch {
    return null
  }
}

export function ArgumentEditor({ draft, setDraft, csrf, types }: {
  draft: CLIDraft
  setDraft: (draft: CLIDraft) => void
  csrf: string
  types: InputKind[]
}) {
  const [mode, setMode] = useState<"builder" | "json">("builder")
  const definition = parseDefinition(draft, types)
  const visual = mode === "builder" && definition !== null

  return (
    <>
      <Card className="gap-0 py-0">
        <CardHeader className="flex flex-wrap items-center justify-between gap-3 border-b p-5">
          <CardTitle className="text-base">Arguments and inputs</CardTitle>
          <div className="flex gap-1 rounded-lg bg-muted p-1" aria-label="Argument editor mode">
            <Button type="button" size="sm" variant={visual ? "outline" : "ghost"} aria-pressed={visual}
              disabled={definition === null} onClick={() => setMode("builder")}>
              <ListOrdered aria-hidden="true" />Builder
            </Button>
            <Button type="button" size="sm" variant={!visual ? "outline" : "ghost"} aria-pressed={!visual} onClick={() => setMode("json")}>
              <Braces aria-hidden="true" />JSON
            </Button>
          </div>
        </CardHeader>
        <CardContent className="space-y-4 p-5">
          {definition === null && <Notice tone="error">Enter valid argument and input JSON to use the builder and preview.</Notice>}
          {visual ? (
            <VisualArguments definition={definition} types={types} onChange={({ args, inputs }) => setDraft({
              ...draft, args: JSON.stringify(args, null, 2), inputs: JSON.stringify(inputs, null, 2),
            })} />
          ) : (
            <div className="grid gap-4 md:grid-cols-2">
              <div className="grid gap-2">
                <Label htmlFor="args-json">Arguments</Label>
                <Textarea id="args-json" rows={7} className="font-mono text-xs" value={draft.args}
                  onChange={(event) => setDraft({ ...draft, args: event.target.value })}
                  placeholder='["status", "--short", "--", "${path}"]' />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="inputs-json">Tool inputs</Label>
                <Textarea id="inputs-json" rows={7} className="font-mono text-xs" value={draft.inputs}
                  onChange={(event) => setDraft({ ...draft, inputs: event.target.value })}
                  placeholder='[{"name":"path","type":"string"}]' />
              </div>
            </div>
          )}
        </CardContent>
      </Card>
      {definition && <Preview draft={draft} inputs={definition.inputs} csrf={csrf} />}
    </>
  )
}

function VisualArguments({ definition, types, onChange }: {
  definition: Definition
  types: InputKind[]
  onChange: (definition: Definition) => void
}) {
  const { args, inputs } = definition
  const inputNames = inputs.map((input) => input.name).filter(Boolean)
  const setArgs = (args: string[]) => onChange({ args, inputs })
  const setArg = (index: number, value: string) => setArgs(args.map((arg, i) => i === index ? value : arg))
  function updateInput(index: number, next: ToolInput) {
    const previous = inputs[index].name
    onChange({
      inputs: inputs.map((input, i) => i === index ? next : input),
      args: previous && next.name && previous !== next.name ? args.map((arg) => arg === reference(previous) ? reference(next.name) : arg) : args,
    })
  }
  function moveArg(index: number, distance: number) {
    const next = [...args]
    const [moving] = next.splice(index, 1)
    next.splice(index + distance, 0, moving)
    setArgs(next)
  }

  return (
    <div className="grid gap-6">
      <section className="space-y-3">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-sm font-semibold">Ordered arguments</h2>
          <Button type="button" variant="outline" size="sm" onClick={() => setArgs([...args, ""])}><Plus />Add argument</Button>
        </div>
        {args.length === 0 && <p className="rounded-lg border border-dashed px-4 py-3 text-sm text-muted-foreground">No arguments</p>}
        {args.map((arg, index) => {
          const input = referenceName(arg)
          return (
            <div key={index} className="flex flex-wrap items-center gap-2 rounded-lg border bg-muted/35 p-2">
              <select className="select-control w-36" aria-label={`Argument ${index + 1} kind`}
                value={input === null ? "fixed" : "input"} onChange={(event) => setArg(index, event.target.value === "fixed" ? "" : reference(inputNames[0] ?? ""))}>
                <option value="fixed">Fixed value</option>
                <option value="input" disabled={!inputNames.length}>Tool input</option>
              </select>
              {input === null ? (
                <Input className="min-w-32 flex-1 font-mono text-xs" aria-label={`Argument ${index + 1} value`}
                  value={arg} placeholder="e.g. --short" onChange={(event) => setArg(index, event.target.value)} />
              ) : (
                <select className="select-control min-w-32 flex-1" aria-label={`Argument ${index + 1} input`} value={input}
                  onChange={(event) => setArg(index, reference(event.target.value))}>
                  {!inputNames.includes(input) && <option value={input}>{input || "Choose an input"}</option>}
                  {[...new Set(inputNames)].map((name) => <option key={name} value={name}>{name}</option>)}
                </select>
              )}
              <div className="flex">
                <Button type="button" variant="ghost" size="icon-sm" aria-label={`Move argument ${index + 1} up`}
                  disabled={index === 0} onClick={() => moveArg(index, -1)}><ArrowUp /></Button>
                <Button type="button" variant="ghost" size="icon-sm" aria-label={`Move argument ${index + 1} down`}
                  disabled={index === args.length - 1} onClick={() => moveArg(index, 1)}><ArrowDown /></Button>
                <Button type="button" variant="ghost" size="icon-sm" aria-label={`Remove argument ${index + 1}`}
                  onClick={() => setArgs(args.filter((_, i) => i !== index))}><Trash2 /></Button>
              </div>
            </div>
          )
        })}
      </section>
      <section className="space-y-3">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-sm font-semibold">Tool inputs</h2>
          <Button type="button" variant="outline" size="sm" onClick={() => onChange({
            args, inputs: [...inputs, { name: "", type: "string" }],
          })}><Plus />Add input</Button>
        </div>
        {inputs.length === 0 && <p className="rounded-lg border border-dashed px-4 py-3 text-sm text-muted-foreground">No inputs</p>}
        {inputs.map((input, index) => (
          <div className="space-y-3 rounded-lg border bg-muted/35 p-3" key={index}>
            <div className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] items-end gap-2">
              <div className="grid gap-2">
                <Label htmlFor={`input-name-${index}`}>Input name</Label>
                <Input id={`input-name-${index}`} value={input.name} placeholder="path"
                  onChange={(event) => updateInput(index, { ...input, name: event.target.value })} />
              </div>
              <div className="grid gap-2">
                <Label htmlFor={`input-type-${index}`}>Type</Label>
                <select className="select-control" id={`input-type-${index}`} value={input.type}
                  onChange={(event) => {
                    const type = event.target.value as InputKind
                    updateInput(index, { ...input, type, flagStyle: type !== "boolean" && input.flagStyle === "switch" ? undefined : input.flagStyle })
                  }}>
                  {types.map((type) => <option key={type}>{type}</option>)}
                </select>
              </div>
              <Button type="button" variant="ghost" size="icon" aria-label={`Remove input ${index + 1}`} onClick={() => onChange({
                inputs: inputs.filter((_, i) => i !== index),
                args: args.filter((arg) => arg !== reference(input.name)),
              })}><Trash2 /></Button>
            </div>
            <div className="grid gap-2">
              <Label htmlFor={`input-description-${index}`}>Help text</Label>
              <Input id={`input-description-${index}`} value={input.description ?? ""}
                onChange={(event) => updateInput(index, { ...input, description: event.target.value || undefined })} />
            </div>
            <details>
              <summary className="text-sm font-medium text-muted-foreground">Argument binding</summary>
              <div className="mt-3 grid gap-3 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor={`input-flag-${index}`}>Flag</Label>
                  <Input id={`input-flag-${index}`} value={input.flag ?? ""} placeholder="--format"
                    onChange={(event) => updateInput(index, { ...input, flag: event.target.value || undefined })} />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor={`input-style-${index}`}>Flag style</Label>
                  <select className="select-control" id={`input-style-${index}`} value={input.flagStyle ?? ""}
                    onChange={(event) => {
                      const flagStyle = (event.target.value || undefined) as ToolInput["flagStyle"]
                      updateInput(index, { ...input, flagStyle, type: flagStyle === "switch" ? "boolean" : input.type,
                        optional: flagStyle === "switch" ? true : input.optional })
                    }}>
                    <option value="">Separate value</option>
                    <option value="equals">Equals sign</option>
                    <option value="switch">Presence switch</option>
                  </select>
                </div>
                <div className="flex items-center gap-2 sm:col-span-2">
                  <Checkbox id={`input-optional-${index}`} checked={input.optional ?? false} disabled={input.flagStyle === "switch"}
                    onCheckedChange={(checked) => updateInput(index, { ...input, optional: checked === true })} />
                  <Label htmlFor={`input-optional-${index}`}>Optional input</Label>
                </div>
              </div>
            </details>
          </div>
        ))}
      </section>
    </div>
  )
}

function Preview({ draft, inputs, csrf }: { draft: CLIDraft; inputs: ToolInput[]; csrf: string }) {
  const [samples, setSamples] = useState<Record<string, string>>({})
  const [included, setIncluded] = useState<Record<string, boolean>>({})
  const [argv, setArgv] = useState<{ definition: string; args: string[] }>()
  const action = useAction()
  const previewState = JSON.stringify({ draft, samples, included })
  const previewInputs = inputs.filter((input) => input.name)

  function preview() {
    setArgv(undefined)
    void action.run("preview", async () => {
      const form = new URLSearchParams({ csrf, ...draft })
      for (const input of previewInputs) {
        if (!input.optional || included[input.name]) form.set(`sample-${input.name}`, samples[input.name] ?? "")
      }
      const result = await request<{ argv?: string[]; error?: string }>("/cli-tools/preview", form)
      if (!result.ok || !result.data.argv) throw new Error(result.data.error || "Could not preview the arguments.")
      setArgv({ definition: previewState, args: result.data.argv })
    })
  }

  return (
    <Card className="gap-0 py-0">
      <CardHeader className="gap-1 border-b p-5">
        <CardTitle className="text-base">Preview a call</CardTitle>
        <p className="text-sm text-muted-foreground">Enter sample values to see the exact argument list.</p>
      </CardHeader>
      <CardContent className="space-y-4 p-5">
        {action.error && <Notice tone="error">{action.error}</Notice>}
        <div className="grid gap-4 empty:hidden sm:grid-cols-2">
          {previewInputs.map((input, index) => {
            const id = `sample-${index}`
            const value = samples[input.name] ?? ""
            const disabled = !!input.optional && !included[input.name]
            const onChange = (value: string) => {
              setSamples({ ...samples, [input.name]: value })
              setArgv(undefined)
            }
            return (
              <div className="grid gap-2" key={index}>
                <Label htmlFor={id}>{input.name}</Label>
                {input.type === "boolean" ? (
                  <select className="select-control" id={id} value={value} disabled={disabled} onChange={(event) => onChange(event.target.value)}>
                    <option value="">Choose a value</option><option value="true">True</option><option value="false">False</option>
                  </select>
                ) : input.type === "string" ? (
                  <Textarea id={id} rows={1} className="min-h-9" value={value} disabled={disabled} onChange={(event) => onChange(event.target.value)} />
                ) : (
                  <Input id={id} inputMode={input.type === "integer" ? "numeric" : "decimal"}
                    value={value} disabled={disabled} onChange={(event) => onChange(event.target.value)} />
                )}
                {input.description && <p className="text-xs text-muted-foreground">{input.description}</p>}
                {input.optional && <div className="flex items-center gap-2">
                  <Checkbox id={`include-${id}`} checked={included[input.name] ?? false} onCheckedChange={(checked) => {
                    setIncluded({ ...included, [input.name]: checked === true })
                    setArgv(undefined)
                  }} />
                  <Label htmlFor={`include-${id}`}>Include {input.name}</Label>
                </div>}
              </div>
            )
          })}
        </div>
        <Button type="button" variant="outline" disabled={!!action.pending} onClick={preview}>
          <Play aria-hidden="true" />{action.pending ? "Previewing…" : "Preview argv"}
        </Button>
        {argv?.definition === previewState && <pre role="status" className="code-block">{JSON.stringify(argv.args, null, 2)}</pre>}
      </CardContent>
    </Card>
  )
}
