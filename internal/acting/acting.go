// Package acting finds the actor a call acts as. A caller that is an actor
// of another bounded context passes the access of an actor of this one
// through an ACL (actor Employee = Auth.User, RFC §23.2): the interpreter
// translates it when it checks the access. The engine decides on
// permissions and scopes before that, so it translates the same way.
package acting

import reasonr "github.com/tycheg/reasonr-compiler"

// As returns the caller as the actor of method mi's access it passes
// through an ACL: the first actor condition, in the access order the
// interpreter checks, whose actor acts as the caller's. A caller that passes
// an earlier condition as itself — any caller, its own actor type, a role it
// holds — or that passes none stays as it is.
func As(s *reasonr.Schema, caller reasonr.Caller, mi *reasonr.MethodInfo) reasonr.Caller {
	if caller.Actor == 0 || mi == nil {
		return caller
	}
	for _, acc := range mi.Access {
		switch acc.Kind {
		case reasonr.AccessAny:
			return caller
		case reasonr.AccessRole:
			for _, r := range caller.Roles {
				if r == acc.Role {
					return caller
				}
			}
		case reasonr.AccessActor:
			if acc.Actor == caller.Actor {
				return caller
			}
			if t := s.Type(acc.Actor); t != nil && t.ActsAs(caller.Actor) {
				c := caller
				c.Actor = acc.Actor
				c.Subject.Type = acc.Actor
				return c
			}
		}
	}
	return caller
}
