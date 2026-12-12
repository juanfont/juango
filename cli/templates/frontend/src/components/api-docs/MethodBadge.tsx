import { Badge } from "@/components/ui/badge"
import { cn } from "@/lib/utils"

const METHOD_STYLES: Record<string, string> = {
  GET: "bg-sky-100 text-sky-900 dark:bg-sky-900/40 dark:text-sky-100",
  POST: "bg-emerald-100 text-emerald-900 dark:bg-emerald-900/40 dark:text-emerald-100",
  PUT: "bg-amber-100 text-amber-900 dark:bg-amber-900/40 dark:text-amber-100",
  PATCH: "bg-violet-100 text-violet-900 dark:bg-violet-900/40 dark:text-violet-100",
  DELETE: "bg-red-100 text-red-900 dark:bg-red-900/40 dark:text-red-100",
}

export function MethodBadge({ method, className }: { method: string; className?: string }) {
  const upper = method.toUpperCase()
  return (
    <Badge
      variant="outline"
      data-method={upper}
      className={cn(
        "min-w-16 justify-center border-transparent font-mono font-bold",
        METHOD_STYLES[upper] ?? "bg-muted text-muted-foreground",
        className,
      )}
    >
      {upper}
    </Badge>
  )
}

function statusStyle(status: string): string {
  if (status.startsWith("2")) return METHOD_STYLES.POST
  if (status.startsWith("3")) return METHOD_STYLES.GET
  if (status.startsWith("4")) return METHOD_STYLES.PUT
  if (status.startsWith("5")) return METHOD_STYLES.DELETE
  return "bg-muted text-muted-foreground"
}

export function StatusBadge({ status }: { status: string }) {
  return (
    <Badge variant="outline" className={cn("border-transparent font-mono", statusStyle(status))}>
      {status}
    </Badge>
  )
}
