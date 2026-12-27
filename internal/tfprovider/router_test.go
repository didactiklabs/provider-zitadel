package tfprovider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/zitadel/zitadel-go/v3/pkg/client/zitadel/management"
	"github.com/zitadel/zitadel-go/v3/pkg/client/zitadel/project"
	"google.golang.org/grpc"
)

// projectConn is a Zitadel instance on which every project has the same name.
type projectConn struct {
	fakeConn
	name string
}

func (c *projectConn) Invoke(_ context.Context, method string, _, reply any, _ ...grpc.CallOption) error {
	c.calls.Add(1)
	if r, ok := reply.(*management.GetProjectByIDResponse); ok && strings.HasSuffix(method, "/GetProjectByID") {
		r.Project = &project.Project{Id: "1", Name: c.name}
	}
	return nil
}

// The Terraform provider has one global client per service. The calls have to
// reach the instance of the session nevertheless.
func TestSessionsAreIsolated(t *testing.T) {
	r := New().ResourcesMap["zitadel_project"]
	read := func(meta any) (*schema.ResourceData, error) {
		d := r.TestResourceData()
		d.SetId("1")
		if diags := r.ReadContext(context.Background(), d, meta); diags.HasError() {
			return nil, errorString(diags[0].Summary)
		}
		return d, nil
	}
	a, b := &projectConn{name: "a"}, &projectConn{name: "b"}
	for _, c := range []*projectConn{a, b, a} {
		d, err := read(&Session{conn: c, drop: func() {}})
		if err != nil {
			t.Fatal(err)
		}
		if got := d.Get("name"); got != c.name {
			t.Errorf("got project %q from the instance %q", got, c.name)
		}
	}
	if a.calls.Load() != 2 || b.calls.Load() != 1 {
		t.Errorf("got %d and %d calls", a.calls.Load(), b.calls.Load())
	}
	for _, meta := range []any{nil, (*Session)(nil), "x"} {
		if _, err := read(meta); err == nil {
			t.Errorf("no error for the provider metadata %v", meta)
		}
	}
}

type errorString string

func (e errorString) Error() string { return string(e) }

func TestNoCallWithoutSession(t *testing.T) {
	if err := routeUnary(context.Background(), "/m", nil, nil, nil, nil); err == nil {
		t.Error("a unary call without a session succeeded")
	}
	if _, err := routeStream(context.Background(), nil, nil, "/m", nil); err == nil {
		t.Error("a stream without a session was opened")
	}
}
