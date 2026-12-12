// User & Session Types
export interface User {
  id: string
  email: string
  name: string
  is_admin: boolean
  display_name: string
  profile_pic_url: string
  last_login?: string
  created_at: string
  modified_at: string
}

export interface SessionResponse {
  authenticated: boolean
  user?: User
  reason?: string
  impersonation?: ImpersonationState
}

// Admin Mode Types
export interface AdminModeState {
  enabled: boolean
  since: string
  reason: string
  ip_address: string
}

export interface AdminModeStatusResponse {
  is_admin: boolean
  admin_mode?: AdminModeState
}

export interface AdminModeEnableRequest {
  reason: string
}

export interface AdminModeEnableResponse {
  message: string
  state?: AdminModeState
}

export interface AdminModeDisableResponse {
  message: string
}

// Impersonation Types
export interface ImpersonationState {
  enabled: boolean
  since: string
  reason: string
  target_user_id: string
  target_user_email: string
  target_user_name: string
  original_admin_id: string
  ip_address: string
}

export interface ImpersonationStartRequest {
  target_user_id: string
  reason: string
}

export interface ImpersonationStartResponse {
  message: string
  impersonation: ImpersonationState
}

export interface ImpersonationStopResponse {
  message: string
}

export interface ImpersonationStatusResponse {
  active: boolean
  impersonation?: ImpersonationState
}

// Audit Logs
export interface AuditLog {
  id: number
  timestamp: string
  actor_user_id?: string | null
  actor_name: string
  action: string
  resource_type: string
  resource_id: string
  changes?: Record<string, unknown>
  ip_address?: string | null
  user_agent?: string | null
}

export interface AuditLogFilters {
  actor_user_id?: string
  action?: string
  resource_type?: string
  resource_id?: string
  search?: string
  start_time?: string
  end_time?: string
  limit?: number
  offset?: number
}

// User Management (admin). Alias for now; extend with admin-visible fields as needed.
export type UserManagement = User

export interface UserStats {
  total_users: number
  admin_users: number
  active_users_30d: number
  active_users_7d: number
  active_users_24h: number
  new_users_30d: number
  new_users_7d: number
  inactive_users: number
}

export interface UpdateUserRequest {
  is_admin?: boolean
  name?: string
  active?: boolean
}

// Audit Log Stats
export interface AuditLogStats {
  total_entries: number
  entries_today: number
  unique_actions: number
  top_actions?: string[]
  top_resource_types?: string[]
}

// Tasks
export interface TaskResponse {
  success: boolean
  task_id: string
  queue: string
  message?: string
  count?: number
}

// Notifications
export interface Notification {
  id: string
  user_id: string
  type: string
  priority: "urgent" | "warning" | "info" | "success"
  title: string
  message: string
  link?: string
  metadata?: Record<string, unknown>
  read_at?: string
  created_at: string
}

// API tokens
export type ApiTokenStatus = "active" | "expired" | "revoked"

export interface ApiToken {
  id: string
  name: string
  token_hint: string
  scopes: string[]
  status: ApiTokenStatus
  expires_at: string
  created_at: string
  last_used_at: string | null
  last_used_ip?: string
  revoked_at: string | null
}

// A token with its owner, as admins see it.
export interface AdminApiToken extends ApiToken {
  user_id: string
  user_email: string
  user_name: string
  user_is_service_account: boolean
}

// Service accounts: users that stand for programs. They never sign in, and act
// through the API tokens an admin issues for them.
export interface ServiceAccount {
  id: string
  name: string
  description: string
  active: boolean
  created_at: string
  disabled_at: string | null
}

export interface CreateServiceAccountRequest {
  name: string
  description: string
}

export interface ApiTokenScope {
  scope: string
  description: string
}

export interface CreateApiTokenRequest {
  name: string
  scopes: string[]
  expires_in_days: number
}

// token is the secret itself. The server sends it this once and never again.
export interface CreateApiTokenResponse {
  token: string
  api_token: ApiToken
}
