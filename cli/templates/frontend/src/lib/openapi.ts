// Pure helpers for rendering the OpenAPI 3.1 description of the API under /api/v1.
// They never mutate the document and tolerate unknown or cyclic $refs.

// The parts of an OpenAPI document the page reads.
export interface OpenApiSchema {
  type?: string | string[]
  format?: string
  description?: string
  enum?: (string | number | null)[]
  items?: OpenApiSchema
  properties?: Record<string, OpenApiSchema>
  required?: string[]
  oneOf?: OpenApiSchema[]
  $ref?: string
  default?: unknown
  minLength?: number
  minItems?: number
  maxItems?: number
  example?: unknown
}

export interface OpenApiParameter {
  name?: string
  in?: "query" | "path" | "header"
  required?: boolean
  description?: string
  schema?: OpenApiSchema
  example?: unknown
  $ref?: string
}

export interface OpenApiMediaType {
  schema?: OpenApiSchema
  example?: unknown
}

export interface OpenApiResponse {
  description?: string
  content?: Record<string, OpenApiMediaType>
  $ref?: string
}

export interface OpenApiOperation {
  tags?: string[]
  operationId?: string
  summary?: string
  description?: string
  "x-required-scope"?: string | null
  parameters?: OpenApiParameter[]
  requestBody?: { required?: boolean; content?: Record<string, OpenApiMediaType> }
  responses?: Record<string, OpenApiResponse>
}

export interface OpenApiDocument {
  openapi: string
  info: { title: string; version: string; description?: string }
  tags?: { name: string; description?: string }[]
  paths: Record<string, Record<string, OpenApiOperation>>
  components?: {
    schemas?: Record<string, OpenApiSchema>
    parameters?: Record<string, OpenApiParameter>
    responses?: Record<string, OpenApiResponse>
  }
}

export const HTTP_METHODS = ["get", "post", "put", "patch", "delete", "head", "options"] as const

export const UNTAGGED = "Other"

export interface OperationEntry {
  method: string // upper-case
  path: string
  operation: OpenApiOperation
  tag: string
  id: string // anchor id (operationId or derived from method + path)
}

export interface TagGroup {
  name: string
  description?: string
  operations: OperationEntry[]
}

export interface SchemaField {
  name: string
  type: string
  required: boolean
  description?: string
  constraints: string[]
}

export interface ResponseEntry {
  status: string
  response: OpenApiResponse
  refName?: string
}

export interface ErrorCodeInfo {
  code: string
  status?: string
  description?: string
}

type Refable = { $ref?: string }

// ---------------------------------------------------------------------------
// $ref resolution

function decodePointerSegment(segment: string): string {
  return segment.replace(/~1/g, "/").replace(/~0/g, "~")
}

function lookupPointer(doc: OpenApiDocument, ref: string): unknown {
  if (!ref.startsWith("#/")) return undefined
  let node: unknown = doc
  for (const raw of ref.slice(2).split("/")) {
    const key = decodePointerSegment(raw)
    if (node === null || typeof node !== "object" || !Object.prototype.hasOwnProperty.call(node, key)) {
      return undefined
    }
    node = (node as Record<string, unknown>)[key]
  }
  return node
}

// resolveRef follows a local "#/components/…" reference, including chains of
// references, and returns undefined for unknown, external or cyclic refs.
export function resolveRef<T = unknown>(doc: OpenApiDocument, ref: string): T | undefined {
  const seen = new Set<string>()
  let current: string | undefined = ref
  while (current !== undefined) {
    if (seen.has(current)) return undefined
    seen.add(current)
    const target = lookupPointer(doc, current)
    if (target === undefined) return undefined
    if (target !== null && typeof target === "object" && typeof (target as Refable).$ref === "string") {
      current = (target as Refable).$ref
      continue
    }
    return target as T
  }
  return undefined
}

// deref returns the object a value points to when it is a $ref, or the value
// itself otherwise. Unresolvable refs yield undefined.
export function deref<T extends Refable>(doc: OpenApiDocument, value: T | undefined): T | undefined {
  if (!value) return undefined
  if (typeof value.$ref === "string") return resolveRef<T>(doc, value.$ref)
  return value
}

