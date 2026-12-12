import type { MouseEvent } from "react"
import { tagAnchor, type TagGroup } from "@/lib/openapi"
import { cn } from "@/lib/utils"
import { AUTH_SECTION_ID } from "./AuthenticationSection"
import { MethodBadge } from "./MethodBadge"

interface TagNavProps {
  groups: TagGroup[]
  onNavigate: (targetId: string, operationId?: string) => void
  className?: string
}

const linkClass = "rounded-sm hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"

// TagNav is the page's table of contents: authentication, then every endpoint
// under its tag.
export function TagNav({ groups, onNavigate, className }: TagNavProps) {
  const go = (event: MouseEvent<HTMLAnchorElement>, targetId: string, operationId?: string) => {
    event.preventDefault()
    onNavigate(targetId, operationId)
  }

  return (
    <nav aria-label="API reference" className={cn("space-y-4 text-sm", className)}>
      <a href={`#${AUTH_SECTION_ID}`} onClick={(e) => go(e, AUTH_SECTION_ID)} className={cn(linkClass, "block")}>
        Authentication
      </a>
      {groups.map((group) => (
        <div key={group.name} className="space-y-1.5">
          <a href={`#${tagAnchor(group.name)}`} onClick={(e) => go(e, tagAnchor(group.name))} className={cn(linkClass, "block")}>
            {group.name}
          </a>
          <ul className="space-y-1 border-l pl-2">
            {group.operations.map((op) => (
              <li key={op.id}>
                <a
                  href={`#${op.id}`}
                  onClick={(e) => go(e, op.id, op.id)}
                  className={cn(linkClass, "flex items-center gap-1.5 text-xs text-muted-foreground")}
                  title={`${op.method} ${op.path}`}
                >
                  <MethodBadge method={op.method} className="min-w-11 px-1 py-0 text-[9px]" />
                  <span className="truncate">{op.operation.summary ?? op.path}</span>
                </a>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  )
}
