package orgadmin

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type OperationRepository interface {
	LoadOperation(context.Context, identity.Actor, string) (*Operation, error)
}

func OperationPermission(kind string) string {
	return map[string]string{
		"member.create": "members.write", "class.create": "classes.write", "course.create": "courses.write",
		"assignment.create": "assignments.write", "template.create": "courses.write", "exhibition.create": "works.write",
		"quota.allocate": "quota.write", "template.use": "courses.read",
	}[kind]
}