// refName returns the last segment of a $ref ("#/components/schemas/Ref" → "Ref").
export function refName(ref: string): string {
  const parts = ref.split("/")
  return decodePointerSegment(parts[parts.length - 1] || ref)
}

// ---------------------------------------------------------------------------
// Operations

export function operationAnchor(method: string, path: string, operation: OpenApiOperation): string {
  if (operation.operationId) return operation.operationId
  const slug = path.replace(/[{}]/g, "").replace(/[^a-zA-Z0-9]+/g, "-").replace(/^-|-$/g, "")
  return `${method.toLowerCase()}-${slug}`
}

export function tagAnchor(tag: string): string {
  return "tag-" + tag.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "")
}

// listOperations returns every operation ordered by the document's tag order
// (unknown tags follow in first-seen order, untagged ones go last under
// "Other"); within a tag the document's path/method order is kept.
export function listOperations(doc: OpenApiDocument): OperationEntry[] {
  const entries: OperationEntry[] = []
  for (const [path, item] of Object.entries(doc.paths ?? {})) {
    if (!item || typeof item !== "object") continue
    for (const [key, operation] of Object.entries(item)) {
      if (!(HTTP_METHODS as readonly string[]).includes(key.toLowerCase())) continue
      if (!operation || typeof operation !== "object") continue
      const tag = operation.tags?.[0] ?? UNTAGGED
      entries.push({
        method: key.toUpperCase(),
        path,
        operation,
        tag,
        id: operationAnchor(key, path, operation),
      })
    }
  }
  const order = tagOrder(doc, entries)
  return entries
    .map((entry, index) => ({ entry, index }))
    .sort((a, b) => order.indexOf(a.entry.tag) - order.indexOf(b.entry.tag) || a.index - b.index)
    .map(({ entry }) => entry)
}

function tagOrder(doc: OpenApiDocument, entries: OperationEntry[]): string[] {
  const order = (doc.tags ?? []).map((t) => t.name)
  for (const entry of entries) {
    if (entry.tag !== UNTAGGED && !order.includes(entry.tag)) order.push(entry.tag)
  }
  order.push(UNTAGGED)
  return order
}

// groupByTag groups operations (as returned by listOperations) by tag,
// keeping the document's tag order and dropping tags without operations.
export function groupByTag(doc: OpenApiDocument, entries: OperationEntry[]): TagGroup[] {
  const groups: TagGroup[] = []
  for (const name of tagOrder(doc, entries)) {
    const operations = entries.filter((e) => e.tag === name)
    if (operations.length === 0) continue
    const description = doc.tags?.find((t) => t.name === name)?.description
    groups.push({ name, description, operations })
  }
  return groups
}

// filterOperations keeps operations whose method, path, summary, operationId
// or tag contain every whitespace-separated word of the query.
export function filterOperations(entries: OperationEntry[], query: string): OperationEntry[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (words.length === 0) return entries
  return entries.filter((e) => {
    const haystack = [e.method, e.path, e.operation.summary, e.operation.operationId, e.tag]
      .filter(Boolean)
      .join(" ")
      .toLowerCase()
    return words.every((w) => haystack.includes(w))
  })
}

export function requiredScope(operation: OpenApiOperation): string | null {
  const scope = operation["x-required-scope"]
  return typeof scope === "string" && scope.trim() !== "" ? scope : null
}

export function operationParameters(operation: OpenApiOperation, doc: OpenApiDocument): OpenApiParameter[] {
  return (operation.parameters ?? [])
    .map((p) => deref(doc, p))
    .filter((p): p is OpenApiParameter => !!p && typeof p.name === "string")
}

