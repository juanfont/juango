import { useEffect, useState } from 'react'
import type { ApiTokenScope, CreateApiTokenRequest, CreateApiTokenResponse } from '../lib/types'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from './ui/dialog'
import { Alert, AlertDescription, AlertTitle } from './ui/alert'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Label } from './ui/label'
import { Check, Copy, TriangleAlert } from 'lucide-react'

const lifetimes = [
  { days: 7, label: '7 days' },
  { days: 30, label: '30 days' },
  { days: 90, label: '90 days' },
  { days: 365, label: '1 year' },
]

interface CreateApiTokenDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  scopes: ApiTokenScope[]
  // What the token will act as, in the dialog's own words: "you", or an account's name.
  actsAs?: string
  create: (request: CreateApiTokenRequest) => Promise<CreateApiTokenResponse>
  // Called once a token exists, so the list behind the dialog can reload.
  onCreated: () => void
}

// CreateApiTokenDialog asks for a token's name, scopes and lifetime, then shows the
// token. That is the only time it is shown: the server keeps its hash alone.
export function CreateApiTokenDialog({ open, onOpenChange, scopes, actsAs = 'you', create, onCreated }: CreateApiTokenDialogProps) {
  const [name, setName] = useState('')
  const [chosen, setChosen] = useState<string[]>([])
  const [days, setDays] = useState(30)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [token, setToken] = useState<string | null>(null)
  const [copied, setCopied] = useState(false)

  // Each time the dialog opens it starts empty, and the last token is gone.
  useEffect(() => {
    if (open) {
      setName('')
      setChosen([])
      setDays(30)
      setError(null)
      setToken(null)
      setCopied(false)
    }
  }, [open])

  const toggle = (scope: string) => {
    setChosen((current) => (current.includes(scope) ? current.filter((s) => s !== scope) : [...current, scope]))
  }

  const submit = async () => {
    setSaving(true)
    setError(null)
    try {
      const created = await create({ name: name.trim(), scopes: chosen, expires_in_days: days })
      setToken(created.token)
      onCreated()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create the token')
    } finally {
      setSaving(false)
    }
  }

  const copy = async () => {
    if (!token) return
    await navigator.clipboard.writeText(token)
    setCopied(true)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        {token ? (
          <>
            <DialogHeader>
              <DialogTitle>Your new API token</DialogTitle>
              <DialogDescription>Copy it now. It is not shown again.</DialogDescription>
            </DialogHeader>
            <div className="flex items-center gap-2">
              <code data-testid="new-token" className="flex-1 break-all rounded-md border bg-muted p-3 font-mono text-sm">
                {token}
              </code>
              <Button variant="outline" size="icon" onClick={copy} aria-label="Copy the token">
                {copied ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
              </Button>
            </div>
            <Alert>
              <TriangleAlert className="h-4 w-4" />
              <AlertTitle>Keep it secret</AlertTitle>
              <AlertDescription>
                Anyone who has this token can act as {actsAs}, within its scopes. If it leaks, revoke it.
              </AlertDescription>
            </Alert>
            <DialogFooter>
              <Button onClick={() => onOpenChange(false)}>Done</Button>
            </DialogFooter>
          </>
        ) : (
          <>
            <DialogHeader>
              <DialogTitle>New API token</DialogTitle>
              <DialogDescription>
                A token acts as {actsAs} on the API, limited to the scopes chosen here. It never has admin rights.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="token-name">Name</Label>
                <Input
                  id="token-name"
                  value={name}
                  maxLength={100}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="What will use this token"
                />
              </div>
              <fieldset className="space-y-2">
                <legend className="text-sm font-medium">Scopes</legend>
                {scopes.map((scope) => (
                  <label key={scope.scope} className="flex items-start gap-2 text-sm">
                    <input
                      type="checkbox"
                      className="mt-1"
                      checked={chosen.includes(scope.scope)}
                      onChange={() => toggle(scope.scope)}
                    />
                    <span>
                      <span className="font-mono">{scope.scope}</span>
                      <span className="block text-muted-foreground">{scope.description}</span>
                    </span>
                  </label>
                ))}
              </fieldset>
              <div className="space-y-2">
                <Label htmlFor="token-lifetime">Expires in</Label>
                <select
                  id="token-lifetime"
                  className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 py-1 text-sm shadow-sm"
                  value={days}
                  onChange={(e) => setDays(Number(e.target.value))}
                >
                  {lifetimes.map((lifetime) => (
                    <option key={lifetime.days} value={lifetime.days}>
                      {lifetime.label}
                    </option>
                  ))}
                </select>
              </div>
              {error && (
                <Alert variant="destructive">
                  <AlertDescription>{error}</AlertDescription>
                </Alert>
              )}
            </div>
            <DialogFooter>
              <Button variant="outline" onClick={() => onOpenChange(false)}>
                Cancel
              </Button>
              <Button onClick={submit} disabled={saving || !name.trim() || chosen.length === 0}>
                Create token
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
