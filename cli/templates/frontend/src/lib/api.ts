import type {
  AdminModeDisableResponse,
  AdminModeEnableRequest,
  AdminModeEnableResponse,
  AdminModeStatusResponse,
  ImpersonationStartRequest,
  ImpersonationStartResponse,
  ImpersonationStopResponse,
  ImpersonationStatusResponse,
  SessionResponse,
  Notification,
  UserManagement,
  UserStats,
  UpdateUserRequest,
  AuditLog,
  AuditLogFilters,
  AuditLogStats,
  TaskResponse,
  ApiToken,
  AdminApiToken,
  ApiTokenScope,
  CreateApiTokenRequest,
  CreateApiTokenResponse,
  ServiceAccount,
  CreateServiceAccountRequest,
} from "./types"
import type { OpenApiDocument } from "./openapi"

const DEFAULT_API_BASE = "/api"

export class ApiClient {
  private baseUrl: string

  constructor(baseUrl: string = DEFAULT_API_BASE) {
    this.baseUrl = baseUrl
  }

  private async request<T>(
    endpoint: string,
    options: RequestInit = {}
  ): Promise<T> {
    const url = `${this.baseUrl}${endpoint}`

    const config: RequestInit = {
      credentials: "include",
      headers: {
        "Content-Type": "application/json",
        ...options.headers,
      },
      ...options,
    }

    const response = await fetch(url, config)

    if (!response.ok) {
      // A plain-text body is the server's own message, which says more than the status.
      const plain = response.headers.get("Content-Type")?.startsWith("text/plain")
      const message = plain ? (await response.text()).trim() : ""
      throw new Error(
        message || `HTTP error! status: ${response.status} ${response.statusText}`
      )
    }

    // 204 No Content has nothing to parse.
    if (response.status === 204) {
      return undefined as T
    }

    return await response.json()
  }

  // Auth endpoints
  async checkSession(): Promise<SessionResponse> {
    return this.request<SessionResponse>("/auth/session")
  }

  // login goes to the SSO, and back to next afterwards: where the user was going.
  login(next?: string | null): void {
    window.location.href = `${this.baseUrl}/auth/login${next ? `?${new URLSearchParams({ next })}` : ""}`
  }

  async logout(): Promise<void> {
    await this.request("/auth/logout", {
      method: "POST",
    })
    window.location.href = "/login"
  }

  // Admin Mode endpoints
  async getAdminModeStatus(): Promise<AdminModeStatusResponse> {
    return this.request<AdminModeStatusResponse>("/admin/mode/status")
  }

  async enableAdminMode(reason: string): Promise<AdminModeEnableResponse> {
    return this.request<AdminModeEnableResponse>("/admin/mode/enable", {
      method: "POST",
      body: JSON.stringify({ reason } as AdminModeEnableRequest),
    })
  }

  async disableAdminMode(): Promise<AdminModeDisableResponse> {
    return this.request<AdminModeDisableResponse>("/admin/mode/disable", {
      method: "POST",
    })
  }

  // Impersonation endpoints
  async startImpersonation(
    targetUserId: string,
    reason: string
  ): Promise<ImpersonationStartResponse> {
    return this.request<ImpersonationStartResponse>(
      "/admin/impersonate/start",
      {
        method: "POST",
        body: JSON.stringify({
          target_user_id: targetUserId,
          reason,
        } as ImpersonationStartRequest),
      }
    )
  }

  async stopImpersonation(): Promise<ImpersonationStopResponse> {
    return this.request<ImpersonationStopResponse>("/admin/impersonate/stop", {
      method: "POST",
    })
  }

  async getImpersonationStatus(): Promise<ImpersonationStatusResponse> {
    return this.request<ImpersonationStatusResponse>(
      "/admin/impersonate/status"
    )
  }

  // Admin: User Management
  async getUsers(search?: string): Promise<UserManagement[]> {
    const params = new URLSearchParams()
    if (search) params.append("search", search)
    const query = params.toString()
    return this.request<UserManagement[]>(`/admin/users${query ? `?${query}` : ""}`)
  }

  async getUserStats(): Promise<UserStats> {
    return this.request<UserStats>("/admin/users/stats")
  }

  async updateUser(userId: string, data: UpdateUserRequest): Promise<UserManagement> {
    return this.request<UserManagement>(`/admin/users/${userId}`, {
      method: "PATCH",
      body: JSON.stringify(data),
    })
  }