// operationResponses lists responses sorted by status code ("default" last),
// with $ref responses resolved and their component name kept.
export function operationResponses(operation: OpenApiOperation, doc: OpenApiDocument): ResponseEntry[] {
  return Object.entries(operation.responses ?? {})
    .map(([status, raw]): ResponseEntry => {
      const resolved = deref(doc, raw)
      return {
        status,
        response: resolved ?? { description: raw.$ref ? `Unresolved reference ${raw.$ref}` : undefined },
        refName: raw.$ref ? refName(raw.$ref) : undefined,
      }
    })
    .sort((a, b) => statusRank(a.status) - statusRank(b.status))
}

function statusRank(status: string): number {
  const n = Number.parseInt(status.replace(/x/gi, "0"), 10)
  return Number.isNaN(n) ? 1000 : n
}

// jsonMediaType picks the JSON media type of a content map, or the first one.
export function jsonMediaType(content: Record<string, OpenApiMediaType> | undefined): OpenApiMediaType | undefined {
  if (!content) return undefined
  const key = Object.keys(content).find((k) => k === "application/json" || k.endsWith("+json")) ?? Object.keys(content)[0]
  return key ? content[key] : undefined
}

// ---------------------------------------------------------------------------
// Schemas

function typesOf(schema: OpenApiSchema): string[] {
  if (Array.isArray(schema.type)) return schema.type
  if (typeof schema.type === "string") return [schema.type]
  return []
}

function isNullSchema(schema: OpenApiSchema): boolean {
  const types = typesOf(schema)
  return types.length === 1 && types[0] === "null"
}

function enumValueLabel(value: string | number | null): string {
  return value === null ? "null" : String(value)
}

export function schemaTypeLabel(schema: OpenApiSchema | undefined, doc: OpenApiDocument, depth = 0): string {
  if (!schema) return "any"
  if (depth > 8) return "…"
  if (schema.$ref) return refName(schema.$ref)

  if (schema.oneOf && schema.oneOf.length > 0) {
    const variants = schema.oneOf.filter((s) => !isNullSchema(s)).map((s) => schemaTypeLabel(s, doc, depth + 1))
    const nullable = schema.oneOf.some(isNullSchema)
    return [...variants, ...(nullable ? ["null"] : [])].join(" | ")
  }

  if (schema.enum && schema.enum.length > 0) {
    return "enum: " + schema.enum.map(enumValueLabel).join(" | ")
  }

  const types = typesOf(schema)
  const nullable = types.includes("null")
  const nonNull = types.filter((t) => t !== "null")
  let base: string
  if (nonNull.length === 0) {
    base = types.length > 0 ? "null" : schema.properties ? "object" : schema.items ? "array" : "any"
    if (base === "array") base = `array of ${schemaTypeLabel(schema.items, doc, depth + 1)}`
  } else {
    base = nonNull
      .map((t) => {
        if (t === "array") return `array of ${schemaTypeLabel(schema.items, doc, depth + 1)}`
        if (schema.format && (t === "string" || t === "integer" || t === "number")) return `${t} (${schema.format})`
        return t
      })
      .join(" | ")
  }
  return nullable && nonNull.length > 0 ? `${base} · nullable` : base
}

// expandable returns the object schema whose properties should be listed
// below a field: the field itself, the non-null branch of a nullable oneOf,
// or — with the "[]" suffix — the item schema of an array.
function expandable(
  schema: OpenApiSchema | undefined,
  doc: OpenApiDocument,
): { schema: OpenApiSchema; suffix: string; ref?: string } | undefined {
  if (!schema) return undefined
  let ref: string | undefined
  let current: OpenApiSchema | undefined = schema
  if (current.$ref) {
    ref = current.$ref
    current = resolveRef<OpenApiSchema>(doc, current.$ref)
  }
  if (!current) return undefined
  if (current.oneOf) {
    const nonNull = current.oneOf.filter((s) => !isNullSchema(s))
    if (nonNull.length !== 1) return undefined
    return expandable(nonNull[0], doc)
  }
  if (current.properties) return { schema: current, suffix: "", ref }
  if (typesOf(current).includes("array") && current.items) {
    const inner = expandable(current.items, doc)
    if (!inner || inner.suffix) return undefined
    return { schema: inner.schema, suffix: "[]", ref: inner.ref }
  }
  return undefined
}

