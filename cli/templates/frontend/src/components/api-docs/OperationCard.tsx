import { ChevronRight, KeyRound, LockOpen } from "lucide-react"
import { useState, type ReactNode } from "react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import {
  buildCurl,
  exampleFor,
  formatJson,
  jsonMediaType,
  operationParameters,
  operationResponses,
  requiredScope,
  schemaFields,
  schemaTypeLabel,
  type OpenApiDocument,
  type OperationEntry,
  type ResponseEntry,
} from "@/lib/openapi"
import { cn } from "@/lib/utils"
import { CodeBlock } from "./CodeBlock"
import { MethodBadge, StatusBadge } from "./MethodBadge"
import { SchemaTable } from "./SchemaTable"

interface OperationCardProps {
  entry: OperationEntry
  doc: OpenApiDocument
  origin: string
  expanded: boolean
  onToggle: () => void
}

// OperationCard is one endpoint: a line that says what it is, which opens to its
// parameters, body, responses and a curl command.
export function OperationCard({ entry, doc, origin, expanded, onToggle }: OperationCardProps) {
  const { method, path, operation, id } = entry
  const detailsId = `${id}-details`

  return (
    <Card id={id} data-testid={`operation-${id}`} className="scroll-mt-20 overflow-hidden">
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={expanded}
        aria-controls={detailsId}
        className="flex w-full flex-wrap items-center gap-x-3 gap-y-1 p-4 text-left hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <ChevronRight
          aria-hidden
          className={cn("h-4 w-4 shrink-0 text-muted-foreground transition-transform", expanded && "rotate-90")}
        />
        <MethodBadge method={method} />
        <code className="break-all font-mono text-sm">{path}</code>
        <span className="text-sm text-muted-foreground">{operation.summary}</span>
        <span className="ml-auto">
          <ScopeBadge scope={requiredScope(operation)} />
        </span>
      </button>
      {expanded && (
        <div id={detailsId} className="space-y-6 border-t p-4">
          {operation.description && <p className="whitespace-pre-line text-sm">{operation.description}</p>}
          <Parameters entry={entry} doc={doc} />
          <RequestBody entry={entry} doc={doc} />
          <Responses entry={entry} doc={doc} />
          <Section title="Example request">
            <CodeBlock label="curl" code={buildCurl({ method, path, operation, origin, doc })} />
          </Section>
        </div>
      )}
    </Card>
  )
}

export function ScopeBadge({ scope }: { scope: string | null }) {
  if (!scope) {
    return (
      <Badge variant="outline" className="gap-1 text-muted-foreground">
        <LockOpen aria-hidden className="h-3 w-3" />
        No scope required
      </Badge>
    )
  }
  return (
    <Badge variant="secondary" className="gap-1 font-normal">
      <KeyRound aria-hidden className="h-3 w-3" />
      Scope: <span className="font-mono">{scope}</span>
    </Badge>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-2">
      <h4 className="text-sm font-bold">{title}</h4>
      {children}
    </section>
  )
}

function Parameters({ entry, doc }: { entry: OperationEntry; doc: OpenApiDocument }) {
  const params = operationParameters(entry.operation, doc)
  if (params.length === 0) return null
  return (
    <Section title="Parameters">
      <div className="rounded-md border">
        <Table aria-label="Parameters">
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>In</TableHead>
              <TableHead>Type</TableHead>
              <TableHead>Required</TableHead>
              <TableHead>Description</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {params.map((p) => (
              <TableRow key={`${p.in}-${p.name}`}>
                <TableCell className="align-top font-mono text-xs">{p.name}</TableCell>
                <TableCell className="align-top text-xs text-muted-foreground">{p.in}</TableCell>
                <TableCell className="max-w-56 whitespace-normal break-words align-top font-mono text-xs text-muted-foreground">
                  {schemaTypeLabel(p.schema, doc)}
                </TableCell>
                <TableCell className="align-top text-xs">{p.required ? "Yes" : "No"}</TableCell>
                <TableCell className="whitespace-normal align-top text-sm">
                  {p.description}
                  {p.example !== undefined && (
                    <span className="block text-xs text-muted-foreground">
                      Example: <code className="font-mono">{String(p.example)}</code>
                    </span>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </Section>
  )
}

function RequestBody({ entry, doc }: { entry: OperationEntry; doc: OpenApiDocument }) {
  const body = entry.operation.requestBody
  const media = jsonMediaType(body?.content)
  if (!body || !media) return null
  return (
    <Section title="Request body">
      {body.required && <p className="text-xs text-muted-foreground">A JSON body is required.</p>}
      <SchemaTable caption="Request body fields" fields={schemaFields(media.schema, doc)} />
      <CodeBlock label="Example request body" code={formatJson(exampleFor(media, doc))} />
    </Section>
  )
}

function Responses({ entry, doc }: { entry: OperationEntry; doc: OpenApiDocument }) {
  const responses = operationResponses(entry.operation, doc)
  if (responses.length === 0) return null
  return (
    <Section title="Responses">
      <ul className="divide-y rounded-md border">
        {responses.map((r) => (
          <ResponseRow key={r.status} entry={r} doc={doc} />
        ))}
      </ul>
    </Section>
  )
}

function ResponseRow({ entry, doc }: { entry: ResponseEntry; doc: OpenApiDocument }) {
  const [open, setOpen] = useState(false)
  const media = jsonMediaType(entry.response.content)
  const success = entry.status.startsWith("2")
  return (
    <li className="space-y-2 p-3">
      <div className="flex flex-wrap items-center gap-2">
        <StatusBadge status={entry.status} />
        <span className="text-sm">{entry.response.description}</span>
        {media?.schema && (
          <span className="font-mono text-xs text-muted-foreground">{schemaTypeLabel(media.schema, doc)}</span>
        )}
        {media && (
          <Button
            type="button"
            variant="link"
            size="sm"
            className="ml-auto h-auto p-0 text-xs"
            aria-expanded={open}
            aria-label={`${open ? "Hide" : "Show"} ${success ? "response" : "example"} ${entry.status}`}
            onClick={() => setOpen((v) => !v)}
          >
            {open ? "Hide" : "Show"} {success ? "response" : "example"}
          </Button>
        )}
      </div>
      {open && media && (
        <div className="space-y-2">
          {success && <SchemaTable caption={`Response ${entry.status} fields`} fields={schemaFields(media.schema, doc)} />}
          <CodeBlock label={`Example ${entry.status} response`} code={formatJson(exampleFor(media, doc))} />
        </div>
      )}
    </li>
  )
}
