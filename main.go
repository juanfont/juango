package main

import (
	"embed"

	"github.com/juanfont/juango/cli"
)

// The packages a generated project gets its own copy of, with the versions of what
// they depend on and their licence. Only the module's root can embed them.
//
//go:embed admin apitoken auth clientip database frontend middleware tasks types go.mod go.sum LICENSE
var source embed.FS

func main() {
	cli.Execute(source)
}
