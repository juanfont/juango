import { Gauge } from "lucide-react"
import { Link } from "react-router-dom"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { errorCodes, type OpenApiDocument } from "@/lib/openapi"
import type { ApiTokenScope } from "@/lib/types"
import { CodeBlock } from "./CodeBlock"
import { StatusBadge } from "./MethodBadge"

// What the error codes mean, for those no response in the description explains.
const ERROR_CODE_FALLBACKS: Record<string, { status: string; description: string }> = {
  missing_token: { status: "401", description: "No Authorization header with a Bearer token was sent." },
  invalid_token: { status: "401", description: "The token is invalid, expired or revoked." },
  insufficient_scope: { status: "403", description: "The token lacks the scope this endpoint requires." },
  rate_limited: { status: "429", description: "Too many requests. Wait for the number of seconds in the Retry-After header." },
  invalid_request: { status: "400", description: "The request is invalid." },
  forbidden: { status: "403", description: "You lack permission for this resource." },
  not_found: { status: "404", description: "There is no such endpoint or resource, or it is not visible to you." },
  internal_error: { status: "500", description: "Unexpected server error. Try again later." },
}

interface AuthenticationSectionProps {
  doc: OpenApiDocument
  origin: string
  // null when the list of scopes could not be loaded.
  scopes: ApiTokenScope[] | null
}

export const AUTH_SECTION_ID = "authentication"

// AuthenticationSection says how to send a token, what the scopes allow, how fast a
// token may go, and what the errors mean.
export function AuthenticationSection({ doc, origin, scopes }: AuthenticationSectionProps) {
  const codes = errorCodes(doc).map((c) => ({
    code: c.code,
    status: c.status ?? ERROR_CODE_FALLBACKS[c.code]?.status,
    description: c.description ?? ERROR_CODE_FALLBACKS[c.code]?.description,
  }))

  return (
    <Card id={AUTH_SECTION_ID} className="scroll-mt-20">
      <CardHeader>
        <CardTitle className="text-lg">Authentication</CardTitle>
        <CardDescription>
          Send an API token as a Bearer token with every request.{" "}
          <Link to="/tokens" className="text-primary underline underline-offset-2 hover:opacity-80">
            Create a token
          </Link>{" "}
          on the API tokens page. It is shown only once.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        <CodeBlock label="Header" code="Authorization: Bearer <token>" />
        <CodeBlock
          label="Test your token"
          code={`export API_TOKEN=<token>\ncurl "${origin.replace(/\/+$/, "")}/api/v1/me" \\\n  -H "Authorization: Bearer $API_TOKEN"`}
        />

        <section className="space-y-2">
          <h3 className="text-sm font-bold">Scopes</h3>
          <p className="text-sm text-muted-foreground">
            Each endpoint lists the scope it requires. A token can only call endpoints whose scope it was created with.
          </p>
          {scopes === null ? (
            <p className="text-sm text-muted-foreground">Could not load the list of scopes.</p>
          ) : (
            <div className="rounded-md border">
              <Table aria-label="Token scopes">
                <TableHeader>
                  <TableRow>
                    <TableHead>Scope</TableHead>
                    <TableHead>Allows</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {scopes.map((s) => (
                    <TableRow key={s.scope}>
                      <TableCell className="font-mono text-xs">{s.scope}</TableCell>
                      <TableCell className="whitespace-normal text-sm">{s.description}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </section>

        <Alert>
          <Gauge aria-hidden className="h-4 w-4" />
          <AlertTitle>Rate limit</AlertTitle>
          <AlertDescription>
            Each token may make 60 requests a minute. Further requests get{" "}
            <code className="font-mono">429 Too Many Requests</code> with a{" "}
            <code className="font-mono">Retry-After</code> header that says how many seconds to wait.
          </AlertDescription>
        </Alert>

        {codes.length > 0 && (
          <section className="space-y-2">
            <h3 className="text-sm font-bold">Errors</h3>
            <p className="text-sm text-muted-foreground">
              Errors come with a JSON body <code className="font-mono text-xs">{`{"error": "…", "code": "…"}`}</code>. Branch on{" "}
              <code className="font-mono text-xs">code</code>: the message may change.
            </p>
            <div className="rounded-md border">
              <Table aria-label="Error codes">
                <TableHeader>
                  <TableRow>
                    <TableHead>Code</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead>Meaning</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {codes.map((c) => (
                    <TableRow key={c.code}>
                      <TableCell className="font-mono text-xs">{c.code}</TableCell>
                      <TableCell>{c.status && <StatusBadge status={c.status} />}</TableCell>
                      <TableCell className="whitespace-normal text-sm">{c.description}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </section>
        )}
      </CardContent>
    </Card>
  )
}
