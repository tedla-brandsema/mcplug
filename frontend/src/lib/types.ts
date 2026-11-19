export type ToolGroup = {
  name: string
  disabled?: boolean
}

export type ToolChoice = {
  key: string
  name: string
  upstream: string
  description: string
  available: boolean
  selected: boolean
  alias: string
}

export type GroupPage = {
  groups: ToolGroup[]
  current: ToolGroup
  tools: ToolChoice[]
  create: boolean
  changed: boolean
  path: string
  csrf: string
  error?: string
}

export type InputKind = "string" | "integer" | "number" | "boolean"

export type ToolInput = {
  name: string
  type: InputKind
  description?: string
  optional?: boolean
  flag?: string
  flagStyle?: "equals" | "switch"
}

export type ToolDefinition = {
  name: string
  command: string
  description?: string
  cwd?: string
  args?: string[]
  inputs?: ToolInput[]
}

export type CLIToolItem = {
  name: string
  published: boolean
}

export type CLIPage = {
  name: string
  csrf: string
  saved: string
  error?: string
  setupPath?: string
  fields: {
    tool: ToolDefinition
    args: string
    inputs: string
    timeout: string
    limit: string
  }
  tools: CLIToolItem[] | null
  groups: string[] | null
  inputTypes: InputKind[]
  hasDraft: boolean
  isPublished: boolean
  changed: boolean
}

export type CLIDraft = {
  name: string
  command: string
  description: string
  cwd: string
  args: string
  inputs: string
  timeout: string
  limit: string
}

export type CLICandidate = {
  tool: ToolDefinition
  help?: string
  notices?: string[]
  label: string
  proposedName: string
  exists: boolean
  selected: boolean
}

export type ImportPage = {
  csrf: string
  executable: string
  cwd: string
  error?: string
  manual?: string
  commands: CLICandidate[] | null
  notices: string[] | null
  saved: string[] | null
}