function constraintsOf(schema: OpenApiSchema | undefined, doc: OpenApiDocument): string[] {
  const s = deref(doc, schema)
  if (!s) return []
  const out: string[] = []
  if (s.default !== undefined) out.push(`default: ${JSON.stringify(s.default)}`)
  if (s.minLength !== undefined) out.push(`min length ${s.minLength}`)
  if (s.minItems !== undefined && s.maxItems !== undefined) out.push(`${s.minItems}–${s.maxItems} items`)
  else if (s.minItems !== undefined) out.push(`at least ${s.minItems} items`)
  else if (s.maxItems !== undefined) out.push(`at most ${s.maxItems} items`)
  return out
}

export const DEFAULT_FIELD_DEPTH = 4

// schemaFields flattens an object schema into rows. Nested objects use dot
// paths (owner.email) and arrays of objects use "[]" (items[].name).
// A top-level array is listed with a "[]" prefix.
export function schemaFields(
  schema: OpenApiSchema | undefined,
  doc: OpenApiDocument,
  maxDepth = DEFAULT_FIELD_DEPTH,
): SchemaField[] {
  const root = expandable(schema, doc)
  if (!root) return []
  const rows: SchemaField[] = []
  const prefix = root.suffix ? "[]." : ""
  walk(root.schema, prefix, 1, root.ref ? [root.ref] : [])
  return rows

  function walk(obj: OpenApiSchema, prefix: string, depth: number, refStack: string[]) {
    const required = new Set(obj.required ?? [])
    for (const [key, prop] of Object.entries(obj.properties ?? {})) {
      const name = prefix + key
      const resolved = deref(doc, prop)
      rows.push({
        name,
        type: schemaTypeLabel(prop, doc),
        required: required.has(key),
        description: prop.description ?? resolved?.description,
        constraints: constraintsOf(prop, doc),
      })
      if (depth >= maxDepth) continue
      const child = expandable(prop, doc)
      if (!child) continue
      if (child.ref && refStack.includes(child.ref)) continue
      walk(child.schema, `${name}${child.suffix}.`, depth + 1, child.ref ? [...refStack, child.ref] : refStack)
    }
  }
}

// ---------------------------------------------------------------------------
// Examples

const FORMAT_EXAMPLES: Record<string, unknown> = {
  uuid: "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "date-time": "2026-01-01T00:00:00Z",
  date: "2026-01-01",
  email: "user@example.com",
  uri: "https://example.com",
  url: "https://example.com",
}

export function exampleFromSchema(
  schema: OpenApiSchema | undefined,
  doc: OpenApiDocument,
  refStack: string[] = [],
  depth = 0,
): unknown {
  if (!schema || depth > 8) return null
  if (schema.example !== undefined) return schema.example
  if (schema.$ref) {
    if (refStack.includes(schema.$ref)) return null
    const target = resolveRef<OpenApiSchema>(doc, schema.$ref)
    return exampleFromSchema(target, doc, [...refStack, schema.$ref], depth + 1)
  }
  if (schema.default !== undefined) return schema.default
  if (schema.enum && schema.enum.length > 0) {
    return schema.enum.find((v) => v !== null) ?? schema.enum[0]
  }
  if (schema.oneOf && schema.oneOf.length > 0) {
    const variant = schema.oneOf.find((s) => !isNullSchema(s)) ?? schema.oneOf[0]
    return exampleFromSchema(variant, doc, refStack, depth + 1)
  }
  const types = typesOf(schema)
  const type = types.find((t) => t !== "null") ?? (types[0] || (schema.properties ? "object" : schema.items ? "array" : undefined))
  switch (type) {
    case "string":
      return (schema.format && FORMAT_EXAMPLES[schema.format]) ?? "string"
    case "integer":
    case "number":
      return 0
    case "boolean":
      return true
    case "null":
      return null
    case "array":
      return [exampleFromSchema(schema.items, doc, refStack, depth + 1)]
    case "object": {
      const out: Record<string, unknown> = {}
      for (const [key, prop] of Object.entries(schema.properties ?? {})) {
        out[key] = exampleFromSchema(prop, doc, refStack, depth + 1)
      }
      return out
    }
    default:
      return null
  }
}

