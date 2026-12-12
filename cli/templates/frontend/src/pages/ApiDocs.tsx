import { AlertCircle, Download, RefreshCw, Search } from "lucide-react"
import { useEffect, useMemo, useState } from "react"
import { AuthenticationSection } from "@/components/api-docs/AuthenticationSection"
import { OperationCard } from "@/components/api-docs/OperationCard"
import { TagNav } from "@/components/api-docs/TagNav"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { useBreadcrumb } from "@/contexts/BreadcrumbContext"
import { getApiClient } from "@/lib/api"
import { filterOperations, groupByTag, listOperations, tagAnchor, type OpenApiDocument } from "@/lib/openapi"
import type { ApiTokenScope } from "@/lib/types"

const SPEC_YAML_URL = "/api/v1/openapi.yaml"
const SPEC_JSON_URL = "/api/v1/openapi.json"

// ApiDocs renders the API's own description, /api/v1/openapi.json, as a reference:
// how to authenticate, then every endpoint with its scope, fields and a curl command.
export default function ApiDocs() {
  const { setItems } = useBreadcrumb()
  const [doc, setDoc] = useState<OpenApiDocument | null>(null)
  const [scopes, setScopes] = useState<ApiTokenScope[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [attempt, setAttempt] = useState(0)
  const [query, setQuery] = useState("")
  const [expanded, setExpanded] = useState<Set<string>>(new Set())

  useEffect(() => {
    setItems([{ label: "API" }])
    return () => setItems([])
  }, [setItems])

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    const api = getApiClient()
    Promise.all([api.getOpenApiSpec(), api.getApiTokenScopes().catch(() => null)])
      .then(([spec, tokenScopes]) => {
        if (cancelled) return
        setDoc(spec)
        setScopes(tokenScopes)
        const first = listOperations(spec)[0]
        setExpanded(new Set(first ? [first.id] : []))
      })
      .catch((err: unknown) => {
        if (cancelled) return
        setError(err instanceof Error ? err.message : "Failed to load the API description")
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [attempt])

  const operations = useMemo(() => (doc ? listOperations(doc) : []), [doc])
  const filtered = useMemo(() => filterOperations(operations, query), [operations, query])
  const groups = useMemo(() => (doc ? groupByTag(doc, filtered) : []), [doc, filtered])
  const origin = window.location.origin

  if (loading) {
    return (
      <div className="space-y-4" aria-busy="true" aria-label="Loading the API documentation">
        <div className="h-40 w-full animate-pulse rounded-md bg-muted" />
        <div className="h-64 w-full animate-pulse rounded-md bg-muted" />
      </div>
    )
  }

  if (error || !doc) {
    return (
      <Alert variant="destructive">
        <AlertCircle aria-hidden className="h-4 w-4" />
        <AlertTitle>Could not load the API documentation</AlertTitle>
        <AlertDescription>
          <p>{error ?? "The API description is unavailable."}</p>
          <Button variant="outline" size="sm" className="mt-2" onClick={() => setAttempt((n) => n + 1)}>
            <RefreshCw aria-hidden />
            Retry
          </Button>
        </AlertDescription>
      </Alert>
    )
  }

  const toggle = (id: string) =>
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })

  const navigate = (targetId: string, operationId?: string) => {
    if (operationId) setExpanded((prev) => new Set(prev).add(operationId))
    document.getElementById(targetId)?.scrollIntoView?.({ behavior: "smooth", block: "start" })
  }

  const allExpanded = filtered.length > 0 && filtered.every((op) => expanded.has(op.id))

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-2">
            <CardTitle className="text-xl">{doc.info.title}</CardTitle>
            <Badge variant="secondary">v{doc.info.version}</Badge>
            <Badge variant="outline" className="font-mono">
              OpenAPI {doc.openapi}
            </Badge>
          </div>
          <CardDescription className="flex flex-wrap items-center gap-2 pt-1">
            <span>Base URL</span>
            <code className="font-mono text-foreground">{origin}</code>
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {doc.info.description && <p className="whitespace-pre-line text-sm">{doc.info.description}</p>}
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" size="sm" asChild>
              <a href={SPEC_YAML_URL} download>
                <Download aria-hidden />
                Download the description (YAML)
              </a>
            </Button>
            <Button variant="outline" size="sm" asChild>
              <a href={SPEC_JSON_URL} download>
                <Download aria-hidden />
                Download the description (JSON)
              </a>
            </Button>
          </div>
          <p className="text-xs text-muted-foreground">
            It is an OpenAPI document: import it into an API client, or generate a typed client from it.
          </p>
        </CardContent>
      </Card>

      <div className="grid gap-6 lg:grid-cols-[13rem_minmax(0,1fr)]">
        <aside className="hidden lg:block">
          <TagNav groups={groups} onNavigate={navigate} className="sticky top-4 max-h-[calc(100vh-2rem)] overflow-y-auto pr-2" />
        </aside>

        <div className="min-w-0 space-y-8">
          <AuthenticationSection doc={doc} origin={origin} scopes={scopes} />

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-0 flex-1">
              <Search aria-hidden className="pointer-events-none absolute left-2.5 top-2.5 h-4 w-4 text-muted-foreground" />
              <Input
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Filter endpoints by path or summary"
                aria-label="Filter endpoints"
                className="pl-8"
              />
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => setExpanded(allExpanded ? new Set() : new Set(filtered.map((op) => op.id)))}
              disabled={filtered.length === 0}
            >
              {allExpanded ? "Collapse all" : "Expand all"}
            </Button>
          </div>

          {groups.length === 0 && <p className="text-sm text-muted-foreground">No endpoints match “{query}”.</p>}

          {groups.map((group) => (
            <section
              key={group.name}
              id={tagAnchor(group.name)}
              aria-labelledby={`${tagAnchor(group.name)}-title`}
              className="scroll-mt-20 space-y-3"
            >
              <div>
                <h2 id={`${tagAnchor(group.name)}-title`} className="text-lg font-bold">
                  {group.name}
                </h2>
                {group.description && <p className="text-sm text-muted-foreground">{group.description}</p>}
              </div>
              {group.operations.map((entry) => (
                <OperationCard
                  key={entry.id}
                  entry={entry}
                  doc={doc}
                  origin={origin}
                  expanded={expanded.has(entry.id)}
                  onToggle={() => toggle(entry.id)}
                />
              ))}
            </section>
          ))}
        </div>
      </div>
    </div>
  )
}
