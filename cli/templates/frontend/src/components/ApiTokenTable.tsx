import { format, formatDistanceToNow } from 'date-fns'
import type { AdminApiToken, ApiToken, ApiTokenStatus } from '../lib/types'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from './ui/table'
import { Badge } from './ui/badge'
import { Button } from './ui/button'

const statusVariant: Record<ApiTokenStatus, 'default' | 'secondary' | 'destructive'> = {
  active: 'default',
  expired: 'secondary',
  revoked: 'destructive',
}

interface ApiTokenTableProps<T extends ApiToken> {
  tokens: T[]
  // Shows who each token belongs to. The tokens must then be AdminApiTokens.
  showOwner?: boolean
  onRevoke: (token: T) => void
  empty: string
}

// OwnerCell says whose a token is: a person, by name and address, or a service account.
function OwnerCell({ token }: { token: AdminApiToken }) {
  return (
    <TableCell>
      <div>{token.user_name}</div>
      {token.user_is_service_account ? (
        <Badge variant="secondary" className="font-normal">
          service account
        </Badge>
      ) : (
        <div className="text-xs text-muted-foreground">{token.user_email}</div>
      )}
    </TableCell>
  )
}

// ApiTokenTable lists tokens. It never shows a token itself, only its last characters.
export function ApiTokenTable<T extends ApiToken>({ tokens, showOwner, onRevoke, empty }: ApiTokenTableProps<T>) {
  if (tokens.length === 0) {
    return <p className="rounded-md border p-6 text-sm text-muted-foreground">{empty}</p>
  }

  return (
    <div className="rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            {showOwner && <TableHead>Owner</TableHead>}
            <TableHead>Token</TableHead>
            <TableHead>Scopes</TableHead>
            <TableHead>Status</TableHead>
            <TableHead>Expires</TableHead>
            <TableHead>Last used</TableHead>
            <TableHead className="text-right">Actions</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {tokens.map((token) => (
            <TableRow key={token.id}>
              <TableCell className="font-medium">{token.name}</TableCell>
              {showOwner && <OwnerCell token={token as unknown as AdminApiToken} />}
              <TableCell className="font-mono text-xs">…{token.token_hint}</TableCell>
              <TableCell>
                <div className="flex flex-wrap gap-1">
                  {token.scopes.map((scope) => (
                    <Badge key={scope} variant="outline" className="font-mono text-xs font-normal">
                      {scope}
                    </Badge>
                  ))}
                </div>
              </TableCell>
              <TableCell>
                <Badge variant={statusVariant[token.status]}>{token.status}</Badge>
              </TableCell>
              <TableCell>{format(new Date(token.expires_at), 'PP')}</TableCell>
              <TableCell>
                {token.last_used_at ? (
                  <span title={token.last_used_ip}>
                    {formatDistanceToNow(new Date(token.last_used_at), { addSuffix: true })}
                  </span>
                ) : (
                  <span className="text-muted-foreground">Never</span>
                )}
              </TableCell>
              <TableCell className="text-right">
                {token.status === 'active' && (
                  <Button variant="outline" size="sm" onClick={() => onRevoke(token)}>
                    Revoke
                  </Button>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