function isMediaType(value: OpenApiMediaType | OpenApiSchema): value is OpenApiMediaType {
  return "schema" in value
}

// exampleFor returns a media type's explicit example, or synthesizes one
// from its schema. It also accepts a bare schema.
export function exampleFor(source: OpenApiMediaType | OpenApiSchema | undefined, doc: OpenApiDocument): unknown {
  if (!source) return undefined
  if (isMediaType(source)) {
    if (source.example !== undefined) return source.example
    return exampleFromSchema(source.schema, doc)
  }
  return exampleFromSchema(source, doc)
}

export function formatJson(value: unknown): string {
  return JSON.stringify(value, null, 2) ?? ""
}

// ---------------------------------------------------------------------------
// curl

export interface CurlOptions {
  method: string
  path: string
  operation: OpenApiOperation
  origin: string
  doc: OpenApiDocument
}

function shellSingleQuote(value: string): string {
  return "'" + value.replace(/'/g, `'\\''`) + "'"
}

function queryValue(value: unknown): string {
  const text = typeof value === "string" ? value : JSON.stringify(value)
  return encodeURIComponent(text).replace(/%40/g, "@").replace(/%3A/gi, ":")
}

export function parameterExample(param: OpenApiParameter, doc: OpenApiDocument): unknown {
  if (param.example !== undefined) return param.example
  if (param.schema) return exampleFromSchema(param.schema, doc)
  return `<${param.name}>`
}

export function buildCurl({ method, path, operation, origin, doc }: CurlOptions): string {
  const upper = method.toUpperCase()
  const params = operationParameters(operation, doc)
  const urlPath = path.replace(/\{([^}]+)\}/g, "<$1>")
  const query = params
    .filter((p) => p.in === "query" && p.required)
    .map((p) => `${encodeURIComponent(p.name ?? "")}=${queryValue(parameterExample(p, doc))}`)
  const url = origin.replace(/\/+$/, "") + urlPath + (query.length > 0 ? "?" + query.join("&") : "")

  const lines = [upper === "GET" ? `curl "${url}"` : `curl -X ${upper} "${url}"`]
  lines.push(`-H "Authorization: Bearer $API_TOKEN"`)
  const body = jsonMediaType(operation.requestBody?.content)
  if (body && upper !== "GET" && upper !== "HEAD") {
    lines.push(`-H "Content-Type: application/json"`)
    lines.push(`-d ${shellSingleQuote(formatJson(exampleFor(body, doc)))}`)
  }
  return lines.join(" \\\n  ")
}

// ---------------------------------------------------------------------------
// Error codes

// errorCodes lists the enum of components.schemas.Error.code, enriched with
// the description and status of the shared component response whose example
// uses that code.
export function errorCodes(doc: OpenApiDocument): ErrorCodeInfo[] {
  const errorSchema = resolveRef<OpenApiSchema>(doc, "#/components/schemas/Error")
  const codeSchema = deref(doc, errorSchema?.properties?.code)
  const codes = (codeSchema?.enum ?? []).filter((c): c is string => typeof c === "string")

  const byCode = new Map<string, { name: string; description?: string }>()
  for (const [name, response] of Object.entries(doc.components?.responses ?? {})) {
    const example = jsonMediaType(response.content)?.example as { code?: unknown } | undefined
    if (example && typeof example.code === "string" && !byCode.has(example.code)) {
      byCode.set(example.code, { name, description: response.description })
    }
  }

  const statusByResponse = new Map<string, string>()
  for (const entry of listOperations(doc)) {
    for (const [status, response] of Object.entries(entry.operation.responses ?? {})) {
      if (response.$ref && !statusByResponse.has(refName(response.$ref))) {
        statusByResponse.set(refName(response.$ref), status)
      }
    }
  }

  return codes.map((code) => {
    const shared = byCode.get(code)
    return {
      code,
      description: shared?.description,
      status: shared ? statusByResponse.get(shared.name) : undefined,
    }
  })
}
