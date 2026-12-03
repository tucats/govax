package dcl

import "github.com/tucats/govax/internal/vmserrors"

// Dispatch calls the Handler bound (via Bind) to r's active entry, which
// reads the command's parameters and qualifiers from r. If no handler is
// bound to the active entry, it returns CLI_NOHANDLER.
func (g *Grammar) Dispatch(r *Result) error {
	h, ok := g.handlers[r.Active]
	if !ok {
		return vmserrors.New(vmserrors.CLI_NOHANDLER, r.Active)
	}

	return h(r)
}
