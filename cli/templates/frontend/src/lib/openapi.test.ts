import { describe, it, expect } from "vitest"
import { fixture as doc } from "@/test/openapi-fixture"
import {
  buildCurl,
  errorCodes,
  exampleFor,
  filterOperations,
  groupByTag,
  listOperations,
  operationParameters,
  operationResponses,
  requiredScope,
  resolveRef,
  schemaFields,
  schemaTypeLabel,
  type OpenApiSchema,
} from "./openapi"

const find = (id: string) => listOperations(doc).find((op) => op.id === id)!

describe("resolveRef", () => {
  it("follows a reference to what it names", () => {
    expect(resolveRef<OpenApiSchema>(doc, "#/components/schemas/Person")?.required).toEqual(["id", "email"])
  })

  it("gives up on references that are unknown, external or go in circles", () => {
    expect(resolveRef(doc, "#/components/schemas/Nothing")).toBeUndefined()
    expect(resolveRef(doc, "https://example.com/schema.json")).toBeUndefined()
    expect(resolveRef(doc, "#/components/schemas/Ping")).toBeUndefined()
  })
})

describe("listOperations", () => {
  it("orders operations by the document's tags, then as the document has them", () => {
    expect(listOperations(doc).map((op) => `${op.method} ${op.path}`)).toEqual([
      "GET /api/v1/me",
      "GET /api/v1/items",
      "POST /api/v1/items",
      "DELETE /api/v1/items/{id}",
    ])
  })

  it("names an operation by its operationId, or by its method and path", () => {
    expect(listOperations(doc).map((op) => op.id)).toEqual(["getMe", "listItems", "createItem", "delete-api-v1-items-id"])
  })

  it("groups by tag with each tag's description", () => {
    const groups = groupByTag(doc, listOperations(doc))
    expect(groups.map((g) => [g.name, g.operations.length])).toEqual([
      ["Account", 1],
      ["Items", 3],
    ])
    expect(groups[1].description).toBe("The things people keep.")
  })
})

describe("filterOperations", () => {
  it("keeps operations that hold every word of the query", () => {
    const all = listOperations(doc)
    expect(filterOperations(all, "items post").map((op) => op.id)).toEqual(["createItem"])
    expect(filterOperations(all, "  ")).toEqual(all)
    expect(filterOperations(all, "nothing-like-this")).toEqual([])
  })
})

describe("an operation's details", () => {
  it("reads the scope it requires", () => {
    expect(requiredScope(find("listItems").operation)).toBe("items:read")
    expect(requiredScope(find("getMe").operation)).toBeNull()
  })

  it("resolves parameters given by reference", () => {
    const params = operationParameters(find("delete-api-v1-items-id").operation, doc)
    expect(params.map((p) => [p.name, p.in, p.required])).toEqual([["id", "path", true]])
  })

  it("lists responses by status, with shared ones resolved", () => {
    const responses = operationResponses(find("listItems").operation, doc)
    expect(responses.map((r) => r.status)).toEqual(["200", "401"])
    expect(responses[1].refName).toBe("Unauthorized")
    expect(responses[1].response.description).toMatch(/missing, invalid/)
  })
})

describe("schemas", () => {
  it("labels types the way a person would say them", () => {
    const item = resolveRef<OpenApiSchema>(doc, "#/components/schemas/Item")!
    expect(schemaTypeLabel(item.properties!.id, doc)).toBe("string (uuid)")
    expect(schemaTypeLabel(item.properties!.owner, doc)).toBe("Person")
    expect(schemaTypeLabel(item.properties!.tags, doc)).toBe("array of string")
    expect(schemaTypeLabel(item.properties!.parent, doc)).toBe("Item | null")
    expect(schemaTypeLabel(resolveRef<OpenApiSchema>(doc, "#/components/schemas/NewItem")!.properties!.state, doc)).toBe(
      "enum: draft | ready",
    )
  })

  it("flattens nested objects into rows, and stops where a schema holds itself", () => {
    const fields = schemaFields({ $ref: "#/components/schemas/Item" }, doc)
    expect(fields.map((f) => f.name)).toEqual(["id", "name", "owner", "owner.id", "owner.email", "owner.name", "tags", "parent"])
    expect(fields.find((f) => f.name === "name")).toMatchObject({
      required: true,
      description: "What the item is called.",
      constraints: ["min length 1"],
    })
    expect(fields.find((f) => f.name === "tags")?.required).toBe(false)
  })

  it("lists the items of an array of objects under []", () => {
    const list = find("listItems").operation.responses!["200"].content!["application/json"].schema
    expect(schemaFields(list, doc).map((f) => f.name).slice(0, 3)).toEqual(["data", "data[].id", "data[].name"])
  })
})

describe("examples", () => {
  it("uses the example the document gives", () => {
    const media = find("getMe").operation.responses!["200"].content!["application/json"]
    expect(exampleFor(media, doc)).toEqual({ id: "1", email: "jane.doe@example.com", name: "Jane Doe" })
  })

  it("makes one up from the schema otherwise", () => {
    expect(exampleFor({ $ref: "#/components/schemas/NewItem" }, doc)).toEqual({ name: "string", state: "draft" })
    expect(exampleFor({ $ref: "#/components/schemas/Person" }, doc)).toEqual({
      id: "3fa85f64-5717-4562-b3fc-2c963f66afa6",
      email: "user@example.com",
      name: "string",
    })
  })
})

describe("buildCurl", () => {
  it("writes a GET with its required query parameters and the token header", () => {
    const { method, path, operation } = find("listItems")
    expect(buildCurl({ method, path, operation, origin: "https://app.example.com/", doc })).toBe(
      ['curl "https://app.example.com/api/v1/items?owner=user@example.com"', '-H "Authorization: Bearer $API_TOKEN"'].join(" \\\n  "),
    )
  })

  it("writes a POST with its JSON body", () => {
    const { method, path, operation } = find("createItem")
    const curl = buildCurl({ method, path, operation, origin: "https://app.example.com", doc })
    expect(curl).toContain('curl -X POST "https://app.example.com/api/v1/items"')
    expect(curl).toContain('-H "Content-Type: application/json"')
    expect(curl).toContain(`"name": "string"`)
  })

  it("leaves path parameters for the reader to fill in", () => {
    const { method, path, operation } = find("delete-api-v1-items-id")
    expect(buildCurl({ method, path, operation, origin: "https://app.example.com", doc })).toContain("/api/v1/items/<id>")
  })
})

describe("errorCodes", () => {
  it("lists the codes, with the meaning and status of those a shared response explains", () => {
    expect(errorCodes(doc)).toEqual([
      { code: "missing_token", description: undefined, status: undefined },
      { code: "invalid_token", description: "The token is missing, invalid, expired or revoked.", status: "401" },
      { code: "rate_limited", description: undefined, status: undefined },
    ])
  })
})
