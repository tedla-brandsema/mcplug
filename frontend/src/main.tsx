import { StrictMode } from "react"
import { createRoot } from "react-dom/client"

import { CLITools } from "@/pages/cli-tools"
import { Groups } from "@/pages/groups"
import { CLIImport } from "@/pages/import"
import "./index.css"

const path = window.location.pathname
const page = path === "/cli-tools/import/" ? <CLIImport />
  : path === "/cli-tools" || path.startsWith("/cli-tools/") ? <CLITools path={path} />
  : <Groups path={path} />

createRoot(document.getElementById("root")!).render(<StrictMode>{page}</StrictMode>)