  // Admin: Audit Logs
  async getAuditLogs(filters?: AuditLogFilters): Promise<AuditLog[]> {
    const params = new URLSearchParams()
    if (filters?.actor_user_id) params.append("actor_user_id", filters.actor_user_id)
    if (filters?.action) params.append("action", filters.action)
    if (filters?.resource_type) params.append("resource_type", filters.resource_type)
    if (filters?.resource_id) params.append("resource_id", filters.resource_id)
    if (filters?.search) params.append("search", filters.search)
    if (filters?.start_time) params.append("start_time", filters.start_time)
    if (filters?.end_time) params.append("end_time", filters.end_time)
    if (filters?.limit) params.append("limit", filters.limit.toString())
    if (filters?.offset) params.append("offset", filters.offset.toString())
    const query = params.toString()
    return this.request<AuditLog[]>(`/admin/audit-logs${query ? `?${query}` : ""}`)
  }

  async getAuditLogStats(): Promise<AuditLogStats> {
    return this.request<AuditLogStats>("/admin/audit-logs/stats")
  }

  // API tokens: the signed-in user's own
  async getApiTokens(): Promise<ApiToken[]> {
    return this.request<ApiToken[]>("/tokens")
  }

  async getApiTokenScopes(): Promise<ApiTokenScope[]> {
    return this.request<ApiTokenScope[]>("/tokens/scopes")
  }

  async createApiToken(data: CreateApiTokenRequest): Promise<CreateApiTokenResponse> {
    return this.request<CreateApiTokenResponse>("/tokens", {
      method: "POST",
      body: JSON.stringify(data),
    })
  }

  async revokeApiToken(id: string): Promise<void> {
    return this.request<void>(`/tokens/${id}`, { method: "DELETE" })
  }

  // Admin: everyone's API tokens
  async getAllApiTokens(): Promise<AdminApiToken[]> {
    return this.request<AdminApiToken[]>("/admin/tokens")
  }

  async adminRevokeApiToken(id: string): Promise<void> {
    return this.request<void>(`/admin/tokens/${id}`, { method: "DELETE" })
  }

  // Admin: service accounts
  async getServiceAccounts(): Promise<ServiceAccount[]> {
    return this.request<ServiceAccount[]>("/admin/service-accounts")
  }

  async createServiceAccount(data: CreateServiceAccountRequest): Promise<ServiceAccount> {
    return this.request<ServiceAccount>("/admin/service-accounts", {
      method: "POST",
      body: JSON.stringify(data),
    })
  }

  async disableServiceAccount(id: string): Promise<void> {
    return this.request<void>(`/admin/service-accounts/${id}`, { method: "DELETE" })
  }

  async createServiceAccountToken(id: string, data: CreateApiTokenRequest): Promise<CreateApiTokenResponse> {
    return this.request<CreateApiTokenResponse>(`/admin/service-accounts/${id}/tokens`, {
      method: "POST",
      body: JSON.stringify(data),
    })
  }

  // The description of the API under /api/v1, as OpenAPI
  async getOpenApiSpec(): Promise<OpenApiDocument> {
    return this.request<OpenApiDocument>("/v1/openapi.json")
  }

  // Tasks
  async enqueueDummyTask(message: string, count: number): Promise<TaskResponse> {
    return this.request<TaskResponse>("/admin/tasks/dummy", {
      method: "POST",
      body: JSON.stringify({ message, count }),
    })
  }

  // Health
  async healthCheck(): Promise<{ status: string; database: string }> {
    return this.request<{ status: string; database: string }>("/health")
  }

  // Notifications
  async getNotifications(params?: {
    unread?: boolean
    type?: string
    limit?: number
    offset?: number
  }): Promise<Notification[]> {
    const searchParams = new URLSearchParams()
    if (params?.unread) searchParams.append("unread", "true")
    if (params?.type) searchParams.append("type", params.type)
    if (params?.limit) searchParams.append("limit", params.limit.toString())
    if (params?.offset) searchParams.append("offset", params.offset.toString())

    const query = searchParams.toString()
    return this.request<Notification[]>(
      `/notifications${query ? `?${query}` : ""}`
    )
  }

  async getUnreadNotificationCount(): Promise<{ count: number }> {
    return this.request<{ count: number }>("/notifications/unread/count")
  }

  async markNotificationAsRead(id: string): Promise<{ success: boolean }> {
    return this.request<{ success: boolean }>(`/notifications/${id}/read`, {
      method: "POST",
    })
  }

  async markAllNotificationsAsRead(): Promise<{ success: boolean }> {
    return this.request<{ success: boolean }>("/notifications/read-all", {
      method: "POST",
    })
  }

  async deleteNotification(id: string): Promise<{ success: boolean }> {
    return this.request<{ success: boolean }>(`/notifications/${id}`, {
      method: "DELETE",
    })
  }
}

// Default singleton instance
let defaultClient: ApiClient | null = null

export function createApiClient(baseUrl?: string): ApiClient {
  return new ApiClient(baseUrl)
}

export function getApiClient(): ApiClient {
  if (!defaultClient) {
    defaultClient = new ApiClient()
  }
  return defaultClient
}
