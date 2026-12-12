import { describe, it, expect, vi, beforeEach } from "vitest"
import { render, screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter } from "react-router-dom"
import { BreadcrumbProvider } from "@/contexts/BreadcrumbContext"
import { fixture } from "@/test/openapi-fixture"
import ApiDocs from "./ApiDocs"

const api = {
  getOpenApiSpec: vi.fn(),
  getApiTokenScopes: vi.fn(),
}

vi.mock("@/lib/api", () => ({ getApiClient: () => api }))

const renderPage = () =>
  render(
    <MemoryRouter>
      <BreadcrumbProvider>
        <ApiDocs />
      </BreadcrumbProvider>
    </MemoryRouter>,
  )

beforeEach(() => {
  vi.clearAllMocks()
  api.getOpenApiSpec.mockResolvedValue(fixture)
  api.getApiTokenScopes.mockResolvedValue([{ scope: "items:read", description: "List your items" }])
})

describe("ApiDocs", () => {
  it("shows what the API is and how to authenticate", async () => {
    renderPage()

    expect(await screen.findByText("Example API")).toBeInTheDocument()
    expect(screen.getByText("OpenAPI 3.1.0")).toBeInTheDocument()
    expect(screen.getByRole("link", { name: "Create a token" })).toHaveAttribute("href", "/tokens")

    const scopes = screen.getByRole("table", { name: "Token scopes" })
    expect(within(scopes).getByText("List your items")).toBeInTheDocument()

    // The code no shared response explains still gets a meaning.
    const errors = screen.getByRole("table", { name: "Error codes" })
    expect(within(errors).getByText("rate_limited").closest("tr")).toHaveTextContent("429")
  })

  it("lists every endpoint with the scope it requires, the first one open", async () => {
    renderPage()

    const me = await screen.findByTestId("operation-getMe")
    expect(within(me).getByText("No scope required")).toBeInTheDocument()
    expect(within(me).getByRole("button", { expanded: true })).toBeInTheDocument()
    expect(within(me).getByText(/curl "http:\/\/localhost:3000\/api\/v1\/me"/)).toBeInTheDocument()

    const list = screen.getByTestId("operation-listItems")
    expect(within(list).getByText("items:read")).toBeInTheDocument()
    expect(within(list).queryByText("Parameters")).not.toBeInTheDocument()
  })

  it("opens an endpoint to its parameters and responses", async () => {
    const user = userEvent.setup()
    renderPage()

    const list = await screen.findByTestId("operation-listItems")
    await user.click(within(list).getByRole("button", { expanded: false }))

    const params = within(list).getByRole("table", { name: "Parameters" })
    expect(within(params).getByText("owner").closest("tr")).toHaveTextContent("Yes")

    await user.click(within(list).getByRole("button", { name: "Show response 200" }))
    expect(within(list).getByRole("table", { name: "Response 200 fields" })).toHaveTextContent("data[].name")
  })

  it("filters endpoints", async () => {
    const user = userEvent.setup()
    renderPage()

    await user.type(await screen.findByRole("searchbox", { name: "Filter endpoints" }), "create")
    expect(screen.getByTestId("operation-createItem")).toBeInTheDocument()
    expect(screen.queryByTestId("operation-getMe")).not.toBeInTheDocument()

    await user.type(screen.getByRole("searchbox", { name: "Filter endpoints" }), " nothing")
    expect(screen.getByText(/No endpoints match/)).toBeInTheDocument()
  })

  it("says so when the description can't be loaded, and tries again when asked", async () => {
    api.getOpenApiSpec.mockRejectedValueOnce(new Error("HTTP error! status: 500 Internal Server Error"))
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText("Could not load the API documentation")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Retry" }))
    expect(await screen.findByText("Example API")).toBeInTheDocument()
  })
})
