import type { OpenApiDocument } from "@/lib/openapi"

// A small API description, for the tests of the code that reads one.
export const fixture: OpenApiDocument = {
  openapi: "3.1.0",
  info: { title: "Example API", version: "1.0", description: "An API for the tests." },
  tags: [
    { name: "Account", description: "Who a token acts as." },
    { name: "Items", description: "The things people keep." },
  ],
  paths: {
    "/api/v1/items": {
      get: {
        tags: ["Items"],
        operationId: "listItems",
        summary: "List items",
        "x-required-scope": "items:read",
        parameters: [
          { name: "owner", in: "query", required: true, schema: { type: "string", format: "email" } },
          { name: "limit", in: "query", schema: { type: "integer", default: 50 } },
        ],
        responses: {
          "200": {
            description: "The items.",
            content: {
              "application/json": {
                schema: {
                  type: "object",
                  required: ["data"],
                  properties: { data: { type: "array", items: { $ref: "#/components/schemas/Item" } } },
                },
              },
            },
          },
          "401": { $ref: "#/components/responses/Unauthorized" },
        },
      },
      post: {
        tags: ["Items"],
        operationId: "createItem",
        summary: "Create an item",
        "x-required-scope": "items:write",
        requestBody: {
          required: true,
          content: { "application/json": { schema: { $ref: "#/components/schemas/NewItem" } } },
        },
        responses: {
          "201": { description: "The new item.", content: { "application/json": { schema: { $ref: "#/components/schemas/Item" } } } },
        },
      },
    },
    "/api/v1/items/{id}": {
      delete: {
        tags: ["Items"],
        summary: "Delete an item",
        "x-required-scope": "items:write",
        parameters: [{ $ref: "#/components/parameters/ItemID" }],
        responses: { "204": { description: "Deleted." } },
      },
    },
    "/api/v1/me": {
      get: {
        tags: ["Account"],
        operationId: "getMe",
        summary: "Current user and token",
        description: "Who the token acts as.",
        "x-required-scope": null,
        responses: {
          "200": {
            description: "The token's owner.",
            content: {
              "application/json": {
                schema: { $ref: "#/components/schemas/Person" },
                example: { id: "1", email: "jane.doe@example.com", name: "Jane Doe" },
              },
            },
          },
          "401": { $ref: "#/components/responses/Unauthorized" },
        },
      },
    },
  },
  components: {
    parameters: {
      ItemID: { name: "id", in: "path", required: true, schema: { type: "string", format: "uuid" } },
    },
    responses: {
      Unauthorized: {
        description: "The token is missing, invalid, expired or revoked.",
        content: {
          "application/json": {
            schema: { $ref: "#/components/schemas/Error" },
            example: { error: "API token has expired", code: "invalid_token" },
          },
        },
      },
    },
    schemas: {
      Error: {
        type: "object",
        required: ["error", "code"],
        properties: {
          error: { type: "string" },
          code: { type: "string", enum: ["missing_token", "invalid_token", "rate_limited"] },
        },
      },
      Person: {
        type: "object",
        required: ["id", "email"],
        properties: {
          id: { type: "string", format: "uuid" },
          email: { type: "string", format: "email" },
          name: { type: "string" },
        },
      },
      Item: {
        type: "object",
        required: ["id", "name", "owner"],
        properties: {
          id: { type: "string", format: "uuid" },
          name: { type: "string", description: "What the item is called.", minLength: 1 },
          owner: { $ref: "#/components/schemas/Person" },
          tags: { type: "array", items: { type: "string" } },
          parent: { oneOf: [{ $ref: "#/components/schemas/Item" }, { type: "null" }] },
        },
      },
      NewItem: {
        type: "object",
        required: ["name"],
        properties: {
          name: { type: "string" },
          state: { type: "string", enum: ["draft", "ready"] },
        },
      },
      // Two schemas that only point at each other.
      Ping: { $ref: "#/components/schemas/Pong" },
      Pong: { $ref: "#/components/schemas/Ping" },
    },
  },
}
